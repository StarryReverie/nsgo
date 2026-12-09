package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	projectcfg "github.com/nsgo-dev/nsgo/project"
)

// TestWebOfflineRelease exercises packaged apps with HTTP caching disabled.
// A live old page can still load its assets while a new release installs.
func TestWebOfflineRelease(t *testing.T) {
	if testing.Short() {
		t.Skip("builds two web releases")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	appDir := t.TempDir()
	writeFiles(t, appDir, map[string]string{
		"go.mod":    "module example.com/offline\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum":    string(sum),
		"nsgo.yaml": "name: Example\nid: com.example.offline\nweb:\n  offline: true\n",
		"main.go": `package main

import (
	_ "embed"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

//go:embed payload.bin
var payload []byte

func main() {
	nsgo.Run(func(*core.Scope) core.Node {
		return core.Text{Content: "Release " + core.App().Version + string(payload[:1]) }
	})
}
`,
	})
	const payloadSize = 20 << 20
	payload, err := os.Create(filepath.Join(appDir, "payload.bin"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := payload.Write(bytes.Repeat([]byte("!"), payloadSize)); err != nil {
		payload.Close()
		t.Fatal(err)
	}
	if err := payload.Close(); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	p, err := load(appDir)
	if err != nil {
		t.Fatal(err)
	}
	p.Release = true
	build := func(version, asset string) (string, webApp) {
		t.Helper()
		p.Version = version
		writeFiles(t, appDir, map[string]string{"resources/sound clip.bin": asset})
		dir := t.TempDir()
		if err := buildWeb(t.Context(), p, dir, false); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "nsgo.json"))
		if err != nil {
			t.Fatal(err)
		}
		var app webApp
		if err := json.Unmarshal(data, &app); err != nil {
			t.Fatal(err)
		}
		info, err := os.Stat(filepath.Join(dir, app.Wasm))
		if err != nil {
			t.Fatal(err)
		}
		if info.Size() < payloadSize {
			t.Fatalf("test module is only %d bytes", info.Size())
		}
		return dir, app
	}
	oldDir, oldApp := build("1.0.0", "old-generation")
	newDir, newApp := build("2.0.0", "new-generation")
	if oldApp.Wasm == newApp.Wasm {
		t.Fatal("both releases use the same module")
	}
	p.Web.Offline = projectcfg.WebOfflineConfig{}
	plainDir, plainApp := build("2.0.0", "new-generation")
	if plainApp.Wasm != newApp.Wasm || plainApp.Loader != newApp.Loader {
		t.Fatal("enabling offline delivery changed the app module or loader")
	}
	if _, err := os.Stat(filepath.Join(plainDir, offlineWorkerName)); !os.IsNotExist(err) {
		t.Fatalf("a default build has a service worker: %v", err)
	}
	plainPage, err := os.ReadFile(filepath.Join(plainDir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(plainPage), `href="manifest.webmanifest"`) {
		t.Fatal("a default build's page lost its existing manifest")
	}

	var deployed atomic.Bool
	var disconnected atomic.Bool
	var oldDownloads atomic.Int64
	oldFiles := http.StripPrefix("/game/", http.FileServer(http.Dir(oldDir)))
	newFiles := http.StripPrefix("/game/", http.FileServer(http.Dir(newDir)))
	oldModule := oldApp.WasmGzip
	if oldModule == "" {
		oldModule = oldApp.Wasm
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if disconnected.Load() {
			conn, _, err := http.NewResponseController(w).Hijack()
			if err == nil {
				conn.Close()
			}
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", strictPolicy)
		if r.URL.Path == "/observer" {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, "<!doctype html><title>Observer</title>")
			return
		}
		if deployed.Load() {
			newFiles.ServeHTTP(w, r)
			return
		}
		if r.URL.Path == "/game/"+oldModule {
			oldDownloads.Add(1)
		}
		oldFiles.ServeHTTP(w, r)
	}))
	defer server.Close()
	browser, err := startBrowser(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()

	open := func(path string) (*webPage, string) {
		t.Helper()
		raw, err := browser.call("", "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			t.Fatal(err)
		}
		var target struct{ TargetID string }
		if err := json.Unmarshal(raw, &target); err != nil {
			t.Fatal(err)
		}
		raw, err = browser.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
		if err != nil {
			t.Fatal(err)
		}
		var attached struct{ SessionID string }
		if err := json.Unmarshal(raw, &attached); err != nil {
			t.Fatal(err)
		}
		pg := &webPage{b: browser, session: attached.SessionID}
		if _, err := pg.call("Page.navigate", map[string]any{"url": server.URL + path}); err != nil {
			t.Fatal(err)
		}
		return pg, target.TargetID
	}
	closeTab := func(id string) {
		t.Helper()
		if _, err := browser.call("", "Target.closeTarget", map[string]any{"targetId": id}); err != nil {
			t.Fatal(err)
		}
	}
	eval := func(pg *webPage, expression string) any {
		t.Helper()
		raw, err := pg.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true})
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Result struct{ Value any } }
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result.Result.Value
	}
	wait := func(pg *webPage, expression string, want any) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for {
			if got := eval(pg, expression); got == want {
				return
			} else if time.Now().After(deadline) {
				t.Fatalf("%s = %v, want %v", expression, got, want)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}
	cacheNames := `caches.keys().then(names => names.filter(name => name.startsWith("nsgo-offline:")).join(","))`
	assetURL := func(app webApp) string {
		return (&url.URL{Path: "/game/" + app.Resources["sound clip.bin"]}).EscapedPath()
	}
	readAsset := func(app webApp) string {
		return fmt.Sprintf("fetch(%q).then(r => r.text())", assetURL(app))
	}
	observer, _ := open("/observer")
	old, oldID := open("/game/")
	wait(old, `document.body?.innerText`, "Release 1.0.0!")
	wait(old, `Boolean(navigator.serviceWorker.controller)`, true)
	initialCache, _ := eval(observer, cacheNames).(string)
	if initialCache == "" || strings.Contains(initialCache, ",") {
		t.Fatalf("expected one installed offline cache, got %q", initialCache)
	}
	downloads := oldDownloads.Load()
	if downloads == 0 {
		t.Fatalf("first visit never downloaded %s", oldModule)
	}
	returning, returningID := open("/game/index.html?second=1")
	wait(returning, `document.body?.innerText`, "Release 1.0.0!")
	if got := oldDownloads.Load(); got != downloads {
		t.Fatalf("second visit downloaded the module again (%d -> %d)", downloads, got)
	}
	closeTab(returningID)

	deployed.Store(true)
	current, currentID := open("/game/?update=1")
	wait(current, `document.body?.innerText`, "Release 2.0.0!")
	wait(current, readAsset(newApp), "new-generation")
	wait(old, readAsset(oldApp), "old-generation")
	wait(observer, `navigator.serviceWorker.getRegistration("/game/").then(r => r?.waiting?.state)`, "installed")
	// The new page is still controlled by the old worker while the old tab
	// lives. Both generations' verified assets must work without the server.
	disconnected.Store(true)
	wait(current, readAsset(newApp), "new-generation")
	wait(old, readAsset(oldApp), "old-generation")
	disconnected.Store(false)
	closeTab(oldID)
	closeTab(currentID)
	wait(observer, `navigator.serviceWorker.getRegistration("/game/").then(r => r?.active?.state === "activated" && !r?.waiting)`, true)
	newCache, _ := eval(observer, cacheNames).(string)
	if newCache == "" || newCache == initialCache || strings.Contains(newCache, ",") {
		t.Fatalf("new cache = %q, old cache = %q", newCache, initialCache)
	}

	server.Close()
	offline, _ := open("/game/index.html?offline=1")
	wait(offline, `document.body?.innerText`, "Release 2.0.0!")
	wait(offline, readAsset(newApp), "new-generation")
	rangeRead := fmt.Sprintf(`fetch(%q, { headers: { Range: "bytes=4-7" } }).then(async r => r.status + " " + await r.text())`, assetURL(newApp))
	wait(offline, rangeRead, "206 gene")
}

func parseOfflineWorkerManifest(t *testing.T, source string) (version string, precache, runtime []offlineFile) {
	t.Helper()
	vMatch := regexp.MustCompile(`(?m)^const version = "([^"]+)";$`).FindStringSubmatch(source)
	if vMatch == nil {
		t.Fatalf("missing version in %s", offlineWorkerName)
	}
	fMatch := regexp.MustCompile(`(?m)^const files = (\[.*\]);$`).FindStringSubmatch(source)
	if fMatch == nil {
		t.Fatalf("missing files in %s", offlineWorkerName)
	}
	rMatch := regexp.MustCompile(`(?m)^const runtime = (\[.*\]);$`).FindStringSubmatch(source)
	if rMatch == nil {
		t.Fatalf("missing runtime in %s", offlineWorkerName)
	}
	if err := json.Unmarshal([]byte(fMatch[1]), &precache); err != nil {
		t.Fatalf("unmarshal files: %v", err)
	}
	if err := json.Unmarshal([]byte(rMatch[1]), &runtime); err != nil {
		t.Fatalf("unmarshal runtime: %v", err)
	}
	return vMatch[1], precache, runtime
}

func offlineFileURLs(list []offlineFile) []string {
	urls := make([]string, len(list))
	for i, f := range list {
		urls[i] = f.URL
	}
	return urls
}

func TestWriteOfflineWorkerSplit(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"index.html":       "<!doctype html>",
		"app.wasm":         "wasm-bytes",
		"level1/map.json":  `{"level":1}`,
		"level2/map.json":  `{"level":2}`,
		"level2/music.bin": "0123456789",
	})
	if err := writeOfflineWorker(dir,
		[]string{"index.html", "app.wasm", "level1/map.json", "app.wasm"},
		[]string{"level2/map.json", "level1/map.json", "level2/music.bin"},
	); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(dir, offlineWorkerName))
	if err != nil {
		t.Fatal(err)
	}
	v1, precache, runtime := parseOfflineWorkerManifest(t, string(raw))
	if want := []string{"./app.wasm", "./index.html", "./level1/map.json"}; !slices.Equal(offlineFileURLs(precache), want) {
		t.Fatalf("files = %v, want %v", offlineFileURLs(precache), want)
	}
	if want := []string{"./level2/map.json", "./level2/music.bin"}; !slices.Equal(offlineFileURLs(runtime), want) {
		t.Fatalf("runtime = %v, want %v", offlineFileURLs(runtime), want)
	}
	for _, f := range append(slices.Clone(precache), runtime...) {
		if !strings.HasPrefix(f.Integrity, "sha256-") {
			t.Errorf("file %s missing sha256 integrity: %q", f.URL, f.Integrity)
		}
	}

	// Changing runtime assets must change the worker version hash.
	if err := writeOfflineWorker(dir,
		[]string{"index.html", "app.wasm", "level1/map.json"},
		[]string{"level2/map.json"},
	); err != nil {
		t.Fatal(err)
	}
	raw2, err := os.ReadFile(filepath.Join(dir, offlineWorkerName))
	if err != nil {
		t.Fatal(err)
	}
	v2, _, _ := parseOfflineWorkerManifest(t, string(raw2))
	if v1 == v2 {
		t.Fatalf("version did not change when runtime list changed (%s)", v1)
	}
}

func TestWebOfflinePrecacheManifest(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")

	build := func(offlineYAML string) (webApp, []string, []string) {
		t.Helper()
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"go.mod":                    "module example.com/precache\n\ngo 1.27.4\n",
			"main.go":                   "package main\n\nfunc main() {}\n",
			"nsgo.yaml":                 "name: Precache\nweb:\n  offline:\n" + offlineYAML,
			"resources/level1/map.json": `{"level":1}`,
			"resources/level1/sub/a.go": "level1-sub",
			"resources/level2/map.json": `{"level":2}`,
			"resources/level2/bgm.bin":  "0123456789",
		})
		if offlineYAML == "true\n" {
			writeFiles(t, dir, map[string]string{
				"nsgo.yaml": "name: Precache\nweb:\n  offline: true\n",
			})
		}
		p, err := load(dir)
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		if err := buildWeb(t.Context(), p, out, false); err != nil {
			t.Fatal(err)
		}
		var app webApp
		data, err := os.ReadFile(filepath.Join(out, "nsgo.json"))
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &app); err != nil {
			t.Fatal(err)
		}
		sw, err := os.ReadFile(filepath.Join(out, offlineWorkerName))
		if err != nil {
			t.Fatal(err)
		}
		_, precache, runtime := parseOfflineWorkerManifest(t, string(sw))
		return app, offlineFileURLs(precache), offlineFileURLs(runtime)
	}

	t.Run("offline true caches everything", func(t *testing.T) {
		app, precache, runtime := build("true\n")
		if len(runtime) != 0 {
			t.Fatalf("offline: true put %v in runtime, want empty", runtime)
		}
		for rel, hashed := range app.Resources {
			if !slices.Contains(precache, "./"+hashed) {
				t.Errorf("offline: true omitted resource %s (%s) from precache", rel, hashed)
			}
		}
	})

	t.Run("precache glob splits level1 and level2", func(t *testing.T) {
		app, precache, runtime := build("    precache: [resources/level1/**]\n    runtime: cache-first\n")
		wasmCore := app.WasmGzip
		if wasmCore == "" {
			wasmCore = app.Wasm
		}
		for _, core := range []string{"./index.html", "./" + wasmCore, "./" + app.Loader, "./" + app.Exec} {
			if !slices.Contains(precache, core) {
				t.Errorf("core file %s missing from precache %v", core, precache)
			}
		}
		for _, rel := range []string{"level1/map.json", "level1/sub/a.go"} {
			url := "./" + app.Resources[rel]
			if !slices.Contains(precache, url) || slices.Contains(runtime, url) {
				t.Errorf("level1 resource %s (%s) not solely in precache (precache=%v runtime=%v)", rel, url, precache, runtime)
			}
		}
		for _, rel := range []string{"level2/map.json", "level2/bgm.bin"} {
			url := "./" + app.Resources[rel]
			if slices.Contains(precache, url) || !slices.Contains(runtime, url) {
				t.Errorf("level2 resource %s (%s) not solely in runtime (precache=%v runtime=%v)", rel, url, precache, runtime)
			}
		}
	})
}

// TestWebOfflinePrecacheAndRuntimeCache verifies that with
// precache: ["resources/level1/**"], a first visit downloads only precached
// files plus the module and loader, and visiting level 2 online caches it so
// level 2 loads offline (including Range requests).
func TestWebOfflinePrecacheAndRuntimeCache(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a web release and runs a headless browser")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	appDir := t.TempDir()
	writeFiles(t, appDir, map[string]string{
		"go.mod": "module example.com/offlineprecache\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum": string(sum),
		"nsgo.yaml": `name: Precache Game
id: com.example.offlineprecache
web:
  offline:
    precache:
      - resources/level1/**
    runtime: cache-first
`,
		"resources/level1/data.txt":  "level-1-content",
		"resources/level2/data.txt":  "level-2-content",
		"resources/level2/music.bin": "0123456789",
		"resources/level3/data.txt":  "level-3-content",
		"main.go": `package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	nsgo.Run(func(*core.Scope) core.Node {
		return core.Text{Content: "Precache ready"}
	})
}
`,
	})
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	p, err := load(appDir)
	if err != nil {
		t.Fatal(err)
	}
	p.Release = true
	siteDir := t.TempDir()
	if err := buildWeb(t.Context(), p, siteDir, false); err != nil {
		t.Fatal(err)
	}
	var app webApp
	data, err := os.ReadFile(filepath.Join(siteDir, "nsgo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &app); err != nil {
		t.Fatal(err)
	}

	var mu sync.Mutex
	hits := map[string]int{}
	files := http.StripPrefix("/game/", http.FileServer(http.Dir(siteDir)))
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		hits[r.URL.Path]++
		mu.Unlock()
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("Content-Security-Policy", strictPolicy)
		files.ServeHTTP(w, r)
	}))
	defer server.Close()
	hitCount := func(path string) int {
		mu.Lock()
		defer mu.Unlock()
		return hits[path]
	}

	browser, err := startBrowser(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()

	open := func(path string) (*webPage, string) {
		t.Helper()
		raw, err := browser.call("", "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			t.Fatal(err)
		}
		var target struct{ TargetID string }
		if err := json.Unmarshal(raw, &target); err != nil {
			t.Fatal(err)
		}
		raw, err = browser.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
		if err != nil {
			t.Fatal(err)
		}
		var attached struct{ SessionID string }
		if err := json.Unmarshal(raw, &attached); err != nil {
			t.Fatal(err)
		}
		pg := &webPage{b: browser, session: attached.SessionID}
		if _, err := pg.call("Page.navigate", map[string]any{"url": server.URL + path}); err != nil {
			t.Fatal(err)
		}
		return pg, target.TargetID
	}
	eval := func(pg *webPage, expression string) any {
		t.Helper()
		raw, err := pg.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true, "awaitPromise": true})
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Result struct{ Value any } }
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result.Result.Value
	}
	wait := func(pg *webPage, expression string, want any) {
		t.Helper()
		deadline := time.Now().Add(25 * time.Second)
		for {
			if got := eval(pg, expression); got == want {
				return
			} else if time.Now().After(deadline) {
				t.Fatalf("%s = %v, want %v", expression, got, want)
			}
			time.Sleep(100 * time.Millisecond)
		}
	}

	resPath := func(rel string) string {
		return (&url.URL{Path: "/game/" + app.Resources[rel]}).EscapedPath()
	}
	level1URL := resPath("level1/data.txt")
	level2URL := resPath("level2/data.txt")
	level2MusicURL := resPath("level2/music.bin")
	level3URL := resPath("level3/data.txt")

	pg, pgID := open("/game/")
	wait(pg, `document.body?.innerText`, "Precache ready")
	wait(pg, `Boolean(navigator.serviceWorker.controller)`, true)

	// First visit downloads precached level1 assets, and NOT level2 or level3.
	if hitCount(level1URL) == 0 {
		t.Fatalf("first visit did not precache %s", level1URL)
	}
	if hitCount(level2URL) != 0 || hitCount(level2MusicURL) != 0 || hitCount(level3URL) != 0 {
		t.Fatalf("first visit downloaded non-precached resources: level2=%d music=%d level3=%d",
			hitCount(level2URL), hitCount(level2MusicURL), hitCount(level3URL))
	}

	// Visit level 2 online (both normal fetch and a Range request on audio/binary).
	wait(pg, fmt.Sprintf(`fetch(%q).then(r => r.text())`, level2URL), "level-2-content")
	wait(pg, fmt.Sprintf(`fetch(%q, { headers: { Range: "bytes=2-5" } }).then(async r => r.status + " " + await r.text())`, level2MusicURL), "206 2345")
	if hitCount(level2URL) != 1 || hitCount(level2MusicURL) != 1 {
		t.Fatalf("expected one network fetch per visited level2 asset, got level2=%d music=%d",
			hitCount(level2URL), hitCount(level2MusicURL))
	}
	if _, err := browser.call("", "Target.closeTarget", map[string]any{"targetId": pgID}); err != nil {
		t.Fatal(err)
	}

	// Go offline: level 1 (precached) and level 2 (visited online) must load;
	// level 3 (never visited) must fail.
	server.Close()
	offlinePg, _ := open("/game/index.html?offline=1")
	wait(offlinePg, `document.body?.innerText`, "Precache ready")
	wait(offlinePg, fmt.Sprintf(`fetch(%q).then(r => r.text())`, level1URL), "level-1-content")
	wait(offlinePg, fmt.Sprintf(`fetch(%q).then(r => r.text())`, level2URL), "level-2-content")
	wait(offlinePg, fmt.Sprintf(`fetch(%q).then(r => r.text())`, level2MusicURL), "0123456789")
	wait(offlinePg, fmt.Sprintf(`fetch(%q, { headers: { Range: "bytes=4-7" } }).then(async r => r.status + " " + await r.text())`, level2MusicURL), "206 4567")
	wait(offlinePg, fmt.Sprintf(`fetch(%q).then(() => "loaded", () => "failed")`, level3URL), "failed")
}

func TestWebOfflineSplitBrotliAndLazyPrecache(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")

	appDir := t.TempDir()
	writeFiles(t, appDir, map[string]string{
		"go.mod": "module example.com/offlinesplit\n\ngo 1.27.5\n",
		"feat/feat.go": `package feat

import "fmt"

//go:noinline
func Hello(n int) string {
	ch := make(chan string, 1)
	go func() { ch <- fmt.Sprintf("feat-%d", n) }()
	return <-ch
}
`,
		"extra/extra.go": `package extra

import "fmt"

//go:noinline
func World(n int) string {
	ch := make(chan string, 1)
	go func() { ch <- fmt.Sprintf("extra-%d", n) }()
	return <-ch
}
`,
		"main.go": `package main

import (
	"fmt"
	"os"

	"example.com/offlinesplit/extra"
	"example.com/offlinesplit/feat"
)

var (
	deferredFeat  = feat.Hello
	deferredExtra = extra.World
)

func main() {
	if len(os.Args) > 99 {
		fmt.Println(deferredFeat(1), deferredExtra(2))
	}
}
`,
		"resources/level1/a.txt": "level1",
	})

	build := func(offlineYAML string) (webApp, []string, []string) {
		t.Helper()
		yaml := "name: SplitOffline\nweb:\n  compress: brotli\n  offline:" + offlineYAML + `
wasm:
  split: always
  mode: shared
  max_chunk_bytes: 350000
  externalize_data: true
  chunks:
    - name: feat
      packages:
        - example.com/offlinesplit/feat
    - name: extra
      packages:
        - example.com/offlinesplit/extra
`
		writeFiles(t, appDir, map[string]string{"nsgo.yaml": yaml})
		p, err := load(appDir)
		if err != nil {
			t.Fatal(err)
		}
		out := t.TempDir()
		if err := buildWeb(t.Context(), p, out, false); err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(out, "nsgo.json"))
		if err != nil {
			t.Fatal(err)
		}
		var app webApp
		if err := json.Unmarshal(data, &app); err != nil {
			t.Fatal(err)
		}
		sw, err := os.ReadFile(filepath.Join(out, offlineWorkerName))
		if err != nil {
			t.Fatal(err)
		}
		_, precache, runtime := parseOfflineWorkerManifest(t, string(sw))
		return app, offlineFileURLs(precache), offlineFileURLs(runtime)
	}

	assertBoth := func(t *testing.T, label, plain, brotliPath string, wantIn, wantNotIn []string) {
		t.Helper()
		if brotliPath == "" {
			t.Fatalf("%s: expected brotli copy to be emitted", label)
		}
		for _, name := range []string{"./" + brotliPath, "./" + plain} {
			if !slices.Contains(wantIn, name) {
				t.Errorf("%s: missing %s from expected manifest list %v", label, name, wantIn)
			}
			if slices.Contains(wantNotIn, name) {
				t.Errorf("%s: unexpected %s in other manifest list %v", label, name, wantNotIn)
			}
		}
	}

	t.Run("brotli offline true precaches split boot lazy and data chunks with uncompressed fallbacks", func(t *testing.T) {
		app, precache, runtime := build(" true\n")
		if len(runtime) != 0 {
			t.Fatalf("offline: true put %v in runtime, want empty", runtime)
		}
		if app.WasmChunks == nil || len(app.WasmChunks.Boot) == 0 || len(app.WasmChunks.Lazy) != 2 || len(app.WasmChunks.Data) == 0 {
			t.Fatalf("expected boot, lazy(2), and data chunks, got %+v", app.WasmChunks)
		}
		assertBoth(t, "primary", app.Wasm, app.WasmBrotli, precache, runtime)
		for i, bc := range app.WasmChunks.Boot {
			assertBoth(t, fmt.Sprintf("boot[%d]", i), bc.Wasm, bc.WasmBrotli, precache, runtime)
		}
		for name, lc := range app.WasmChunks.Lazy {
			assertBoth(t, "lazy:"+name, lc.Wasm, lc.WasmBrotli, precache, runtime)
		}
		for i, dc := range app.WasmChunks.Data {
			assertBoth(t, fmt.Sprintf("data[%d]", i), dc.File, dc.Brotli, precache, runtime)
		}
	})

	t.Run("brotli runtime policy keeps lazy chunks in runtime with uncompressed fallbacks", func(t *testing.T) {
		app, precache, runtime := build("\n    precache: [resources/level1/**]\n    runtime: cache-first\n")
		if app.WasmChunks == nil || len(app.WasmChunks.Boot) == 0 || len(app.WasmChunks.Lazy) != 2 || len(app.WasmChunks.Data) == 0 {
			t.Fatalf("expected boot, lazy(2), and data chunks, got %+v", app.WasmChunks)
		}
		assertBoth(t, "primary", app.Wasm, app.WasmBrotli, precache, runtime)
		for i, bc := range app.WasmChunks.Boot {
			assertBoth(t, fmt.Sprintf("boot[%d]", i), bc.Wasm, bc.WasmBrotli, precache, runtime)
		}
		for i, dc := range app.WasmChunks.Data {
			assertBoth(t, fmt.Sprintf("data[%d]", i), dc.File, dc.Brotli, precache, runtime)
		}
		for name, lc := range app.WasmChunks.Lazy {
			assertBoth(t, "lazy:"+name, lc.Wasm, lc.WasmBrotli, runtime, precache)
		}
	})

	t.Run("precache glob matches chunks/<name> selectively", func(t *testing.T) {
		app, precache, runtime := build("\n    precache: [chunks/feat]\n    runtime: cache-first\n")
		assertBoth(t, "lazy:feat", app.WasmChunks.Lazy["feat"].Wasm, app.WasmChunks.Lazy["feat"].WasmBrotli, precache, runtime)
		assertBoth(t, "lazy:extra", app.WasmChunks.Lazy["extra"].Wasm, app.WasmChunks.Lazy["extra"].WasmBrotli, runtime, precache)
	})
}

func findJSRuntime(t *testing.T) string {
	t.Helper()
	if node, err := exec.LookPath("node"); err == nil {
		return node
	}
	if bun, err := exec.LookPath("bun"); err == nil {
		return bun
	}
	t.Skip("neither node nor bun found on PATH")
	return ""
}

// TestOfflineWorkerMultiTabSRICache simulates a multi-tab rollout where Release
// v1's service worker remains active while Release v2's service worker has
// installed and is waiting. It verifies that v1's active worker enforces SRI
// for v2's runtime-cached lazy chunk, rejects tampered bytes, populates v2's
// cache on valid bytes, serves it offline (including Range), and keeps it after
// v2 activates.
func TestOfflineWorkerMultiTabSRICache(t *testing.T) {
	jsBin := findJSRuntime(t)

	dirV1 := t.TempDir()
	writeFiles(t, dirV1, map[string]string{
		"index.html":           "<!doctype html><title>v1</title>",
		"app.v1.wasm":          "v1-primary-wasm",
		"chunk-editor.v1.wasm": "v1-editor-chunk-0123456789",
	})
	if err := writeOfflineWorker(dirV1, []string{"index.html", "app.v1.wasm"}, []string{"chunk-editor.v1.wasm"}); err != nil {
		t.Fatal(err)
	}
	swV1, err := os.ReadFile(filepath.Join(dirV1, offlineWorkerName))
	if err != nil {
		t.Fatal(err)
	}

	dirV2 := t.TempDir()
	writeFiles(t, dirV2, map[string]string{
		"index.html":           "<!doctype html><title>v2</title>",
		"app.v2.wasm":          "v2-primary-wasm",
		"chunk-editor.v2.wasm": "v2-editor-chunk-abcdefghij",
	})
	if err := writeOfflineWorker(dirV2, []string{"index.html", "app.v2.wasm"}, []string{"chunk-editor.v2.wasm"}); err != nil {
		t.Fatal(err)
	}
	swV2, err := os.ReadFile(filepath.Join(dirV2, offlineWorkerName))
	if err != nil {
		t.Fatal(err)
	}

	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "sw-v1.js"), swV1, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(workDir, "sw-v2.js"), swV2, 0o644); err != nil {
		t.Fatal(err)
	}

	harness := `
import assert from "node:assert/strict";
import crypto from "node:crypto";
import fs from "node:fs";
import path from "node:path";
import vm from "node:vm";

const scopeHref = "https://example.com/app/";
const workDir = process.argv[2];

// In-memory CacheStorage shared by v1 and v2 workers.
const store = new Map();
function makeCache(map) {
  return {
    async put(req, res) {
      const key = typeof req === "string" ? req : req.url;
      const body = Buffer.from(await res.arrayBuffer());
      map.set(key, { status: res.status, headers: Array.from(res.headers.entries()), body });
    },
    async addAll(reqs) {
      for (const req of reqs) {
        const res = await sriFetch(req);
        if (!res.ok) throw new Error("addAll HTTP " + res.status);
        await this.put(req, res);
      }
    },
    async match(req) {
      const key = typeof req === "string" ? req : req.url;
      const hit = map.get(key);
      if (!hit) return undefined;
      return new Response(hit.body, { status: hit.status, headers: hit.headers });
    },
  };
}
const caches = {
  async open(name) {
    if (!store.has(name)) store.set(name, new Map());
    return makeCache(store.get(name));
  },
  async keys() {
    return Array.from(store.keys());
  },
  async has(name) {
    return store.has(name);
  },
  async delete(name) {
    return store.delete(name);
  },
};

const networkFiles = new Map([
  [scopeHref + "index.html", "<!doctype html><title>v1</title>"],
  [scopeHref + "app.v1.wasm", "v1-primary-wasm"],
  [scopeHref + "chunk-editor.v1.wasm", "v1-editor-chunk-0123456789"],
  [scopeHref + "app.v2.wasm", "v2-primary-wasm"],
  [scopeHref + "chunk-editor.v2.wasm", "v2-editor-chunk-abcdefghij"],
]);
let offline = false;
let tamperedV2Chunk = false;
const fetchLog = [];

async function sriFetch(input, init) {
  const req = input instanceof Request ? input : new Request(input, init);
  fetchLog.push({ url: req.url, integrity: req.integrity || "" });
  if (offline) throw new TypeError("network offline");
  if (!networkFiles.has(req.url)) return new Response("not found", { status: 404 });
  let body = networkFiles.get(req.url);
  if (tamperedV2Chunk && req.url.endsWith("chunk-editor.v2.wasm")) {
    body = "TAMPERED-MALICIOUS-BYTES!!";
  }
  const buf = Buffer.from(body);
  if (req.integrity) {
    const digest = "sha256-" + crypto.createHash("sha256").update(buf).digest("base64");
    if (digest !== req.integrity) {
      throw new TypeError("Failed to fetch: SRI mismatch for " + req.url);
    }
  }
  return new Response(buf, { status: 200, headers: { "Content-Type": "application/wasm" } });
}

function loadWorker(filename) {
  const listeners = new Map();
  const selfObj = {
    registration: { scope: scopeHref },
    clients: { async claim() {} },
    addEventListener(type, fn) { listeners.set(type, fn); },
    caches,
    fetch: sriFetch,
    URL,
    Request,
    Response,
    Headers,
  };
  selfObj.self = selfObj;
  const code = fs.readFileSync(path.join(workDir, filename), "utf8");
  vm.runInNewContext(code, selfObj, { filename });
  return {
    async dispatchLifecycle(type) {
      let pending = Promise.resolve();
      listeners.get(type)({ waitUntil(p) { pending = p; } });
      await pending;
    },
    async dispatchFetch(req) {
      let responded = false;
      let result = null;
      listeners.get("fetch")({
        request: req,
        respondWith(p) { responded = true; result = p; },
      });
      if (!responded) return null;
      return await result;
    },
  };
}

// 1. Install and activate Release v1.
const v1 = loadWorker("sw-v1.js");
await v1.dispatchLifecycle("install");
await v1.dispatchLifecycle("activate");
const keysAfterV1 = await caches.keys();
assert.equal(keysAfterV1.length, 1);
const v1CacheName = keysAfterV1[0];

// 2. Deploy Release v2: update index.html and install v2 (waiting, NOT activated).
networkFiles.set(scopeHref + "index.html", "<!doctype html><title>v2</title>");
const v2 = loadWorker("sw-v2.js");
await v2.dispatchLifecycle("install");
const keysAfterV2 = await caches.keys();
assert.equal(keysAfterV2.length, 2);
const v2CacheName = keysAfterV2.find((k) => k !== v1CacheName);
assert.ok(v2CacheName, "v2 cache must exist");

// Manifest entry must exist in v2 cache, and must NOT be served by v1 fetch handler.
const manifestHref = scopeHref + "_nsgo/offline-manifest.json";
assert.ok(store.get(v2CacheName).has(manifestHref), "v2 manifest persisted in v2 cache");
const directManifest = await v1.dispatchFetch(new Request(manifestHref));
assert.equal(directManifest, null, "internal manifest URL must not be intercepted");

// 3. New v2 tab requests v2 lazy chunk through active v1 SW while server sends TAMPERED bytes.
const v2ChunkHref = scopeHref + "chunk-editor.v2.wasm";
tamperedV2Chunk = true;
fetchLog.length = 0;
await assert.rejects(
  () => v1.dispatchFetch(new Request(v2ChunkHref)),
  /SRI mismatch/,
  "active v1 SW must reject tampered v2 lazy chunk via SRI",
);
assert.equal(fetchLog.length, 1);
assert.ok(fetchLog[0].integrity.startsWith("sha256-"), "fetch must carry v2 SRI integrity hash");
assert.equal(store.get(v1CacheName).has(v2ChunkHref), false, "tampered chunk must not enter v1 cache");
assert.equal(store.get(v2CacheName).has(v2ChunkHref), false, "tampered chunk must not enter v2 cache");

// 4. Server sends valid v2 lazy chunk: active v1 SW verifies SRI and writes into v2's cache (NOT v1's).
tamperedV2Chunk = false;
fetchLog.length = 0;
const validRes = await v1.dispatchFetch(new Request(v2ChunkHref));
assert.equal(validRes.status, 200);
assert.equal(await validRes.text(), "v2-editor-chunk-abcdefghij");
assert.equal(fetchLog.length, 1);
assert.ok(fetchLog[0].integrity.startsWith("sha256-"), "valid fetch must carry v2 SRI integrity hash");
assert.equal(store.get(v1CacheName).has(v2ChunkHref), false, "v2 chunk must not pollute v1 cache");
assert.equal(store.get(v2CacheName).has(v2ChunkHref), true, "v2 chunk must be populated in v2 cache");

// 5. Go offline: v1 SW serves v2 chunk (full and Range) from v2 cache with zero network requests.
offline = true;
fetchLog.length = 0;
const offlineRes = await v1.dispatchFetch(new Request(v2ChunkHref));
assert.equal(offlineRes.status, 200);
assert.equal(await offlineRes.text(), "v2-editor-chunk-abcdefghij");
const rangeRes = await v1.dispatchFetch(new Request(v2ChunkHref, { headers: { Range: "bytes=3-8" } }));
assert.equal(rangeRes.status, 206);
assert.equal(await rangeRes.text(), "editor");
assert.equal(fetchLog.length, 0);

// 6. Activate v2 (all v1 tabs closed): v1 cache is deleted, v2 chunk remains available offline.
await v2.dispatchLifecycle("activate");
assert.deepEqual(await caches.keys(), [v2CacheName]);
const afterActivate = await v2.dispatchFetch(new Request(v2ChunkHref));
assert.equal(afterActivate.status, 200);
assert.equal(await afterActivate.text(), "v2-editor-chunk-abcdefghij");
`
	harnessPath := filepath.Join(workDir, "test-sw.mjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(jsBin, harnessPath, workDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("multi-tab SW SRI test failed: %v\n%s", err, out)
	}
}

// TestChunkVersionMismatchClassification runs the real nsgo.js loader against
// simulated stale-deploy responses (404, SPA HTML fallback, non-WASM payload)
// and non-skew failures (500, offline, same-release 404).
func TestChunkVersionMismatchClassification(t *testing.T) {
	jsBin := findJSRuntime(t)

	workDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(workDir, "nsgo.mjs"), loaderJS, 0o644); err != nil {
		t.Fatal(err)
	}

	harness := `
import assert from "node:assert/strict";
import path from "node:path";
import { pathToFileURL } from "node:url";

const workDir = process.argv[2];
const { mount, ChunkVersionMismatchError } = await import(pathToFileURL(path.join(workDir, "nsgo.mjs")).href);

// Minimal valid WebAssembly module (magic + version) exporting mem and __nsgo_tbl.
const primaryWasm = new Uint8Array([
  0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00,
  0x04, 0x04, 0x01, 0x70, 0x00, 0x01,             // table: funcref min 1
  0x05, 0x03, 0x01, 0x00, 0x01,                   // memory: min 1 page
  0x07, 0x14, 0x02,
    0x03, 0x6d, 0x65, 0x6d, 0x02, 0x00,           // export "mem"
    0x0a, 0x5f, 0x5f, 0x6e, 0x73, 0x67, 0x6f, 0x5f, 0x74, 0x62, 0x6c, 0x01, 0x00, // export "__nsgo_tbl"
]);

globalThis.document = {
  baseURI: "https://example.com/app/",
  querySelector() { return null; },
  createElement() {
    return {
      setAttribute() {},
      remove() {},
      style: {},
    };
  },
  body: { append() {} },
};
globalThis.location = { search: "" };

let lastWasmKey = "";
globalThis.Go = class {
  argv = [];
  env = {};
  importObject = {};
  run() {
    lastWasmKey = this.env.NSGO_WASM;
    return Promise.resolve();
  }
};

const v1Config = {
  release: true,
  version: "1.0.0",
  wasm: "app.v1.wasm",
  wasmSize: primaryWasm.byteLength,
  exec: "wasm_exec.js",
  loader: "nsgo.js",
  wasmChunks: {
    mode: "shared",
    lazy: {
      editor: { wasm: "chunk-editor.v1.wasm", wasmSize: 128 },
      brotliOnly: { wasm: "chunk-br.v1.wasm", wasmBrotli: "chunk-br.v1.wasm.brotli", wasmSize: 128 },
    },
  },
};

const v2Manifest = {
  release: true,
  version: "2.0.0",
  wasm: "app.v2.wasm",
  wasmChunks: {
    mode: "shared",
    lazy: {
      editor: { wasm: "chunk-editor.v2.wasm", wasmSize: 128 },
      brotliOnly: { wasm: "chunk-br.v2.wasm", wasmBrotli: "chunk-br.v2.wasm.brotli", wasmSize: 128 },
    },
  },
};

let chunkResponder = null;
let manifestResponder = null;
let manifestFetchInits = [];

globalThis.fetch = async (url, init) => {
  const href = typeof url === "string" ? url : url.href;
  if (href.endsWith("/app.v1.wasm")) {
    return new Response(primaryWasm, { status: 200, headers: { "Content-Type": "application/wasm" } });
  }
  if (href.endsWith("/nsgo.json")) {
    manifestFetchInits.push(init);
    return manifestResponder();
  }
  return chunkResponder(href);
};

await mount(null, null, { config: v1Config, onProgress() {} });
const runtime = globalThis[lastWasmKey];
assert.equal(typeof runtime.loadChunk, "function");

// 1. Stale deploy 404 -> ChunkVersionMismatchError.
manifestFetchInits = [];
chunkResponder = () => new Response("Not Found", { status: 404 });
manifestResponder = () => new Response(JSON.stringify(v2Manifest), { status: 200, headers: { "Content-Type": "application/json" } });
await assert.rejects(
  () => runtime.loadChunk("editor"),
  (err) => {
    assert.ok(err instanceof ChunkVersionMismatchError, "expected ChunkVersionMismatchError, got " + err);
    assert.equal(err.name, "ChunkVersionMismatchError");
    assert.equal(err.chunk, "editor");
    assert.equal(err.expected, "chunk-editor.v1.wasm");
    assert.equal(err.latest, "chunk-editor.v2.wasm");
    assert.equal(err.status, 404);
    return true;
  },
);
assert.equal(manifestFetchInits.length, 1);
assert.equal(manifestFetchInits[0]?.cache, "no-store");

// 2. SPA index.html fallback (HTTP 200 text/html) -> ChunkVersionMismatchError.
chunkResponder = () => new Response("<!doctype html><html><body>SPA</body></html>", {
  status: 200,
  headers: { "Content-Type": "text/html; charset=utf-8" },
});
await assert.rejects(
  () => runtime.loadChunk("editor"),
  (err) => {
    assert.ok(err instanceof ChunkVersionMismatchError, "expected ChunkVersionMismatchError for SPA fallback, got " + err);
    assert.equal(err.chunk, "editor");
    assert.equal(err.status, 200);
    return true;
  },
);

// 3. Non-WASM bytes served as application/octet-stream (including brotli candidate) -> ChunkVersionMismatchError.
chunkResponder = () => new Response("<!doctype html><html>fallback</html>", {
  status: 200,
  headers: { "Content-Type": "application/octet-stream" },
});
await assert.rejects(
  () => runtime.loadChunk("brotliOnly"),
  (err) => {
    assert.ok(err instanceof ChunkVersionMismatchError, "expected ChunkVersionMismatchError for non-WASM bytes, got " + err);
    assert.equal(err.chunk, "brotliOnly");
    assert.equal(err.latest, "chunk-br.v2.wasm");
    return true;
  },
);

// 4. Transient HTTP 500 -> NOT ChunkVersionMismatchError (and must not probe nsgo.json).
manifestFetchInits = [];
chunkResponder = () => new Response("server error", { status: 500 });
await assert.rejects(
  () => runtime.loadChunk("editor"),
  (err) => {
    assert.equal(err instanceof ChunkVersionMismatchError, false, "HTTP 500 must not be classified as version mismatch");
    assert.match(err.message, /HTTP 500/);
    return true;
  },
);
assert.equal(manifestFetchInits.length, 0);

// 5. Offline network error -> NOT ChunkVersionMismatchError.
manifestFetchInits = [];
chunkResponder = () => { throw new TypeError("Failed to fetch"); };
await assert.rejects(
  () => runtime.loadChunk("editor"),
  (err) => {
    assert.equal(err instanceof ChunkVersionMismatchError, false, "offline error must not be classified as version mismatch");
    return true;
  },
);
assert.equal(manifestFetchInits.length, 0);

// 6. 404 when fresh nsgo.json still names the SAME v1 chunk -> NOT ChunkVersionMismatchError.
manifestFetchInits = [];
chunkResponder = () => new Response("Not Found", { status: 404 });
manifestResponder = () => new Response(JSON.stringify(v1Config), { status: 200, headers: { "Content-Type": "application/json" } });
await assert.rejects(
  () => runtime.loadChunk("editor"),
  (err) => {
    assert.equal(err instanceof ChunkVersionMismatchError, false, "same-release 404 must not be classified as version mismatch");
    assert.match(err.message, /HTTP 404/);
    return true;
  },
);
assert.equal(manifestFetchInits.length, 1);
`
	harnessPath := filepath.Join(workDir, "test-chunk-mismatch.mjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(jsBin, harnessPath, workDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("chunk version mismatch test failed: %v\n%s", err, out)
	}
}
