package main

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	licenseclassifier "github.com/google/licenseclassifier/v2"
	"github.com/google/licenseclassifier/v2/assets"
)

func TestLicenseNoticesFollowBuildTags(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	dep := filepath.Join(dir, "dep")
	files := map[string]string{
		filepath.Join(app, "go.mod"):        "module go.example/app\ngo 1.27.4\nrequire go.example/dep v0.0.0\nreplace go.example/dep => ../dep\n",
		filepath.Join(app, "main.go"):       "package main\nfunc main() {}\n",
		filepath.Join(app, "extra.go"):      "//go:build extras\n\npackage main\nimport _ \"go.example/dep/sub\"\n",
		filepath.Join(dep, "go.mod"):        "module go.example/dep\ngo 1.27.4\n",
		filepath.Join(dep, "sub", "dep.go"): "package sub\n",
		filepath.Join(dep, "LICENSE"):       "A test license specific to this dependency.\n",
	}
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := &project{Dir: app}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, nil, nil, ""); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(p.thirdPartyNotices, "go.example/dep") {
		t.Fatal("included a dependency excluded by the build tags")
	}

	tags := []string{"extras"}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, tags, nil, ""); err == nil || !strings.Contains(err.Error(), "go.example/dep has unrecognized license text in LICENSE") {
		t.Fatalf("unrecognized license = %v", err)
	}
	p.Licenses.Allow = []string{"go.example/dep"}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, tags, nil, ""); err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"go.example/dep v0.0.0 (local replacement)", files[filepath.Join(dep, "LICENSE")]} {
		if !strings.Contains(p.thirdPartyNotices, want) {
			t.Errorf("notice text lacks %q", want)
		}
	}
	if strings.Contains(p.thirdPartyNotices, dir) {
		t.Fatal("notice text reveals the local replacement path")
	}
	p.Mobile.ExcludeResources = []string{noticesName}
	var resource string
	if err := walkMobileResources(p, func(name string, data []byte) error {
		if name == noticesName {
			resource = string(data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if resource != p.thirdPartyNotices {
		t.Fatal("the package's notice resource differs from the generated notices")
	}
}

func TestLicenseNoticesCopyleftPolicy(t *testing.T) {
	data, err := assets.ReadLicenseFile("License/MPL-2.0/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), data, 0o644); err != nil {
		t.Fatal(err)
	}
	const name = "go.example/module"
	sources := map[string]*licenseSource{
		name: {name: name, label: name, root: dir, dirs: map[string]bool{dir: true}},
	}
	p := &project{Licenses: licensePolicy{Copyleft: "error"}}
	if _, err := p.renderLicenseNotices(t.Context(), sources, nil); err == nil || !strings.Contains(err.Error(), "copyleft license text (MPL-2.0)") {
		t.Fatalf("copyleft license = %v", err)
	}
	p.Licenses.Copyleft = "warn"
	if text, err := p.renderLicenseNotices(t.Context(), sources, nil); err != nil || !strings.Contains(text, string(data)) {
		t.Fatalf("copyleft warning did not preserve the text, err = %v", err)
	}
}

func TestLicenseNoticesWorkspaceModules(t *testing.T) {
	t.Setenv("GOWORK", "")
	t.Setenv("GOFLAGS", "")
	copyleftText, err := assets.ReadLicenseFile("License/MPL-2.0/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}

	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	lib := filepath.Join(dir, "lib")
	dep := filepath.Join(dir, "dep")
	files := map[string]string{
		filepath.Join(dir, "go.work"):           "go 1.27.4\n\nuse (\n\t./app\n\t./lib\n)\n\nreplace go.example/dep => ./dep\n",
		filepath.Join(app, "go.mod"):            "module go.example/app\n\ngo 1.27.4\n\nrequire go.example/dep v0.0.0\n",
		filepath.Join(app, "main.go"):           "package main\n\nimport _ \"go.example/lib/sub\"\n\nfunc main() {}\n",
		filepath.Join(app, "dep.go"):            "//go:build withdep\n\npackage main\n\nimport _ \"go.example/dep/sub\"\n",
		filepath.Join(lib, "go.mod"):            "module go.example/lib\n\ngo 1.27.4\n",
		filepath.Join(lib, "sub", "sub.go"):     "package sub\n",
		filepath.Join(lib, "unused", "u.go"):    "package unused\n",
		filepath.Join(lib, "unused", "LICENSE"): "Unused package license text.\n",
		filepath.Join(dep, "go.mod"):            "module go.example/dep\n\ngo 1.27.4\n",
		filepath.Join(dep, "sub", "dep.go"):     "package sub\n",
	}
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	// A sibling workspace module without a license file is first-party:
	// no error, and omitted from the notices when it has no license documents.
	p := &project{Dir: app, Licenses: licensePolicy{Unknown: "error", Copyleft: "error"}}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, nil, nil, ""); err != nil {
		t.Fatalf("workspace sibling without license failed: %v", err)
	}
	if strings.Contains(p.thirdPartyNotices, "go.example/lib") {
		t.Fatalf("workspace sibling without license documents should be omitted:\n%s", p.thirdPartyNotices)
	}

	// A nested license document in an imported package of a workspace module is
	// included in notices without triggering unknown or copyleft policy errors.
	nestedLicense := filepath.Join(lib, "sub", "LICENSE")
	if err := os.WriteFile(nestedLicense, copyleftText, 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, nil, nil, ""); err != nil {
		t.Fatalf("workspace sibling with nested copyleft license failed: %v", err)
	}
	for _, want := range []string{"go.example/lib", "sub/LICENSE", string(copyleftText)} {
		if !strings.Contains(p.thirdPartyNotices, want) {
			t.Errorf("notices lack %q", want)
		}
	}
	for _, unwanted := range []string{"License identification incomplete.", "unused/LICENSE"} {
		if strings.Contains(p.thirdPartyNotices, unwanted) {
			t.Errorf("notices should not contain %q", unwanted)
		}
	}

	// A root license with unrecognized text in a workspace module is also
	// included without failing unknown-license checks.
	if err := os.Remove(nestedLicense); err != nil {
		t.Fatal(err)
	}
	const customLicense = "Proprietary workspace module license.\n"
	if err := os.WriteFile(filepath.Join(lib, "LICENSE"), []byte(customLicense), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, nil, nil, ""); err != nil {
		t.Fatalf("workspace sibling with custom license failed: %v", err)
	}
	for _, want := range []string{"go.example/lib", customLicense} {
		if !strings.Contains(p.thirdPartyNotices, want) {
			t.Errorf("notices lack %q", want)
		}
	}
	if strings.Contains(p.thirdPartyNotices, "License identification incomplete.") {
		t.Error("workspace sibling should not be marked incomplete")
	}

	// A module replaced by go.work (not listed in use) stays third-party and is
	// still subject to unknown-license checks.
	tags := []string{"withdep"}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, tags, nil, ""); err == nil || !strings.Contains(err.Error(), "go.example/dep has no recognized license text") {
		t.Fatalf("replaced third-party module in go.work = %v", err)
	}
	p.Licenses.Allow = []string{"go.example/dep"}
	if _, err := p.collectLicenseNotices(t.Context(), "", nil, tags, nil, ""); err != nil {
		t.Fatalf("allowed replaced third-party module failed: %v", err)
	}
}

func TestLicenseNoticesGoLayouts(t *testing.T) {
	dir := t.TempDir()
	plain := filepath.Join(dir, "go")
	brew := filepath.Join(dir, "homebrew")
	libexec := filepath.Join(brew, "libexec")
	bsd, err := assets.ReadLicenseFile("License/BSD-3-Clause/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	goLicense := "Copyright 2009 The Go Authors.\n\n" + string(bsd)
	const (
		version     = "go1.27.4"
		vendorPath  = "src/vendor/golang.org/x/fixture"
		patentsText = "Go distribution patent terms.\n"
		noticeText  = "Notice from a vendored Go dependency.\n"
	)
	for _, root := range []string{plain, libexec} {
		writeFiles(t, root, map[string]string{
			"VERSION":                version + "\ntime 2026-11-01T00:00:00Z\n",
			vendorPath + "/LICENSE":  string(mit),
			vendorPath + "/NOTICE":   noticeText,
			vendorPath + "/sub/f.go": "package sub\n",
		})
	}
	for _, root := range []string{plain, brew} {
		writeFiles(t, root, map[string]string{"LICENSE": goLicense, "PATENTS": patentsText})
	}
	// A distribution's own file takes precedence over a same-named fallback.
	writeFiles(t, brew, map[string]string{"NOTICE": "Not the notice selected from GOROOT.\n"})
	for _, root := range []string{plain, libexec} {
		writeFiles(t, root, map[string]string{"NOTICE": "Go distribution notice.\n"})
	}
	p := &project{Licenses: licensePolicy{Unknown: "error"}}
	render := func(root string) string {
		t.Helper()
		sources := map[string]*licenseSource{}
		// go list gives a vendored standard package no Root under -mod=vendor.
		if _, err := p.applyLicensePackages("linux_x64", []licensePackage{
			{Standard: true, Root: root, ImportPath: "runtime"},
			{Standard: true, ImportPath: "vendor/golang.org/x/fixture/sub", Dir: filepath.Join(root, filepath.FromSlash(vendorPath), "sub")},
		}, sources); err != nil {
			t.Fatal(err)
		}
		text, err := p.renderLicenseNotices(t.Context(), sources, []string{"GOOS=js"})
		if err != nil {
			t.Fatal(err)
		}
		return text
	}
	want := render(plain)
	if got := render(libexec); got != want {
		t.Fatalf("notices differ between toolchain layouts:\nplain:\n%s\nHomebrew:\n%s", want, got)
	}
	pos := 0
	for _, part := range []string{
		"\nGo runtime and standard library (" + version + ")\n",
		"\nLICENSE\n\n" + goLicense,
		"\nNOTICE\n\nGo distribution notice.\n",
		"\nPATENTS\n\n" + patentsText,
		"\n" + vendorPath + "/LICENSE\n\n" + string(mit),
		"\n" + vendorPath + "/NOTICE\n\n" + noticeText,
	} {
		index := strings.Index(want[pos:], part)
		if index < 0 {
			t.Fatalf("ordered license section lacks %q:\n%s", part, want)
		}
		pos += index + len(part)
	}
	if strings.Contains(want, dir) || strings.Contains(want, "libexec/") {
		t.Fatalf("notice text leaks the Go installation layout:\n%s", want)
	}

	// An unrelated parent directory must not supply the license and notices.
	writeFiles(t, brew, map[string]string{"LICENSE": string(mit)})
	if got := render(libexec); strings.Contains(got, "\nLICENSE\n\n") || strings.Contains(got, patentsText) || !strings.Contains(got, vendorPath+"/LICENSE") {
		t.Fatalf("unrelated parent license affected Go's notices:\n%s", got)
	}
}

func TestLicenseNoticesWasmOverlay(t *testing.T) {
	if testing.Short() {
		t.Skip("runs small Wasm builds")
	}
	t.Setenv("GOENV", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	env := []string{"GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0"}
	const coreFixture = `package core

var notices string

func SetBundledThirdPartyNotices(text string) { notices = text }
func ThirdPartyNotices() string { return notices }
`
	build := func(app, notice string) []byte {
		t.Helper()
		writeFiles(t, app, map[string]string{
			"go.mod":       "module " + nsgoModule + "\n\ngo 1.27.4\n",
			"main.go":      "package main\nimport \"" + corePath + "\"\nfunc main() { println(core.ThirdPartyNotices()) }\n",
			"core/core.go": coreFixture,
			"NOTICE":       notice,
		})
		p := &project{Dir: app, Name: "Fixture", Version: "1.0.0", Release: true, packageLicenses: true}
		path := filepath.Join(app, "app.wasm")
		if err := goBuild(t.Context(), p, path, env); err != nil {
			t.Fatal(err)
		}
		wasm, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Contains(wasm, []byte(nsgoModule+"/zz_nsgo_notices.go")) {
			t.Fatal("linked Wasm lacks the stable in-package notices source name")
		}
		for _, unexpected := range []string{filepath.ToSlash(app), ".nsgo/notices-", "nsgo-notices-"} {
			if bytes.Contains(wasm, []byte(unexpected)) {
				t.Errorf("linked Wasm retains the notices backing path %q", unexpected)
			}
		}
		if !bytes.Contains(wasm, []byte(notice)) {
			t.Fatalf("linked Wasm lacks notice %q", notice)
		}
		return wasm
	}

	const before = "Fixture upstream notice, original."
	one := build(filepath.Join(dir, "one"), before)
	two := build(filepath.Join(dir, "two"), before)
	if !bytes.Equal(one, two) {
		t.Error("release Wasm differs across app directories")
	}
	// Reuse Go's build cache, but the new notice must replace the old one.
	after := build(filepath.Join(dir, "one"), "Fixture upstream notice, edited.")
	if bytes.Contains(after, []byte(before)) {
		t.Error("release Wasm retained the previous notice")
	}
}

func TestAndroidReviewNotices(t *testing.T) {
	var data bytes.Buffer
	z := zip.NewWriter(&data)
	f, err := z.Create("META-INF/nsgo-play-review-NOTICE.txt")
	if err != nil {
		t.Fatal(err)
	}
	const notice = "Play Core Software Development Kit Terms of Service\nSDK license text\n"
	if _, err := f.Write([]byte(notice)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	got, err := androidReviewNotices(data.Bytes())
	if err != nil || !strings.Contains(got, notice) {
		t.Fatalf("SDK notices lost from packaged runtime: %q, %v", got, err)
	}
}

func TestLicenseClassificationDiskCache(t *testing.T) {
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	// Unique payload so this test exercises a fresh disk cache entry.
	data := append([]byte("Copyright 2026 Cache Fixture\n\n"), mit...)
	sum := sha256.Sum256(data)
	licenseMemCache.Delete(sum)
	t.Cleanup(func() { licenseMemCache.Delete(sum) })

	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	t.Setenv("HOME", cacheHome)

	first, err := classifyLicenseData(data)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(first, "MIT") {
		t.Fatalf("first classification = %v, want MIT", first)
	}

	// Evict in-memory cache and make classifier fail if invoked: warm disk cache must serve it.
	licenseMemCache.Delete(sum)
	orig := licenseClassifier
	licenseClassifier = func() (*licenseclassifier.Classifier, error) {
		return nil, errors.New("classifier should not be called on disk cache hit")
	}
	t.Cleanup(func() { licenseClassifier = orig })

	second, err := classifyLicenseData(data)
	if err != nil {
		t.Fatalf("warm disk cache hit failed: %v", err)
	}
	if !slices.Equal(first, second) {
		t.Fatalf("cached classification = %v, want %v", second, first)
	}
}

func TestLicenseClassificationMIT0(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	const mit0WithHeader = `MIT No Attribution

Copyright 2023 Segment

Permission is hereby granted, free of charge, to any person obtaining a copy of this
software and associated documentation files (the "Software"), to deal in the Software
without restriction, including without limitation the rights to use, copy, modify,
merge, publish, distribute, sublicense, and/or sell copies of the Software, and to
permit persons to whom the Software is furnished to do so.

THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR IMPLIED,
INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY, FITNESS FOR A
PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE AUTHORS OR COPYRIGHT
HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER LIABILITY, WHETHER IN AN ACTION
OF CONTRACT, TORT OR OTHERWISE, ARISING FROM, OUT OF OR IN CONNECTION WITH THE
SOFTWARE OR THE USE OR OTHER DEALINGS IN THE SOFTWARE.
`
	for _, tc := range []struct {
		name string
		text string
	}{
		{"with header and copyright", mit0WithHeader},
		{"body only", spdxMIT0License},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.text)
			sum := sha256.Sum256(data)
			licenseMemCache.Delete(sum)
			t.Cleanup(func() { licenseMemCache.Delete(sum) })

			got, err := classifyLicenseData(data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(got, "MIT-0") {
				t.Fatalf("classifyLicenseData() = %v, want MIT-0", got)
			}
			if copyleftLicense("MIT-0") {
				t.Fatal("MIT-0 should not be classified as copyleft")
			}
		})
	}

	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "LICENSE"), []byte(mit0WithHeader), 0o644); err != nil {
		t.Fatal(err)
	}
	const modName = "github.com/segmentio/asm"
	sources := map[string]*licenseSource{
		modName: {name: modName, label: modName, root: dir, dirs: map[string]bool{dir: true}},
	}
	p := &project{}
	text, err := p.renderLicenseNotices(t.Context(), sources, nil)
	if err != nil {
		t.Fatalf("renderLicenseNotices failed for MIT-0 dependency: %v", err)
	}
	if !strings.Contains(text, "MIT No Attribution") {
		t.Fatalf("rendered notices missing MIT-0 license text")
	}
}

func TestLicenseNoticesExtraAssets(t *testing.T) {
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	modDir := filepath.Join(dir, "dep")
	appDir := filepath.Join(dir, "app")
	writeFiles(t, modDir, map[string]string{"LICENSE": string(mit)})
	writeFiles(t, appDir, map[string]string{
		"THIRD_PARTY_NOTICES.md": "Sound effects by Example Audio (CC0-1.0)\n",
		"assets/OFL.txt":         "SIL Open Font License 1.1 body\n",
	})
	sources := map[string]*licenseSource{
		"go.example/dep": {name: "go.example/dep", label: "go.example/dep v1.0.0", root: modDir, dirs: map[string]bool{modDir: true}},
	}

	// Baseline without licenses.notices stays unchanged.
	baseProj := &project{Dir: appDir}
	baseline, err := baseProj.renderLicenseNotices(t.Context(), sources, nil)
	if err != nil {
		t.Fatalf("baseline renderLicenseNotices: %v", err)
	}

	// Extra notices render after Go module notices, deduplicated in declared order.
	p := &project{
		Dir: appDir,
		Licenses: licensePolicy{
			Notices: []licenseNotice{
				{Path: "THIRD_PARTY_NOTICES.md"},
				{Path: "./THIRD_PARTY_NOTICES.md"}, // duplicate file notice
				{
					Name:    "Fox model",
					License: "CC-BY-4.0",
					Author:  "Tomás",
					Source:  "https://example.com/fox",
				},
				{
					Name:    "Fox model",
					License: "CC-BY-4.0",
					Author:  "Tomás",
					Source:  "https://example.com/fox",
				}, // duplicate structured notice
				{
					Name:    "Inter font",
					License: "OFL-1.1",
					Text:    "Subsetted glyphs.",
					Path:    "assets/OFL.txt",
				},
			},
		},
	}
	got, err := p.renderLicenseNotices(t.Context(), sources, nil)
	if err != nil {
		t.Fatalf("renderLicenseNotices with extra notices: %v", err)
	}
	if !strings.HasPrefix(got, baseline) {
		t.Fatalf("extra notices altered Go module notices prefix:\n%s", got)
	}
	suffix := strings.TrimPrefix(got, baseline)
	wantSuffix := "\nSound effects by Example Audio (CC0-1.0)\n" +
		"\nFox model\n---------\n\nLicense: CC-BY-4.0\nAuthor: Tomás\nSource: https://example.com/fox\n" +
		"\nInter font\n----------\n\nLicense: OFL-1.1\n\nSubsetted glyphs.\n\nSIL Open Font License 1.1 body\n"
	if suffix != wantSuffix {
		t.Fatalf("extra notices suffix mismatch:\n got:\n%q\nwant:\n%q", suffix, wantSuffix)
	}
	if strings.Contains(got, appDir) {
		t.Fatalf("rendered notices leak project directory path:\n%s", got)
	}

	// Bundled resources receive the exact same combined notices.
	p.thirdPartyNotices = got
	var resource string
	if err := walkMobileResources(p, func(name string, data []byte) error {
		if name == noticesName {
			resource = string(data)
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if resource != got {
		t.Fatal("packaged THIRD_PARTY_NOTICES.txt differs from rendered notices")
	}

	// Missing file fails with a clear error.
	missing := &project{
		Dir:      appDir,
		Licenses: licensePolicy{Notices: []licenseNotice{{Path: "missing.md"}}},
	}
	if _, err := missing.renderLicenseNotices(t.Context(), sources, nil); err == nil || !strings.Contains(err.Error(), "missing.md") {
		t.Fatalf("missing notice file error = %v, want missing.md", err)
	}

	// Traversal path fails with a clear error.
	traversal := &project{
		Dir:      appDir,
		Licenses: licensePolicy{Notices: []licenseNotice{{Path: "../dep/LICENSE"}}},
	}
	if _, err := traversal.renderLicenseNotices(t.Context(), sources, nil); err == nil || !strings.Contains(err.Error(), "inside the project") {
		t.Fatalf("traversal notice path error = %v, want inside the project", err)
	}
}

func TestLicenseNoticesExtraAssetsInOverlayBuild(t *testing.T) {
	if testing.Short() {
		t.Skip("runs small Wasm build")
	}
	t.Setenv("GOENV", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "off")
	dir := t.TempDir()
	env := []string{"GOOS=js", "GOARCH=wasm", "CGO_ENABLED=0"}
	const coreFixture = `package core

var notices string

func SetBundledThirdPartyNotices(text string) { notices = text }
func ThirdPartyNotices() string { return notices }
`
	build := func(app string) []byte {
		t.Helper()
		writeFiles(t, app, map[string]string{
			"go.mod":                 "module " + nsgoModule + "\n\ngo 1.27.5\n",
			"main.go":                "package main\nimport \"" + corePath + "\"\nfunc main() { println(core.ThirdPartyNotices()) }\n",
			"core/core.go":           coreFixture,
			"THIRD_PARTY_NOTICES.md": "Asset pack attribution (CC-BY-4.0).\n",
		})
		p := &project{
			Dir:             app,
			Name:            "Fixture",
			Version:         "1.0.0",
			Release:         true,
			packageLicenses: true,
			Licenses: licensePolicy{
				Notices: []licenseNotice{
					{Path: "THIRD_PARTY_NOTICES.md"},
					{Name: "Fox model", License: "CC-BY-4.0", Author: "Example Studio", Source: "https://example.com/fox"},
				},
			},
		}
		out := filepath.Join(app, "app.wasm")
		if err := goBuild(t.Context(), p, out, env); err != nil {
			t.Fatal(err)
		}
		wasm, err := os.ReadFile(out)
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{"Asset pack attribution (CC-BY-4.0).", "Fox model", "License: CC-BY-4.0", "Author: Example Studio"} {
			if !bytes.Contains(wasm, []byte(want)) {
				t.Fatalf("linked Wasm lacks extra notice %q", want)
			}
		}
		if bytes.Contains(wasm, []byte(filepath.ToSlash(app))) {
			t.Fatal("linked Wasm leaks project path")
		}
		return wasm
	}
	one := build(filepath.Join(dir, "one"))
	two := build(filepath.Join(dir, "two"))
	if !bytes.Equal(one, two) {
		t.Error("release Wasm with extra notices differs across app directories")
	}
}

func TestLicenseClassificationSQLiteBlessing(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	const sqliteLicenseFull = `SQLite Is Public Domain

All of the code and documentation in SQLite has been dedicated to the public
domain by the authors. All code authors, and representatives of the companies
they work for, have signed affidavits dedicating their contributions to the
public domain and originals of those signed affidavits are stored in a firesafe
at the main offices of Hwaci. Anyone is free to copy, modify, publish, use,
compile, sell, or distribute the original SQLite code, either in source code
form or as a compiled binary, for any purpose, commercial or non-commercial,
and by any means.

The previous paragraph applies to the deliverable code and documentation in
SQLite - those parts of the SQLite library that you actually bundle and ship
with a larger application. Some scripts used as part of the build process (for
example the "configure" scripts generated by autoconf) might fall under other
open-source licenses. Nothing from these build scripts ever reaches the final
deliverable SQLite library, however, and so the licenses associated with those
scripts should not be a factor in assessing your rights to copy and use the
SQLite library.

All of the deliverable code in SQLite has been written from scratch. No code
has been taken from other projects or from the open internet. Every line of
code can be traced back to its original author, and all of those authors have
public domain dedications on file. So the SQLite code base is clean and is
uncontaminated with licensed code from other projects.
`
	const spdxBlessing = `The author disclaims copyright to this source code. In place of a legal notice, here is a blessing:

May you do good and not evil.

May you find forgiveness for yourself and forgive others.

May you share freely, never taking more than you give.
`

	for _, tc := range []struct {
		name string
		text string
	}{
		{"modernc sqlite full LICENSE-SQLITE", sqliteLicenseFull},
		{"sqlite public domain core paragraph", sqlitePublicDomainLicense},
		{"spdx blessing short form", spdxBlessing},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := []byte(tc.text)
			sum := sha256.Sum256(data)
			licenseMemCache.Delete(sum)
			t.Cleanup(func() { licenseMemCache.Delete(sum) })

			got, err := classifyLicenseData(data)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Contains(got, "blessing") {
				t.Fatalf("classifyLicenseData() = %v, want blessing", got)
			}
			if copyleftLicense("blessing") {
				t.Fatal("blessing should not be classified as copyleft")
			}
		})
	}

	bsd, err := assets.ReadLicenseFile("License/BSD-3-Clause/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"LICENSE":            string(bsd),
		"LICENSE-SQLITE":     sqliteLicenseFull,
		"LICENSE-SQLITE_VEC": string(mit),
	})
	const modName = "modernc.org/sqlite"
	sources := map[string]*licenseSource{
		modName: {name: modName, label: modName + " v1.64.0", root: dir, dirs: map[string]bool{dir: true}},
	}
	p := &project{}
	text, err := p.renderLicenseNotices(t.Context(), sources, nil)
	if err != nil {
		t.Fatalf("renderLicenseNotices failed for modernc.org/sqlite fixture: %v", err)
	}
	for _, want := range []string{"LICENSE-SQLITE", "SQLite Is Public Domain", "LICENSE-SQLITE_VEC"} {
		if !strings.Contains(text, want) {
			t.Errorf("rendered notices missing %q", want)
		}
	}
	if strings.Contains(text, "License identification incomplete.") {
		t.Error("modernc.org/sqlite fixture should not be marked incomplete")
	}
}

func TestLicenseNonLicenseCompanionFiles(t *testing.T) {
	t.Setenv("XDG_CACHE_HOME", t.TempDir())
	t.Setenv("HOME", t.TempDir())

	bsd, err := assets.ReadLicenseFile("License/BSD-3-Clause/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	mpl, err := assets.ReadLicenseFile("License/MPL-2.0/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}

	const logoURL = "https://commons.wikimedia.org/wiki/File:Memory_infra_logo.png\n"

	// modernc.org/memory layout: BSD-3-Clause primary licenses plus bare logo URL in LICENSE-LOGO.
	t.Run("modernc memory LICENSE-LOGO passes and keeps notice", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"LICENSE":         string(bsd),
			"LICENSE-GO":      string(bsd),
			"LICENSE-MMAP-GO": string(bsd),
			"LICENSE-LOGO":    logoURL,
		})
		const modName = "modernc.org/memory"
		sources := map[string]*licenseSource{
			modName: {name: modName, label: modName + " v1.12.1", root: dir, dirs: map[string]bool{dir: true}},
		}
		p := &project{}
		text, err := p.renderLicenseNotices(t.Context(), sources, nil)
		if err != nil {
			t.Fatalf("renderLicenseNotices failed for modernc.org/memory fixture: %v", err)
		}
		for _, want := range []string{"LICENSE-LOGO", logoURL} {
			if !strings.Contains(text, want) {
				t.Errorf("rendered notices missing %q", want)
			}
		}
		if strings.Contains(text, "License identification incomplete.") {
			t.Error("modernc.org/memory fixture should not be marked incomplete")
		}
	})

	// Other valid short attribution companion files pass when a primary license classifies.
	for _, tc := range []struct {
		name    string
		content string
	}{
		{"angle bracket URL", "<https://commons.wikimedia.org/wiki/File:Memory_infra_logo.png>\n"},
		{"markdown link", "[Memory logo](https://commons.wikimedia.org/wiki/File:Memory_infra_logo.png)\n"},
		{"labeled attribution", "Logo: https://commons.wikimedia.org/wiki/File:Memory_infra_logo.png\nAuthor: Jane Doe\n"},
		{"short credit with URL", "Logo by Jane Doe (https://example.com/assets/logo.svg)\n"},
	} {
		t.Run("valid companion/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, map[string]string{
				"LICENSE":      string(mit),
				"LICENSE-LOGO": tc.content,
			})
			sources := map[string]*licenseSource{
				"go.example/mod": {name: "go.example/mod", label: "go.example/mod", root: dir, dirs: map[string]bool{dir: true}},
			}
			p := &project{}
			text, err := p.renderLicenseNotices(t.Context(), sources, nil)
			if err != nil {
				t.Fatalf("renderLicenseNotices failed for %s: %v", tc.name, err)
			}
			if !strings.Contains(text, tc.content) {
				t.Errorf("rendered notices missing companion text %q", tc.content)
			}
		})
	}

	// Negative cases: genuinely unknown licenses, main LICENSE files, license URLs,
	// or companion-only modules must still fail the default policy.
	for _, tc := range []struct {
		name        string
		files       map[string]string
		extraDirs   []string
		wantErrPart string
	}{
		{
			name:        "main LICENSE with bare URL still fails",
			files:       map[string]string{"LICENSE": logoURL},
			wantErrPart: "has unrecognized license text in LICENSE",
		},
		{
			name: "unrecognized main LICENSE with LICENSE-LOGO still fails",
			files: map[string]string{
				"LICENSE":      "Custom proprietary license.\n",
				"LICENSE-LOGO": logoURL,
			},
			wantErrPart: "has unrecognized license text in LICENSE",
		},
		{
			name:        "only LICENSE-LOGO with no primary license still fails",
			files:       map[string]string{"LICENSE-LOGO": logoURL},
			wantErrPart: "has unrecognized license text in LICENSE-LOGO",
		},
		{
			name: "NOTICE plus LICENSE-LOGO without primary license still fails",
			files: map[string]string{
				"NOTICE":       string(mit),
				"LICENSE-LOGO": logoURL,
			},
			wantErrPart: "has unrecognized license text in LICENSE-LOGO",
		},
		{
			name: "companion with custom license prose still fails",
			files: map[string]string{
				"LICENSE":        string(bsd),
				"LICENSE-CUSTOM": "A custom license specific to this component.\n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-CUSTOM",
		},
		{
			name: "companion with restriction prose without legal keywords still fails",
			files: map[string]string{
				"LICENSE":        string(bsd),
				"LICENSE-CUSTOM": "Private use only.\n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-CUSTOM",
		},
		{
			name: "companion with payment restriction still fails",
			files: map[string]string{
				"LICENSE":        string(bsd),
				"LICENSE-CUSTOM": "Do not use this code without paying Acme Corp.\n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-CUSTOM",
		},
		{
			name: "companion with bare GPL license URL still fails",
			files: map[string]string{
				"LICENSE":     string(bsd),
				"LICENSE-EXT": "https://www.gnu.org/licenses/gpl-3.0.en.html\n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-EXT",
		},
		{
			name: "companion with proprietary EULA URL still fails",
			files: map[string]string{
				"LICENSE":      string(bsd),
				"LICENSE-EULA": "https://example.com/eula\n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-EULA",
		},
		{
			name: "empty companion file still fails",
			files: map[string]string{
				"LICENSE":       string(bsd),
				"LICENSE-EMPTY": "   \n",
			},
			wantErrPart: "has unrecognized license text in LICENSE-EMPTY",
		},
		{
			name: "nested unsuffixed sub/LICENSE with bare URL still fails",
			files: map[string]string{
				"LICENSE":     string(bsd),
				"sub/LICENSE": logoURL,
			},
			extraDirs:   []string{"sub"},
			wantErrPart: "has unrecognized license text in sub/LICENSE",
		},
	} {
		t.Run("rejects/"+tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFiles(t, dir, tc.files)
			dirs := map[string]bool{dir: true}
			for _, sub := range tc.extraDirs {
				dirs[filepath.Join(dir, sub)] = true
			}
			sources := map[string]*licenseSource{
				"go.example/mod": {name: "go.example/mod", label: "go.example/mod", root: dir, dirs: dirs},
			}
			p := &project{}
			if _, err := p.renderLicenseNotices(t.Context(), sources, nil); err == nil || !strings.Contains(err.Error(), tc.wantErrPart) {
				t.Fatalf("renderLicenseNotices error = %v, want substring %q", err, tc.wantErrPart)
			}
		})
	}

	// Copyleft text inside a companion LICENSE-LOGO file is still caught.
	t.Run("copyleft in companion file still triggers policy", func(t *testing.T) {
		dir := t.TempDir()
		writeFiles(t, dir, map[string]string{
			"LICENSE":      string(bsd),
			"LICENSE-LOGO": string(mpl),
		})
		sources := map[string]*licenseSource{
			"go.example/mod": {name: "go.example/mod", label: "go.example/mod", root: dir, dirs: map[string]bool{dir: true}},
		}
		p := &project{Licenses: licensePolicy{Copyleft: "error"}}
		if _, err := p.renderLicenseNotices(t.Context(), sources, nil); err == nil || !strings.Contains(err.Error(), "copyleft license text (MPL-2.0)") {
			t.Fatalf("copyleft companion error = %v, want MPL-2.0", err)
		}
	})
}
