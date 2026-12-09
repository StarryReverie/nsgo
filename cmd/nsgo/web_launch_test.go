package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"

	projectcfg "github.com/nsgo-dev/nsgo/project"
)

// writeLaunchPNG writes a w×h opaque PNG at path.
func writeLaunchPNG(t *testing.T, path string, w, h int) {
	t.Helper()
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := range img.Pix {
		img.Pix[i] = 0xff
	}
	img.SetNRGBA(0, 0, color.NRGBA{R: 0xf2, G: 0xc1, B: 0x4e, A: 0xff})
	var out bytes.Buffer
	if err := png.Encode(&out, img); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, out.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// The launch screen's markup and render-blocking CSS honor nsgo.yaml, including an appearance pinned against the system's.
func TestWebLaunchPage(t *testing.T) {
	for _, tc := range []struct {
		name, yaml string
		html, css  []string
		not        []string
	}{
		{
			name: "system",
			yaml: "launch_screen:\n  background: \"#0b1020\"\n  image: assets/Launch.png\n  progress: \"#f2c14e\"\n  dark:\n    background: \"#05070d\"\n    image: assets/LaunchDark.png\n",
			css: []string{
				":root { --nsgo-launch-background: #0b1020; --nsgo-launch-ink: #ffffff; --nsgo-launch-progress: #f2c14e; }",
				"@media (prefers-color-scheme: dark) { :root { --nsgo-launch-background: #05070d; --nsgo-launch-ink: #ffffff; --nsgo-launch-progress: #f2c14e; } }",
				"html { background: var(--nsgo-launch-background); }",
				".nsgo-launch { color-scheme: light dark; }",
			},
			html: []string{
				`<html lang="en">`,
				`<meta name="theme-color" content="#0b1020" media="(prefers-color-scheme: light)">`,
				`<meta name="theme-color" content="#05070d" media="(prefers-color-scheme: dark)">`,
				`<link rel="preload" as="image" href="launch.png" media="(prefers-color-scheme: light)">`,
				`<link rel="preload" as="image" href="launch-dark.png" media="(prefers-color-scheme: dark)">`,
				`<source srcset="launch-dark.png" media="(prefers-color-scheme: dark)"><img class="nsgo-launch-image" src="launch.png" alt="">`,
				`<progress class="nsgo-load-progress" aria-label="Loading application"></progress>`,
			},
			not: []string{`class="nsgo-launch-name"`},
		},
		{
			name: "pinned dark",
			yaml: "appearance: dark\nlaunch_screen:\n  background: \"#F5F1EA\"\n  image: assets/Launch.png\n  dark:\n    background: \"#201C26\"\n",
			css: []string{
				":root { --nsgo-launch-background: #201C26; --nsgo-launch-ink: #ffffff; }",
			},
			html: []string{
				`<html lang="en">`,
				`<meta name="color-scheme" content="dark">`,
				`<meta name="theme-color" content="#201C26">`,
				`<img class="nsgo-launch-image" src="launch.png" alt="">`,
			},
			not: []string{"prefers-color-scheme", "color-scheme: light dark", "#F5F1EA", "launch-dark.png"},
		},
		{
			name: "pinned dark with a single background",
			yaml: "appearance: dark\nlaunch_screen:\n  background: \"#0D1117\"\n",
			html: []string{`<meta name="color-scheme" content="dark">`, `<meta name="theme-color" content="#0D1117">`},
			not:  []string{"prefers-color-scheme"},
		},
		{
			name: "pinned dark without a background",
			yaml: "appearance: dark\nlaunch_screen:\n  image: assets/Launch.png\n",
			html: []string{`<meta name="color-scheme" content="dark">`, `<meta name="theme-color" content="#000000">`},
			not:  []string{"prefers-color-scheme"},
		},
		{
			name: "pinned light",
			yaml: "appearance: light\nlaunch_screen:\n  background: \"#F5F1EA\"\n  dark:\n    background: \"#201C26\"\n",
			html: []string{`<meta name="color-scheme" content="light">`, `<meta name="theme-color" content="#F5F1EA">`},
			not:  []string{"prefers-color-scheme", "#201C26"},
		},
		{
			name: "light background",
			yaml: "i18n:\n  source: ja\nlaunch_screen:\n  background: \"#F5F1EA\"\n",
			css: []string{
				":root { --nsgo-launch-background: #F5F1EA; --nsgo-launch-ink: #000000; }",
				".nsgo-launch { color-scheme: light dark; }",
			},
			html: []string{
				`<html lang="ja">`,
				`<meta name="theme-color" content="#F5F1EA">`,
				`<img class="nsgo-launch-icon" src="icon.png" alt="">`,
				`<div class="nsgo-launch-name">Tom &amp; Jerry</div>`,
			},
			not: []string{`class="nsgo-launch-image"`, "prefers-color-scheme: dark"},
		},
		{
			name: "matching dark background",
			yaml: "launch_screen:\n  background: \"#101418\"\n  dark:\n    background: \"#101418\"\n",
			css: []string{
				":root { --nsgo-launch-background: #101418; --nsgo-launch-ink: #ffffff; }",
				"html { background: var(--nsgo-launch-background); }",
			},
			html: []string{
				`<html lang="en">`,
				`<meta name="theme-color" content="#101418">`,
			},
			not: []string{"prefers-color-scheme"},
		},
		{
			name: "none",
			html: []string{`<html lang="en">`, `<div class="nsgo-launch-name">Tom &amp; Jerry</div>`},
			css:  []string{".nsgo-launch { color-scheme: light dark; }", ".nsgo-launch {"},
			not:  []string{":root {", "html { background", "--nsgo-launch-background:", `name="theme-color"`},
		},
		{
			name: "pinned light without launch screen",
			yaml: "appearance: light\n",
			html: []string{
				`<html lang="en">`,
				`<meta name="color-scheme" content="light">`,
				`<meta name="theme-color" content="#ffffff">`,
				`<div class="nsgo-launch-name">Tom &amp; Jerry</div>`,
			},
			css: []string{".nsgo-launch {"},
			not: []string{":root {", "color-scheme: light dark", "html { background"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeLaunchPNG(t, filepath.Join(dir, "assets", "Launch.png"), 1024, 512)
			writeLaunchPNG(t, filepath.Join(dir, "assets", "LaunchDark.png"), 64, 64)
			if err := os.WriteFile(filepath.Join(dir, "nsgo.yaml"), []byte("name: Tom & Jerry\n"+tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := load(dir)
			if err != nil {
				t.Fatal(err)
			}
			written := map[string][]byte{}
			launch, err := p.webLaunchScreen(func(name string, data []byte) (string, error) {
				written[name] = data
				return name, nil
			})
			if err != nil {
				t.Fatal(err)
			}
			var page bytes.Buffer
			data := p.webPage("", false)
			data["Icon"] = "icon.png"
			data["Style"] = "page.css"
			data["Exec"] = "exec.js"
			data["Module"] = "mount.js"
			data["Launch"] = launch
			if err := indexHTML.Execute(&page, data); err != nil {
				t.Fatal(err)
			}
			html, css := page.String(), string(pageCSS(p, launch.Style))
			for _, want := range tc.html {
				if !strings.Contains(html, want) {
					t.Errorf("index.html lacks %q:\n%s", want, html)
				}
			}
			for _, want := range tc.css {
				if !strings.Contains(css, want) {
					t.Errorf("page.css lacks %q:\n%s", want, css)
				}
			}
			for _, not := range tc.not {
				if strings.Contains(html, not) || strings.Contains(css, not) {
					t.Errorf("index.html or page.css has %q", not)
				}
			}
			if strings.Contains(css, ":root { }") {
				t.Errorf("page.css has empty :root rule:\n%s", css)
			}
			if strings.Contains(html, "<style>") || !strings.Contains(html, `<link rel="stylesheet" href="page.css">`) {
				t.Error("index.html does not use only the external stylesheet")
			}
			if data, ok := written["launch.png"]; ok {
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				// Within 3× the 128 points it shows at, in proportion.
				if b := img.Bounds(); b.Dx() != 384 || b.Dy() != 192 {
					t.Errorf("launch.png is %v, want 384×192", b.Size())
				}
			}
			if data, ok := written["launch-dark.png"]; ok {
				img, err := png.Decode(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
				if b := img.Bounds(); b.Dx() != 64 {
					t.Errorf("a small launch image was resized to %v", b.Size())
				}
			}
		})
	}
}

// A published web app shows its styled launch screen while WebAssembly loads, then mounts and lays out its views under a policy that disallows inline styles.
func TestPublishedWebAppShowsLaunchScreen(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a published web app")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	sum, err := os.ReadFile(filepath.Join(root, "go.sum"))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod": "module example.com/weblaunch\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum": string(sum),
		"nsgo.yaml": `name: Orbit
id: dev.nsgo.WebLaunch2901
web:
  orientation: landscape
launch_screen:
  background: "#0b1020"
  image: assets/Launch.png
  progress: "#f2c14e"
  dark:
    background: "#05070d"
`,
		"main.go": `package main
import (
 "github.com/nsgo-dev/nsgo"
 "github.com/nsgo-dev/nsgo/core"
)
func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		scroll := &core.Ref{}
		return core.View{Children: []core.Node{
			core.View{TestID: "styled", Class: "w-[123px] h-[45px] p-[8px] bg-[#123456]", PointerEvents: core.PointerEventsNone, Children: []core.Node{
				core.Text{TestID: "caption", Content: "Orbit ready", Class: "text-[#abcdef]"},
			}},
			core.View{Style: core.Style{Width: core.Pt(180), Height: core.Pt(80)}, Children: []core.Node{
				core.Scroll{Ref: scroll, TestID: "scroll", Style: core.Style{FlexGrow: 1},
					EdgeEffects: core.EdgeEffects{Top: core.EdgeEffectHard},
					Children: []core.Node{core.View{Style: core.Style{Height: core.Pt(200)}}}},
				core.View{EdgeBar: core.EdgeBar{Scroll: scroll, Side: core.SideTop},
					Style: core.Style{Position: core.Absolute, Top: core.Pt(0), Left: core.Pt(0), Right: core.Pt(0), Height: core.Pt(16)}},
			}},
		}}
	})
}
`,
	})
	writeLaunchPNG(t, filepath.Join(dir, "assets", "Launch.png"), 512, 512)
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	p, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	p.Release = true
	out := t.TempDir()
	if err := buildWeb(ctx, p, out, false); err != nil {
		t.Fatal(err)
	}
	index, err := os.ReadFile(filepath.Join(out, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		`<html lang="en">`,
		`<meta name="theme-color" content="#0b1020" media="(prefers-color-scheme: light)">`,
		`<meta name="theme-color" content="#05070d" media="(prefers-color-scheme: dark)">`,
	} {
		if !bytes.Contains(index, []byte(want)) {
			t.Errorf("index.html lacks %q:\n%s", want, index)
		}
	}
	manifestData, err := os.ReadFile(filepath.Join(out, "manifest.webmanifest"))
	if err != nil {
		t.Fatal(err)
	}
	var manifest webManifest
	if err := json.Unmarshal(manifestData, &manifest); err != nil {
		t.Fatal(err)
	}
	if manifest.BackgroundColor != "#0b1020" || manifest.ThemeColor != "#0b1020" || manifest.Orientation != "landscape" || manifest.Lang != "en" {
		t.Errorf("manifest.webmanifest = %+v", manifest)
	}
	launchImage := regexp.MustCompile(`<img class="nsgo-launch-image" src="(launch\.[0-9a-f]{10}\.png)"`).FindSubmatch(index)
	if launchImage == nil || !bytes.Contains(index, []byte(`<link rel="preload" as="image" href="`+string(launchImage[1])+`">`)) {
		t.Fatalf("index.html does not show and preload a hashed launch image:\n%s", index)
	}
	if _, err := os.Stat(filepath.Join(out, string(launchImage[1]))); err != nil {
		t.Fatal(err)
	}

	// An offline release caches its hashed launch image in nsgo-sw.js.
	offlineProject := *p
	offlineProject.Web.Offline = projectcfg.WebOfflineConfig{Enabled: true, PrecacheAll: true}
	outOffline := t.TempDir()
	if err := buildWeb(ctx, &offlineProject, outOffline, false); err != nil {
		t.Fatal(err)
	}
	worker, err := os.ReadFile(filepath.Join(outOffline, offlineWorkerName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(worker, []byte(`"./`+string(launchImage[1])+`"`)) {
		t.Errorf("%s does not cache launch image %s:\n%s", offlineWorkerName, launchImage[1], worker)
	}

	// The module waits for the test, which holds the page on its launch screen
	// and releases it only once its request waits on the gate: a page asks for
	// its module only after its scripts load, which can be after its launch image.
	var mu sync.Mutex
	gate := make(chan struct{})
	asked := make(chan struct{}, 1)
	site := webFiles(out)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		policy := "default-src 'self'; script-src 'self' 'wasm-unsafe-eval'"
		if r.URL.Query().Has("style-src") {
			policy += "; style-src 'self'"
		}
		w.Header().Set("Content-Security-Policy", policy)
		w.Header().Set("Cache-Control", "no-store")
		if strings.Contains(r.URL.Path, ".wasm") {
			mu.Lock()
			wait := gate
			mu.Unlock()
			select {
			case asked <- struct{}{}:
			default:
			}
			select {
			case <-wait:
			case <-r.Context().Done():
				return
			}
		}
		site.ServeHTTP(w, r)
	}))
	defer server.Close()
	browser, err := startBrowser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()
	var console strings.Builder
	page, closePage, err := openWebPage(browser, webPageOptions{url: "about:blank", width: 640, height: 480, out: &console})
	if err != nil {
		t.Fatal(err)
	}
	defer closePage()
	_, err = page.call("Page.addScriptToEvaluateOnNewDocument", map[string]any{"source": `
		globalThis.styleViolations = [];
		document.addEventListener("securitypolicyviolation", event => {
			if (event.effectiveDirective.startsWith("style-src")) {
				styleViolations.push(event.effectiveDirective + ": " + event.blockedURI);
			}
		});
	`})
	if err != nil {
		t.Fatal(err)
	}
	navigate := func(path string) {
		t.Helper()
		if _, err := page.call("Page.navigate", map[string]any{"url": server.URL + path}); err != nil {
			t.Fatal(err)
		}
	}
	eval := func(expression string) any {
		t.Helper()
		raw, err := page.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true})
		if err != nil {
			return nil
		}
		var result struct{ Result struct{ Value any } }
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result.Result.Value
	}
	waitFor := func(what, expression string) {
		t.Helper()
		deadline := time.Now().Add(60 * time.Second)
		for eval(expression) != true {
			if time.Now().After(deadline) {
				t.Fatalf("%s: %s stayed false; body=%q console=%s", what, expression, eval("document.body.innerHTML"), console.String())
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	const loading = `(() => { const img = document.querySelector(".nsgo-launch-image"); return img !== null && img.complete && img.naturalWidth > 0; })()`
	const drawn = `document.querySelector(".nsgo-launch") === null && document.body.innerText.includes("Orbit ready")`
	const styled = `(() => {
		const box = document.querySelector('[data-testid="styled"]');
		const caption = box.querySelector('[data-testid="caption"]');
		const edge = document.querySelector('[data-testid="scroll"] > [aria-hidden="true"] > div');
		const bounds = box.getBoundingClientRect(), style = getComputedStyle(box);
		return [bounds.width, bounds.height, caption.getBoundingClientRect().left - bounds.left,
			style.position, style.backgroundColor, style.pointerEvents,
			getComputedStyle(caption.querySelector(".nsgo-text")).color,
			edge && getComputedStyle(edge).backdropFilter].join(" | ");
	})()`
	check := func(scheme, background string) {
		t.Helper()
		waitFor(scheme+" launch image", loading)
		got := eval(`[getComputedStyle(document.documentElement).backgroundColor, getComputedStyle(document.querySelector(".nsgo-launch")).backgroundColor, getComputedStyle(document.querySelector(".nsgo-launch > progress")).color, document.querySelector(".nsgo-launch-image").getBoundingClientRect().width].join(" | ")`)
		want := background + " | " + background + " | rgb(242, 193, 78) | 128"
		if got != want {
			t.Errorf("%s loading page = %q, want %q", scheme, got, want)
		}
		select {
		case <-asked:
		case <-time.After(60 * time.Second):
			t.Fatalf("%s app never asked for its module; console=%s", scheme, console.String())
		}
		mu.Lock()
		close(gate)
		gate = make(chan struct{})
		mu.Unlock()
		waitFor(scheme+" app", drawn)
		if got := eval(`getComputedStyle(document.documentElement).backgroundColor`); got != background {
			t.Errorf("%s page background under the app = %v, want %s", scheme, got, background)
		}
		const wantStyle = "123 | 45 | 8 | absolute | rgb(18, 52, 86) | none | rgb(171, 205, 239) | blur(6.4px)"
		if got := eval(styled); got != wantStyle {
			t.Errorf("%s app styles and layout = %q, want %q", scheme, got, wantStyle)
		}
		if got := eval(`styleViolations.join("\n")`); got != "" {
			t.Errorf("%s page style CSP violations: %q", scheme, got)
		}
	}
	navigate("/")
	check("light", "rgb(11, 16, 32)")
	if _, err := page.call("Emulation.setEmulatedMedia", map[string]any{"features": []map[string]string{{"name": "prefers-color-scheme", "value": "dark"}}}); err != nil {
		t.Fatal(err)
	}
	navigate("/?style-src")
	check("dark", "rgb(5, 7, 13)")
	mu.Lock()
	close(gate)
	mu.Unlock()
}

// manifest.webmanifest carries the launch background, theme_color, orientation and lang.
func TestWebLaunchManifest(t *testing.T) {
	for _, tc := range []struct {
		name, yaml                    string
		wantBG, wantTheme, wantOrient string
		wantLang                      string
	}{
		{
			name:      "system uses light background and theme",
			yaml:      "launch_screen:\n  background: \"#0b1020\"\n  dark:\n    background: \"#05070d\"\n",
			wantBG:    "#0b1020",
			wantTheme: "#0b1020",
			wantLang:  "en",
		},
		{
			name:       "orientation and custom lang",
			yaml:       "i18n:\n  source: zh-Hans\nweb:\n  orientation: landscape\nlaunch_screen:\n  background: \"#101418\"\n",
			wantBG:     "#101418",
			wantTheme:  "#101418",
			wantOrient: "landscape",
			wantLang:   "zh-Hans",
		},
		{
			name:       "portrait orientation without launch screen",
			yaml:       "web:\n  orientation: portrait\n",
			wantOrient: "portrait",
			wantLang:   "en",
		},
		{
			name:       "any orientation",
			yaml:       "web:\n  orientation: any\n",
			wantOrient: "any",
			wantLang:   "en",
		},
		{
			name:      "pinned dark uses dark background",
			yaml:      "appearance: dark\nlaunch_screen:\n  background: \"#0b1020\"\n  dark:\n    background: \"#05070d\"\n",
			wantBG:    "#05070d",
			wantTheme: "#05070d",
			wantLang:  "en",
		},
		{
			name:      "pinned dark uses a single background",
			yaml:      "appearance: dark\nlaunch_screen:\n  background: \"#0D1117\"\n",
			wantBG:    "#0D1117",
			wantTheme: "#0D1117",
			wantLang:  "en",
		},
		{
			name:      "pinned light uses light background",
			yaml:      "appearance: light\nlaunch_screen:\n  background: \"#F5F1EA\"\n  dark:\n    background: \"#201C26\"\n",
			wantBG:    "#F5F1EA",
			wantTheme: "#F5F1EA",
			wantLang:  "en",
		},
		{
			name:      "pinned dark without launch screen",
			yaml:      "appearance: dark\n",
			wantBG:    "#000000",
			wantTheme: "#000000",
			wantLang:  "en",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "nsgo.yaml"), []byte("name: Orbit\n"+tc.yaml), 0o644); err != nil {
				t.Fatal(err)
			}
			p, err := load(dir)
			if err != nil {
				t.Fatal(err)
			}
			out := t.TempDir()
			if err := writeWebManifest(p, out, nil); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(out, "manifest.webmanifest"))
			if err != nil {
				t.Fatal(err)
			}
			var m webManifest
			if err := json.Unmarshal(data, &m); err != nil {
				t.Fatal(err)
			}
			if m.BackgroundColor != tc.wantBG {
				t.Errorf("background_color = %q, want %q", m.BackgroundColor, tc.wantBG)
			}
			if m.ThemeColor != tc.wantTheme {
				t.Errorf("theme_color = %q, want %q", m.ThemeColor, tc.wantTheme)
			}
			if m.Orientation != tc.wantOrient {
				t.Errorf("orientation = %q, want %q", m.Orientation, tc.wantOrient)
			}
			if m.Lang != tc.wantLang {
				t.Errorf("lang = %q, want %q", m.Lang, tc.wantLang)
			}
		})
	}
}

// Early mount failures remove .nsgo-launch so the error message is visible, and bubbling transitionend events from children do not remove .nsgo-launch before its own opacity transition ends.
func TestWebLaunchLifecycle(t *testing.T) {
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 2*time.Minute)
	defer cancel()
	browser, err := startBrowser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()

	open := func(t *testing.T, handler http.Handler) (*webPage, func(string) any, func(string, string)) {
		t.Helper()
		server := httptest.NewServer(handler)
		t.Cleanup(server.Close)
		var console strings.Builder
		page, closePage, err := openWebPage(browser, webPageOptions{url: server.URL + "/", width: 640, height: 480, out: &console})
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(closePage)
		eval := func(expression string) any {
			t.Helper()
			raw, err := page.call("Runtime.evaluate", map[string]any{"expression": expression, "returnByValue": true})
			if err != nil {
				t.Fatal(err)
			}
			var result struct{ Result struct{ Value any } }
			if err := json.Unmarshal(raw, &result); err != nil {
				t.Fatal(err)
			}
			return result.Result.Value
		}
		waitFor := func(what, expression string) {
			t.Helper()
			deadline := time.Now().Add(10 * time.Second)
			for eval(expression) != true {
				if time.Now().After(deadline) {
					t.Fatalf("%s: %s stayed false; body=%q console=%s", what, expression, eval("document.body.innerHTML"), console.String())
				}
				time.Sleep(20 * time.Millisecond)
			}
		}
		return page, eval, waitFor
	}

	for _, tc := range []struct {
		name      string
		config    string
		serveExec bool
	}{
		{
			name:      "early host failure removes launch screen",
			config:    `{"wasm":"app.wasm","exec":"wasm_exec.js","host":"host.js"}`,
			serveExec: true,
		},
		{
			name:      "early exec failure removes launch screen",
			config:    `{"wasm":"app.wasm","exec":"wasm_exec.js"}`,
			serveExec: false,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			_, _, waitFor := open(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/":
					w.Header().Set("Content-Type", "text/html")
					fmt.Fprint(w, `<!doctype html><html><head><style>`+webLaunchCSS+`</style></head><body><div class="nsgo-launch"><progress class="nsgo-load-progress"></progress></div><script type="module" src="mount.js"></script></body></html>`)
				case "/mount.js":
					w.Header().Set("Content-Type", "text/javascript")
					w.Write(mountJS("nsgo.js", tc.config, false))
				case "/nsgo.js":
					w.Header().Set("Content-Type", "text/javascript")
					w.Write(loaderJS)
				case "/wasm_exec.js":
					if !tc.serveExec {
						http.NotFound(w, r)
						return
					}
					w.Header().Set("Content-Type", "text/javascript")
					fmt.Fprint(w, `globalThis.Go = class { argv = []; importObject = {}; run() { return new Promise(() => {}); } };`)
				default:
					http.NotFound(w, r)
				}
			}))
			waitFor("launch removed and error visible", `(() => {
				if (document.querySelector(".nsgo-launch") !== null) return false;
				const pre = document.querySelector("pre");
				return pre !== null && pre.textContent.includes("The app could not be loaded:") && pre.getBoundingClientRect().height > 0;
			})()`)
		})
	}

	t.Run("child transitionend does not remove launch screen early", func(t *testing.T) {
		_, eval, waitFor := open(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, `<!doctype html><html><head><style>.nsgo-launch { opacity: 1; transition: opacity 2s linear; } .nsgo-launch.nsgo-launched { opacity: 0; }</style></head><body><div class="nsgo-launch"><div class="child"></div><progress class="nsgo-load-progress"></progress></div><script type="module" src="main.js"></script></body></html>`)
			case "/main.js":
				w.Header().Set("Content-Type", "text/javascript")
				fmt.Fprint(w, `import { mount } from "./nsgo.js";
globalThis.Go = class {
	argv = [];
	importObject = {};
	run() {
		window.shown = globalThis[this.env.NSGO_WASM].shown;
		return new Promise(() => {});
	}
};
mount(null, null, { config: { wasm: "app.wasm", exec: "wasm_exec.js" } });`)
			case "/nsgo.js":
				w.Header().Set("Content-Type", "text/javascript")
				w.Write(loaderJS)
			case "/app.wasm":
				w.Header().Set("Content-Type", "application/wasm")
				w.Write([]byte("\x00asm\x01\x00\x00\x00"))
			default:
				http.NotFound(w, r)
			}
		}))
		waitFor("shown captured", `typeof window.shown === "function"`)
		if got := eval(`(() => {
			window.shown();
			const launch = document.querySelector(".nsgo-launch");
			if (!launch || !launch.classList.contains("nsgo-launched")) return "not launched";
			launch.querySelector(".child").dispatchEvent(new TransitionEvent("transitionend", { bubbles: true, propertyName: "opacity" }));
			if (document.querySelector(".nsgo-launch") === null) return "removed by child transitionend";
			launch.dispatchEvent(new TransitionEvent("transitionend", { bubbles: true, propertyName: "background-color" }));
			if (document.querySelector(".nsgo-launch") === null) return "removed by non-opacity transitionend";
			launch.dispatchEvent(new TransitionEvent("transitionend", { bubbles: true, propertyName: "opacity" }));
			if (document.querySelector(".nsgo-launch") !== null) return "not removed by opacity transitionend";
			return "ok";
		})()`); got != "ok" {
			t.Fatalf("hideLaunch transition handling = %v, want ok", got)
		}
	})
}
