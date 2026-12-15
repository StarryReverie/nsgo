//go:build linux && !android

package linux

import (
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestGTKUsesPortal(t *testing.T) {
	yes := func() bool { return true }
	no := func() bool { return false }
	v := func(n uint32) func() uint32 { return func() uint32 { return n } }
	for _, c := range []struct {
		name        string
		debug       string
		sandboxed   bool
		activatable func() bool
		version     uint32
		want        bool
	}{
		{"portal v3", "", false, yes, 3, true},
		{"portal too old", "", false, yes, 2, false},
		{"no portal frontend", "", false, no, 3, false},
		{"no-portals wins", "portals,no-portals", true, yes, 3, false},
		{"portals forced", "PORTALS", false, no, 0, true},
		{"flatpak", "", true, no, 0, true},
		{"all minus no-portals", "all:no-portals", false, no, 0, true},
	} {
		if got := gtkUsesPortal(c.debug, c.sandboxed, c.activatable, v(c.version), fileChooserPortalVersion); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}

func TestPortalFileResult(t *testing.T) {
	for _, c := range []struct {
		name  string
		code  uint32
		uris  []string
		paths []string
		why   string
	}{
		{"chosen", 0, []string{"file:///home/a/My%20Report.txt"}, []string{"/home/a/My Report.txt"}, ""},
		{"several", 0, []string{"file:///a", "file:///b"}, []string{"/a", "/b"}, ""},
		{"cancelled", 1, nil, nil, ""},
		{"failed", 2, nil, nil, driver.NoFileChooser},
		{"not local", 0, []string{"sftp://host/a"}, nil, "the chosen file has no path"},
	} {
		paths, why := portalFileResult(c.code, c.uris)
		if !slices.Equal(paths, c.paths) || why != c.why {
			t.Errorf("%s: got %q %q, want %q %q", c.name, paths, why, c.paths, c.why)
		}
	}
}

func TestPortalChooserOptions(t *testing.T) {
	dir := t.TempDir()
	got := portalChooserOptions("tok", "Pick", dir, "'directory': <true>")
	want := "{'handle_token': <'tok'>, 'modal': <true>, 'accept_label': <'Pick'>, 'current_folder': <b'" + dir + "'>, 'directory': <true>}"
	if got != want {
		t.Errorf("got %s, want %s", got, want)
	}
	if got := portalChooserOptions("tok", "", dir+"/missing"); got != "{'handle_token': <'tok'>, 'modal': <true>}" {
		t.Errorf("missing folder: got %s", got)
	}
}

func TestPortalSaveOptions(t *testing.T) {
	got := portalSaveOptions(driver.SaveRequest{
		Name:      "example.crychic_theme.yaml",
		Types:     []string{".crychic_theme.yaml"},
		TypesName: "Crychic Theme",
	})
	want := []string{
		"'current_name': <'example.crychic_theme.yaml'>",
		"'filters': <[('Crychic Theme', [(uint32 0, '*.crychic_theme.yaml')]), ('All files', [(uint32 0, '*')])] >",
		"'current_filter': <('Crychic Theme', [(uint32 0, '*.crychic_theme.yaml')])>",
	}
	want[1] = "'filters': <[('Crychic Theme', [(uint32 0, '*.crychic_theme.yaml')]), ('All files', [(uint32 0, '*')])]" + ">"
	if !slices.Equal(got, want) {
		t.Fatalf("explicit types:\n got: %q\nwant: %q", got, want)
	}
	fallback := portalSaveOptions(driver.SaveRequest{Name: "report.zip"})
	wantFallback := []string{
		"'current_name': <'report.zip'>",
		"'filters': <[('Files', [(uint32 0, '*.zip')]), ('All files', [(uint32 0, '*')])]" + ">",
		"'current_filter': <('Files', [(uint32 0, '*.zip')])>",
	}
	if !slices.Equal(fallback, wantFallback) {
		t.Fatalf("fallback ext:\n got: %q\nwant: %q", fallback, wantFallback)
	}
	if plain := portalSaveOptions(driver.SaveRequest{Name: "README"}); !slices.Equal(plain, []string{"'current_name': <'README'>"}) {
		t.Fatalf("no ext: got %q", plain)
	}
}
