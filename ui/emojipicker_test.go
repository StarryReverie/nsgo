package ui

import (
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/i18n"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

func TestEmojiPickerSearchClearAndSelect(t *testing.T) {
	each(t, func(t *testing.T, e core.Environment) {
		var picked []base.Emoji
		var ref base.EmojiPickerRef
		app, _ := start(t, e, func(cx *core.Scope) core.Node {
			return EmojiPicker{
				TestID:   "emoji",
				Ref:      &ref,
				OnSelect: func(em base.Emoji) { picked = append(picked, em) },
			}
		})

		if !app.Exists("role:textbox") {
			t.Fatal("styled emoji picker missing search field")
		}
		if !app.Exists("role:tablist") {
			t.Fatal("styled emoji picker missing category tabs")
		}
		if !app.Exists("role:radiogroup") {
			t.Fatal("styled emoji picker missing skin tone selector")
		}
		// Preview footer shows the initially highlighted emoji's name.
		if !app.Exists("text:grinning face") {
			t.Fatal("preview footer missing initially highlighted emoji name")
		}

		// Search, verify clear button appears, select via Enter.
		app.Type("role:textbox", "rocket")
		if app.Exists("text:grinning face") {
			t.Fatal("preview retained the previous result after searching for rocket")
		}
		if !app.Exists("label:Clear") {
			t.Fatal("clear button did not appear when search query is non-empty")
		}
		app.Key("Enter")
		if len(picked) != 1 || picked[0].Emoji != "🚀" {
			t.Fatalf("picked = %+v, want 🚀", picked)
		}

		// Pressing clear resets query back to the full catalog.
		app.Press("label:Clear")
		if ref.MatchedCount() < 1900 {
			t.Fatalf("MatchedCount after Clear = %d, want >= 1900", ref.MatchedCount())
		}
	})
}

func TestEmojiPickerSearchFocusWinsOverHover(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return EmojiPicker{TestID: "emoji"}
	}, nsgotest.Size(400, 440), nsgotest.Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))

	app.Hover("role:textbox")
	bar := app.Find("role:textbox").Parent
	hovered := bar.Style.BorderColor
	app.Focus("role:textbox")
	focusedHovered := bar.Style.BorderColor
	app.HoverOut()
	focused := app.Find("role:textbox").Parent.Style.BorderColor
	if hovered == focused {
		t.Fatalf("hover border %x equals focus border %x, test cannot tell them apart", hovered, focused)
	}
	if focusedHovered != focused {
		t.Fatalf("focused hovered border = %x, want focus border %x", focusedHovered, focused)
	}
}

func TestEmojiPickerCategoriesSkinToneAndLocales(t *testing.T) {
	i18n.SetApp(i18n.NewCatalog("en", "zh-Hans"))
	defer i18n.SetApp(nil)

	var picked []base.Emoji
	var cats []base.EmojiCategory
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return EmojiPicker{
			TestID:           "emoji",
			Recent:           func() []string { return []string{"🔥"} },
			OnSelect:         func(em base.Emoji) { picked = append(picked, em) },
			OnCategoryChange: func(c base.EmojiCategory) { cats = append(cats, c) },
		}
	}, nsgotest.Size(400, 440), nsgotest.Environment(core.Environment{Locale: "zh-CN"}))

	// Chinese UI strings routed through base/locales.
	if !app.Exists("role:tab 最近使用") || !app.Exists("role:tab 动物与自然") {
		t.Fatalf("expected localized Chinese category tabs\n%s", app.Dump())
	}

	// Switch category to Animals & Nature.
	app.Press("role:tab 动物与自然")
	if len(cats) == 0 || cats[len(cats)-1] != base.EmojiAnimals {
		t.Fatalf("OnCategoryChange = %v, want EmojiAnimals", cats)
	}

	// Choose Dark skin tone and search for waving hand in Chinese.
	app.Press("role:radio 深肤色")
	app.Type("role:textbox", "挥手")
	app.Key("Enter")
	if len(picked) != 1 || picked[0].Emoji != "👋🏿" {
		t.Fatalf("picked with dark skin tone = %+v, want 👋🏿", picked)
	}

	// Non-matching query displays Chinese empty text from base/locales.
	app.Type("role:textbox", "zzzznotanemoji")
	if !app.Exists("text:没有匹配的表情") {
		t.Fatal("missing Chinese empty message '没有匹配的表情'")
	}
}

func TestEmojiPickerMinimalOptions(t *testing.T) {
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		return EmojiPicker{
			TestID:       "emoji",
			NoSearch:     true,
			NoCategories: true,
			NoSkinTone:   true,
			NoPreview:    true,
			Style:        core.Style{Width: core.Pt(260), Height: core.Pt(220)},
		}
	}, nsgotest.Size(320, 320))

	if app.Exists("role:textbox") || app.Exists("role:tablist") || app.Exists("role:radiogroup") {
		t.Fatal("disabled parts should not render when NoSearch/NoCategories/NoSkinTone are set")
	}
	v := app.Find("id:emoji")
	if v.Frame.Size.Width != 260 || v.Frame.Size.Height != 220 {
		t.Fatalf("custom size = %+v, want 260x220", v.Frame.Size)
	}
}

func TestEmojiPickerZeroViewChurnOnScrollHoverAndSkinTone(t *testing.T) {
	root := core.NewRoot(core.RootOptions{
		Post:         func(func()) {},
		Clock:        core.NewManualClock(time.Unix(0, 0)),
		RequestFrame: func() {},
	})
	defer root.Dispose()
	tree := core.NewTree(root, core.ApproxTextEngine{})
	tree.SetViewPacing(false)
	tree.Resize(core.Size{Width: 400, Height: 420}, core.Geometry{})

	var tone *core.Signal[base.EmojiSkinTone]
	tree.Mount(func(cx *core.Scope) core.Node {
		cx.SetTheme(core.DefaultTheme())
		tone = core.NewSignal(cx, base.SkinToneDefault)
		return EmojiPicker{
			SkinTone: tone.Get,
			Recent:   func() []string { return []string{"🔥", "🚀"} },
		}
	})

	var scrollID driver.NodeID
	var cellIDs []driver.NodeID
	for range 8 {
		batch := tree.Commit()
		if batch == nil {
			break
		}
		for _, it := range batch.Items {
			if it.Kind == driver.ItemCreate && it.View == driver.KindScroll {
				scrollID = it.ID
			}
			if it.Kind == driver.ItemEvents && it.Events&(1<<driver.EventMouseMove) != 0 {
				cellIDs = append(cellIDs, it.ID)
			}
		}
		if !tree.Pacing() {
			break
		}
		root.RunFrame()
	}
	if scrollID == 0 || len(cellIDs) < 8 {
		t.Fatalf("initial mount failed: scrollID=%d cells=%d", scrollID, len(cellIDs))
	}

	// Warm up both section and cell pools through a section-free span so
	// overscan above and below the viewport reaches steady-state pool size.
	for y := core.Points(36); y <= 1440; y += 36 {
		tree.Dispatch(driver.Event{Kind: driver.EventScroll, ID: scrollID, Point: core.Point{Y: y}})
		tree.Commit()
	}

	// Steady-state scrolling across 30 rows must recycle existing cells with zero view churn.
	creates, deletes := 0, 0
	for step := range 30 {
		y := core.Points(1476 + step*36)
		tree.Dispatch(driver.Event{Kind: driver.EventScroll, ID: scrollID, Point: core.Point{Y: y}})
		if batch := tree.Commit(); batch != nil {
			for _, it := range batch.Items {
				switch it.Kind {
				case driver.ItemCreate:
					creates++
				case driver.ItemDelete:
					deletes++
				}
			}
		}
	}
	if creates != 0 || deletes != 0 {
		t.Errorf("steady-state scroll caused view churn: creates=%d deletes=%d", creates, deletes)
	}

	// Hovering across cells updates the preview in place with zero view churn.
	for i := range 16 {
		tree.Dispatch(driver.Event{
			Kind: driver.EventMouseMove,
			ID:   cellIDs[i%len(cellIDs)],
			Page: core.Point{X: core.Points(10 + i*5), Y: core.Points(100)},
		})
		if batch := tree.Commit(); batch != nil {
			for _, it := range batch.Items {
				if it.Kind == driver.ItemCreate || it.Kind == driver.ItemDelete {
					t.Errorf("hover caused view churn: %v", it.Kind)
				}
			}
		}
	}

	// Switching skin tones updates cells in place with zero view churn.
	for _, st := range base.EmojiSkinTones() {
		tone.Set(st)
		if batch := tree.Commit(); batch != nil {
			for _, it := range batch.Items {
				if it.Kind == driver.ItemCreate || it.Kind == driver.ItemDelete {
					t.Errorf("skin tone change caused view churn: %v", it.Kind)
				}
			}
		}
	}
}
