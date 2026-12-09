package main

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestWriteWebWasmCopiesCompressModes(t *testing.T) {
	wasm := append([]byte("\x00asm\x01\x00\x00\x00"), bytes.Repeat([]byte{0}, 4096)...)
	for _, tc := range []struct {
		mode       string
		wantGzip   bool
		wantBrotli bool
	}{
		{"", true, false},
		{"gzip", true, false},
		{"brotli", false, true},
		{"off", false, false},
	} {
		t.Run("mode="+tc.mode, func(t *testing.T) {
			dir := t.TempDir()
			path := filepath.Join(dir, "app.abc.wasm")
			if err := os.WriteFile(path, wasm, 0o644); err != nil {
				t.Fatal(err)
			}
			copies, err := writeWebWasmCopies(path, tc.mode)
			if err != nil {
				t.Fatal(err)
			}
			// Negotiated sidecars are always written when smaller.
			for _, ext := range []string{".br", ".gz"} {
				if _, err := os.Stat(path + ext); err != nil {
					t.Errorf("missing %s sidecar: %v", ext, err)
				}
			}
			if tc.wantGzip {
				if copies.gzipPath != "app.abc.wasm.gzip" || copies.gzipSize <= 0 {
					t.Fatalf("gzip copies = %+v", copies)
				}
				info, err := os.Stat(filepath.Join(dir, copies.gzipPath))
				if err != nil || info.Size() != copies.gzipSize {
					t.Fatalf("stat %s: info=%v err=%v", copies.gzipPath, info, err)
				}
			} else {
				if copies.gzipPath != "" || copies.gzipSize != 0 {
					t.Fatalf("unexpected gzip copy: %+v", copies)
				}
				if _, err := os.Stat(path + ".gzip"); !os.IsNotExist(err) {
					t.Errorf("unexpected .gzip file: %v", err)
				}
			}
			if tc.wantBrotli {
				if copies.brotliPath != "app.abc.wasm.brotli" || copies.brotliSize <= 0 {
					t.Fatalf("brotli copies = %+v", copies)
				}
				info, err := os.Stat(filepath.Join(dir, copies.brotliPath))
				if err != nil || info.Size() != copies.brotliSize {
					t.Fatalf("stat %s: info=%v err=%v", copies.brotliPath, info, err)
				}
			} else {
				if copies.brotliPath != "" || copies.brotliSize != 0 {
					t.Fatalf("unexpected brotli copy: %+v", copies)
				}
				if _, err := os.Stat(path + ".brotli"); !os.IsNotExist(err) {
					t.Errorf("unexpected .brotli file: %v", err)
				}
			}
		})
	}
}

func TestIndexHTMLPreloads(t *testing.T) {
	t.Run("compressed wasm", func(t *testing.T) {
		var out bytes.Buffer
		err := indexHTML.Execute(&out, map[string]any{
			"Name":        "Game",
			"Style":       "page.1.css",
			"Exec":        "wasm_exec.1.js",
			"Module":      "mount.1.js",
			"Loader":      "nsgo.1.js",
			"Host":        "host.1.js",
			"WasmPreload": "app.1.wasm.gzip",
		})
		if err != nil {
			t.Fatal(err)
		}
		html := out.String()
		for _, want := range []string{
			`<link rel="preload" href="app.1.wasm.gzip" as="fetch">`,
			`<link rel="modulepreload" href="mount.1.js">`,
			`<link rel="modulepreload" href="nsgo.1.js">`,
			`<link rel="modulepreload" href="host.1.js">`,
		} {
			if !strings.Contains(html, want) {
				t.Errorf("index.html missing %q:\n%s", want, html)
			}
		}
		if strings.Contains(html, `href="app.1.wasm.gzip" as="fetch" crossorigin`) {
			t.Errorf("index.html must not emit crossorigin on same-origin fetch preload:\n%s", html)
		}
		if strings.Index(html, `<link rel="preload" href="app.1.wasm.gzip"`) > strings.Index(html, `<script src="wasm_exec.1.js">`) {
			t.Errorf("wasm preload appears after wasm_exec.js:\n%s", html)
		}
	})

	t.Run("plain wasm", func(t *testing.T) {
		var out bytes.Buffer
		err := indexHTML.Execute(&out, map[string]any{
			"Name":            "Game",
			"Style":           "page.css",
			"Exec":            "wasm_exec.js",
			"Module":          "mount.js",
			"Loader":          "nsgo.js",
			"WasmPreload":     "app.wasm",
			"WasmPreloadType": "application/wasm",
		})
		if err != nil {
			t.Fatal(err)
		}
		html := out.String()
		want := `<link rel="preload" href="app.wasm" as="fetch" type="application/wasm">`
		if !strings.Contains(html, want) {
			t.Errorf("index.html missing %q:\n%s", want, html)
		}
		if strings.Contains(html, `type="application/wasm" crossorigin`) {
			t.Errorf("index.html must not emit crossorigin on same-origin fetch preload:\n%s", html)
		}
	})
}

func TestWebWasmFetchInitPreloadMatching(t *testing.T) {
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
const { mount } = await import(pathToFileURL(path.join(workDir, "nsgo.mjs")).href);

const minimalWasm = new Uint8Array([0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00]);
const gzStream = new Response(minimalWasm).body.pipeThrough(new CompressionStream("gzip"));
const minimalGzip = new Uint8Array(await new Response(gzStream).arrayBuffer());

function makeLink(hrefAttr, baseURI, attrs = {}) {
  return {
    href: new URL(hrefAttr, baseURI).href,
    hasAttribute(name) {
      return Object.prototype.hasOwnProperty.call(attrs, name);
    },
    getAttribute(name) {
      if (name === "href") return hrefAttr;
      return Object.prototype.hasOwnProperty.call(attrs, name) ? attrs[name] : null;
    },
  };
}

function makeResponse(bytes, { status = 200, type = "basic", contentType = "application/octet-stream" } = {}) {
  return {
    ok: status >= 200 && status < 300,
    status,
    type,
    headers: new Headers({ "Content-Type": contentType }),
    body: new ReadableStream({
      start(c) {
        if (bytes.byteLength > 0) c.enqueue(bytes);
        c.close();
      },
    }),
    async arrayBuffer() {
      return bytes.buffer.slice(bytes.byteOffset, bytes.byteOffset + bytes.byteLength);
    },
  };
}

globalThis.Go = class {
  argv = [];
  env = {};
  importObject = {};
  run() {}
};

async function runCase({ pageURL, baseURI = pageURL, origin = new URL(pageURL).origin, links = [], mountURL = null, config, respond }) {
  const calls = [];
  globalThis.location = { href: pageURL, origin, search: "" };
  globalThis.document = {
    baseURI,
    querySelector() { return null; },
    querySelectorAll(sel) {
      assert.equal(sel, 'link[rel~="preload"][as="fetch" i]');
      return links;
    },
  };
  globalThis.fetch = async (url, init) => {
    calls.push({ url: String(url), hasInit: arguments.length > 1 || init !== undefined, init });
    return respond(String(url), init, calls.length);
  };
  const player = await mount(null, mountURL, { config, onProgress() {} });
  player.unmount();
  return calls;
}

// 1. Same-origin preload without crossorigin uses mode: "no-cors", credentials: "include".
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    links: [makeLink("app.1.wasm.gzip", base)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "https://example.com/app.1.wasm.gzip");
  assert.deepEqual(calls[0].init, { mode: "no-cors", credentials: "include" });
}

// 2. Respects <base href="/sub/"> when matching preloads.
{
  const pageURL = "https://example.com/index.html";
  const baseURI = "https://example.com/sub/";
  const calls = await runCase({
    pageURL,
    baseURI,
    links: [makeLink("app.1.wasm.gzip", baseURI)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "https://example.com/sub/app.1.wasm.gzip");
  assert.deepEqual(calls[0].init, { mode: "no-cors", credentials: "include" });
}

// 3. Same-origin preload WITH crossorigin (anonymous) keeps default fetch(url).
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    links: [makeLink("app.1.wasm.gzip", base, { crossorigin: "" })],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].init, undefined);
}

// 4. Same-origin preload with crossorigin="use-credentials" matches mode: "cors", credentials: "include".
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    links: [makeLink("app.1.wasm.gzip", base, { crossorigin: "use-credentials" })],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.deepEqual(calls[0].init, { mode: "cors", credentials: "include" });
}

// 5. Cross-origin CDN fetch never uses mode: "no-cors".
{
  const pageURL = "https://app.example.com/";
  const cdnURL = "https://cdn.example.com/nsgo.json";
  const calls = await runCase({
    pageURL,
    mountURL: cdnURL,
    links: [makeLink("https://cdn.example.com/app.1.wasm.gzip", pageURL)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].url, "https://cdn.example.com/app.1.wasm.gzip");
  assert.equal(calls[0].init, undefined);
}

// 6. Opaque origin ("null") never uses mode: "no-cors".
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    origin: "null",
    links: [makeLink("app.1.wasm.gzip", base)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: () => makeResponse(minimalGzip),
  });
  assert.equal(calls.length, 1);
  assert.equal(calls[0].init, undefined);
}

// 7. Opaque response on a no-cors fetch (e.g. cross-origin redirect) retries with default CORS fetch.
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    links: [makeLink("app.1.wasm.gzip", base)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: (_url, init) => {
      if (init?.mode === "no-cors") {
        return makeResponse(new Uint8Array(0), { status: 0, type: "opaque" });
      }
      return makeResponse(minimalGzip);
    },
  });
  assert.equal(calls.length, 2);
  assert.deepEqual(calls[0].init, { mode: "no-cors", credentials: "include" });
  assert.equal(calls[1].init, undefined);
}

// 8. Fallback to unpreloaded plain .wasm uses default fetch(url).
{
  const base = "https://example.com/";
  const calls = await runCase({
    pageURL: base,
    links: [makeLink("app.1.wasm.gzip", base)],
    config: { wasm: "app.1.wasm", wasmSize: minimalWasm.byteLength, wasmGzip: "app.1.wasm.gzip", wasmGzipSize: minimalGzip.byteLength, exec: "wasm_exec.js" },
    respond: (url) => {
      if (url.endsWith(".wasm.gzip")) {
        return makeResponse(new Uint8Array(0), { status: 404 });
      }
      return makeResponse(minimalWasm, { contentType: "application/wasm" });
    },
  });
  assert.equal(calls.length, 2);
  assert.deepEqual(calls[0].init, { mode: "no-cors", credentials: "include" });
  assert.equal(calls[1].url, "https://example.com/app.1.wasm");
  assert.equal(calls[1].init, undefined);
}
`
	harnessPath := filepath.Join(workDir, "harness.mjs")
	if err := os.WriteFile(harnessPath, []byte(harness), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(jsBin, harnessPath, workDir)
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("nsgo.js preload fetch matching test failed: %v\n%s", err, out)
	}
}

func TestWebWasmCompressedClientDecodeAndPreload(t *testing.T) {
	if _, err := findBrowser(); err != nil {
		t.Skip(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
	defer cancel()
	b, err := startBrowser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()

	// Valid wasm module with a compressible custom section.
	wasm := []byte("\x00asm\x01\x00\x00\x00\x00")
	wasm = binary.AppendUvarint(wasm, 32768)
	wasm = append(wasm, make([]byte, 32768)...)

	dir := t.TempDir()
	wasmPath := filepath.Join(dir, "app.wasm")
	if err := os.WriteFile(wasmPath, wasm, 0o644); err != nil {
		t.Fatal(err)
	}
	copies, err := writeWebWasmCopies(wasmPath, "gzip")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "nsgo.js"), loaderJS, 0o644); err != nil {
		t.Fatal(err)
	}

	openTab := func() (*webPage, func()) {
		t.Helper()
		raw, err := b.call("", "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			t.Fatal(err)
		}
		var target struct{ TargetID string }
		if err := json.Unmarshal(raw, &target); err != nil {
			t.Fatal(err)
		}
		raw, err = b.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
		if err != nil {
			t.Fatal(err)
		}
		var attached struct{ SessionID string }
		if err := json.Unmarshal(raw, &attached); err != nil {
			t.Fatal(err)
		}
		pg := &webPage{b: b, session: attached.SessionID}
		return pg, func() { b.call("", "Target.closeTarget", map[string]any{"targetId": target.TargetID}) }
	}
	eval := func(pg *webPage, expr string) any {
		t.Helper()
		raw, err := pg.call("Runtime.evaluate", map[string]any{"expression": expr, "returnByValue": true, "awaitPromise": true})
		if err != nil {
			t.Fatal(err)
		}
		var res struct {
			Result struct{ Value any }
		}
		if err := json.Unmarshal(raw, &res); err != nil {
			t.Fatal(err)
		}
		return res.Result.Value
	}
	waitDone := func(pg *webPage) {
		t.Helper()
		for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); time.Sleep(20 * time.Millisecond) {
			if fail, ok := eval(pg, "window.failure || ''").(string); ok && fail != "" {
				t.Fatalf("page failed: %s", fail)
			}
			if eval(pg, "window.ran === true") == true {
				return
			}
		}
		t.Fatal("page did not start the wasm instance")
	}

	bootScript := fmt.Sprintf(`<!doctype html><html><head>
<link rel="preload" href="%s" as="fetch">
<link rel="modulepreload" href="nsgo.js">
</head><body><script type="module">
import { mount } from "./nsgo.js";
globalThis.Go = class {
  argv = [];
  env = {};
  importObject = {};
  run(instance) {
    window.loaderTimings = globalThis[this.env.NSGO_WASM]?.timings ?? null;
    window.marks = ["nsgo:wasm-fetch-start", "nsgo:wasm-response-end", "nsgo:wasm-compile-end", "nsgo:main-start"]
      .map((name) => performance.getEntriesByName(name, "mark").at(-1)?.startTime ?? 0);
    window.ran = instance instanceof WebAssembly.Instance;
  }
};
window.progress = [];
mount(null, "nsgo.json", {
  onProgress: (p) => window.progress.push(p),
}).catch((e) => { window.failure = String(e?.message ?? e); });
</script></body></html>`, copies.gzipPath)

	nsgoJSON := fmt.Sprintf(`{"wasm":"app.wasm","wasmSize":%d,"wasmGzip":%q,"wasmGzipSize":%d}`,
		len(wasm), copies.gzipPath, copies.gzipSize)

	t.Run("static FileServer decodes .wasm.gzip and preloads before nsgo.json", func(t *testing.T) {
		files := http.FileServer(http.Dir(dir))
		var mu sync.Mutex
		hits := map[string]int{}
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.URL.Path]++
			mu.Unlock()
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, bootScript)
			case "/nsgo.json":
				// Delay nsgo.json so the preload ordering is unmistakable.
				time.Sleep(120 * time.Millisecond)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, nsgoJSON)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		pg, closeTab := openTab()
		defer closeTab()

		var netMu sync.Mutex
		var wasmReqTime, configRespTime float64
		var preloadWarnings []string
		reqURL := map[string]string{}
		b.mu.Lock()
		prevOn := b.on
		b.on = func(m cdpMessage) {
			if m.SessionID != pg.session {
				return
			}
			switch m.Method {
			case "Log.entryAdded":
				var ev struct {
					Entry struct {
						Level string `json:"level"`
						Text  string `json:"text"`
					} `json:"entry"`
				}
				if json.Unmarshal(m.Params, &ev) == nil && strings.Contains(ev.Entry.Text, "preload") {
					netMu.Lock()
					preloadWarnings = append(preloadWarnings, ev.Entry.Text)
					netMu.Unlock()
				}
			case "Network.requestWillBeSent":
				var ev struct {
					RequestID string  `json:"requestId"`
					Timestamp float64 `json:"timestamp"`
					Request   struct {
						URL string `json:"url"`
					} `json:"request"`
				}
				if json.Unmarshal(m.Params, &ev) == nil {
					netMu.Lock()
					reqURL[ev.RequestID] = ev.Request.URL
					if strings.HasSuffix(ev.Request.URL, "/"+copies.gzipPath) && wasmReqTime == 0 {
						wasmReqTime = ev.Timestamp
					}
					netMu.Unlock()
				}
			case "Network.responseReceived":
				var ev struct {
					RequestID string  `json:"requestId"`
					Timestamp float64 `json:"timestamp"`
				}
				if json.Unmarshal(m.Params, &ev) == nil {
					netMu.Lock()
					if strings.HasSuffix(reqURL[ev.RequestID], "/nsgo.json") && configRespTime == 0 {
						configRespTime = ev.Timestamp
					}
					netMu.Unlock()
				}
			}
		}
		b.mu.Unlock()
		defer func() {
			b.mu.Lock()
			b.on = prevOn
			b.mu.Unlock()
		}()
		if _, err := pg.call("Log.enable", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.call("Network.enable", nil); err != nil {
			t.Fatal(err)
		}
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg)

		mu.Lock()
		gzipHits := hits["/"+copies.gzipPath]
		plainHits := hits["/app.wasm"]
		mu.Unlock()
		if gzipHits != 1 {
			t.Errorf("compressed module hits = %d, want 1 (preload reused without double fetch)", gzipHits)
		}
		if plainHits != 0 {
			t.Errorf("uncompressed module hits = %d, want 0", plainHits)
		}

		netMu.Lock()
		gotWasmReq, gotConfigResp := wasmReqTime, configRespTime
		gotWarnings := append([]string(nil), preloadWarnings...)
		netMu.Unlock()
		if len(gotWarnings) > 0 {
			t.Errorf("browser reported preload warnings: %v", gotWarnings)
		}
		if gotWasmReq == 0 || gotConfigResp == 0 {
			t.Fatalf("missing network timestamps: wasmReq=%v configResp=%v", gotWasmReq, gotConfigResp)
		}
		if gotWasmReq >= gotConfigResp {
			t.Errorf("wasm request started at %v, not before nsgo.json response at %v", gotWasmReq, gotConfigResp)
		}

		if got := eval(pg, fmt.Sprintf("window.progress.at(-2)?.loaded === %d && window.progress.at(-1) === null", len(wasm))); got != true {
			t.Errorf("progress = %v, want final loaded=%d then null", eval(pg, "JSON.stringify(window.progress)"), len(wasm))
		}
		if got := eval(pg, `(() => {
			const t = window.loaderTimings;
			const m = window.marks;
			return Boolean(t && m && m.every(v => v > 0) &&
				t.fetchStart > 0 && t.fetchStart <= t.responseEnd &&
				t.responseEnd <= t.compileEnd && t.compileEnd <= t.mainStart);
		})()`); got != true {
			t.Errorf("invalid timings=%v marks=%v", eval(pg, "JSON.stringify(window.loaderTimings)"), eval(pg, "JSON.stringify(window.marks)"))
		}
	})

	t.Run("host sending Content-Encoding gzip on .wasm.gzip still works", func(t *testing.T) {
		files := http.FileServer(http.Dir(dir))
		var gzipHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, bootScript)
			case "/nsgo.json":
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, nsgoJSON)
			case "/" + copies.gzipPath:
				gzipHits.Add(1)
				w.Header().Set("Content-Encoding", "gzip")
				w.Header().Set("Content-Type", "application/octet-stream")
				files.ServeHTTP(w, r)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		pg, closeTab := openTab()
		defer closeTab()
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg)
		if gzipHits.Load() != 1 {
			t.Errorf("gzipHits = %d, want 1", gzipHits.Load())
		}
	})

	t.Run("missing compressed copy falls back to plain wasm", func(t *testing.T) {
		files := http.FileServer(http.Dir(dir))
		var plainHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, bootScript)
			case "/nsgo.json":
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, nsgoJSON)
			case "/" + copies.gzipPath:
				http.NotFound(w, r)
			case "/app.wasm":
				plainHits.Add(1)
				files.ServeHTTP(w, r)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		pg, closeTab := openTab()
		defer closeTab()
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg)
		if plainHits.Load() != 1 {
			t.Errorf("plainHits = %d, want 1", plainHits.Load())
		}
	})

	t.Run("plain wasm preload with application/wasm type is reused", func(t *testing.T) {
		plainPage := `<!doctype html><html><head>
<link rel="preload" href="app.wasm" as="fetch" type="application/wasm">
<link rel="modulepreload" href="nsgo.js">
</head><body><script type="module">
import { mount } from "./nsgo.js";
globalThis.Go = class {
  argv = [];
  env = {};
  importObject = {};
  run(instance) { window.ran = instance instanceof WebAssembly.Instance; }
};
mount(null, "nsgo.json").catch((e) => { window.failure = String(e?.message ?? e); });
</script></body></html>`
		files := http.FileServer(http.Dir(dir))
		var plainHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, plainPage)
			case "/nsgo.json":
				time.Sleep(100 * time.Millisecond)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"wasm":"app.wasm","wasmSize":%d}`, len(wasm))
			case "/app.wasm":
				plainHits.Add(1)
				w.Header().Set("Content-Type", "application/wasm")
				files.ServeHTTP(w, r)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		pg, closeTab := openTab()
		defer closeTab()
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg)
		if plainHits.Load() != 1 {
			t.Errorf("plainHits = %d, want 1 (preload reused)", plainHits.Load())
		}
	})

	t.Run("custom page with crossorigin preload still reuses preload", func(t *testing.T) {
		corsPage := strings.Replace(bootScript,
			fmt.Sprintf(`<link rel="preload" href="%s" as="fetch">`, copies.gzipPath),
			fmt.Sprintf(`<link rel="preload" href="%s" as="fetch" crossorigin>`, copies.gzipPath),
			1)
		files := http.FileServer(http.Dir(dir))
		var gzipHits atomic.Int32
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, corsPage)
			case "/nsgo.json":
				time.Sleep(100 * time.Millisecond)
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprint(w, nsgoJSON)
			case "/" + copies.gzipPath:
				gzipHits.Add(1)
				files.ServeHTTP(w, r)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		pg, closeTab := openTab()
		defer closeTab()
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg)
		if gzipHits.Load() != 1 {
			t.Errorf("gzipHits = %d, want 1 (crossorigin preload reused)", gzipHits.Load())
		}
	})

	t.Run("brotli config decodes with br when supported and falls back when unsupported", func(t *testing.T) {
		brotliCopies, err := writeWebWasmCopies(wasmPath, "brotli")
		if err != nil {
			t.Fatal(err)
		}
		files := http.FileServer(http.Dir(dir))
		var mu sync.Mutex
		hits := map[string]int{}
		page := fmt.Sprintf(`<!doctype html><html><body><script type="module">
import { mount } from "./nsgo.js";
globalThis.Go = class {
  argv = [];
  env = {};
  importObject = {};
  run(instance) { window.ran = instance instanceof WebAssembly.Instance; }
};
const params = new URLSearchParams(location.search);
if (params.get("mockBr") === "1") {
  const Orig = globalThis.DecompressionStream;
  globalThis.DecompressionStream = class extends Orig {
    constructor(format) { super(format === "br" ? "gzip" : format); }
  };
}
mount(null, "nsgo.json").catch((e) => { window.failure = String(e?.message ?? e); });
</script></body></html>`)
		// Serve gzip bytes at the .brotli path only when mockBr=1 tests the
		// DecompressionStream("br") branch; otherwise serve the real .brotli.
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.URL.Path]++
			mu.Unlock()
			switch r.URL.Path {
			case "/":
				w.Header().Set("Content-Type", "text/html")
				fmt.Fprint(w, page)
			case "/nsgo.json":
				w.Header().Set("Content-Type", "application/json")
				fmt.Fprintf(w, `{"wasm":"app.wasm","wasmSize":%d,"wasmBrotli":%q,"wasmBrotliSize":%d}`,
					len(wasm), brotliCopies.brotliPath, brotliCopies.brotliSize)
			case "/" + brotliCopies.brotliPath:
				if r.Header.Get("Referer") != "" && strings.Contains(r.Header.Get("Referer"), "mockBr=1") {
					http.ServeFile(w, r, filepath.Join(dir, copies.gzipPath))
					return
				}
				files.ServeHTTP(w, r)
			default:
				files.ServeHTTP(w, r)
			}
		}))
		defer srv.Close()

		// Without DecompressionStream("br"), loader falls back to plain app.wasm.
		pg, closeTab := openTab()
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			closeTab()
			t.Fatal(err)
		}
		waitDone(pg)
		closeTab()
		mu.Lock()
		plainCount := hits["/app.wasm"]
		brotliCount := hits["/"+brotliCopies.brotliPath]
		mu.Unlock()
		if plainCount == 0 && brotliCount == 0 {
			t.Fatalf("neither brotli nor plain wasm was fetched")
		}

		// With DecompressionStream("br") available, loader fetches and decodes .wasm.brotli.
		mu.Lock()
		clear(hits)
		mu.Unlock()
		pg2, closeTab2 := openTab()
		defer closeTab2()
		if _, err := pg2.call("Page.navigate", map[string]any{"url": srv.URL + "/?mockBr=1"}); err != nil {
			t.Fatal(err)
		}
		waitDone(pg2)
		mu.Lock()
		mockBrotliHits := hits["/"+brotliCopies.brotliPath]
		mockPlainHits := hits["/app.wasm"]
		mu.Unlock()
		if mockBrotliHits != 1 || mockPlainHits != 0 {
			t.Errorf("with br support: brotliHits=%d plainHits=%d, want 1 and 0", mockBrotliHits, mockPlainHits)
		}
	})
}

func TestWebStaticHostBuildAndLoadTimings(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a web app and runs it in headless Chrome")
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
		"go.mod":    "module example.com/timings\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum":    string(sum),
		"nsgo.yaml": "name: Timings\nid: com.example.timings\n",
		"main.go": `package main

import (
	"fmt"

	"github.com/nsgo-dev/nsgo"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/web"
)

func main() {
	t := web.LoadTimings()
	msg := fmt.Sprintf("timings=%d,%d,%d,%d",
		t.FetchStart.Nanoseconds(),
		t.ResponseEnd.Nanoseconds(),
		t.CompileEnd.Nanoseconds(),
		t.MainStart.Nanoseconds(),
	)
	nsgo.Run(func(*core.Scope) core.Node {
		return core.Text{Content: msg}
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
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	if err := buildWeb(ctx, p, dir, false); err != nil {
		t.Fatal(err)
	}

	var app webApp
	data, err := os.ReadFile(filepath.Join(dir, "nsgo.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(data, &app); err != nil {
		t.Fatal(err)
	}
	if app.WasmGzip == "" || app.WasmGzipSize <= 0 || app.WasmGzipSize >= app.WasmSize {
		t.Fatalf("unexpected compressed wasm metadata: %+v", app)
	}
	indexBytes, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	indexStr := string(indexBytes)
	for _, want := range []string{
		fmt.Sprintf(`<link rel="preload" href="%s" as="fetch">`, app.WasmGzip),
		fmt.Sprintf(`<link rel="modulepreload" href="%s">`, app.Loader),
	} {
		if !strings.Contains(indexStr, want) {
			t.Errorf("index.html missing %q:\n%s", want, indexStr)
		}
	}
	if strings.Contains(indexStr, fmt.Sprintf(`href="%s" as="fetch" crossorigin`, app.WasmGzip)) {
		t.Errorf("index.html must not emit crossorigin on same-origin fetch preload:\n%s", indexStr)
	}

	b, err := startBrowser(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer b.close()

	runInBrowser := func(t *testing.T, handler http.Handler) string {
		t.Helper()
		srv := httptest.NewServer(handler)
		defer srv.Close()
		raw, err := b.call("", "Target.createTarget", map[string]any{"url": "about:blank"})
		if err != nil {
			t.Fatal(err)
		}
		var target struct{ TargetID string }
		if err := json.Unmarshal(raw, &target); err != nil {
			t.Fatal(err)
		}
		defer b.call("", "Target.closeTarget", map[string]any{"targetId": target.TargetID})
		raw, err = b.call("", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
		if err != nil {
			t.Fatal(err)
		}
		var attached struct{ SessionID string }
		if err := json.Unmarshal(raw, &attached); err != nil {
			t.Fatal(err)
		}
		pg := &webPage{b: b, session: attached.SessionID}
		if _, err := pg.call("Page.navigate", map[string]any{"url": srv.URL + "/"}); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
			raw, err := pg.call("Runtime.evaluate", map[string]any{"expression": "document.body?.innerText || ''", "returnByValue": true})
			if err != nil {
				t.Fatal(err)
			}
			var res struct{ Result struct{ Value string } }
			if err := json.Unmarshal(raw, &res); err == nil && strings.HasPrefix(res.Result.Value, "timings=") {
				return res.Result.Value
			}
		}
		t.Fatal("app never rendered its LoadTimings output")
		return ""
	}

	checkTimings := func(t *testing.T, text string) {
		t.Helper()
		var fs, re, ce, ms int64
		if _, err := fmt.Sscanf(text, "timings=%d,%d,%d,%d", &fs, &re, &ce, &ms); err != nil {
			t.Fatalf("parse %q: %v", text, err)
		}
		if fs <= 0 || re <= 0 || ce <= 0 || ms <= 0 {
			t.Fatalf("LoadTimings not all positive: %q", text)
		}
		if fs > re || re > ce || ce > ms || fs >= ms {
			t.Fatalf("LoadTimings not increasing: %q", text)
		}
	}

	t.Run("plain static FileServer", func(t *testing.T) {
		files := http.FileServer(http.Dir(dir))
		var mu sync.Mutex
		hits := map[string]int{}
		out := runInBrowser(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			mu.Lock()
			hits[r.URL.Path]++
			mu.Unlock()
			files.ServeHTTP(w, r)
		}))
		checkTimings(t, out)
		mu.Lock()
		gzipHits := hits["/"+app.WasmGzip]
		plainHits := hits["/"+app.Wasm]
		mu.Unlock()
		if gzipHits != 1 {
			t.Errorf("compressed wasm hits = %d, want 1", gzipHits)
		}
		if plainHits != 0 {
			t.Errorf("plain wasm hits = %d, want 0", plainHits)
		}
	})

	t.Run("host sending Content-Encoding gzip", func(t *testing.T) {
		files := http.FileServer(http.Dir(dir))
		out := runInBrowser(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path == "/"+app.WasmGzip {
				w.Header().Set("Content-Encoding", "gzip")
			}
			files.ServeHTTP(w, r)
		}))
		checkTimings(t, out)
	})
}
