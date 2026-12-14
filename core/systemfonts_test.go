package core

import (
	"reflect"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

func TestSystemFonts(t *testing.T) {
	prev := driver.SystemFontLister
	t.Cleanup(func() { driver.SystemFontLister = prev })

	driver.SystemFontLister = nil
	if got := SystemFonts(); got != nil {
		t.Fatalf("SystemFonts() with nil lister = %+v, want nil", got)
	}

	driver.SystemFontLister = func() []driver.SystemFontFamily {
		return []driver.SystemFontFamily{
			{Name: "Noto Sans"},
			{Name: "Fira Code", Monospace: true},
			{Name: ".SF NS"},
			{Name: "fira code"},
		}
	}
	want := []SystemFontFamily{
		{Name: "Fira Code", Monospace: true},
		{Name: "Noto Sans", Monospace: false},
	}
	if got := SystemFonts(); !reflect.DeepEqual(got, want) {
		t.Fatalf("SystemFonts() = %+v, want %+v", got, want)
	}
}
