package main

import (
	"bytes"
	"context"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/nsgo-dev/nsgo/internal/icumsg"
)

func TestParseMessage(t *testing.T) {
	for src, want := range map[string]string{
		"Hello, {name}!":                                                     `[text "Hello, " arg name text "!"]`,
		"Use '{braces}' and don't":                                           `[text "Use {braces} and don't"]`,
		"It''s {n, number, percent}":                                         `[text "It's " arg n number percent]`,
		"{n, plural, =0 {none} one {# x} other {'#' #}}":                     `[plural n =0[text "none"] one[pound text " x"] other[text "# " pound]]`,
		"{g, select, female {She} other {They}}":                             `[select g female[text "She"] other[text "They"]]`,
		"{n, plural, offset:1 other {#}}":                                    `[plural n other[pound]]`,
		"{n, plural, other {{g, select, female {# files} other {# files}}}}": `[plural n other[select g female[pound text " files"] other[pound text " files"]]]`,
		"{g, select, female {# files} other {# files}}":                      `[select g female[text "# files"] other[text "# files"]]`,
		"{n, plural, other {{g, select, female {{m, plural, other {# inner}}} other {# outer}}}}": `[plural n other[select g female[plural m other[pound text " inner"]] other[pound text " outer"]]]`,
		"{n, plural, other {{g, select, female {'#' files} other {# files}}}}":                    `[plural n other[select g female[text "# files"] other[pound text " files"]]]`,
		"{d, date, short} {d, time} {d, date, ::yMMMd}":                                           `[arg d date short text " " arg d time text " " arg d date ::yMMMd]`,
		"{n, number, ::.00 group-off}":                                                            `[arg n number ::.00 group-off]`,
	} {
		parts, err := icumsg.Parse(src)
		if err != nil {
			t.Errorf("%q: %v", src, err)
			continue
		}
		if got := dumpParts(parts); got != want {
			t.Errorf("%q:\n got %s\nwant %s", src, got, want)
		}
	}
	for src, want := range map[string]string{
		"{n, plural, one {x}}":                   "no other case",
		"{n, plural, lots {x} other {y}}":        "not a plural category",
		"{d, date, shortish}":                    "date style",
		"{d, date, ::yMMMQ}":                     "date skeleton",
		"{n, number, ::currency/EUR}":            "not supported",
		"{n":                                     "want",
		"a } b":                                  "unexpected }",
		"{n, plural, one {x} one {y} other {z}}": "twice",
	} {
		if _, err := icumsg.Parse(src); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%q: error %v, want one saying %q", src, err, want)
		}
	}
}

func dumpParts(parts []icumsg.Part) string {
	var out []string
	for _, p := range parts {
		switch p := p.(type) {
		case icumsg.Text:
			out = append(out, "text "+strconvQuote(string(p)))
		case icumsg.Pound:
			out = append(out, "pound")
		case icumsg.Arg:
			out = append(out, strings.TrimSpace("arg "+p.Name+" "+p.Kind+" "+p.Style))
		case icumsg.Choice:
			s := p.Kind + " " + p.Name
			for _, c := range p.Cases {
				s += " " + c.Key + dumpParts(c.Parts)
			}
			out = append(out, s)
		}
	}
	return "[" + strings.Join(out, " ") + "]"
}

func strconvQuote(s string) string { return `"` + s + `"` }

func writeFiles(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	for name, content := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestCatalogDiagnostics(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.yaml": `
files: "{count, plural, one {# file} few {# files} other {# files}}"
name: "{who}"
FooBar: x
fooBar: y
counted:
  message: "{n, plural, other {#}}"
  placeholders:
    n: {type: String}
unused:
  message: plain
  placeholders:
    extra: {}
when:
  message: "{d, date} {d, plural, other {#}}"
`,
		"de.yaml": `
files: "{count, plural, other {# Dateien}} {other}"
extra: "Mehr"
`,
		"EN-gb.yaml": `name: x`,
		"ru.yaml":    `files: "{count, plural, one {# файл} other {# файлов}}"`,
	})
	_, ds := loadCatalog(dir, "en")
	var errs, warns []string
	for _, d := range ds {
		if d.warn {
			warns = append(warns, d.String())
		} else {
			errs = append(errs, d.String())
		}
	}
	all := strings.Join(errs, "\n")
	for _, want := range []string{
		"not named after a canonical BCP 47 tag (en-GB.yaml)",
		"FooBar and fooBar make functions of the same name",
		"n is a string, which a number or plural cannot count",
		"extra is not a message of en.yaml",
		"{other} is not an argument",
		"d is both a date and a number or a choice",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no error saying %q in\n%s", want, all)
		}
	}
	all = strings.Join(warns, "\n")
	for _, want := range []string{
		"en has no few plural case",
		"lacks ru's few case",
		"lacks ru's many case",
		"placeholder extra is not in the message",
		"lacks 6 of the source's messages",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning saying %q in\n%s", want, all)
		}
	}
}

func TestPluralExactMatchesSingletonCategory(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.yaml": `
certExpiresIn: "{days, plural, =0 {Expires today} one {Expires in # day} other {Expires in # days}}"
exactOne: "{days, plural, =1 {One day} other {# days}}"
withOffset: "{days, plural, offset:1 =0 {None} =1 {Just you} one {# other} other {# others}}"
`,
		"ar.yaml": `
certExpiresIn: "{days, plural, =0 {تنتهي اليوم} one {تنتهي خلال يوم} two {تنتهي خلال يومين} few {تنتهي خلال # أيام} many {تنتهي خلال # يومًا} other {تنتهي خلال # يوم}}"
exactOne: "{days, plural, =0 {صفر} =1 {يوم} =2 {يومان} few {# أيام} many {# يومًا} other {# يوم}}"
withOffset: "{days, plural, offset:1 =0 {لا أحد} =1 {أنت فقط} one {واحد} two {اثنان} few {# آخرين} many {# آخرًا} other {# آخر}}"
`,
	})
	_, ds := loadCatalog(dir, "en")
	if err := ds.err(); err != nil {
		t.Fatalf("unexpected catalog error: %v", err)
	}
	for _, d := range ds {
		if d.warn {
			t.Errorf("unexpected warning: %s", d)
		}
	}

	// Missing zero (without =0), offset:1 where =0 does not cover zero (days=1 -> 0),
	// Latvian zero (matches 0, 10, 11..19), and French one (matches 0 and 1) must still warn.
	warnDir := t.TempDir()
	writeFiles(t, warnDir, map[string]string{
		"en.yaml": `
missingZero: "{days, plural, one {# day} other {# days}}"
offsetMissing: "{days, plural, offset:1 =0 {None} one {# other} other {# others}}"
`,
		"ar.yaml": `
missingZero: "{days, plural, one {يوم} two {يومان} few {# أيام} many {# يومًا} other {# يوم}}"
offsetMissing: "{days, plural, offset:1 =0 {لا أحد} one {واحد} two {اثنان} few {# آخرين} many {# آخرًا} other {# آخر}}"
`,
		"lv.yaml": `
missingZero: "{days, plural, =0 {0 dienu} one {# diena} other {# dienas}}"
offsetMissing: "{days, plural, zero {#} one {#} other {#}}"
`,
		"fr.yaml": `
missingZero: "{days, plural, =1 {1 jour} other {# jours}}"
offsetMissing: "{days, plural, one {#} other {#}}"
`,
	})
	_, warnDS := loadCatalog(warnDir, "en")
	if err := warnDS.err(); err != nil {
		t.Fatalf("unexpected catalog error: %v", err)
	}
	var warns []string
	for _, d := range warnDS {
		if d.warn {
			warns = append(warns, d.String())
		}
	}
	all := strings.Join(warns, "\n")
	for _, want := range []string{
		"ar.yaml",
		"missingZero: lacks ar's zero case, which says other",
		"offsetMissing: lacks ar's zero case, which says other",
		"missingZero: lacks lv's zero case, which says other",
		"missingZero: lacks fr's one case, which says other",
	} {
		if !strings.Contains(all, want) {
			t.Errorf("no warning saying %q in\n%s", want, all)
		}
	}
}

// TestCatalogsUpToDate checks the code of every built-in NSGo catalog against
// what nsgo i18n writes and ensures none emit warnings.
func TestCatalogsUpToDate(t *testing.T) {
	dirs := []string{
		"../../base/locales",
		"../../base/terminal/locales",
		"../../base/textview/locales",
		"../../desktop/locales",
		"../../devtools/locales",
		"../../internal/dev/locales",
		"../../mobile/locales",
		"../../ui/chat/locales",
		"../../updater/locales",
	}
	for _, dir := range dirs {
		source, app, ok := generatedCatalog(dir)
		if !ok {
			t.Errorf("%s: no generated catalog", dir)
			continue
		}
		c, ds := loadCatalog(dir, source)
		c.app = app
		if err := ds.err(); err != nil {
			t.Fatal(err)
		}
		for _, d := range ds {
			if d.warn {
				t.Errorf("%s: unexpected catalog warning: %s", dir, d)
			}
		}
		code, err := c.generate()
		if err != nil {
			t.Fatal(err)
		}
		old, _ := os.ReadFile(filepath.Join(dir, genFile))
		if string(old) != string(code) {
			t.Errorf("%s is out of date: run go generate ./...", filepath.Join(dir, genFile))
		}
	}
}

// TestNSGoCatalogsShippedLanguagesZeroWarnings verifies that an app with en,
// ja, zh-Hans and zh-Hant (plus zh-TW and zh-HK) catalogs runs catalog
// coverage checks across all built-in NSGo packages without any missing
// language or fallback warnings (#4073, #4255).
func TestNSGoCatalogsShippedLanguagesZeroWarnings(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"go.mod":               "module example.com/i18napp\n",
		"locales/en.yaml":      "title: Example\n",
		"locales/ja.yaml":      "title: 例\n",
		"locales/zh-Hans.yaml": "title: 示例\n",
		"locales/zh-Hant.yaml": "title: 範例\n",
		"locales/zh-TW.yaml":   "title: 範例\n",
		"locales/zh-HK.yaml":   "title: 範例\n",
	})
	p := &project{Dir: dir}
	p.I18n.Dir, p.I18n.Source = filepath.Join(dir, "locales"), "en"
	pkgs := []goPackage{
		{importPath: "example.com/i18napp/locales", dir: filepath.Join(dir, "locales"), main: true},
		{importPath: nsgoModule + "/base/locales", dir: "../../base/locales"},
		{importPath: nsgoModule + "/base/terminal/locales", dir: "../../base/terminal/locales"},
		{importPath: nsgoModule + "/base/textview/locales", dir: "../../base/textview/locales"},
		{importPath: nsgoModule + "/desktop/locales", dir: "../../desktop/locales"},
		{importPath: nsgoModule + "/devtools/locales", dir: "../../devtools/locales"},
		{importPath: nsgoModule + "/internal/dev/locales", dir: "../../internal/dev/locales"},
		{importPath: nsgoModule + "/mobile/locales", dir: "../../mobile/locales"},
		{importPath: nsgoModule + "/ui/chat/locales", dir: "../../ui/chat/locales"},
		{importPath: nsgoModule + "/updater/locales", dir: "../../updater/locales"},
	}
	var err error
	out := captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "has no ") || strings.Contains(out, "falls back to en") || strings.Contains(out, "the app's catalogs can supply") {
		t.Fatalf("unexpected coverage warning for en/ja/zh-Hans/zh-Hant/zh-TW/zh-HK app:\n%s", out)
	}
}

// TestCatalogApp writes an app's catalogs, which supply base's, and runs
// a test of the code in the app's module.
func TestCatalogApp(t *testing.T) {
	if testing.Short() {
		t.Skip("builds a module")
	}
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
		"go.mod": "module example.com/app\n\ngo 1.27.4\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum": string(sum),
		"app.go": "package app\n\nimport _ \"example.com/app/locales\"\n",
		"locales/en.yaml": `
filesSelected:
  message: "{count, plural, =0 {No files selected} one {# file selected} other {# files selected}}"
  description: The status bar, while files are selected.
greeting: "Hello, {name}!"
replied: "{gender, select, female {She} male {He} other {They}} replied."
guests: "{n, plural, offset:1 =0 {Nobody} =1 {{host}} one {{host} and # other} other {{host} and # others}}"
place: "You came {n, selectordinal, one {#st} two {#nd} few {#rd} other {#th}}"
progress: "{done, number, percent} done"
quoted: "Use '{braces}' and don't"
positional: "{0} of {1}"
type: "{type} {string}"
object:
  message: "Item {item}"
  placeholders:
    item: {type: Object}
ratio:
  message: "Ratio {r}"
  placeholders:
    r: {type: double}
due: "Due {d, date, medium} at {d, time, short}"
month: "{d, date, ::yMMMM}"
sent:
  message: "Sent {at}"
  placeholders:
    at: {type: DateTime}
fixed:
  message: "{n, number, ::.00} or {n, number, ::group-off}"
  placeholders:
    n: {type: double}
`,
		"locales/de.yaml": `
filesSelected: "{count, plural, =0 {Keine Dateien ausgewählt} one {# Datei ausgewählt} other {# Dateien ausgewählt}}"
greeting: "Hallo, {name}!"
github.com/nsgo-dev/nsgo/base/locales:
  sortBy: "Nach {column} sortieren"
  diffExpandAll: "Alle aufklappen"
  calendarMonth: "Monat: {d, date, ::yMMMM}"
  calendarMonthName: "Monat: {d, date, ::MMM}, {d, time, short}"
  calendarWeekday: "Tag: {d, date, ::EEEEE}"
github.com/nsgo-dev/nsgo/desktop/locales:
  keySpace: "Leertaste"
  keyEnter: "Eingabe"
  keyBackspace: "Rücktaste"
`,
		"locales/en-GB.yaml": `greeting: "Hiya, {name}!"`,
		"locales/ar.yaml": `
due: "{d, date, medium}"
github.com/nsgo-dev/nsgo/base/locales:
  calendarWeekday: "يوم"
`,
		"locales/en.yaml.txt": "",
		"app_test.go": `package app

import (
	"slices"
	"sync"
	"testing"
	"time"

	"example.com/app/locales"
	baselocales "github.com/nsgo-dev/nsgo/base/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestMessages(t *testing.T) {
	en, de := locales.In("en-US"), locales.In("de-CH")
	day := time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC)
	for _, c := range []struct{ got, want string }{
		{en.FilesSelected(0), "No files selected"},
		{en.FilesSelected(1), "1 file selected"},
		{en.FilesSelected(1234), "1,234 files selected"},
		{de.FilesSelected(1234), "1.234 Dateien ausgewählt"},
		{de.Greeting("Ada"), "Hallo, Ada!"},
		{de.Replied("female"), "She replied."},
		{locales.In("en-AU").Greeting("Ada"), "Hiya, Ada!"},
		{locales.In("en-AU").FilesSelected(2), "2 files selected"},
		{locales.In("fr").Greeting("Ada"), "Hello, Ada!"},
		{en.Replied("male"), "He replied."},
		{en.Replied(""), "They replied."},
		{en.Guests(0, "Ada"), "Nobody"},
		{en.Guests(1, "Ada"), "Ada"},
		{en.Guests(2, "Ada"), "Ada and 1 other"},
		{en.Guests(3, "Ada"), "Ada and 2 others"},
		{en.Place(22), "You came 22nd"},
		{en.Place(11), "You came 11th"},
		{en.Progress(0.25), "25% done"},
		{en.Quoted(), "Use {braces} and don't"},
		{en.Positional("1", "2"), "1 of 2"},
		{en.Type("a", "b"), "a b"},
		{en.Object(true), "Item true"},
		{en.Ratio(1.5), "Ratio 1.5"},
		{en.Due(day), "Due Jan 5, 2026 at 1:07 PM"},
		{de.Due(day), "Due Jan 5, 2026 at 1:07 PM"},
		{locales.In("ar-EG").Due(day), "05\u200f/01\u200f/2026"},
		{en.Month(day), "January 2026"},
		{en.Sent(day), "Sent 1/5/26, 1:07 PM"},
		{en.Fixed(1234.5), "1,234.50 or 1234.5"},
		{locales.In("en-XA").Greeting("Ada"), "[Ĥéĺĺó, Ada! ~~~]"},
		{locales.In("en-XA").Quoted(), "[Úśé {ƀŕáćéś} áńď ďóń'ť ~~~~~~~~]"},
		{locales.In("ar-XB").Positional("1", "2"), "\u200f1\u200f \u200f\u202eof\u202c\u200f \u200f2\u200f"},
		{baselocales.In("en-XA").SortBy("Name"), "[Śóŕť ƀý Name ~~~]"},
		{baselocales.In("de-AT").SortBy("Name"), "Nach Name sortieren"},
		{baselocales.In("de-AT").DiffExpandAll(), "Alle aufklappen"},
		{baselocales.In("de-AT").CalendarMonth(day), "Monat: Januar 2026"},
		{baselocales.In("de-AT").CalendarMonthName(day), "Monat: Jan, 13:07"},
		{baselocales.In("de-AT").CalendarWeekday(day), "Tag: M"},
		{baselocales.In("ar").CalendarWeekday(day), "يوم"},
		{baselocales.In("fr").DiffExpandAll(), "Expand all"},
		{baselocales.In("zh-CN").SortBy("名称"), "按名称排序"},
		{baselocales.In("fr").SortBy("Nom"), "Sort by Nom"},
		{core.KeyLabel("space", core.OSMacOS, true, "de-DE"), "Leertaste"},
		{core.KeyLabel("space", core.OSWindows, false, "de-DE"), "Leertaste"},
		{core.KeyLabel("enter", core.OSMacOS, true, "de-DE"), "↩"},
		{core.KeyLabel("enter", core.OSWindows, false, "de-DE"), "Eingabe"},
		{core.KeyLabel("mod+backspace", core.OSLinux, false, "de-DE"), "Ctrl+Rücktaste"},
		{core.KeyLabel("mod+backspace", core.OSMacOS, true, "de-DE"), "⌘⌫"},
		{core.KeyLabel("space", core.OSMacOS, true, "zh-CN"), "空格"},
	} {
		if c.got != c.want {
			t.Errorf("got %q, want %q", c.got, c.want)
		}
	}
	if got := locales.Catalog.Languages(); len(got) != 4 || got[0] != "en" {
		t.Errorf("languages %v", got)
	}
}

// A supplied time follows the hour cycle the user set, as the package's own do.
func TestSuppliedHours(t *testing.T) {
	day := time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC)
	for _, c := range []struct {
		locale, hc, want string
	}{
		{"de-AT", "", "Monat: Jan, 13:07"},
		{"de-AT", "h12", "Monat: Jan, 1:07 PM"},
		{"en-US", "", "Jan"},
		{"en-US", "h23", "Jan"},
	} {
		var got, own string
		nsgotest.Start(t, func(cx *core.Scope) core.Node {
			got = baselocales.CalendarMonthName(cx, day)
			own = locales.Sent(cx, day)
			return core.View{}
		}, nsgotest.Environment(core.Environment{Locale: c.locale, LocaleSettings: core.LocaleSettings{HourCycle: c.hc}}))
		if got != c.want {
			t.Errorf("%s with %q hours: %q, want %q", c.locale, c.hc, got, c.want)
		}
		if c.locale == "en-US" && c.hc == "h23" && own != "Sent 1/5/26, 13:07" {
			t.Errorf("the app's own message with h23 hours: %q", own)
		}
	}
}

func TestKeyLabelInGermanApp(t *testing.T) {
	var appleSpace, appleEnter, winSpace, winEnter string
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		appleSpace = cx.KeyLabel("space")
		appleEnter = cx.KeyLabel("enter")
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSMacOS, AppleKeyboard: true, Locale: "de-DE"}))
	if appleSpace != "Leertaste" || appleEnter != "↩" {
		t.Errorf("German macOS Scope.KeyLabel = (%q, %q), want (Leertaste, ↩)", appleSpace, appleEnter)
	}
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		winSpace = cx.KeyLabel("space")
		winEnter = cx.KeyLabel("enter")
		return core.View{}
	}, nsgotest.Environment(core.Environment{OS: core.OSWindows, Locale: "de-DE"}))
	if winSpace != "Leertaste" || winEnter != "Eingabe" {
		t.Errorf("German Windows Scope.KeyLabel = (%q, %q), want (Leertaste, Eingabe)", winSpace, winEnter)
	}
}

func TestSupplyConcurrent(t *testing.T) {
	var wg sync.WaitGroup
	for range 4 {
		wg.Go(func() {
			for range 100 {
				locales.Supply("qaa", locales.Translation{
					Texts: map[string]string{"quoted": "QAA quoted"},
					Greeting: func(name string) string {
						return "QAA " + name
					},
				})
			}
		})
	}
	for range 4 {
		wg.Go(func() {
			for range 200 {
				msgs := locales.In("qaa")
				_ = msgs.Quoted()
				_ = msgs.Greeting("Ada")
			}
		})
	}
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		for range 50 {
			_ = locales.For(cx).Quoted()
			_ = locales.For(cx).Greeting("Ada")
		}
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "qaa"}))
	wg.Wait()
	if got := locales.In("qaa").Quoted(); got != "QAA quoted" {
		t.Errorf("In(qaa).Quoted() = %q", got)
	}
	if got := locales.In("qaa").Greeting("Ada"); got != "QAA Ada" {
		t.Errorf("In(qaa).Greeting(Ada) = %q", got)
	}
}

func TestRuntimePartialMerge(t *testing.T) {
	var scope1, scope2 *core.Scope
	app1 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope1 = cx
		return core.View{Children: []core.Node{
			core.Text{TestID: "quoted", ContentFunc: func() string { return locales.Quoted(cx) }},
			core.Text{TestID: "greeting", ContentFunc: func() string { return locales.Greeting(cx, "Ada") }},
			core.Text{TestID: "files", ContentFunc: func() string { return locales.FilesSelected(cx, 2) }},
			core.Text{TestID: "due", ContentFunc: func() string { return locales.Due(cx, time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC)) }},
			core.Text{TestID: "in-fr", ContentFunc: func() string { return locales.For(cx).In("fr").Quoted() }},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "de-DE", LocaleSettings: core.LocaleSettings{HourCycle: "h23"}}))
	app2 := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		scope2 = cx
		return core.View{Children: []core.Node{
			core.Text{TestID: "quoted", ContentFunc: func() string { return locales.Quoted(cx) }},
			core.Text{TestID: "greeting", ContentFunc: func() string { return locales.Greeting(cx, "Ada") }},
		}}
	}, nsgotest.Environment(core.Environment{Locale: "de-DE"}))

	var err error
	app1.Post(func() {
		err = locales.Catalog.Merge(scope1, "de", map[string]string{
			"greeting":      "Servus, {name}!",
			"filesSelected": "{count, plural, =0 {Keine} one {# Datei} other {# Dateien (neu)}}",
		})
	})
	app1.Settle()
	if err != nil {
		t.Fatalf("Merge(de): %v", err)
	}
	if got := app1.Find("id:greeting").Text; got != "Servus, Ada!" {
		t.Errorf("app1 greeting = %q, want Servus, Ada!", got)
	}
	if got := app1.Find("id:files").Text; got != "2 Dateien (neu)" {
		t.Errorf("app1 files = %q, want 2 Dateien (neu)", got)
	}
	if got := app2.Find("id:greeting").Text; got != "Hallo, Ada!" {
		t.Errorf("app2 greeting = %q, want Hallo, Ada!", got)
	}

	// Merge partial new locale "fr" on surface 1 and verify For(cx).In("fr") and fallback.
	app1.Post(func() {
		err = locales.Catalog.Merge(scope1, "fr", map[string]string{
			"quoted": "Français",
			"due":    "Le {d, date, medium} à {d, time, short}",
		})
	})
	app1.Settle()
	if err != nil {
		t.Fatalf("Merge(fr): %v", err)
	}
	if got := app1.Find("id:in-fr").Text; got != "Français" {
		t.Errorf("app1 For(cx).In(fr).Quoted = %q, want Français", got)
	}
	if !slices.Contains(locales.Catalog.LanguagesFor(scope1), "fr") {
		t.Errorf("scope1 LanguagesFor missing fr: %v", locales.Catalog.LanguagesFor(scope1))
	}
	if slices.Contains(locales.Catalog.LanguagesFor(scope2), "fr") {
		t.Errorf("scope2 LanguagesFor unexpectedly contains fr: %v", locales.Catalog.LanguagesFor(scope2))
	}
	app1.Post(func() { scope1.SetLocale("fr") })
	app1.Settle()
	if got := app1.Find("id:quoted").Text; got != "Français" {
		t.Errorf("app1 fr quoted = %q, want Français", got)
	}
	if got := app1.Find("id:greeting").Text; got != "Hello, Ada!" {
		t.Errorf("app1 fr greeting fallback = %q, want Hello, Ada!", got)
	}
	wantDue := "Le " + i18n.FormatDate("fr-u-hc-h23", time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC), i18n.DateOptions{Date: i18n.MediumStyle}) +
		" à " + i18n.FormatDate("fr-u-hc-h23", time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC), i18n.DateOptions{Time: i18n.ShortStyle})
	if got := app1.Find("id:due").Text; got != wantDue {
		t.Errorf("app1 fr due = %q, want %q", got, wantDue)
	}

	// Atomic rejection on invalid placeholder leaves "fr" unchanged.
	app1.Post(func() {
		err = locales.Catalog.Merge(scope1, "fr", map[string]string{
			"quoted":   "ShouldNotApply",
			"greeting": "{name, number}",
		})
	})
	app1.Settle()
	if err == nil {
		t.Fatal("expected error for incompatible placeholder")
	}
	if got := app1.Find("id:quoted").Text; got != "Français" {
		t.Errorf("app1 quoted mutated to %q after rejected merge", got)
	}
}
`,
	})
	// The module requires what NSGo's go.mod does once go adds it.
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	p := &project{Dir: dir}
	p.I18n.Dir, p.I18n.Source = filepath.Join(dir, "locales"), "en"
	ctx := context.Background()
	if err := p.prepareCatalogs(ctx, false, "./..."); err != nil {
		t.Fatal(err)
	}
	if err := p.prepareCatalogs(ctx, true, "./..."); err != nil {
		t.Errorf("check after writing: %v", err)
	}
	code, _ := os.ReadFile(filepath.Join(dir, "locales", genFile))
	if err := os.WriteFile(filepath.Join(dir, "locales", genFile), bytes.ReplaceAll(code, []byte("\n"), []byte("\r\n")), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := p.prepareCatalogs(ctx, true, "./..."); err != nil {
		t.Errorf("check after a CRLF checkout: %v", err)
	}
	if source, app, ok := generatedCatalog(filepath.Join(dir, "locales")); !ok || !app || source != "en" {
		t.Errorf("a CRLF checkout of the app's catalogs reads as source %q, app %v, ok %v", source, app, ok)
	}
	for _, want := range []string{
		"i18n.SetApp(Catalog)", `baselocales.Supply("de"`, "func Type(cx *core.Scope, type_ string, string_ string) string",
		// Messages with dates take the hour cycle; others keep their parameters alone, and one that writes no date makes no Messages.
		"CalendarMonth: func(hc string, d time.Time) string {\n\t\t\tmsgs := Messages{hc: hc}\n",
		"SortBy: func(column string) string {\n\t\t\treturn ",
		"CalendarWeekday: func(hc string, d time.Time) string {\n\t\t\treturn ",
	} {
		if !strings.Contains(string(code), want) {
			t.Errorf("generated code lacks %q", want)
		}
	}
	cmd := exec.Command("go", "test", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go test: %v\n%s\n%s", err, out, code)
	}

	// A message changed makes the code out of date.
	writeFiles(t, dir, map[string]string{"locales/en-GB.yaml": `greeting: "Hello there, {name}!"`})
	if err := p.prepareCatalogs(ctx, true, "./..."); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Errorf("check after a change: %v", err)
	}
}

func TestCatalogCoverage(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	widgets := filepath.Join(dir, "widgets/locales")
	const widgetsPath = "example.com/app/widgets/locales"
	writeFiles(t, dir, map[string]string{
		"go.mod":                  "module example.com/app\n",
		"locales/en.yaml":         "title: Example\n",
		"locales/de.yaml":         "title: Beispiel\n" + widgetsPath + ":\n  open: Öffnen\n  close: Schließen\n  clear: Leeren\n",
		"locales/fr.yaml":         "title: Exemple\n" + widgetsPath + ":\n  close: Fermer\n  clear: \"\"\n",
		"locales/ja.yaml":         "title: 例\n",
		"locales/pt-BR.yaml":      "title: Exemplo\n" + widgetsPath + ":\n  open: Abrir\n",
		"widgets/locales/en.yaml": "open: Open\nclose: Close\nclear: Clear\n",
		"widgets/locales/fr.yaml": "open: Ouvrir\n",
		"widgets/locales/pt.yaml": "close: Fechar\nclear: Limpar\n",
	})
	if err := generateCatalog(ctx, widgets, "en"); err != nil {
		t.Fatal(err)
	}
	pkgs := []goPackage{
		{importPath: "example.com/app/locales", dir: filepath.Join(dir, "locales"), main: true},
		{importPath: widgetsPath, dir: widgets, main: true},
	}
	for _, mode := range []string{"", "warn", "off", "mute"} {
		t.Run(mode, func(t *testing.T) {
			yaml := "name: Coverage\n"
			if mode != "" {
				yaml += "i18n: {coverage: " + mode + "}\n"
			}
			writeFiles(t, dir, map[string]string{"nsgo.yaml": yaml})
			p, err := load(dir)
			if mode == "mute" {
				if err == nil || !strings.Contains(err.Error(), `i18n.coverage is "mute"`) {
					t.Fatalf("invalid coverage: %v", err)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			out := captureStderr(t, func() {
				_, err = p.writeCatalogs(ctx, pkgs, false)
			})
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(out, "lacks 2 of the source's messages") {
				t.Errorf("catalog diagnostics missing with coverage %q:\n%s", mode, out)
			}
			coverage := strings.Count(out, "the app's catalogs can supply")
			if mode == "off" {
				if coverage != 0 {
					t.Errorf("coverage warnings not suppressed:\n%s", out)
				}
				return
			}
			if coverage != 2 || !strings.Contains(out, "in fr, falls back to en for: clear;") ||
				!strings.Contains(out, "has no ja, so says en there;") {
				t.Errorf("want a missing French key and missing Japanese locale only:\n%s", out)
			}
		})
	}
}

func TestDesktopKeyLabelCoverage(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	const desktopPath = nsgoModule + "/desktop/locales"
	writeFiles(t, dir, map[string]string{
		"go.mod":          "module example.com/app\n",
		"locales/en.yaml": "title: Example\n",
		"locales/de.yaml": "title: Beispiel\n" + desktopPath + ":\n  edit: Bearbeiten\n",
	})
	p := &project{Dir: dir}
	p.I18n.Dir, p.I18n.Source = filepath.Join(dir, "locales"), "en"
	pkgs := []goPackage{
		{importPath: "example.com/app/locales", dir: filepath.Join(dir, "locales"), main: true},
		{importPath: desktopPath, dir: "../../desktop/locales"},
	}
	var err error
	out := captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"keyEnter", "keyEscape", "keyTab", "keyBackspace", "keyDelete", "keyHome", "keyEnd", "keyPageUp", "keyPageDown", "keySpace"} {
		if !strings.Contains(out, key) {
			t.Errorf("expected coverage warning to report missing %s:\n%s", key, out)
		}
	}

	writeFiles(t, dir, map[string]string{
		"locales/de.yaml": "title: Beispiel\n" + desktopPath + ":\n" +
			"  edit: Bearbeiten\n" +
			"  keyEnter: Eingabe\n" +
			"  keyEscape: Esc\n" +
			"  keyTab: Tab\n" +
			"  keyBackspace: Rücktaste\n" +
			"  keyDelete: Entf\n" +
			"  keyHome: Pos1\n" +
			"  keyEnd: Ende\n" +
			"  keyPageUp: Bild↑\n" +
			"  keyPageDown: Bild↓\n" +
			"  keySpace: Leertaste\n",
	})
	out = captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"keyEnter", "keyEscape", "keyTab", "keyBackspace", "keyDelete", "keyHome", "keyEnd", "keyPageUp", "keyPageDown", "keySpace"} {
		if strings.Contains(out, key) {
			t.Errorf("supplied %s should no longer be reported missing:\n%s", key, out)
		}
	}
}

func TestCatalogInternalVisibility(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	const (
		modulePath = nsgoModule + "-app" // Not a child of nsgoModule.
		appDir     = "widgets/internal/tools-extra/locales"
		localDir   = "widgets/internal/tools-extra/internal"
		hiddenDir  = "widgets/internal/tools/internal/locales"
		localPath  = modulePath + "/" + localDir
		hiddenPath = modulePath + "/" + hiddenDir
		devPath    = nsgoModule + "/internal/dev/locales"
		publicPath = nsgoModule + "/base/locales"
	)
	const german = "title: Beispiel\n"
	writeFiles(t, dir, map[string]string{
		"go.mod":               "module " + modulePath + "\n",
		appDir + "/en.yaml":    "title: Example\n",
		appDir + "/de.yaml":    german,
		localDir + "/en.yaml":  "open: Open\n",
		hiddenDir + "/en.yaml": "open: Open\n",
	})
	for _, subdir := range []string{localDir, hiddenDir} {
		if err := generateCatalog(ctx, filepath.Join(dir, subdir), "en"); err != nil {
			t.Fatal(err)
		}
	}
	p := &project{Dir: dir}
	p.I18n.Dir, p.I18n.Source = filepath.Join(dir, appDir), "en"
	pkgs := []goPackage{
		{importPath: modulePath + "/" + appDir, dir: p.I18n.Dir, main: true},
		{importPath: localPath, dir: filepath.Join(dir, localDir), main: true},
		{importPath: hiddenPath, dir: filepath.Join(dir, hiddenDir), main: true},
		{importPath: devPath, dir: "../../internal/dev/locales"},
		{importPath: publicPath, dir: "../../base/locales"},
	}
	var err error
	out := captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(out, "has no de, so says en there;") != 2 ||
		!strings.Contains(out, "under the key "+publicPath) || !strings.Contains(out, "under the key "+localPath) ||
		strings.Contains(out, "under the key "+devPath) || strings.Contains(out, "under the key "+hiddenPath) {
		t.Errorf("want coverage warnings only for the two importable catalogs:\n%s", out)
	}

	const override = german + localPath + ":\n  open: Öffnen\n"
	writeFiles(t, dir, map[string]string{appDir + "/de.yaml": override})
	out = captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(out, "under the key "+localPath) {
		t.Errorf("the supplied German text should cover the internal catalog:\n%s", out)
	}
	generated := filepath.Join(p.I18n.Dir, genFile)
	valid, err := os.ReadFile(generated)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(valid, []byte(`"`+localPath+`"`)) ||
		!bytes.Contains(valid, []byte(`.Supply("de"`)) || !bytes.Contains(valid, []byte(`"open": "Öffnen"`)) {
		t.Fatalf("generated catalog did not supply the allowed internal translation:\n%s", valid)
	}

	for _, denied := range []struct{ path, key string }{{devPath, "appFailed"}, {hiddenPath, "open"}} {
		t.Run(denied.path, func(t *testing.T) {
			writeFiles(t, dir, map[string]string{appDir + "/de.yaml": override + denied.path + ":\n  " + denied.key + ": Verboten\n"})
			captureStderr(t, func() { _, err = p.writeCatalogs(ctx, pkgs, false) })
			want := filepath.Join(p.I18n.Dir, "de.yaml") + ":4: cannot supply " + denied.path
			if err == nil || !strings.Contains(err.Error(), want) || !strings.Contains(err.Error(), "internal package") {
				t.Errorf("want a YAML-line error naming the inaccessible catalog: %v", err)
			}
			got, err := os.ReadFile(generated)
			if err != nil || !bytes.Equal(got, valid) {
				t.Fatalf("invalid override changed the previously generated Go: %v\n%s", err, got)
			}
		})
	}
}

func TestTranslationTimeSignature(t *testing.T) {
	params := []param{{name: "d", typ: "time.Time"}}
	if got := translationSignature(params); got != "hc string, d time.Time" {
		t.Fatalf("translationSignature = %q", got)
	}
	if got := translationArguments(params); got != "msgs.hc, d" {
		t.Fatalf("translationArguments = %q", got)
	}
	plain := []param{{name: "name", typ: "string"}}
	if got := translationSignature(plain); got != "name string" {
		t.Fatalf("plain translationSignature = %q", got)
	}
	if got := translationArguments(plain); got != "name" {
		t.Fatalf("plain translationArguments = %q", got)
	}
}

func TestLacksModule(t *testing.T) {
	for _, c := range []struct {
		err  string
		want bool
	}{
		{"missing go.sum entry for module providing package github.com/yuin/goldmark (imported by github.com/nsgo-dev/nsgo/base/textview); to add:", true},
		{"no required module provides package example.com/x; to add it:", true},
		{"go: updates to go.mod needed; to update it:\n\tgo mod tidy", true},
		{"cannot find package \"fmtx\" in GOROOT", false},
		{"", false},
	} {
		if got := lacksModule(c.err); got != c.want {
			t.Errorf("lacksModule(%q) = %v, want %v", c.err, got, c.want)
		}
	}
}

func TestWriteCatalogsCacheInvalidation(t *testing.T) {
	cacheHome := t.TempDir()
	t.Setenv("XDG_CACHE_HOME", cacheHome)
	t.Setenv("HOME", cacheHome)

	dir := t.TempDir()
	locDir := filepath.Join(dir, "locales")
	writeFiles(t, dir, map[string]string{
		"go.mod":          "module example.com/catcache\n\ngo 1.27\n",
		"locales/en.yaml": "hello: Hello\n",
	})
	p := &project{Dir: dir}
	p.I18n.Dir = locDir
	p.I18n.Source = "en"
	pkgs := []goPackage{{importPath: "example.com/catcache/locales", dir: locDir, main: true}}

	// First run writes catalog_gen.go and populates the cache.
	wrote, err := p.writeCatalogs(t.Context(), pkgs, false)
	if err != nil || !wrote {
		t.Fatalf("first writeCatalogs = (%v, %v), want (true, nil)", wrote, err)
	}
	// Second run in check mode hits the cache cleanly.
	if wrote, err := p.writeCatalogs(t.Context(), pkgs, true); err != nil || wrote {
		t.Fatalf("cached check writeCatalogs = (%v, %v), want (false, nil)", wrote, err)
	}
	// Tampering with catalog_gen.go invalidates the cache so check fails.
	genPath := filepath.Join(locDir, genFile)
	orig, err := os.ReadFile(genPath)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(genPath, append(orig, []byte("// stale\n")...), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := p.writeCatalogs(t.Context(), pkgs, true); err == nil || !strings.Contains(err.Error(), "out of date") {
		t.Fatalf("stale catalog_gen.go check = %v, want out of date", err)
	}
	// Editing a YAML file invalidates the cache and regenerates.
	writeFiles(t, dir, map[string]string{"locales/en.yaml": "hello: Updated\n"})
	wrote, err = p.writeCatalogs(t.Context(), pkgs, false)
	if err != nil || !wrote {
		t.Fatalf("updated YAML writeCatalogs = (%v, %v), want (true, nil)", wrote, err)
	}
	updated, err := os.ReadFile(genPath)
	if err != nil || !bytes.Contains(updated, []byte("Updated")) {
		t.Fatalf("regenerated catalog_gen.go missing Updated: %v", err)
	}
}

func TestAssignParamNames(t *testing.T) {
	cases := []struct {
		name  string
		input []string
		want  []string
	}{
		{"normal", []string{"first", "second"}, []string{"first", "second"}},
		{"keyword_alone", []string{"type", "string"}, []string{"type_", "string_"}},
		{"keyword_collision", []string{"type", "type_"}, []string{"type_2", "type_"}},
		{"keyword_collision_reverse", []string{"type_", "type"}, []string{"type_", "type_2"}},
		{"keyword_cascade", []string{"type", "type_", "type_2"}, []string{"type_3", "type_", "type_2"}},
		{"predeclared_collision", []string{"string", "string_"}, []string{"string_2", "string_"}},
		{"numbered_collision", []string{"0", "arg0"}, []string{"arg0_2", "arg0"}},
		{"numbered_collision_reverse", []string{"arg0", "0"}, []string{"arg0", "arg0_2"}},
		{"numbered_cascade", []string{"0", "arg0", "arg0_2"}, []string{"arg0_3", "arg0", "arg0_2"}},
		{"reserved_local_collision", []string{"lang", "lang_", "cx", "cx_", "msgs", "msgs_", "b", "b_", "s", "s_", "hc", "hc_"}, []string{"lang_2", "lang_", "cx_2", "cx_", "msgs_2", "msgs_", "b_2", "b_", "s_2", "s_", "hc_2", "hc_"}},
		{"reserved_package_syms", []string{"For", "For_", "Messages", "Messages_", "Source", "Source_", "_", "__"}, []string{"For_2", "For_", "Messages_2", "Messages_", "Source_2", "Source_", "__2", "__"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			params := make([]param, len(tc.input))
			for i, name := range tc.input {
				params[i] = param{name: name, typ: "string"}
			}
			assignParamNames(params)
			got := names(params)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("assignParamNames(%v) = %v, want %v", tc.input, got, tc.want)
			}
		})
	}
}

func TestPlaceholderDeclarationDiagnostics(t *testing.T) {
	dir := t.TempDir()
	writeFiles(t, dir, map[string]string{
		"en.yaml": `
dup:
  message: "{x}"
  placeholders:
    x: {type: String}
    x: {type: int}
bad:
  message: "plain"
  placeholders:
    not-valid: {}
`,
	})
	_, ds := loadCatalog(dir, "en")
	err := ds.err()
	if err == nil {
		t.Fatal("expected errors for duplicate and invalid placeholder declarations")
	}
	for _, want := range []string{
		"dup: placeholder x twice",
		`bad: bad placeholder name "not-valid"`,
	} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error missing %q:\n%v", want, err)
		}
	}
}

func assertUniqueGeneratedParams(t *testing.T, src []byte) {
	t.Helper()
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, genFile, src, 0)
	if err != nil {
		t.Fatalf("generated code failed to parse: %v\n%s", err, src)
	}
	checkList := func(pos token.Pos, list *ast.FieldList) {
		if list == nil {
			return
		}
		seen := map[string]bool{}
		for _, field := range list.List {
			for _, id := range field.Names {
				if id.Name == "_" {
					continue
				}
				if seen[id.Name] {
					t.Errorf("%s: duplicate parameter %q", fset.Position(pos), id.Name)
				}
				seen[id.Name] = true
			}
		}
	}
	ast.Inspect(file, func(n ast.Node) bool {
		switch fn := n.(type) {
		case *ast.FuncDecl:
			checkList(fn.Pos(), fn.Type.Params)
		case *ast.FuncType:
			checkList(fn.Pos(), fn.Params)
		}
		return true
	})
}

func TestCatalogParameterCollisions(t *testing.T) {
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
		"go.mod": "module example.com/collision\n\ngo 1.27.5\n\nrequire github.com/nsgo-dev/nsgo v0.0.0\n\nreplace github.com/nsgo-dev/nsgo => " + root + "\n",
		"go.sum": string(sum),
		"app.go": "package collision\n\nimport (\n\t_ \"example.com/collision/lib/locales\"\n\t_ \"example.com/collision/locales\"\n)\n",
		"lib/locales/en.yaml": `
suppliedCompare: "{type} vs {type_}"
suppliedPair: "{0} then {arg0}"
suppliedTimed: "{hc} / {hc_} at {d, time, short}"
`,
		"lib/locales/fr.yaml": `
suppliedCompare: "{type_} contre {type}"
suppliedPair: "{arg0} puis {0}"
suppliedTimed: "{hc_} / {hc} à {d, time, short}"
`,
		"locales/en.yaml": `
compare: "{type} vs {type_}"
compareRev: "{type_} vs {type}"
compareCascade: "{type} / {type_} / {type_2}"
pair: "{0} then {arg0}"
pairRev: "{arg0} then {0}"
pairCascade: "{0} / {arg0} / {arg0_2}"
predeclared: "{string} vs {string_}"
reserved: "{lang} / {lang_} / {cx} / {cx_} / {msgs} / {msgs_} / {s} / {s_}"
packageSyms: "{For} / {For_} / {Messages} / {Messages_} / {Source} / {Source_} / {_} / {__}"
choiceBuilder: "{b, plural, one {# ({b_})} other {# ({b_})}}"
selectKeyword: "{type, select, a {A:{type_}} other {O:{type}:{type_}}}"
timedReserved: "{hc} / {hc_} at {time, time, short} ({time_})"
normal: "{first} vs {second}"
`,
		"locales/de.yaml": `
compare: "{type_} gegen {type}"
compareRev: "{type} gegen {type_}"
compareCascade: "{type_2} | {type_} | {type}"
pair: "{arg0} nach {0}"
pairRev: "{0} nach {arg0}"
pairCascade: "{arg0_2} | {arg0} | {0}"
predeclared: "{string_} gegen {string}"
reserved: "{s_} / {s} / {msgs_} / {msgs} / {cx_} / {cx} / {lang_} / {lang}"
packageSyms: "{__} / {_} / {Source_} / {Source} / {Messages_} / {Messages} / {For_} / {For}"
choiceBuilder: "{b, plural, one {# [{b_}]} other {# [{b_}]}}"
selectKeyword: "{type, select, a {DE-A:{type_}} other {DE-O:{type_}:{type}}}"
timedReserved: "{hc_} / {hc} um {time, time, short} [{time_}]"
normal: "{second} gegen {first}"
example.com/collision/lib/locales:
  suppliedCompare: "{type_} gegen {type}"
  suppliedPair: "{arg0} nach {0}"
  suppliedTimed: "{hc_} / {hc} um {d, time, short}"
`,
		"app_test.go": `package collision

import (
	"slices"
	"testing"
	"time"

	liblocales "example.com/collision/lib/locales"
	"example.com/collision/locales"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestCollidingPlaceholders(t *testing.T) {
	en, de, xa := locales.In("en"), locales.In("de"), locales.In("en-XA")
	libEn, libFr, libDe := liblocales.In("en"), liblocales.In("fr"), liblocales.In("de")
	day := time.Date(2026, 1, 5, 13, 7, 0, 0, time.UTC)

	for _, tc := range []struct {
		name, got, want string
	}{
		{"en.Compare", en.Compare("alpha", "beta"), "alpha vs beta"},
		{"de.Compare", de.Compare("alpha", "beta"), "beta gegen alpha"},
		{"xa.Compare", xa.Compare("alpha", "beta"), "[alpha ṽś beta ~~]"},
		{"en.CompareRev", en.CompareRev("alpha", "beta"), "alpha vs beta"},
		{"de.CompareRev", de.CompareRev("alpha", "beta"), "beta gegen alpha"},
		{"en.CompareCascade", en.CompareCascade("one", "two", "three"), "one / two / three"},
		{"de.CompareCascade", de.CompareCascade("one", "two", "three"), "three | two | one"},
		{"en.Pair", en.Pair("zero", "named"), "zero then named"},
		{"de.Pair", de.Pair("zero", "named"), "named nach zero"},
		{"en.PairRev", en.PairRev("named", "zero"), "named then zero"},
		{"de.PairRev", de.PairRev("named", "zero"), "zero nach named"},
		{"en.PairCascade", en.PairCascade("z", "a0", "a02"), "z / a0 / a02"},
		{"de.PairCascade", de.PairCascade("z", "a0", "a02"), "a02 | a0 | z"},
		{"en.Predeclared", en.Predeclared("kw", "raw"), "kw vs raw"},
		{"de.Predeclared", de.Predeclared("kw", "raw"), "raw gegen kw"},
		{"en.Reserved", en.Reserved("L1", "L2", "C1", "C2", "M1", "M2", "S1", "S2"), "L1 / L2 / C1 / C2 / M1 / M2 / S1 / S2"},
		{"de.Reserved", de.Reserved("L1", "L2", "C1", "C2", "M1", "M2", "S1", "S2"), "S2 / S1 / M2 / M1 / C2 / C1 / L2 / L1"},
		{"en.PackageSyms", en.PackageSyms("F1", "F2", "MS1", "MS2", "SR1", "SR2", "U1", "U2"), "F1 / F2 / MS1 / MS2 / SR1 / SR2 / U1 / U2"},
		{"de.PackageSyms", de.PackageSyms("F1", "F2", "MS1", "MS2", "SR1", "SR2", "U1", "U2"), "U2 / U1 / SR2 / SR1 / MS2 / MS1 / F2 / F1"},
		{"en.ChoiceBuilder", en.ChoiceBuilder(2, "items"), "2 (items)"},
		{"de.ChoiceBuilder", de.ChoiceBuilder(2, "Teile"), "2 [Teile]"},
		{"en.SelectKeyword(a)", en.SelectKeyword("a", "tail"), "A:tail"},
		{"en.SelectKeyword(x)", en.SelectKeyword("x", "tail"), "O:x:tail"},
		{"de.SelectKeyword(x)", de.SelectKeyword("x", "Ende"), "DE-O:Ende:x"},
		{"en.TimedReserved", en.TimedReserved("H1", "H2", day, "zone"), "H1 / H2 at 1:07 PM (zone)"},
		{"de.TimedReserved", de.TimedReserved("H1", "H2", day, "Zone"), "H2 / H1 um 13:07 [Zone]"},
		{"en.Normal", en.Normal("left", "right"), "left vs right"},
		{"de.Normal", de.Normal("left", "right"), "right gegen left"},
		{"libEn.SuppliedCompare", libEn.SuppliedCompare("alpha", "beta"), "alpha vs beta"},
		{"libFr.SuppliedCompare", libFr.SuppliedCompare("alpha", "beta"), "beta contre alpha"},
		{"libDe.SuppliedCompare", libDe.SuppliedCompare("alpha", "beta"), "beta gegen alpha"},
		{"libEn.SuppliedPair", libEn.SuppliedPair("first", "second"), "first then second"},
		{"libFr.SuppliedPair", libFr.SuppliedPair("first", "second"), "second puis first"},
		{"libDe.SuppliedPair", libDe.SuppliedPair("first", "second"), "second nach first"},
		{"libEn.SuppliedTimed", libEn.SuppliedTimed("H1", "H2", day), "H1 / H2 at 1:07 PM"},
		{"libFr.SuppliedTimed", libFr.SuppliedTimed("H1", "H2", day), "H2 / H1 à 13:07"},
		{"libDe.SuppliedTimed", libDe.SuppliedTimed("H1", "H2", day), "H2 / H1 um 13:07"},
	} {
		if tc.got != tc.want {
			t.Errorf("%s = %q, want %q", tc.name, tc.got, tc.want)
		}
	}

	// Verify top-level Scope wrappers and hour-cycle forwarding on supplied translations.
	var gotCompare, gotPair, gotSyms, gotLibDe string
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		gotCompare = locales.Compare(cx, "alpha", "beta")
		gotPair = locales.Pair(cx, "zero", "named")
		gotSyms = locales.PackageSyms(cx, "F1", "F2", "MS1", "MS2", "SR1", "SR2", "U1", "U2")
		gotLibDe = liblocales.SuppliedTimed(cx, "H1", "H2", day)
		return core.View{}
	}, nsgotest.Environment(core.Environment{Locale: "de-DE", LocaleSettings: core.LocaleSettings{HourCycle: "h12"}}))
	if gotCompare != "beta gegen alpha" || gotPair != "named nach zero" || gotSyms != "U2 / U1 / SR2 / SR1 / MS2 / MS1 / F2 / F1" || gotLibDe != "H2 / H1 um 1:07 PM" {
		t.Errorf("Scope wrappers = (%q, %q, %q, %q)", gotCompare, gotPair, gotSyms, gotLibDe)
	}

	// Verify Parameters metadata has unique names matching allocated Go parameters.
	for method, params := range locales.Parameters {
		seen := map[string]bool{}
		for _, p := range params {
			if seen[p] {
				t.Errorf("locales.Parameters[%q] has duplicate parameter %q: %v", method, p, params)
			}
			seen[p] = true
		}
	}
	if !slices.Equal(locales.Parameters["Compare"], []string{"type_2", "type_"}) {
		t.Errorf("Parameters[Compare] = %v", locales.Parameters["Compare"])
	}
	if !slices.Equal(locales.Parameters["Pair"], []string{"arg0_2", "arg0"}) {
		t.Errorf("Parameters[Pair] = %v", locales.Parameters["Pair"])
	}
}
`,
	})

	ctx := context.Background()
	libDir := filepath.Join(dir, "lib", "locales")
	appDir := filepath.Join(dir, "locales")
	cs := newCatalogSet(ctx)
	libCat := cs.add(libDir, "example.com/collision/lib/locales", "en", false)
	appCat := cs.add(appDir, "example.com/collision/locales", "en", true)
	cs.writable[libCat] = true
	cs.writable[appCat] = true
	cs.resolve()
	if err := cs.ds.err(); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.write(false); err != nil {
		t.Fatal(err)
	}
	for _, genPath := range []string{filepath.Join(libDir, genFile), filepath.Join(appDir, genFile)} {
		genCode, err := os.ReadFile(genPath)
		if err != nil {
			t.Fatal(err)
		}
		assertUniqueGeneratedParams(t, genCode)
	}

	if testing.Short() {
		return
	}
	t.Setenv("GOFLAGS", "-mod=mod")
	t.Setenv("GOWORK", "off")
	p := &project{Dir: dir}
	p.I18n.Dir, p.I18n.Source = appDir, "en"
	if err := p.prepareCatalogs(ctx, true, "./..."); err != nil {
		t.Fatalf("check after writing: %v", err)
	}
	cmd := exec.Command("go", "test", "-count=1", "./...")
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		genCode, _ := os.ReadFile(filepath.Join(appDir, genFile))
		t.Fatalf("go test: %v\n%s\n%s", err, out, genCode)
	}
}
