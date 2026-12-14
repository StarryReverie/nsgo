package main

import (
	"bytes"
	"encoding/json"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/google/licenseclassifier/v2/assets"
)

// writeLicensesFixture writes a small app depending on dep (path depDir)
// through the local replace, and returns the app directory.
func writeLicensesFixture(t *testing.T, root, depDir string, depLicense string, extra map[string]string) string {
	t.Helper()
	app := filepath.Join(root, "app")
	dep := depDir
	files := map[string]string{
		filepath.Join(app, "go.mod"):    "module go.example/app\n\ngo 1.27.4\n\nrequire go.example/dep v0.0.0\n\nreplace go.example/dep => " + dep + "\n",
		filepath.Join(app, "main.go"):   "package main\n\nimport _ \"go.example/dep\"\n\nfunc main() {}\n",
		filepath.Join(app, "nsgo.yaml"): "name: Fixture\nid: dev.example.fixture\nlicenses: { unknown: warn, copyleft: warn }\n",
		filepath.Join(dep, "go.mod"):    "module go.example/dep\n\ngo 1.27.4\n",
		filepath.Join(dep, "dep.go"):    "package dep\n",
		filepath.Join(dep, "LICENSE"):   depLicense,
	}
	maps.Copy(files, extra)
	for name, data := range files {
		if err := os.MkdirAll(filepath.Dir(name), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(name, []byte(data), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return app
}

func TestLicensesCommandText(t *testing.T) {
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	app := writeLicensesFixture(t, dir, filepath.Join(dir, "dep"), string(mit), nil)

	// The command's text is what the collector produces for the same inputs.
	p, err := load(app)
	if err != nil {
		t.Fatal(err)
	}
	target, err := resolveLicensesTarget("")
	if err != nil {
		t.Fatal(err)
	}
	if err := collectProjectLicenses(t.Context(), p, target); err != nil {
		t.Fatal(err)
	}

	outFile := filepath.Join(dir, "notices.txt")
	var stdout bytes.Buffer
	if err := licensesCommand(t.Context(), app, licensesOptions{out: outFile}, &stdout); err != nil {
		t.Fatal(err)
	}
	if stdout.Len() != 0 {
		t.Fatalf("-o wrote to stdout: %q", stdout.String())
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != p.thirdPartyNotices {
		t.Fatal("written notices differ from collected notices")
	}
	if !strings.Contains(string(got), "go.example/dep") || !strings.Contains(string(got), string(mit)) {
		t.Fatal("written notices lack the fixture dependency's license")
	}

	// No -o writes to stdout.
	stdout.Reset()
	if err := licensesCommand(t.Context(), app, licensesOptions{}, &stdout); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != p.thirdPartyNotices {
		t.Fatal("stdout notices differ from collected notices")
	}
	// -o - writes to stdout too.
	stdout.Reset()
	if err := licensesCommand(t.Context(), app, licensesOptions{out: "-"}, &stdout); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != p.thirdPartyNotices {
		t.Fatal("-o - notices differ from collected notices")
	}
}

func TestLicensesCommandOverlay(t *testing.T) {
	if testing.Short() {
		t.Skip("runs a small build with the overlay")
	}
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOENV", "off")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	app := writeLicensesFixture(t, filepath.Join(dir, "src"), filepath.Join(dir, "src", "dep"), string(mit), nil)

	// The fixture app links core through the module's own package layout
	// below; this app only needs the overlay shape checked.
	overlayDir := filepath.Join(dir, "overlay")
	if err := licensesCommand(t.Context(), app, licensesOptions{overlayDir: overlayDir}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	source, err := os.ReadFile(filepath.Join(overlayDir, noticesSourceName))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(source, []byte("Permission is hereby granted, free of charge, to any person obtaining a copy")) {
		t.Fatalf("overlay notices source lacks the fixture license:\n%s", source)
	}
	raw, err := os.ReadFile(filepath.Join(overlayDir, "overlay.json"))
	if err != nil {
		t.Fatal(err)
	}
	var ov struct {
		Replace map[string]string
	}
	if err := json.Unmarshal(raw, &ov); err != nil {
		t.Fatal(err)
	}
	wantKey := filepath.Join(app, noticesSourceName)
	wantDest := filepath.Join(overlayDir, noticesSourceName)
	if got := ov.Replace[wantKey]; got == "" {
		// p.Dir may be the symlinked spelling of the app directory.
		realApp, err := filepath.EvalSymlinks(app)
		if err != nil {
			t.Fatal(err)
		}
		got = ov.Replace[filepath.Join(realApp, noticesSourceName)]
		if got == "" {
			t.Fatalf("overlay.json does not map %q:\n%s", wantKey, raw)
		}
	}
	if got := ov.Replace[wantKey]; got != "" && got != wantDest {
		t.Fatalf("overlay.json maps %q to %q, want %q:\n%s", wantKey, got, wantDest, raw)
	}

	// An overlay directory inside the app package is refused.
	inside := filepath.Join(app, "overlay")
	if err := licensesCommand(t.Context(), app, licensesOptions{overlayDir: inside}, &bytes.Buffer{}); err == nil || !strings.Contains(err.Error(), "inside the app package") {
		t.Fatalf("inside overlay = %v", err)
	}
	if _, err := os.Stat(inside); !os.IsNotExist(err) {
		t.Fatalf("refused overlay left %s behind", inside)
	}

	// A plain go build with the overlay links the notices into core.
	if runtime.GOOS == "js" {
		t.Skip("no exec for the overlay build")
	}
	coreFixture := "package core\n\nvar notices string\n\nfunc SetBundledThirdPartyNotices(text string) { notices = text }\nfunc ThirdPartyNotices() string { return notices }\n"
	coreDir := filepath.Join(dir, "coreapp")
	writeFiles(t, coreDir, map[string]string{
		"go.mod":       "module " + nsgoModule + "\n\ngo 1.27.4\n",
		"main.go":      "package main\n\nimport (\"fmt\"; \"" + corePath + "\")\n\nfunc main() { fmt.Print(core.ThirdPartyNotices()) }\n",
		"core/core.go": coreFixture,
		"nsgo.yaml":    "name: Fixture\nid: dev.example.fixture\nlicenses: { unknown: warn, copyleft: warn }\n",
		"LICENSE":      string(mit),
	})
	overlay2 := filepath.Join(dir, "overlay2")
	if err := licensesCommand(t.Context(), coreDir, licensesOptions{overlayDir: overlay2}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	built := filepath.Join(dir, "fixtureapp")
	cmd := exec.CommandContext(t.Context(), "go", "build", "-overlay", filepath.Join(overlay2, "overlay.json"), "-o", built, ".")
	cmd.Dir = coreDir
	cmd.Env = append(os.Environ(), "GOFLAGS=", "GOWORK=off", "GOENV=off")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build with overlay: %v\n%s", err, out)
	}
	out, err := exec.CommandContext(t.Context(), built).Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(out, []byte("Permission is hereby granted, free of charge, to any person obtaining a copy")) {
		t.Fatal("overlay-built app does not print the notices")
	}
}

func TestLicensesCommandVendorOffline(t *testing.T) {
	mit, err := assets.ReadLicenseFile("License/MIT/pristine.txt")
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "-mod=vendor")
	dir := t.TempDir()
	app := filepath.Join(dir, "app")
	writeFiles(t, app, map[string]string{
		"go.mod":             "module go.example/app\n\ngo 1.27.4\n\nrequire go.example/dep v0.0.0\n",
		"main.go":            "package main\n\nimport _ \"go.example/dep\"\n\nfunc main() {}\n",
		"nsgo.yaml":          "name: Fixture\nid: dev.example.fixture\nlicenses: { unknown: warn, copyleft: warn }\n",
		"vendor/modules.txt": "# go.example/dep v0.0.0\n## explicit; go 1.27.4\ngo.example/dep\n",
		filepath.Join("vendor", "go.example", "dep", "go.mod"):  "module go.example/dep\n\ngo 1.27.4\n",
		filepath.Join("vendor", "go.example", "dep", "dep.go"):  "package dep\n",
		filepath.Join("vendor", "go.example", "dep", "LICENSE"): string(mit),
	})

	outFile := filepath.Join(dir, "notices.txt")
	if err := licensesCommand(t.Context(), app, licensesOptions{out: outFile}, &bytes.Buffer{}); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(outFile)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(got), "go.example/dep") || !strings.Contains(string(got), string(mit)) {
		t.Fatalf("vendor notices lack the dependency:\n%s", got)
	}
}

func TestLicensesCommandUnknownPolicy(t *testing.T) {
	t.Setenv("GOWORK", "off")
	t.Setenv("GOFLAGS", "")
	dir := t.TempDir()
	app := writeLicensesFixture(t, dir, filepath.Join(dir, "dep"), "A license specific to this fixture.\n", nil)
	if err := os.WriteFile(filepath.Join(app, "nsgo.yaml"), []byte("name: Fixture\nid: dev.example.fixture\nlicenses: { unknown: error, copyleft: warn }\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	outFile := filepath.Join(dir, "notices.txt")
	err := licensesCommand(t.Context(), app, licensesOptions{out: outFile}, &bytes.Buffer{})
	if err == nil || !strings.Contains(err.Error(), "go.example/dep has unrecognized license text in LICENSE") {
		t.Fatalf("unknown license = %v", err)
	}
	if _, statErr := os.Stat(outFile); !os.IsNotExist(statErr) {
		t.Fatalf("failed run left %s behind", outFile)
	}
}
