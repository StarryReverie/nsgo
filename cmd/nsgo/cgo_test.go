package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
)

const (
	fixtureApp              = "example.com/cgoapp"
	fixtureOptionalCgo      = "example.com/optional"
	fixtureDialector        = "gorm.io/driver/sqlite"
	fixtureSQLiteNative     = "package sqlite3\n\nimport \"C\"\n"
	fixtureSQLiteStub       = "//go:build !cgo\n\npackage sqlite3\n"
	fixtureOptionalNative   = "package optional\n\nimport \"C\"\n\nconst Value = 1\n"
	fixtureOptionalFallback = "//go:build !cgo\n\npackage optional\n\nconst Value = 2\n"
)

func cgoAppFixture(t *testing.T, source string) *project {
	t.Helper()
	t.Setenv("GOENV", "off")
	t.Setenv("GOWORK", "off")
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOSUMDB", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOEXPERIMENT", "")
	t.Setenv("GOTOOLCHAIN", "local")
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":    "module " + fixtureApp + "\n\ngo 1.27.4\n",
		"main.go":   source,
		"nsgo.yaml": "name: CgoApp\nversion: 1.0.0\n",
	})
	p, err := load(dir)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestCgoBuildRejectsAppPackages(t *testing.T) {
	for _, target := range []string{"macos_arm64", "android_arm64"} {
		for _, pkg := range []string{"root", "nested"} {
			t.Run(target+"/"+pkg, func(t *testing.T) {
				p := cgoAppFixture(t, "package main\nimport \"C\"\nfunc main() {}\n")
				path, file := fixtureApp, "main.go"
				if pkg == "nested" {
					path, file = fixtureApp+"/backend/db", "native.go"
					writeFiles(t, p.Dir, map[string]string{
						"cmd/app/main.go":      "package main\nfunc main() {}\n",
						"cmd/app/db.go":        "//go:build !cgo\n\npackage main\nimport _ \"" + fixtureApp + "/backend\"\n",
						"backend/db.go":        "package backend\nimport _ \"" + path + "\"\n",
						"backend/db/native.go": "package db\nimport \"C\"\n",
						"backend/db/pure.go":   "//go:build !cgo\n\npackage db\n",
					})
					p.Dir = filepath.Join(p.Dir, "cmd", "app")
				}
				env, err := vetEnv(t.Context(), target)
				if err != nil {
					t.Fatal(err)
				}
				p.packageLicenses = true
				_, done, err := goBuildCommand(t.Context(), p, filepath.Join(t.TempDir(), "app"), env, buildExtra{target: target})
				if done != nil {
					done()
				}
				if err == nil || !strings.Contains(err.Error(), target+" disables cgo") || !strings.Contains(err.Error(), "app package "+path+" contains cgo files") || !strings.Contains(err.Error(), file) {
					t.Fatalf("build must refuse %s in %s before compiling: %v", file, path, err)
				}
			})
		}
	}
}

func TestCgoBuildRejectsPackagedHelper(t *testing.T) {
	const appYAML = `name: CgoApp
version: 1.0.0
file_types:
  - name: Test document
    extensions: [cgotest]
quicklook:
  main: ./cmd/helper
`
	p := cgoAppFixture(t, "package main\nfunc main() {}\n")
	writeFiles(t, p.Dir, map[string]string{
		"nsgo.yaml":          appYAML,
		"cmd/helper/main.go": "package main\nimport \"C\"\nfunc main() {}\n",
	})
	loaded, err := load(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func(string) error
	}{
		{"command", func(out string) error {
			return loaded.buildCommand(t.Context(), command{Name: "helper", Package: "./cmd/helper"}, "linux_x64", out)
		}},
		{"quicklook", func(out string) error {
			return loaded.buildQuickLook(t.Context(), loaded.quickLookExtensions()[0], "arm64", "13.0", out)
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.run(filepath.Join(t.TempDir(), "helper"))
			if err == nil || !strings.Contains(err.Error(), "app package "+fixtureApp+"/cmd/helper contains cgo files") {
				t.Fatalf("packaged helper must use the app's cgo policy: %v", err)
			}
		})
	}
}

func TestCgoBuildSQLiteTargetMatrix(t *testing.T) {
	p := cgoAppFixture(t, "package main\nfunc main() {}\n")
	t.Setenv("GOFLAGS", "-tags=database")
	extraDir := t.TempDir()
	writeFiles(t, extraDir, map[string]string{
		"db.go": "//go:build database && driver\n\npackage main\n\nimport _ \"" + fixtureDialector + "\"\n",
	})
	// The app's import exists only in the overlay, and its two modules are
	// resolvable only through the same -modfile as the actual build.
	writeFiles(t, p.Dir, map[string]string{
		"planned.mod":         "module " + fixtureApp + "\n\ngo 1.27.4\n\nrequire (\n" + fixtureDialector + " v1.0.0\n" + mattnSQLite + " v1.0.0 // indirect\n)\nreplace " + fixtureDialector + " => ./dialector\nreplace " + mattnSQLite + " => ./sqlite\n",
		"dialector/go.mod":    "module " + fixtureDialector + "\n\ngo 1.27.4\n\nrequire " + mattnSQLite + " v1.0.0\n",
		"dialector/driver.go": "package sqlite\n\nimport _ \"" + mattnSQLite + "\"\n",
		"sqlite/go.mod":       "module " + mattnSQLite + "\n\ngo 1.27.4\n",
		"sqlite/cgo.go":       fixtureSQLiteNative,
		"sqlite/stub.go":      fixtureSQLiteStub,
	})

	for _, tc := range []struct {
		target string
		refuse bool
	}{
		{"macos_arm64", true}, {"macos_x64", true},
		{"windows_arm64", true}, {"windows_x64", true},
		{"linux_arm64", true}, {"linux_x64", true},
		{"android_arm64", true}, {"android_x64", false},
		{"ios", false}, {"ios_simulator", false}, {"tvos", false}, {"tvos_simulator", false},
		{"web", false},
	} {
		t.Run(tc.target, func(t *testing.T) {
			// Use the same target environments as add without finding an SDK
			// or compiler. Building must reach the policy before invoking one.
			slices, err := addTargetSlices(tc.target)
			if err != nil {
				t.Fatal(err)
			}
			extra := buildExtra{
				target: tc.target,
				tags:   []string{"driver"},
				flags:  []string{"-modfile=planned.mod"},
				files:  map[string]string{"generated.go": filepath.Join(extraDir, "db.go")},
			}
			_, done, err := goBuildCommand(t.Context(), p, filepath.Join(t.TempDir(), "app"), slices[0].env, extra)
			if done != nil {
				done()
			}
			if !tc.refuse {
				if err != nil {
					t.Fatalf("build command preparation rejected %s: %v", tc.target, err)
				}
				return
			}
			assertSQLiteRefusal(t, tc.target, err)
		})
	}
}

func assertSQLiteRefusal(t *testing.T, target string, err error) {
	t.Helper()
	for _, want := range []string{target + " disables cgo", mattnSQLite + " is a runtime stub", "github.com/ncruces/go-sqlite3/gormlite"} {
		if err == nil || !strings.Contains(err.Error(), want) {
			t.Fatalf("expected a SQLite stub refusal naming %q, got %v", want, err)
		}
	}
}

func TestCgoBuildAndCheckKeepPureGoFallback(t *testing.T) {
	p := cgoAppFixture(t, "package main\nimport \""+fixtureOptionalCgo+"\"\nfunc main() { var _ [optional.Value-2]byte }\n")
	writeFiles(t, p.Dir, map[string]string{
		"go.mod":         "module " + fixtureApp + "\n\ngo 1.27.4\n\nrequire (\n" + fixtureOptionalCgo + " v1.0.0\n" + mattnSQLite + " v1.0.0 // indirect\n)\nreplace " + fixtureOptionalCgo + " => ./dep\nreplace " + mattnSQLite + " => ./sqlite\n",
		"dep/go.mod":     "module " + fixtureOptionalCgo + "\n\ngo 1.27.4\n\nrequire " + mattnSQLite + " v1.0.0\n",
		"dep/cgo.go":     fixtureOptionalNative,
		"dep/sqlite.go":  "//go:build cgo\n\npackage optional\n\nimport _ \"" + mattnSQLite + "\"\n",
		"dep/purego.go":  fixtureOptionalFallback,
		"sqlite/go.mod":  "module " + mattnSQLite + "\n\ngo 1.27.4\n",
		"sqlite/cgo.go":  fixtureSQLiteNative,
		"sqlite/stub.go": fixtureSQLiteStub,
	})
	const target = "linux_x64"
	env, err := vetEnv(t.Context(), target)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name string
		run  func() error
	}{
		{"build", func() error {
			return goBuildWith(t.Context(), p, filepath.Join(t.TempDir(), "app"), env, buildExtra{target: target})
		}},
		{"check", func() error { return check(t.Context(), p, target, 0) }},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var err error
			out := captureStderr(t, func() { err = tc.run() })
			if err != nil || !strings.Contains(out, "warn "+target+" disables cgo (CGO_ENABLED=0): dependency "+fixtureOptionalCgo) || strings.Contains(out, "runtime/cgo") || strings.Contains(out, mattnSQLite) {
				t.Fatalf("%s must succeed with a warning about the dependency only: %v\n%s", tc.name, err, out)
			}
		})
	}
}

func TestCgoCheckRejectsSQLiteInNoCgoBranch(t *testing.T) {
	p := cgoAppFixture(t, "package main\nfunc main() {}\n")
	writeFiles(t, p.Dir, map[string]string{
		"go.mod":         "module " + fixtureApp + "\n\ngo 1.27.4\n\nrequire " + mattnSQLite + " v1.0.0\nreplace " + mattnSQLite + " => ./sqlite\n",
		"sqlite/go.mod":  "module " + mattnSQLite + "\n\ngo 1.27.4\n",
		"sqlite/cgo.go":  fixtureSQLiteNative,
		"sqlite/stub.go": fixtureSQLiteStub,
		"nsgo.yaml":      "name: CgoApp\nversion: 1.0.0\nbuild:\n  release_tags: [storedb]\n",
		"driver.go":      "//go:build !cgo && storedb\n\npackage main\n\nimport _ \"" + mattnSQLite + "\"\n",
	})
	loaded, err := load(p.Dir)
	if err != nil {
		t.Fatal(err)
	}
	assertSQLiteRefusal(t, "android_arm64", check(t.Context(), loaded, "android_arm64", 0))
	if host := hostTargetName(); host != "" {
		assertSQLiteRefusal(t, host, check(t.Context(), loaded, "", 0))
	}
}

func TestCgoAddPlanWarnsOrRefuses(t *testing.T) {
	proxy := t.TempDir()
	mit := licenseFixtureText(t, "MIT")
	addProxyModule(t, proxy, mattnSQLite, "v1.0.0", "module "+mattnSQLite+"\n\ngo 1.27.4\n", map[string]string{
		"native.go": fixtureSQLiteNative, "stub.go": fixtureSQLiteStub, "LICENSE": mit,
	})
	addProxyModule(t, proxy, fixtureDialector, "v1.0.0", "module "+fixtureDialector+"\n\ngo 1.27.4\n\nrequire "+mattnSQLite+" v1.0.0\n", map[string]string{
		"driver.go": "package sqlite\n\nimport _ \"" + mattnSQLite + "\"\n", "LICENSE": mit,
	})
	addProxyModule(t, proxy, fixtureOptionalCgo, "v1.0.0", "module "+fixtureOptionalCgo+"\n\ngo 1.27.4\n", map[string]string{
		"native.go": fixtureOptionalNative, "fallback.go": fixtureOptionalFallback, "LICENSE": mit,
	})
	p := cgoAppFixture(t, "package main\nfunc main() {}\n")
	offlineAdd(t, proxy)
	writeFiles(t, p.Dir, map[string]string{
		"nsgo.yaml": "name: CgoApp\nversion: 1.0.0\nbuild:\n  targets: [macos_arm64, windows_x64, linux_x64, android_arm64, android_x64, ios, tvos, web]\n",
	})
	oldMod, oldSum := moduleFiles(t, p.Dir)
	for _, opts := range []addOptions{{dryRun: true}, {yes: true}} {
		plan, err := runAdd(t, p.Dir, opts, nil, fixtureDialector)
		for _, target := range []string{"macos_arm64", "windows_x64", "linux_x64", "android_arm64"} {
			assertSQLiteRefusal(t, target, err)
			if !strings.Contains(plan, target+" disables cgo (CGO_ENABLED=0): "+mattnSQLite) {
				t.Errorf("missing %s SQLite refusal from plan:\n%s", target, plan)
			}
		}
		for _, target := range []string{"android_x64", "ios", "tvos", "web"} {
			if strings.Contains(plan, target+" disables cgo") {
				t.Errorf("plan diagnosed untouched target %s:\n%s", target, plan)
			}
		}
		if gotMod, gotSum := moduleFiles(t, p.Dir); !bytes.Equal(gotMod, oldMod) || !bytes.Equal(gotSum, oldSum) {
			t.Fatal("refused plan changed go.mod or go.sum")
		}
	}
	plan, err := runAdd(t, p.Dir, addOptions{yes: true}, nil, fixtureOptionalCgo)
	if err != nil || !strings.Contains(plan, "warn android_arm64 disables cgo (CGO_ENABLED=0): dependency "+fixtureOptionalCgo) {
		t.Fatalf("optional cgo should warn without refusing -y: %v\n%s", err, plan)
	}
	if mod, _ := moduleFiles(t, p.Dir); !bytes.Contains(mod, []byte(fixtureOptionalCgo+" v1.0.0")) {
		t.Fatalf("confirmed plan did not add the optional dependency:\n%s", mod)
	}
}
