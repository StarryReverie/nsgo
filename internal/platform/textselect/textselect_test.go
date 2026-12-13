package textselect

import (
	"testing"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// monospace lays a text out on one line, 10 points a UTF-16 unit.
type monospace int

func (n monospace) HitTest(p driver.Point) driver.Caret {
	return driver.Caret{Offset: min(max(int(p.X+5)/10, 0), int(n))}
}

func (n monospace) CaretRect(c driver.Caret) (driver.Bounds, bool) {
	return driver.Bounds{Origin: driver.Point{X: driver.Points(c.Offset * 10)}, Size: driver.Size{Height: 20}}, true
}

func (n monospace) RangeRects(start, end int, out []driver.Bounds) []driver.Bounds {
	return append(out, driver.Bounds{Origin: driver.Point{X: driver.Points(start * 10)}, Size: driver.Size{Width: driver.Points((end - start) * 10), Height: 20}})
}

// TestTellFollowsTheTextWithinOneText holds Tell to reporting a selection that grows within one text, whose extent, the text's box, stays, and to reporting none once it clears.
func TestTellFollowsTheTextWithinOneText(t *testing.T) {
	const content = "abcdefgh"
	s := &Selection{Area: 1, Texts: []Text{{ID: 2, Content: content, Box: driver.Bounds{Origin: driver.Point{X: 100, Y: 50}, Size: driver.Size{Width: 80, Height: 20}}, Layout: monospace(len(content))}}}
	area := driver.Point{X: 100, Y: 40}
	s.Model.Press(s, driver.Point{X: 100, Y: 60}, 1, false)
	s.Model.Drag(s, driver.Point{X: 130, Y: 60})
	ev, ok := s.Tell(area, false)
	box := driver.Bounds{Origin: driver.Point{Y: 10}, Size: driver.Size{Width: 80, Height: 20}}
	if !ok || ev.Text != "abc" || ev.Point != box.Origin || ev.Size != box.Size || ev.ID != 1 {
		t.Fatalf("first report = %+v, %v", ev, ok)
	}
	s.Model.Drag(s, driver.Point{X: 150, Y: 60})
	if ev, ok = s.Tell(area, false); !ok || ev.Text != "abcde" || ev.Point != box.Origin || ev.Size != box.Size {
		t.Fatalf("grown within the text = %+v, %v", ev, ok)
	}
	if _, ok = s.Tell(area, false); ok {
		t.Fatal("reported again with nothing changed")
	}
	if ev, ok = s.Tell(area, true); !ok || ev.Text != "" || ev.Size != (driver.Size{}) {
		t.Fatalf("cleared = %+v, %v", ev, ok)
	}
}

// TestTellReportsRepeatedTextElsewhere holds Tell to reporting again when the selection moves to the same words elsewhere: text and extent stay, the ranges differ.
func TestTellReportsRepeatedTextElsewhere(t *testing.T) {
	const content = "same same"
	s := &Selection{Area: 1, Texts: []Text{{ID: 2, Content: content, Box: driver.Bounds{Origin: driver.Point{X: 100, Y: 50}, Size: driver.Size{Width: 90, Height: 20}}, Layout: monospace(len(content))}}}
	area := driver.Point{X: 100, Y: 40}
	s.Model.Set(s, driver.TextPosition{Offset: 0}, driver.TextPosition{Offset: 4})
	ev, ok := s.Tell(area, false)
	if !ok || ev.Text != "same" || len(ev.Ranges) != 1 || ev.Ranges[0] != (driver.SelectedRange{ID: 2, End: 4}) {
		t.Fatalf("first report = %+v, %v", ev, ok)
	}
	s.Model.Set(s, driver.TextPosition{Offset: 5}, driver.TextPosition{Offset: 9})
	ev, ok = s.Tell(area, false)
	if !ok || ev.Text != "same" || len(ev.Ranges) != 1 || ev.Ranges[0] != (driver.SelectedRange{ID: 2, Start: 5, End: 9}) {
		t.Fatalf("repeated text elsewhere = %+v, %v", ev, ok)
	}
	if _, ok = s.Tell(area, false); ok {
		t.Fatal("reported again with nothing changed")
	}
}

func TestAreaAtRespectsKeepsAroundSelectableText(t *testing.T) {
	type node struct {
		name  string
		taker Taker
	}
	cases := []struct {
		name  string
		under []node // innermost first
		want  string
		ok    bool
	}{
		{
			name:  "standalone selectable text",
			under: []node{{"label", SelectableText}, {"root", Passes}},
			want:  "label",
			ok:    true,
		},
		{
			name:  "selectable text inside selection area expands to area",
			under: []node{{"label", SelectableText}, {"root", Area}},
			want:  "root",
			ok:    true,
		},
		{
			name:  "keeps ancestor blocks selectable text and enclosing area",
			under: []node{{"label", SelectableText}, {"tab", Keeps}, {"root", Area}},
			ok:    false,
		},
		{
			name:  "keeps ancestor blocks standalone selectable text",
			under: []node{{"label", SelectableText}, {"tab", Keeps}},
			ok:    false,
		},
		{
			name:  "keeps child inside selectable text blocks selection",
			under: []node{{"btn", Keeps}, {"label", SelectableText}},
			ok:    false,
		},
		{
			name:  "explicit area inside keeps ancestor still selects",
			under: []node{{"label", SelectableText}, {"inner", Area}, {"outer", Keeps}},
			want:  "inner",
			ok:    true,
		},
		{
			name:  "nested areas select outermost area",
			under: []node{{"label", Passes}, {"inner", Area}, {"outer", Area}},
			want:  "outer",
			ok:    true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := AreaAt(tc.under, func(n node) Taker { return n.taker })
			if ok != tc.ok || got.name != tc.want {
				t.Fatalf("AreaAt = (%q, %v), want (%q, %v)", got.name, ok, tc.want, tc.ok)
			}
		})
	}
}

// TestLinkPressSelectsOnlyPastTheSlop holds a press on a link to pressing it when it does not drag past LinkPressSlop, and to selecting instead once it does.
func TestLinkPressSelectsOnlyPastTheSlop(t *testing.T) {
	const content = "see https://a.b now"
	s := &Selection{Area: 1, Texts: []Text{{ID: 2, Content: content, Box: driver.Bounds{Size: driver.Size{Width: 190, Height: 20}}, Layout: monospace(len(content))}}}
	s.Press(driver.Point{X: 60, Y: 10}, 1, false, true)
	if selects, ends := s.Drag(driver.Point{X: 65, Y: 10}); selects || ends {
		t.Fatalf("drag within the slop = %v, %v", selects, ends)
	}
	if !s.OnLink || s.Release() {
		t.Fatal("a release short of the slop did not go on to the link")
	}
	s.Press(driver.Point{X: 0, Y: 10}, 1, false, true)
	if selects, ends := s.Drag(driver.Point{X: 30, Y: 10}); !selects || !ends {
		t.Fatalf("drag past the slop = %v, %v", selects, ends)
	}
	if selects, ends := s.Drag(driver.Point{X: 190, Y: 10}); !selects || ends {
		t.Fatalf("drag on = %v, %v", selects, ends)
	}
	if got := s.Model.Text(s); got != content {
		t.Fatalf("selected %q", got)
	}
	if !s.Release() {
		t.Fatal("the release of a drag that selected went on to the link")
	}
}
