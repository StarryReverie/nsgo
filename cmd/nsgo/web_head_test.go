package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWebHeadBuildReleaseAndDev(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":  "module example.com/webhead\n\ngo 1.27.4\n",
		"main.go": "package main\n\nfunc main() {}\n",
		"nsgo.yaml": `name: Portal Game
web:
  base: /play/
  head:
    - script:
        src: https://game-cdn.poki.com/scripts/v2/poki-sdk.js
    - script:
        src: https://cdn.example.com/analytics.js?x=1&y=2
        defer: true
        integrity: sha384-test
        data-domain: example.com
    - meta:
        http-equiv: Content-Security-Policy
        content: "default-src 'self' https://game-cdn.poki.com"
    - link:
        rel: preconnect
        href: https://game-cdn.poki.com
`,
	})
	p, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, dev := range []bool{false, true} {
		mode := "release"
		if dev {
			mode = "dev"
		}
		t.Run(mode, func(t *testing.T) {
			out := t.TempDir()
			if err := buildWeb(t.Context(), p, out, dev); err != nil {
				t.Fatal(err)
			}
			raw, err := os.ReadFile(filepath.Join(out, "index.html"))
			if err != nil {
				t.Fatal(err)
			}
			doc := string(raw)
			poki := `<script src="https://game-cdn.poki.com/scripts/v2/poki-sdk.js"></script>`
			analytics := `<script src="https://cdn.example.com/analytics.js?x=1&amp;y=2" defer integrity="sha384-test" data-domain="example.com"></script>`
			csp := `<meta http-equiv="Content-Security-Policy" content="default-src &#39;self&#39; https://game-cdn.poki.com">`
			preconnect := `<link rel="preconnect" href="https://game-cdn.poki.com">`
			for _, want := range []string{poki, analytics, csp, preconnect} {
				if !strings.Contains(doc, want) {
					t.Errorf("%s index.html lacks %s:\n%s", mode, want, doc)
				}
			}
			charsetPos := strings.Index(doc, `<meta charset="utf-8">`)
			basePos := strings.Index(doc, `<base href="/play/">`)
			pokiPos := strings.Index(doc, poki)
			preconnectPos := strings.Index(doc, preconnect)
			execPos := strings.Index(doc, `<script src="wasm_exec`)
			headEndPos := strings.Index(doc, `</head>`)
			modulePos := strings.Index(doc, `<script type="module" src="mount`)
			if !(charsetPos >= 0 && charsetPos < basePos && basePos < pokiPos && pokiPos < preconnectPos && preconnectPos < execPos && execPos < headEndPos && headEndPos < modulePos) {
				t.Fatalf("%s head tag order wrong (charset=%d base=%d poki=%d preconnect=%d exec=%d </head>=%d module=%d):\n%s",
					mode, charsetPos, basePos, pokiPos, preconnectPos, execPos, headEndPos, modulePos, doc)
			}
		})
	}
}

// TestWebHeadPokiSDKAvailableInCreateHost verifies that a script declared in
// web.head runs before the web loader and its global (window.PokiSDK) already
// exists when web.host's createHost(player) runs.
func TestWebHeadPokiSDKAvailableInCreateHost(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a web app and runs a headless browser")
	}
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 3*time.Minute)
	defer cancel()

	// Serve a mock Poki SDK before building so its URL can be placed in web.head.
	sdkServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/scripts/v2/poki-sdk.js" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "text/javascript")
		fmt.Fprint(w, `window.PokiSDK = { init() { return Promise.resolve("ready"); }, gameLoadingFinished() {} };`)
	}))
	defer sdkServer.Close()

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
		"go.mod": "module example.com/pokihead\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum": string(sum),
		"nsgo.yaml": fmt.Sprintf(`name: Poki Head
id: com.example.pokihead
web:
  host: host.js
  head:
    - script:
        src: %s/scripts/v2/poki-sdk.js
`, sdkServer.URL),
		"host.js": `export function createHost(player) {
  window.pokiInCreateHost = Boolean(window.PokiSDK && typeof window.PokiSDK.init === "function");
  return {
    call(name) {
      if (name === "hasPoki") return Promise.resolve(window.pokiInCreateHost ? "yes" : "no");
      throw new Error("unknown host call: " + name);
    },
  };
}
`,
		"main.go": `package main

import (
	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
)

func main() {
	nsgo.Run(func(cx *core.Scope) core.Node {
		return core.Text{Content: "Poki head ready"}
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
	if err := buildWeb(ctx, p, siteDir, false); err != nil {
		t.Fatal(err)
	}
	siteServer := httptest.NewServer(webFiles(siteDir))
	defer siteServer.Close()

	browser, err := startBrowser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer browser.close()
	var console strings.Builder
	page, closePage, err := openWebPage(browser, webPageOptions{url: siteServer.URL + "/", width: 640, height: 480, out: &console})
	if err != nil {
		t.Fatal(err)
	}
	defer closePage()

	eval := func(expr string) any {
		t.Helper()
		raw, err := page.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true})
		if err != nil {
			t.Fatal(err)
		}
		var result struct{ Result struct{ Value any } }
		if err := json.Unmarshal(raw, &result); err != nil {
			t.Fatal(err)
		}
		return result.Result.Value
	}
	deadline := time.Now().Add(30 * time.Second)
	for eval(`document.body?.innerText?.includes("Poki head ready")`) != true {
		if time.Now().After(deadline) {
			t.Fatalf("app never rendered; body=%v console=%s", eval(`document.body?.innerText`), console.String())
		}
		time.Sleep(50 * time.Millisecond)
	}
	if got := eval(`window.pokiInCreateHost`); got != true {
		t.Fatalf("window.pokiInCreateHost = %v, want true (console=%s)", got, console.String())
	}
}
