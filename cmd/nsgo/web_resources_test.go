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

// A release's resource map grows with the app, and wasm_exec.js allows argv and the environment only 8 KiB together: an app with hundreds of resources must start, read them by their published names, and do so for each of several apps on one page.
func TestPublishedWebAppWithManyResourcesStarts(t *testing.T) {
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
	const count = 400
	files := map[string]string{
		"go.mod":    "module example.com/webresources\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum":    string(sum),
		"nsgo.yaml": "name: WebResources\nid: dev.nsgo.WebResources2894\n",
		"main.go": `package main
import (
 "github.com/nsgo-dev/nsgo"
 "github.com/nsgo-dev/nsgo/core"
)
func main(){ nsgo.Run(func(cx *core.Scope) core.Node {
 text := core.NewSignal(cx, "Reading")
 cx.ReadAsset("asset:levels/level-399.txt", func(data []byte, err error) {
  if err != nil { text.Set("Failed: "+err.Error()); return }
  text.Set(string(data))
 })
 return core.Text{ContentFunc: text.Get}
}) }
`,
	}
	for i := range count {
		files[fmt.Sprintf("resources/levels/level-%03d.txt", i)] = fmt.Sprintf("Level %d loaded", i)
	}
	dir := t.TempDir()
	writeFiles(t, dir, files)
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
	data, err := os.ReadFile(filepath.Join(out, "nsgo.json"))
	if err != nil {
		t.Fatal(err)
	}
	var app webApp
	if err := json.Unmarshal(data, &app); err != nil {
		t.Fatal(err)
	}
	if len(app.Resources) != count {
		t.Fatalf("nsgo.json names %d resources, want %d", len(app.Resources), count)
	}
	if len(data) <= 8192 {
		t.Fatalf("nsgo.json is %d bytes, too small to exceed wasm_exec.js's limit", len(data))
	}
	two := fmt.Sprintf(`<!doctype html><div id="a" style="width:300px;height:100px"></div><div id="b" style="width:300px;height:100px"></div><script type="module">import {mount} from "./%s"; mount(document.getElementById("a"), "nsgo.json"); mount(document.getElementById("b"), "nsgo.json");</script>`, app.Loader)
	site := webFiles(out)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/two.html" {
			w.Header().Set("Content-Type", "text/html")
			fmt.Fprint(w, two)
			return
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
	for _, path := range []string{"/", "/two.html"} {
		page, closePage, err := openWebPage(browser, webPageOptions{url: server.URL + path, width: 640, height: 480, out: &console})
		if err != nil {
			t.Fatal(err)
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
		want := 1
		if path == "/two.html" {
			want = 2
		}
		expression := fmt.Sprintf(`document.body.innerText.split("Level 399 loaded").length - 1 === %d`, want)
		deadline := time.Now().Add(60 * time.Second)
		for eval(expression) != true {
			if time.Now().After(deadline) {
				t.Fatalf("%s did not show the resource in %d apps; text=%q console=%s", path, want, eval("document.body.innerText"), console.String())
			}
			time.Sleep(50 * time.Millisecond)
		}
		closePage()
	}
}
