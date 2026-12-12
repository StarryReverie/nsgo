package nsgotest

import (
	"errors"
	"fmt"
	"image"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/desktop"
	"github.com/nsgo-dev/nsgo/internal/driver"
)

// closingDialog is a dialog with an exit transition and a button outside it that closes it.
func closingDialog(cx *core.Scope) core.Node {
	open := core.NewSignal(cx, true)
	return base.Dialog{
		Open: open.Get, Animation: core.ModalNone, TestID: "dialog",
		PopupStyle: core.Style{Width: core.Pt(100), Height: core.Pt(100),
			Transition: core.Transition{Duration: 200 * time.Millisecond, Properties: core.TransitionOpacity}},
		EndingStyle: core.Style{Opacity: core.Alpha(0)},
		After: []core.Node{core.View{Role: core.RoleButton, Label: "close", TestID: "close",
			OnPress: func(core.PressEvent) { open.Set(false) }, Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}}},
	}
}

// A step that closes a dialog returns once its exit transition is over and it has left the tree.
func TestStepsWaitForEndingStyleTransition(t *testing.T) {
	app := Start(t, closingDialog)
	app.Press("id:close")
	if app.Exists("id:dialog") {
		t.Fatal("Press returned while the dialog's ending transition still runs")
	}
}

// ManualFrames leaves the exit transition to the test's Advance.
func TestManualFramesKeepsEndingStyleTransitionPending(t *testing.T) {
	app := Start(t, closingDialog, ManualFrames())
	app.Press("id:close")
	if !app.Exists("id:dialog") {
		t.Fatal("ManualFrames advanced the ending transition")
	}
	app.Advance(200 * time.Millisecond)
	if app.Exists("id:dialog") {
		t.Fatal("ending transition did not finish after Advance")
	}
}

func TestWaitForGoneFinishesSheetClosedByPost(t *testing.T) {
	if onTarget() {
		t.Skip("checks the headless clock")
	}
	reply := make(chan struct{})
	app := Start(t, func(cx *core.Scope) core.Node {
		open := core.NewSignal(cx, true)
		return base.Sheet{
			Open: open.Get, TestID: "sheet",
			PopupStyle: core.Style{Width: core.Pt(160), Height: core.Pt(100)},
			Children: []core.Node{core.View{
				Role: core.RoleButton, TestID: "close",
				Style: core.Style{Width: core.Pt(60), Height: core.Pt(40)},
				OnPress: func(core.PressEvent) {
					go func() {
						select {
						case <-t.Context().Done():
						case <-reply:
							cx.Post(func() { open.Set(false) })
						}
					}()
				},
			}},
		}
	})
	app.Press("id:close")
	app.Find("id:sheet")
	close(reply)
	app.WaitForGone("id:sheet", time.Second)
}

type settleLogTB struct {
	testing.TB
	log []string
}

func (t *settleLogTB) Logf(format string, args ...any) {
	t.log = append(t.log, fmt.Sprintf(format, args...))
}

func TestHeadlessSettleBoundsBusyPosts(t *testing.T) {
	if onTarget() {
		t.Skip("checks headless settling")
	}
	tb := &settleLogTB{TB: t}
	var scope *core.Scope
	app := Start(tb, func(cx *core.Scope) core.Node {
		scope = cx
		return core.View{}
	})

	replenish, posted := make(chan struct{}), make(chan string)
	defer close(replenish)
	post := func() string {
		replenish <- struct{}{}
		return <-posted
	}
	ran := 0
	noop := func() {
		ran++
		// Keep at least one post waiting every pass until just past the limit.
		// The test can then fail promptly even if Settle has no limit.
		if ran <= settlePassLimit {
			post()
		}
	}
	go func() {
		for range replenish {
			_, file, line, _ := runtime.Caller(0)
			scope.Post(noop)
			posted <- fmt.Sprintf("%s:%d", file, line+1)
		}
	}()
	app.Post(func() {}) // A one-off post must not be reported as the busiest.
	site := post()
	before := app.Clock.Now()
	app.Settle()
	if ran != settlePassLimit {
		t.Fatalf("Settle ran %d callbacks, want %d before the limit", ran, settlePassLimit)
	}
	if after := app.Clock.Now(); after != before {
		t.Fatalf("Settle moved the test clock by %v", after.Sub(before))
	}
	if want := "busiest poster: " + site; len(tb.log) != 1 || !strings.Contains(tb.log[0], want) {
		t.Fatalf("Settle logged %q, want one diagnostic with %q", tb.log, want)
	}
	app.Settle()
	if ran != settlePassLimit+1 || len(tb.log) != 1 {
		t.Fatalf("second Settle ran %d callbacks total and logged %q, want one more callback and no fresh diagnostic", ran, tb.log)
	}
}

func TestHeadlessSettleCommitsFinitePostChain(t *testing.T) {
	if onTarget() {
		t.Skip("checks headless settling")
	}
	var scope *core.Scope
	var text *core.Signal[string]
	app := Start(t, func(cx *core.Scope) core.Node {
		scope = cx
		text = core.NewSignal(cx, "pending")
		return core.Text{ContentFunc: text.Get}
	})
	app.Post(func() {
		scope.Post(func() {
			scope.Post(func() { text.Set("done") })
		})
	})
	app.Settle()
	if got := app.Texts(); !slices.Equal(got, []string{"done"}) {
		t.Fatalf("after Settle, app shows %q, want [done]", got)
	}
}

func TestManualFramesKeepsTheClockStillDuringWaits(t *testing.T) {
	app := Start(t, func(*core.Scope) core.Node { return core.View{} }, ManualFrames())
	before := app.Clock.Now()
	checks := 0
	app.WaitUntil(time.Second, func() bool {
		checks++
		return checks == 2
	})
	if after := app.Clock.Now(); after != before {
		t.Fatalf("WaitUntil advanced the manual clock by %v", after.Sub(before))
	}
}

// fading is a dynamic style whose opacity follows on, with a transition of delay and duration.
func fading(on *core.Signal[bool], delay, duration time.Duration) func() core.Style {
	return func() core.Style {
		opacity := core.Alpha(1)
		if on.Get() {
			opacity = core.Alpha(0.5)
		}
		return core.Style{Width: core.Pt(40), Height: core.Pt(40), Opacity: opacity,
			Transition: core.Transition{Delay: delay, Duration: duration, Properties: core.TransitionOpacity}}
	}
}

// A step that restyles a view runs its OnTransitionEnd once the transition's delay and duration are over, and returns then.
func TestStepsRunOnTransitionEnd(t *testing.T) {
	var ends []time.Duration
	var began time.Time
	app := Start(t, func(cx *core.Scope) core.Node {
		on := core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			core.View{TestID: "faded", OnTransitionEnd: func() { ends = append(ends, cx.Now().Sub(began)) },
				StyleFunc: fading(on, 50*time.Millisecond, 250*time.Millisecond)},
			core.View{Role: core.RoleButton, Label: "fade", TestID: "fade", OnPress: func(core.PressEvent) { on.Set(true) },
				Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}},
		}}
	})
	ends = nil
	began = app.Clock.Now()
	app.Press("id:fade")
	if len(ends) != 1 {
		t.Fatalf("OnTransitionEnd ran %d times in the step, want once", len(ends))
	}
	if want := 300 * time.Millisecond; ends[0] < want || ends[0] > want+driver.FrameInterval {
		t.Fatalf("OnTransitionEnd ran %v after the press, want %v", ends[0], want)
	}
	if took := app.Clock.Now().Sub(began); took > 300*time.Millisecond+driver.FrameInterval {
		t.Fatalf("the step took %v of the clock, past the transition's end", took)
	}
}

// Answering an alert is a step: what the answer starts, as a sheet's exit, runs its frames before Answer returns, and so do the answers OnAlert gives at the end of a step.
func TestAnswerRunsOnTransitionEnd(t *testing.T) {
	ends := 0
	app := Start(t, func(cx *core.Scope) core.Node {
		on := core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			core.View{TestID: "faded", OnTransitionEnd: func() { ends++ }, StyleFunc: fading(on, 0, 250*time.Millisecond)},
			core.View{Role: core.RoleButton, Label: "ask", TestID: "ask", Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}, OnPress: func(core.PressEvent) {
				cx.ShowAlert(core.AlertConfig{Title: "Fade?", Actions: []core.AlertAction{{Label: "No", Role: core.AlertCancel}, {Label: "Yes"}}}, func(i int) {
					if i == 1 {
						on.Set(!on.Get())
					}
				})
			}},
		}}
	}, PendingAlerts())
	ends = 0
	app.Press("id:ask")
	app.Answer(1)
	if ends != 1 {
		t.Fatalf("OnTransitionEnd ran %d times by the time Answer returned, want once", ends)
	}
	app.OnAlert = func(driver.AlertConfig) int { return 1 }
	app.Press("id:ask")
	if ends != 2 {
		t.Fatalf("OnTransitionEnd ran %d times after OnAlert answered, want twice", ends)
	}
}

// An OnAlert answer that brings its alert back each time fails the step, naming it, rather than holding the test for good.
func TestOnAlertThatNeverEndsFailsTheStep(t *testing.T) {
	msg := fails(t, func(tb testing.TB) {
		app := Start(tb, func(cx *core.Scope) core.Node {
			var ask func()
			ask = func() {
				cx.ShowAlert(core.AlertConfig{Title: "Retry?", Actions: []core.AlertAction{{Label: "Retry"}, {Label: "Cancel", Role: core.AlertCancel}}}, func(i int) {
					if i == 0 {
						ask()
					}
				})
			}
			return core.View{Role: core.RoleButton, Label: "load", TestID: "load", Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}, OnPress: func(core.PressEvent) { ask() }}
		})
		app.OnAlert = func(driver.AlertConfig) int { return 0 }
		app.Press("id:load")
	})
	if !strings.Contains(msg, "press(id:load)") || !strings.Contains(msg, `"Retry?"`) {
		t.Fatalf("an answer that brings its alert back failed with %q, want the step and the alert named", msg)
	}
}

// A view whose OnTransitionEnd restyles it again holds a step for settleLimit at most.
func TestEndlessTransitionsHoldAStepForTheLimit(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		flip := core.NewSignal(cx, false)
		toggle := func() { flip.Set(!flip.GetUntracked()) }
		return core.View{TestID: "pulse", Role: core.RoleButton, Label: "pulse",
			OnPress: func(core.PressEvent) { toggle() }, OnTransitionEnd: toggle,
			StyleFunc: fading(flip, 0, 100*time.Millisecond)}
	})
	began := app.Clock.Now()
	app.Press("id:pulse")
	if took := app.Clock.Now().Sub(began); took < settleLimit || took > settleLimit+2*driver.FrameInterval {
		t.Fatalf("the step took %v of the clock, want the %v limit", took, settleLimit)
	}
}

// A view removed while its transition runs holds the step no longer.
func TestARemovedViewsTransitionHoldsNoStep(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		shown, faded := core.NewSignal(cx, true), core.NewSignal(cx, false)
		return core.View{Children: []core.Node{
			core.View{Role: core.RoleButton, Label: "fade", TestID: "fade",
				OnPress: func(core.PressEvent) {
					faded.Set(true)
					cx.AfterFunc(50*time.Millisecond, func() { shown.Set(false) })
				}, Style: core.Style{Width: core.Pt(40), Height: core.Pt(40)}},
			core.Show{When: shown.Get, Then: func(*core.Scope) core.Node {
				return core.View{TestID: "faded", OnTransitionEnd: func() { t.Error("OnTransitionEnd ran for a removed view") },
					StyleFunc: fading(faded, 0, time.Second)}
			}},
		}}
	})
	began := app.Clock.Now()
	app.Press("id:fade")
	if app.Exists("id:faded") {
		t.Fatal("the view was not removed")
	}
	if took := app.Clock.Now().Sub(began); took > 50*time.Millisecond+2*driver.FrameInterval {
		t.Fatalf("the step took %v of the clock for a view removed after 50ms", took)
	}
}

// Idiom changes the idiom alone: the rest of the environment stays the default, or the Environment option's in either order, also when one Environment option starts more than one app.
func TestIdiomOptionChangesOnlyTheIdiom(t *testing.T) {
	root := func(cx *core.Scope) core.Node {
		return core.Text{TestID: "env", ContentFunc: func() string {
			e := cx.Env()
			return fmt.Sprintf("desktop=%v os=%q dark=%v scale=%v lifecycle=%v locale=%q", e.Desktop(), e.OS(), e.Dark(), e.FontScale(), e.Lifecycle(), e.Locale())
		}}
	}
	read := func(opts ...Option) string { return Start(t, root, opts...).Find("id:env").Text }
	if got, want := read(), `desktop=false os="" dark=false scale=1 lifecycle=active locale=""`; got != want {
		t.Fatalf("default environment = %s, want %s", got, want)
	}
	if got, want := read(Idiom(core.IdiomDesktop)), `desktop=true os="" dark=false scale=1 lifecycle=active locale=""`; got != want {
		t.Fatalf("with Idiom = %s, want %s", got, want)
	}
	env := Environment(core.Environment{OS: core.OSWindows, Dark: true, FontScale: 1.5, Locale: "fr-FR"})
	want := `desktop=true os="windows" dark=true scale=1.5 lifecycle=active locale="fr-FR"`
	if got := read(env, Idiom(core.IdiomDesktop)); got != want {
		t.Fatalf("Environment then Idiom = %s, want %s", got, want)
	}
	if got := read(Idiom(core.IdiomDesktop), env); got != want {
		t.Fatalf("Idiom then Environment = %s, want %s", got, want)
	}
	if got, want := read(env), `desktop=false os="windows" dark=true scale=1.5 lifecycle=active locale="fr-FR"`; got != want {
		t.Fatalf("Environment reused after Idiom = %s, want %s", got, want)
	}
}

// A desktop idiom is all a headless test needs to hover a view and find its tooltip, which phones never show.
func TestIdiomOptionShowsHoverTooltips(t *testing.T) {
	root := func(cx *core.Scope) core.Node {
		return core.View{TestID: "target", Tooltip: core.Text{Content: "the tip"}, Children: []core.Node{core.Text{Content: "hover me"}}}
	}
	for _, c := range []struct {
		name string
		opts []Option
		want bool
	}{{"phone", nil, false}, {"desktop", []Option{Idiom(core.IdiomDesktop)}, true}} {
		t.Run(c.name, func(t *testing.T) {
			app := Start(t, root, c.opts...)
			app.Hover("id:target")
			app.Advance(time.Second)
			if got := app.Exists("text:the tip"); got != c.want {
				t.Fatalf("tooltip shown = %v, want %v", got, c.want)
			}
		})
	}
}

// Frames follow the manual clock: Advance runs the frame an app waits for
// at each display interval, with the frame's time from that clock.
func TestFramesFollowTheClock(t *testing.T) {
	var times []time.Time
	app := Start(t, func(cx *core.Scope) core.Node {
		var loop func(at time.Time)
		loop = func(at time.Time) {
			times = append(times, at)
			cx.RequestAnimationFrame(loop)
		}
		cx.RequestAnimationFrame(loop)
		return core.View{}
	})
	app.Advance(3 * driver.FrameInterval)
	if len(times) != 3 {
		t.Fatalf("the callback ran %d times in three frames, want 3", len(times))
	}
	for i := 1; i < len(times); i++ {
		if got := times[i].Sub(times[i-1]); got != driver.FrameInterval {
			t.Fatalf("frame %d came %v after the one before, want %v", i, got, driver.FrameInterval)
		}
	}
	if !times[2].Equal(app.Clock.Now()) {
		t.Fatalf("the last frame's time = %v, want the clock's %v", times[2], app.Clock.Now())
	}
}

func TestWallTimeOptionSetsTheFirstFrame(t *testing.T) {
	want := time.Date(2031, 4, 5, 6, 7, 8, 0, time.FixedZone("test", 9*60*60))
	var got time.Time
	Start(t, func(cx *core.Scope) core.Node {
		got = cx.WallTime()
		return core.View{}
	}, WallTime(want))
	if !got.Equal(want) || got.Location() != want.Location() {
		t.Fatalf("first wall time = %v (%v), want %v (%v)", got, got.Location(), want, want.Location())
	}
}

// Without an option the first render reads the clock's documented start, in UTC.
func TestWallTimeStartsAtTheClocksStart(t *testing.T) {
	var got time.Time
	app := Start(t, func(cx *core.Scope) core.Node {
		got = cx.WallTime()
		return core.View{}
	})
	if want := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC); !got.Equal(want) || !app.Clock.Now().Equal(want) {
		t.Fatalf("first wall time = %v, clock = %v, want both %v", got, app.Clock.Now(), want)
	}
}

func TestClockOptionRunsAppTimers(t *testing.T) {
	clock := core.NewManualClock(time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC))
	var fired int
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.AfterFunc(time.Hour, func() { fired++ })
		return core.View{}
	}, Clock(clock))
	if app.Clock != clock {
		t.Fatal("Clock option did not install the supplied clock")
	}
	clock.Advance(time.Hour - time.Millisecond)
	app.Settle()
	if fired != 0 {
		t.Fatalf("timer fired %d times before its hour, want 0", fired)
	}
	clock.Advance(time.Millisecond)
	app.Settle()
	if fired != 1 {
		t.Fatalf("timer fired %d times, want 1", fired)
	}
}

// WallTime applies over the Clock option's clock whichever comes first, and moves none of its timers.
func TestWallTimeAppliesToTheClockOption(t *testing.T) {
	want := time.Date(2040, 6, 1, 12, 0, 0, 0, time.UTC)
	for _, order := range []string{"wall first", "clock first"} {
		t.Run(order, func(t *testing.T) {
			clock := core.NewManualClock(time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC))
			opts := []Option{WallTime(want), Clock(clock)}
			if order == "clock first" {
				opts = []Option{Clock(clock), WallTime(want)}
			}
			var got time.Time
			var fired int
			app := Start(t, func(cx *core.Scope) core.Node {
				got = cx.WallTime()
				cx.AfterFunc(time.Hour, func() { fired++ })
				return core.View{}
			}, opts...)
			if !got.Equal(want) {
				t.Fatalf("first wall time = %v, want %v", got, want)
			}
			if !app.Clock.Now().Equal(time.Date(2032, 1, 1, 0, 0, 0, 0, time.UTC)) {
				t.Fatalf("clock = %v, want the clock's own start", app.Clock.Now())
			}
			app.Settle()
			if fired != 0 {
				t.Fatalf("timer fired %d times, want 0", fired)
			}
		})
	}
}

// The app's directories are the test's own, made before the app starts, so a test never writes to the user's data, cache, logs or settings; in a browser they are empty, as the web backend's are.
func TestAppDirectoriesAreTemporary(t *testing.T) {
	if Target() == "web" {
		t.Skip("the web has no app directories")
	}
	var dirs []string
	Start(t, func(cx *core.Scope) core.Node {
		dirs = []string{cx.DataDir(), cx.CacheDir(), cx.LogsDir(), cx.ConfigDir()}
		return core.View{}
	})
	if runtime.GOOS == "js" {
		for _, dir := range dirs {
			if dir != "" {
				t.Fatalf("browser app directories = %q, want empty", dirs)
			}
		}
		return
	}
	root := os.TempDir()
	// Headless apps use t.TempDir, which follows GOTMPDIR even when it is on a separate volume.
	if dir := os.Getenv("GOTMPDIR"); !onTarget() && dir != "" {
		root = dir
	}
	tmp, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatal(err)
	}
	seen := map[string]bool{}
	for _, d := range dirs {
		real, err := filepath.EvalSymlinks(d)
		if err != nil {
			t.Fatalf("%q: %v", d, err)
		}
		if fi, err := os.Stat(real); err != nil || !fi.IsDir() || !strings.HasPrefix(real, tmp+string(filepath.Separator)) || seen[real] {
			t.Fatalf("app directories %q: %q is not a directory of its own in %s", dirs, d, tmp)
		}
		seen[real] = true
	}
}

func TestEnvironmentReportsMinimized(t *testing.T) {
	var states []bool
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() { states = append(states, desktop.Minimized(cx)) })
		return core.View{}
	})
	app.SetEnvironment(core.Environment{Minimized: true})
	if len(states) != 2 || states[0] || !states[1] {
		t.Fatalf("minimized states %v", states)
	}
}

func TestEnvironmentReportsPowerChangesIndependently(t *testing.T) {
	var thermal []core.ThermalState
	var lowPower []core.LowPowerMode
	env := core.Environment{ThermalState: core.ThermalNominal, LowPowerMode: core.LowPowerOff}
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() { thermal = append(thermal, cx.Env().ThermalState()) })
		cx.Effect(func() { lowPower = append(lowPower, cx.Env().LowPowerMode()) })
		return core.View{}
	}, Environment(env))

	env.LowPowerMode = core.LowPowerOn
	app.SetEnvironment(env)
	env.ThermalState = core.ThermalSerious
	app.SetEnvironment(env)
	app.SetEnvironment(env)
	if !slices.Equal(thermal, []core.ThermalState{core.ThermalNominal, core.ThermalSerious}) {
		t.Errorf("thermal states %v", thermal)
	}
	if !slices.Equal(lowPower, []core.LowPowerMode{core.LowPowerOff, core.LowPowerOn}) {
		t.Errorf("low-power modes %v", lowPower)
	}
}

func TestEnvironmentReportsBatteryChanges(t *testing.T) {
	initial := core.Battery{Level: 0.45, State: core.BatteryUnplugged}
	charging := core.Battery{Level: 0.55, State: core.BatteryCharging}
	full := core.Battery{Level: 1, State: core.BatteryFull}

	var heard []core.Battery
	env := core.Environment{Battery: initial}
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.OnBatteryChange(func(b core.Battery) { heard = append(heard, b) })
		return core.Text{TestID: "battery", ContentFunc: func() string {
			b := cx.Env().Battery()
			return fmt.Sprintf("%.2f %v", b.Level, b.State)
		}}
	}, Environment(env))

	if got := app.Find("id:battery").Text; got != fmt.Sprintf("%.2f %v", initial.Level, initial.State) {
		t.Fatalf("initial battery text = %q", got)
	}
	if len(heard) != 0 {
		t.Fatalf("OnBatteryChange fired initially: %+v", heard)
	}

	env.Battery = charging
	app.SetEnvironment(env)
	env.Dark = true
	app.SetEnvironment(env) // unchanged battery must not fire OnBatteryChange
	env.Battery = full
	app.SetEnvironment(env)

	if got := app.Find("id:battery").Text; got != fmt.Sprintf("%.2f %v", full.Level, full.State) {
		t.Fatalf("updated battery text = %q", got)
	}
	if want := []core.Battery{charging, full}; !slices.Equal(heard, want) {
		t.Fatalf("heard battery changes %+v, want %+v", heard, want)
	}
}

// TestHotKeyRegistrationAnswers: the headless platform registers an app's global shortcuts, answers a combination the app holds already as taken, and those HotKeyTaken and HotKeyUnsupported list as they say, so a test sees what the app shows for each.
func TestHotKeyRegistrationAnswers(t *testing.T) {
	if Target() != "" {
		t.Skip("a platform answers the shortcuts itself")
	}
	recorder := func(cx *core.Scope) core.Node {
		first := cx.RegisterHotKey("Ctrl+Alt+K", nil)
		again := cx.RegisterHotKey("ctrl+alt+k", nil)
		other := cx.RegisterHotKey("Alt+Space", nil)
		return core.View{Children: []core.Node{
			core.Text{ContentFunc: func() string { return "first " + first.State().String() }},
			core.Text{ContentFunc: func() string { return "again " + again.State().String() }},
			core.Text{ContentFunc: func() string { return "other " + other.State().String() }},
		}}
	}
	app := Start(t, recorder)
	app.Find("text:first registered")
	app.Find("text:again taken")
	app.Find("text:other registered")

	app = Start(t, recorder, HotKeyTaken("ctrl+alt+k"), HotKeyUnsupported("alt + space"))
	app.Find("text:first taken")
	app.Find("text:again taken")
	app.Find("text:other unsupported")
}

// Headless there are no native pixels: Capture and CapturePNG skip the test, and Screenshot only logs, but still fails on a name that leaves the screenshots directory.
func TestCaptureSkipsHeadlessAndScreenshotNamesStayInside(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless behavior")
	}
	root := func(cx *core.Scope) core.Node { return core.View{} }
	for name, capture := range map[string]func(*App){
		"Capture":    func(a *App) { a.Capture() },
		"CapturePNG": func(a *App) { a.CapturePNG() },
	} {
		var sub *testing.T
		t.Run(name, func(t *testing.T) {
			sub = t
			capture(Start(t, root))
			t.Error("captured headless")
		})
		if !sub.Skipped() {
			t.Errorf("%s did not skip the test headless", name)
		}
	}
	for _, name := range []string{"", ".", "./", "../outside", "en/../../outside", filepath.Join(os.TempDir(), "outside")} {
		if msg := fails(t, func(tb testing.TB) { Start(tb, root).Screenshot(name) }); !strings.Contains(msg, "relative file path") {
			t.Errorf("Screenshot(%q) failed with %q, want a relative file path asked for", name, msg)
		}
	}
	if msg := fails(t, func(tb testing.TB) { Start(tb, root).Screenshot("en/my library") }); msg != "" {
		t.Errorf("Screenshot of a relative name failed headless: %s", msg)
	}
}

// A drop on a view inside a drop zone reaches the zone, as a platform's hit test walks up to it; one with no zone around it, a disabled zone, or a zone outside the modal the view is in fails the step.
func TestDropFilesUsesTheNearestEnabledDropAncestor(t *testing.T) {
	var got []string
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.View{TestID: "zone", Style: core.Style{Width: core.Pt(100), Height: core.Pt(40)},
			OnFileDrop: func(uris []string) { got = append([]string(nil), uris...) },
			Children:   []core.Node{core.Text{Content: "drop here", TestID: "label"}}}
	})
	app.DropFiles("id:label", "file:///video.mp4")
	if len(got) != 1 || got[0] != "file:///video.mp4" {
		t.Fatalf("drop reached %q, want the ancestor", got)
	}
	if msg := fails(t, func(tb testing.TB) {
		Start(tb, func(cx *core.Scope) core.Node { return core.Text{Content: "elsewhere", TestID: "outside"} }).DropFiles("id:outside", "file:///a.mp4")
	}); !strings.Contains(msg, "no view hearing file drops matches") {
		t.Errorf("a drop with no zone failed with %q", msg)
	}
	if msg := fails(t, func(tb testing.TB) {
		app := Start(tb, func(cx *core.Scope) core.Node {
			return core.View{Disabled: func() bool { return true }, OnFileDrop: func([]string) { t.Error("a disabled zone took the drop") },
				Children: []core.Node{core.Text{Content: "drop here", TestID: "label"}}}
		})
		app.DropFiles("id:label", "file:///a.mp4")
	}); !strings.Contains(msg, "is disabled") {
		t.Errorf("a drop on a disabled zone failed with %q", msg)
	}
	if msg := fails(t, func(tb testing.TB) {
		app := Start(tb, func(cx *core.Scope) core.Node {
			return core.View{OnFileDrop: func([]string) { t.Error("a zone outside the modal took the drop") }, Children: []core.Node{
				core.Modal{Children: []core.Node{core.Text{Content: "in the modal", TestID: "inmodal"}}}}}
		})
		app.DropFiles("id:inmodal", "file:///a.mp4")
	}); !strings.Contains(msg, "no view hearing file drops matches") {
		t.Errorf("a drop in a modal failed with %q", msg)
	}
}

// A drag out of the app starts from the nearest view around the match offering files, returns them and ends with the operation given; a view offering none fails the step.
func TestDragFilesOutUsesTheNearestSource(t *testing.T) {
	var ended []core.DragOperation
	presses := 0
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.View{TestID: "thumb", Style: core.Style{Width: core.Pt(100), Height: core.Pt(40)},
			OnPress: func(core.PressEvent) { presses++ },
			Desktop: core.DesktopViewProps{DragFiles: func() []string { return []string{"/rec/take 1.mov"} },
				OnDragFilesEnd: func(op core.DragOperation) { ended = append(ended, op) }},
			Children: []core.Node{core.Text{Content: "Recording", TestID: "label"}}}
	})
	if got := app.Find("id:thumb").Props.DragFileList(); len(got) != 1 || got[0] != "/rec/take 1.mov" {
		t.Fatalf("offered %q", got)
	}
	got := app.DragFilesOut("id:label", core.DragCopied)
	if len(got) != 1 || got[0] != "/rec/take 1.mov" || len(ended) != 1 || ended[0] != core.DragCopied {
		t.Fatalf("dragged %q, ended %v", got, ended)
	}
	app.Press("id:thumb")
	if presses != 1 {
		t.Fatalf("presses = %d after a drag, want the press to stay one", presses)
	}
	if msg := fails(t, func(tb testing.TB) {
		Start(tb, func(cx *core.Scope) core.Node {
			return core.View{Desktop: core.DesktopViewProps{DragFiles: func() []string { return nil }},
				Children: []core.Node{core.Text{Content: "empty", TestID: "label"}}}
		}).DragFilesOut("id:label", core.DragCopied)
	}); !strings.Contains(msg, "no view dragging files out matches") {
		t.Errorf("a drag from a view offering no files failed with %q", msg)
	}
}

// Bounds is the frame Press aims at, in surface points: its ancestors' origins less the scroll offsets of the scroll views around it.
func TestViewBoundsUsesSurfaceCoordinates(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Padding: core.All(10)}, Children: []core.Node{
			core.View{TestID: "child", Style: core.Style{Width: core.Pt(40), Height: core.Pt(20)}},
			core.Scroll{TestID: "scroll", Style: core.Style{Height: core.Pt(100)}, Children: []core.Node{
				core.View{Style: core.Style{Height: core.Pt(300)}},
				core.View{TestID: "row", Style: core.Style{Height: core.Pt(30)}}}}}}
	})
	b := app.Find("id:child").Bounds()
	if b.Origin != (core.Point{X: 10, Y: 10}) || b.Size != (core.Size{Width: 40, Height: 20}) {
		t.Fatalf("bounds = %+v, want 10,10 40x20", b)
	}
	app.ScrollTo("id:scroll", core.Point{Y: 250})
	if b := app.Find("id:row").Bounds(); b.Origin.Y != 10+20+300-250 {
		t.Fatalf("scrolled row bounds = %+v, want y %v", b, 10+20+300-250)
	}
}

// Headless, the system switch takes a press itself, as on a target: it reports the value it flips to. A disabled one fails the press, and a hidden one matches nothing.
func TestPressTogglesSystemSwitchHeadless(t *testing.T) {
	for _, os := range []core.OS{core.OSMacOS, core.OSIOS} {
		var changes []bool
		checked := false
		disabled := false
		app := Start(t, func(cx *core.Scope) core.Node {
			on := core.NewSignal(cx, false)
			return core.SystemSwitch{Checked: func() bool { checked = on.Get(); return checked }, Disabled: func() bool { return disabled },
				OnChange: func(v bool) { changes = append(changes, v); on.Set(v) }, TestID: "switch"}
		}, Environment(core.Environment{OS: os}))
		app.Press("id:switch")
		app.Press("id:switch")
		if len(changes) != 2 || !changes[0] || changes[1] || checked {
			t.Fatalf("%v: presses reported %v, checked %v", os, changes, checked)
		}
	}
	if msg := fails(t, func(tb testing.TB) {
		Start(tb, func(cx *core.Scope) core.Node {
			return core.SystemSwitch{Disabled: func() bool { return true }, OnChange: func(bool) { t.Error("a disabled switch changed") }, TestID: "switch"}
		}, Environment(core.Environment{OS: core.OSMacOS})).Press("id:switch")
	}); !strings.Contains(msg, "disabled") {
		t.Errorf("a press on a disabled switch failed with %q", msg)
	}
	if msg := fails(t, func(tb testing.TB) {
		Start(tb, func(cx *core.Scope) core.Node {
			return core.View{Style: core.Style{Display: core.DisplayNone}, Children: []core.Node{
				core.SystemSwitch{OnChange: func(bool) { t.Error("a hidden switch changed") }, TestID: "switch"}}}
		}, Environment(core.Environment{OS: core.OSMacOS})).Press("id:switch")
	}); msg == "" {
		t.Error("a press on a hidden switch passed")
	}
}

// A web view that is mounted but hidden goes on loading and posting messages, as a platform's does.
func TestNavigateReportsToHiddenMountedWebView(t *testing.T) {
	var loaded []string
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.View{Style: core.Style{Display: core.DisplayNone}, Children: []core.Node{
			core.WebView{TestID: "web", Source: core.WebSrc("https://example.com"),
				OnLoadStart: func(n core.WebNavigation) { loaded = append(loaded, "start:"+n.URL) },
				OnLoad:      func(n core.WebNavigation) { loaded = append(loaded, "load:"+n.URL) },
				OnMessage:   func(d string) { loaded = append(loaded, "message:"+d) }}}}
	})
	app.Navigate("id:web", core.WebNavigation{URL: "https://example.com/next"})
	app.PostMessage("id:web", "hi")
	if want := "start:https://example.com/next load:https://example.com/next message:hi"; strings.Join(loaded, " ") != want {
		t.Fatalf("web view events = %v, want %s", loaded, want)
	}
}

func TestWebCommandsRecordAppActions(t *testing.T) {
	if Target() != "" {
		t.Skip("inspects headless command records")
	}
	ref := &core.Ref{}
	app := Start(t, func(*core.Scope) core.Node {
		return core.WebView{TestID: "web", Ref: ref, Source: core.WebHTML("<p>Home</p>", ""), Style: core.Style{Height: core.Pt(100)}}
	}, Environment(core.Environment{CanSendInput: true}))
	source := core.WebSrc("https://example.com/next")
	input := core.WebClick(10, 20)
	app.Post(func() {
		ref.Reload()
		ref.GoBack()
		ref.GoForward()
		ref.StopLoading()
		ref.PostMessage("hello")
		ref.InjectJavaScript("document.title")
		ref.SendInput(input)
		ref.Load(source)
	})
	app.Settle()
	commands := app.Find("id:web").WebCommands
	want := []WebCommandKind{
		WebReload, WebGoBack, WebGoForward, WebStopLoading,
		WebPostMessage, WebInjectJavaScript, WebSendInput, WebLoad,
	}
	if len(commands) != len(want) {
		t.Fatalf("recorded %d commands, want %d", len(commands), len(want))
	}
	for i, kind := range want {
		if got := commands[i].Command; got != kind {
			t.Fatalf("command %d = %v, want %v", i, got, kind)
		}
	}
	if commands[4].Value != "hello" || commands[5].Value != "document.title" {
		t.Fatalf("message and script were not recorded: %v", commands)
	}
	if got, ok := commands[6].Data.(*core.WebInput); !ok || *got != input {
		t.Fatalf("web input = %v, want %v", got, input)
	}
	if got, ok := commands[7].Data.(*core.WebSource); !ok || *got != source {
		t.Fatalf("load source = %v, want %v", got, source)
	}
}

// The model records reveals and trashes, answers them as the test says, and passes core.ErrNoTrash on as itself.
func TestRevealAndTrashAnswerAsTheTestSays(t *testing.T) {
	if runtime.GOOS == "js" {
		t.Skip("revealing a file needs one on a filesystem, which a browser lacks")
	}
	var cx *core.Scope
	app := Start(t, func(c *core.Scope) core.Node { cx = c; return core.View{} })
	path := filepath.Join(t.TempDir(), "film.mp4")
	if err := os.WriteFile(path, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	var revealed error = errors.New("no answer")
	cx.RevealFile(path, func(err error) { revealed = err })
	app.Settle()
	if revealed != nil || len(app.RevealedFiles) != 1 || app.RevealedFiles[0] != path {
		t.Fatalf("reveal answered %v, recorded %q", revealed, app.RevealedFiles)
	}
	var at string
	var trashed error
	trash := func() {
		at, trashed = "unanswered", nil
		cx.TrashFile(path, func(a string, err error) { at, trashed = a, err })
		app.Settle()
	}
	trash()
	if at != "" || trashed != nil {
		t.Fatalf("default trash answered %q, %v", at, trashed)
	}
	app.TrashFile = func(string) (string, error) { return "/Trash/film.mp4", nil }
	trash()
	if at != "/Trash/film.mp4" || trashed != nil {
		t.Fatalf("trash answered %q, %v", at, trashed)
	}
	app.TrashFile = func(string) (string, error) { return "", core.ErrNoTrash }
	trash()
	if !errors.Is(trashed, core.ErrNoTrash) {
		t.Fatalf("no trash answered %v", trashed)
	}
	if len(app.TrashedFiles) != 3 {
		t.Fatalf("recorded %q", app.TrashedFiles)
	}
}

// With a desktop environment the main view shows in the main window, whose close CloseWindow asks for: its handlers run newest first, and it closes unless one cancels.
func TestCloseWindowRunsTheMainWindowsHandlers(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var calls []string
	var w *desktop.Window
	cancel := true
	app := Start(t, func(cx *core.Scope) core.Node {
		w = desktop.CurrentWindow(cx)
		if w == nil {
			t.Fatal("the main view is in no window")
		}
		w.OnClosing(cx, func(c *desktop.WindowClosing) {
			calls = append(calls, "old")
			if cancel {
				c.Cancel()
			}
		})
		w.OnClosing(cx, func(c *desktop.WindowClosing) { calls = append(calls, "new") })
		return core.Text{Content: "main", TestID: "main"}
	}, Environment(core.Environment{OS: core.OSMacOS}))
	if app.root.MainWindow() != w {
		t.Fatal("the main view's window is not the main window")
	}
	if app.CloseWindow() {
		t.Fatal("a canceled close closed the window")
	}
	if got, want := strings.Join(calls, ","), "new,old"; got != want {
		t.Fatalf("closing handlers ran %q, want %q", got, want)
	}
	app.Find("id:main")
	cancel, calls = false, nil
	if !app.CloseWindow() || app.root.MainWindow() != nil {
		t.Fatal("an accepted close left the window open")
	}
	if len(app.Query("id:main")) != 0 {
		t.Fatal("steps still reach the closed window's views")
	}
	if msg := fails(t, func(tb testing.TB) { Start(tb, func(cx *core.Scope) core.Node { return core.View{} }).CloseWindow() }); !strings.Contains(msg, "no window to close") {
		t.Errorf("CloseWindow without a desktop environment failed with %q", msg)
	}
}

// Application-menu items with a standard role and no OnSelect do headless what the desktop platforms do with them, by their shortcut and by ChooseMenu, and a role the model does not carry out fails the step rather than swallow its key (#711).
func TestApplicationMenuRolesHeadless(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless menu role path")
	}
	mac := Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})
	start := func(tb testing.TB, menu []desktop.MenuItem, view func(cx *core.Scope) core.Node, opts ...Option) *App {
		return StartApp(tb, func(cx *core.Scope) {
			desktop.SetApplicationMenu(cx, menu)
			cx.SetMainView(view)
		}, opts...)
	}
	text := func(cx *core.Scope) core.Node { return core.Text{Content: "main"} }

	// Close closes the main window as its close button does, its OnClosing handlers deciding.
	cancel, closings := true, 0
	app := start(t, []desktop.MenuItem{{Label: "File", Items: []desktop.MenuItem{{Role: core.MenuClose}}}}, func(cx *core.Scope) core.Node {
		desktop.CurrentWindow(cx).OnClosing(cx, func(c *desktop.WindowClosing) {
			closings++
			if cancel {
				c.Cancel()
			}
		})
		return core.Text{Content: "main"}
	}, mac)
	app.Key("mod+w")
	if closings != 1 || app.root.MainWindow() == nil {
		t.Fatalf("a canceled close role ran %d handlers and closed the window: %v", closings, app.root.MainWindow() == nil)
	}
	cancel = false
	app.ChooseMenu("File", "Close")
	if closings != 2 || app.root.MainWindow() != nil {
		t.Fatalf("the close role ran %d handlers and left the window open: %v", closings, app.root.MainWindow() != nil)
	}

	// Quit asks the app on all three desktops.
	quitMenu := []desktop.MenuItem{{Label: "App", Items: []desktop.MenuItem{{Role: core.MenuQuit}}}}
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		requests, keep := 0, true
		app = StartApp(t, func(cx *core.Scope) {
			desktop.SetApplicationMenu(cx, quitMenu)
			desktop.OnQuitRequest(cx, func(q *desktop.QuitRequest) {
				requests++
				if keep {
					q.Cancel()
				}
			})
			cx.SetMainView(text)
		}, Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))
		app.ChooseMenu("App", "Quit")
		if requests != 1 || app.Quits != 0 {
			t.Fatalf("%v: a canceled quit role asked %d times and quit %d times", os, requests, app.Quits)
		}
		keep = false
		if os == core.OSMacOS {
			app.Key("meta+q")
		} else {
			app.Key("alt+f4")
		}
		if requests != 2 || app.Quits != 1 {
			t.Fatalf("%v: an approved quit role asked %d times and quit %d times", os, requests, app.Quits)
		}
	}

	// Minimize, Zoom and Toggle Full Screen change the window state the environment reports.
	var env *core.Env
	app = start(t, []desktop.MenuItem{{Label: "Window", Items: []desktop.MenuItem{{Role: core.MenuMinimize}, {Role: core.MenuZoom}, {Role: core.MenuToggleFullScreen}}}}, func(cx *core.Scope) core.Node {
		env = cx.Env()
		return core.Text{Content: "main"}
	}, mac)
	app.ChooseMenu("Window", "Zoom")
	app.Key("ctrl+meta+f")
	if !env.Maximized() || !env.FullScreen() || env.Minimized() {
		t.Fatalf("zoom and full screen reported maximized %v, full screen %v, minimized %v", env.Maximized(), env.FullScreen(), env.Minimized())
	}
	app.Key("meta+m")
	app.ChooseMenu("Window", "Zoom")
	if env.Maximized() || !env.FullScreen() || !env.Minimized() {
		t.Fatalf("minimize and a second zoom reported maximized %v, full screen %v, minimized %v", env.Maximized(), env.FullScreen(), env.Minimized())
	}

	// A non-editing role with OnSelect is an app action on every desktop; it does not also minimize or quit.
	selected := 0
	app = start(t, []desktop.MenuItem{{Label: "App", Items: []desktop.MenuItem{
		{Role: core.MenuQuit, OnSelect: func() { selected++ }},
		{Role: core.MenuMinimize, OnSelect: func() { selected++ }},
	}}}, func(cx *core.Scope) core.Node {
		env = cx.Env()
		return core.Text{Content: "main"}
	}, mac)
	app.ChooseMenu("App", "Quit")
	app.ChooseMenu("App", "Minimize")
	if selected != 2 || app.Quits != 0 || env.Minimized() {
		t.Fatalf("role callbacks ran %d times, quit %d times, minimized %v", selected, app.Quits, env.Minimized())
	}

	// The editing roles act on the focused field; one with OnSelect runs it only when no field takes it.
	var pastes []string
	selected = 0
	app = start(t, []desktop.MenuItem{{Label: "Edit", Items: []desktop.MenuItem{
		{Role: core.MenuCopy}, {Role: core.MenuPaste}, {Role: core.MenuPasteAndMatchStyle}, {Role: core.MenuDelete},
		{Role: core.MenuSelectAll, OnSelect: func() { selected++ }}, {Role: core.MenuUndo},
	}}}, func(cx *core.Scope) core.Node {
		return core.View{Children: []core.Node{
			core.Input{TestID: "field", DefaultValue: "hello world", MaxLength: 14},
			core.Input{TestID: "report", PasteBehavior: core.PasteReport, OnPaste: func(p core.PasteEvent) { pastes = append(pastes, p.Text) }},
		}}
	}, mac)
	app.ChooseMenu("Edit", "Select All")
	if selected != 1 {
		t.Fatalf("select all with no field focused ran OnSelect %d times", selected)
	}
	app.Focus("id:field")
	app.Select("id:field", 0, 5)
	app.ChooseMenu("Edit", "Copy")
	app.Select("id:field", 6, 11)
	app.ChooseMenu("Edit", "Delete")
	if got := app.Find("id:field").Text; app.Clipboard != "hello" || got != "hello " {
		t.Fatalf("copy and delete left %q in the clipboard and %q in the field", app.Clipboard, got)
	}
	app.Clipboard = "big\nworld"
	app.Key("alt+shift+meta+v")
	if got := app.Find("id:field").Text; got != "hello big worl" {
		t.Fatalf("paste and match style produced %q", got)
	}
	app.Key("meta+a")
	app.ChooseMenu("Edit", "Select All")
	if s := app.Find("id:field").Selection; selected != 1 || s.Start != 0 || s.End != 14 {
		t.Fatalf("select all in the field ran OnSelect %d times and selected %+v", selected, s)
	}
	app.Focus("id:report")
	app.ChooseMenu("Edit", "Paste")
	if got := app.Find("id:report").Text; len(pastes) != 1 || pastes[0] != "big\nworld" || got != "" {
		t.Fatalf("a reporting field heard %q and holds %q", pastes, got)
	}

	// Roles the model does not carry out fail the step, naming the role.
	for _, c := range []struct {
		name string
		run  func(*App)
		want string
	}{
		{"about", func(app *App) { app.ChooseMenu("App", "About") }, `menu role "About" is not modelled headless`},
		{"hide", func(app *App) { app.Key("meta+h") }, `menu role "Hide" is not modelled headless`},
		{"undo", func(app *App) { app.Focus("id:field"); app.Key("meta+z") }, `menu role "Undo" is not modelled headless in a field`},
		{"holder", func(app *App) { app.ChooseMenu("App", "Window") }, `does nothing`},
	} {
		msg := fails(t, func(tb testing.TB) {
			app := start(tb, []desktop.MenuItem{{Label: "App", Items: []desktop.MenuItem{
				{Role: core.MenuAbout}, {Role: core.MenuHide}, {Role: core.MenuUndo}, {Role: core.MenuWindowMenu},
			}}}, func(cx *core.Scope) core.Node { return core.Input{TestID: "field"} }, mac)
			c.run(app)
		})
		if !strings.Contains(msg, c.want) {
			t.Errorf("%s failed with %q, want %q", c.name, msg, c.want)
		}
	}
}

// A focused field takes its own clipboard keys, with or without an Edit menu, as the platforms' fields do: copy and cut take a selection a masked field keeps to itself, and paste replaces the selection.
func TestFieldClipboardKeys(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	for _, os := range []core.OS{core.OSWindows, core.OSAndroid} {
		app := Start(t, func(cx *core.Scope) core.Node {
			return core.View{Children: []core.Node{
				core.Input{TestID: "field", DefaultValue: "abc"},
				core.Input{TestID: "secret", DefaultValue: "pw", Masked: true},
			}}
		}, Environment(core.Environment{OS: os}))
		app.Focus("id:field")
		app.Key("ctrl+c")
		if app.Clipboard != "" {
			t.Fatalf("%v: copy with no selection put %q in the clipboard", os, app.Clipboard)
		}
		app.Select("id:field", 0, 3)
		app.Key("ctrl+c")
		app.Select("id:field", 1, 2)
		app.Key("ctrl+v")
		if got := app.Find("id:field").Text; app.Clipboard != "abc" || got != "aabcc" {
			t.Fatalf("%v: copy and paste left %q in the clipboard and %q in the field", os, app.Clipboard, got)
		}
		app.Select("id:field", 0, 2)
		app.Key("ctrl+x")
		if got := app.Find("id:field").Text; app.Clipboard != "aa" || got != "bcc" {
			t.Fatalf("%v: cut left %q in the clipboard and %q in the field", os, app.Clipboard, got)
		}
		app.Focus("id:secret")
		app.Select("id:secret", 0, 2)
		app.Key("ctrl+x")
		if got := app.Find("id:secret").Text; app.Clipboard != "aa" || got != "pw" {
			t.Fatalf("%v: cutting a masked field left %q in the clipboard and %q in the field", os, app.Clipboard, got)
		}
	}

	// An application-menu item the app gave a clipboard key as its shortcut takes it before the field, as the desktops' menus do.
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		chosen := 0
		app := StartApp(t, func(cx *core.Scope) {
			desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "Edit", Items: []desktop.MenuItem{{Label: "Copy Link", Shortcut: "mod+c", OnSelect: func() { chosen++ }}}}})
			cx.SetMainView(func(cx *core.Scope) core.Node { return core.Input{TestID: "field", DefaultValue: "abc"} })
		}, Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))
		app.Focus("id:field")
		app.Select("id:field", 0, 3)
		app.Key("mod+c")
		if chosen != 1 || app.Clipboard != "" {
			t.Fatalf("%v: the item with mod+c ran %d times and the field copied %q", os, chosen, app.Clipboard)
		}
	}
}

// A focused field selects all with mod+a unless an application-menu item has that shortcut, in which case the item wins as it does on each desktop.
func TestFieldSelectAllKeyYieldsToApplicationMenu(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless field model")
	}
	for _, system := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		t.Run(string(system), func(t *testing.T) {
			app := Start(t, func(cx *core.Scope) core.Node {
				return core.Input{TestID: "field", DefaultValue: "hello"}
			}, Environment(core.Environment{OS: system, Idiom: core.IdiomDesktop}))
			app.Focus("id:field")
			app.Key("mod+a")
			if s := app.Find("id:field").Selection; s.Start != 0 || s.End != 5 {
				t.Fatalf("without a menu item, mod+a selected %+v", s)
			}

			chosen := 0
			app = StartApp(t, func(cx *core.Scope) {
				desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "Edit", Items: []desktop.MenuItem{
					{Label: "Select Layer", Shortcut: "mod+a", OnSelect: func() { chosen++ }},
				}}})
				cx.SetMainView(func(cx *core.Scope) core.Node {
					return core.Input{TestID: "field", DefaultValue: "hello"}
				})
			}, Environment(core.Environment{OS: system, Idiom: core.IdiomDesktop}))
			app.Focus("id:field")
			app.Key("mod+a")
			if chosen != 1 {
				t.Fatalf("the menu item ran %d times, want once", chosen)
			}
			if s := app.Find("id:field").Selection; s.Start != 5 || s.End != 5 {
				t.Fatalf("the menu item left field selection %+v", s)
			}
		})
	}
}

// Another window the app opens runs beside the main one without disturbing the views steps reach, and each window's alerts are answered to the window that showed them, though both number them alike.
func TestOtherWindowsLeaveTheMainOnesViews(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var answers []string
	app := Start(t, func(cx *core.Scope) core.Node {
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Other"}, func(cx *core.Scope) core.Node {
			cx.ShowAlert(core.AlertConfig{Title: "Other?", Actions: []core.AlertAction{{Label: "Yes"}}}, func(i int) { answers = append(answers, "other") })
			return core.View{TestID: "other", Children: []core.Node{core.Text{Content: "other window"}}}
		})
		cx.ShowAlert(core.AlertConfig{Title: "Main?", Actions: []core.AlertAction{{Label: "Yes"}}}, func(i int) { answers = append(answers, "main") })
		return core.View{TestID: "main", Children: []core.Node{core.Text{Content: "main window"}}}
	}, Environment(core.Environment{OS: core.OSMacOS}), PendingAlerts())
	app.Find("id:main")
	app.Find("text:main window")
	if len(app.Query("id:other")) != 0 {
		t.Fatal("steps reach another window's views")
	}
	if len(app.Alerts()) != 2 {
		t.Fatalf("alerts %v, want both windows'", app.Alerts())
	}
	first := app.Alerts()[0].Title
	app.Answer(0)
	app.Answer(0)
	want := "main other"
	if first == "Other?" {
		want = "other main"
	}
	if got := strings.Join(answers, " "); got != want {
		t.Fatalf("answers reached %q, want %q", got, want)
	}
}

func TestDesktopLastWindowKeepsItsViewDuringAQuitRequest(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless window model")
	}
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		var closing, requested int
		var answer func(bool)
		var main, other *desktop.Window
		app := StartApp(t, func(cx *core.Scope) {
			desktop.OnQuitRequest(cx, func(q *desktop.QuitRequest) {
				requested++
				if requested == 1 {
					q.Cancel()
				} else {
					answer = q.Defer()
				}
			})
			other = desktop.OpenWindow(cx, desktop.WindowOptions{Title: "Other"}, func(*core.Scope) core.Node { return nil })
			view := func(cx *core.Scope) core.Node {
				main = desktop.CurrentWindow(cx)
				main.OnClosing(cx, func(*desktop.WindowClosing) { closing++ })
				return core.Text{Content: "Main", TestID: "main"}
			}
			cx.SetMainView(view)
			desktop.OnReopen(cx, func() { cx.SetMainView(view) })
		}, Environment(core.Environment{OS: os}))

		if !app.CloseWindow() || requested != 0 || app.Quits != 0 {
			t.Fatalf("%v: closing a window with another open asked %d times and quit %d times", os, requested, app.Quits)
		}
		app.Report(Event{Kind: driver.EventReopen})
		other.Close()
		app.Settle()
		if app.Quits != 0 {
			t.Fatalf("%v: closing the other window quit %d times", os, app.Quits)
		}

		if app.CloseWindow() || requested != 1 || main.Closed() {
			t.Fatalf("%v: a canceled quit closed the last window", os)
		}
		if app.CloseWindow() || requested != 2 || main.Closed() {
			t.Fatalf("%v: a deferred quit closed the last window", os)
		}
		app.Find("id:main")
		answer(true)
		app.Settle()
		if closing != 3 || !main.Closed() || app.Quits != 1 {
			t.Fatalf("%v: approval ran %d closing handlers, left the window closed=%t and quit %d times", os, closing, main.Closed(), app.Quits)
		}
	}
}

// StartApp runs the app's function once in the app's own scope, as nsgo.Run does: what it registers lives as long as the app, and with a desktop environment the view it sets shows in the main window, whose steps reach it, while its application menu chooses in that scope.
func TestStartAppKeepsTheAppsScope(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		var disposed bool
		var chosen, quits int
		var w *desktop.Window
		app := StartApp(t, func(cx *core.Scope) {
			cx.Cleanup(func() { disposed = true })
			desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "File", Items: []desktop.MenuItem{{Label: "New", OnSelect: func() { chosen++ }}}}})
			desktop.OnQuitRequest(cx, func(*desktop.QuitRequest) { quits++ })
			cx.SetMainView(func(cx *core.Scope) core.Node {
				w = desktop.CurrentWindow(cx)
				return core.Text{Content: "main", TestID: "main"}
			})
		}, Environment(core.Environment{OS: os}))
		if disposed {
			t.Fatalf("%v: the app's scope was disposed as it started", os)
		}
		if w == nil || app.root.MainWindow() != w {
			t.Fatalf("%v: the main view is not in the main window", os)
		}
		app.Find("id:main")
		app.ChooseMenu("File", "New")
		if chosen != 1 {
			t.Fatalf("%v: the menu item ran %d times", os, chosen)
		}
		app.Report(Event{Kind: driver.EventQuitRequest, Count: 1})
		if quits != 1 {
			t.Fatalf("%v: the quit handler ran %d times", os, quits)
		}
	}
	// Elsewhere the main view fills the app's one surface.
	app := StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			if desktop.CurrentWindow(cx) != nil {
				t.Error("a phone opened a window")
			}
			return core.Text{Content: "main", TestID: "main"}
		})
	}, Environment(core.Environment{OS: core.OSIOS}))
	app.Find("id:main")
}

// Keys provided on the app scope in StartApp are visible via Key.Use inside
// the main window opened by SetMainView on desktop platforms, both on initial
// open and after closing and reopening via desktop.OnReopen (#3450).
func TestStartAppMainViewInheritsProvidedKeys(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless desktop environments")
	}
	appKey := core.NewKey("startapp-key", "")
	for _, os := range []core.OS{core.OSMacOS, core.OSWindows, core.OSLinux} {
		var seen []string
		view := func(cx *core.Scope) core.Node {
			val := appKey.Use(cx)
			seen = append(seen, val)
			return core.Text{Content: val, TestID: "provided"}
		}
		app := StartApp(t, func(cx *core.Scope) {
			desktop.SetShutdownMode(cx, desktop.ShutdownOnExplicit)
			appKey.Provide(cx, "hello-"+string(os))
			cx.SetMainView(view)
			desktop.OnReopen(cx, func() {
				cx.SetMainView(view)
			})
		}, Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))

		want := "hello-" + string(os)
		if got := app.Find("id:provided").Text; got != want {
			t.Fatalf("%v: initial main window read %q, want %q", os, got, want)
		}
		if !app.CloseWindow() {
			t.Fatalf("%v: main window did not close", os)
		}
		app.Report(Event{Kind: driver.EventReopen})
		if got := app.Find("id:provided").Text; got != want {
			t.Fatalf("%v: reopened main window read %q, want %q", os, got, want)
		}
		if !slices.Equal(seen, []string{want, want}) {
			t.Fatalf("%v: main view reads = %q, want [%q %q]", os, seen, want, want)
		}
	}
}

// A key nothing else takes chooses the enabled application-menu item it is the shortcut of, in a submenu too and a role's own on a Mac; a disabled item takes nothing, and on a Mac, as AppKit stops at the first item with the key, leaves nothing to a later item with it, which Windows chooses; a NotInText one leaves the key to a focused field and keeps it from a later item with it on every desktop, and Linux offers the menu no key pressed without Control, Alt or the logo key while a field has the focus (#710).
func TestApplicationMenuShortcuts(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless menu shortcut path")
	}
	var chosen []string
	choose := func(name string) func() { return func() { chosen = append(chosen, name) } }
	menu := []desktop.MenuItem{{Label: "File", Items: []desktop.MenuItem{
		{Label: "Reload", Shortcut: "mod+r", OnSelect: choose("reload")},
		{Label: "Disabled", Shortcut: "mod+d", Disabled: true, OnSelect: choose("disabled")},
		{Label: "Refresh", Shortcut: "mod+i", When: core.MenuNotEditing, OnSelect: choose("refresh")},
		{Label: "Shadow", Shortcut: "mod+i", OnSelect: choose("shadow")},
		{Label: "Stop", Shortcut: "f5", OnSelect: choose("stop")},
		{Label: "Off", Shortcut: "mod+e", Disabled: true, OnSelect: choose("off")},
		{Label: "Export", Items: []desktop.MenuItem{
			{Label: "Again", Shortcut: "mod+e", OnSelect: choose("again")},
			{Label: "Grayed", Disabled: true, Items: []desktop.MenuItem{{Label: "Inside", Shortcut: "mod+g", OnSelect: choose("inside")}}},
		}},
		{Role: core.MenuCopy, OnSelect: choose("copy")},
	}}}
	start := func(os core.OS) *App {
		chosen = nil
		return StartApp(t, func(cx *core.Scope) {
			desktop.SetApplicationMenu(cx, menu)
			cx.SetMainView(func(cx *core.Scope) core.Node {
				return core.Input{TestID: "field", Style: core.Style{Width: core.Pt(100), Height: core.Pt(20)}}
			})
		}, Environment(core.Environment{OS: os, Idiom: core.IdiomDesktop}))
	}
	app := start(core.OSMacOS)
	for _, key := range []string{"mod+r", "meta+r", "mod+d", "mod+i", "mod+e", "mod+g", "mod+c"} {
		app.Key(key)
	}
	if want := []string{"reload", "reload", "refresh", "copy"}; !slices.Equal(chosen, want) {
		t.Errorf("on macOS: chose %q, want %q", chosen, want)
	}
	chosen = nil
	app.Focus("id:field")
	app.Key("mod+i")
	app.Key("mod+r")
	app.Key("f5")
	if want := []string{"reload", "stop"}; !slices.Equal(chosen, want) {
		t.Errorf("with the field focused: chose %q, want %q", chosen, want)
	}

	// Elsewhere the focused field handles the editing roles' keys, and an item with OnSelect takes one when no field does; a disabled item leaves its key to a later one.
	app = start(core.OSWindows)
	app.Key("ctrl+c")
	app.Key("ctrl+r")
	app.Key("ctrl+e")
	if want := []string{"copy", "reload", "again"}; !slices.Equal(chosen, want) {
		t.Errorf("on Windows: chose %q, want %q", chosen, want)
	}
	for _, os := range []core.OS{core.OSWindows, core.OSLinux} {
		app = start(os)
		app.Key("ctrl+i")
		app.Key("f5")
		app.Focus("id:field")
		app.Key("ctrl+i")
		app.Key("f5")
		want := []string{"refresh", "stop", "stop"}
		if os == core.OSLinux {
			want = []string{"refresh", "stop"}
		}
		if !slices.Equal(chosen, want) {
			t.Errorf("on %s: chose %q, want %q", os, chosen, want)
		}
	}

	// Phones show no application menu.
	app = start(core.OSAndroid)
	app.Key("ctrl+r")
	if len(chosen) != 0 {
		t.Errorf("on Android: chose %q", chosen)
	}
}

// A root view's menu takes its shortcut as an app's does (#399).
func TestApplicationMenuShortcutOfAView(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless menu shortcut path")
	}
	app := Start(t, func(cx *core.Scope) core.Node {
		n := core.NewSignal(cx, 0)
		desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "View", Items: []desktop.MenuItem{
			{Label: "Reload", Shortcut: "mod+r", OnSelect: func() { n.Set(n.Get() + 1) }},
		}}})
		return core.Text{ContentFunc: func() string { return fmt.Sprint(n.Get()) }}
	}, Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	app.Key("mod+r")
	app.WaitFor("text:1", time.Second)
}

// Given a root view, Windows and Linux open no window, as nsgo.Run does there, and macOS shows it in the main window.
func TestStartOpensWindowsWhereRunDoes(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	for os, want := range map[core.OS]bool{core.OSMacOS: true, core.OSWindows: false, core.OSLinux: false} {
		var w *desktop.Window
		app := Start(t, func(cx *core.Scope) core.Node {
			w = desktop.CurrentWindow(cx)
			return core.Text{Content: "main", TestID: "main"}
		}, Environment(core.Environment{OS: os}))
		app.Find("id:main")
		if (w != nil) != want {
			t.Errorf("%v: the root view's window is %v, want one %v", os, w, want)
		}
	}
}

// A window or a panel opened Transparent reports it, as on a compositing desktop, also after the test reports a new environment, and a window follows SetWindowTransparent; another panel does not report it, and a panel keeps what it opened with.
func TestTransparentSurfacesReportIt(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var clear, plain, pet, main bool
	var card, mainScope *core.Scope
	app := StartApp(t, func(cx *core.Scope) {
		desktop.OpenPanel(cx, desktop.PanelOptions{Width: 300, Height: 400, FitContent: true, Transparent: true}, func(cx *core.Scope) core.Node {
			card = cx
			cx.Effect(func() { clear = desktop.Transparent(cx) })
			return core.Text{Content: "card"}
		})
		desktop.OpenPanel(cx, desktop.PanelOptions{}, func(cx *core.Scope) core.Node {
			cx.Effect(func() { plain = desktop.Transparent(cx) })
			return core.Text{Content: "plain"}
		})
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 120, Height: 90, Transparent: true}, func(cx *core.Scope) core.Node {
			cx.Effect(func() { pet = desktop.Transparent(cx) })
			return core.View{}
		})
		cx.SetMainView(func(cx *core.Scope) core.Node {
			mainScope = cx
			cx.Effect(func() { main = desktop.Transparent(cx) })
			return core.Text{Content: "main", TestID: "main"}
		})
	}, Environment(core.Environment{OS: core.OSMacOS}))
	app.Find("id:main")
	if !clear || plain || !pet || main {
		t.Fatalf("the transparent panel reports %v, the other %v, the transparent window %v and the main window %v", clear, plain, pet, main)
	}
	desktop.SetWindowTransparent(mainScope, true)
	desktop.SetWindowTransparent(card, false)
	app.Settle()
	if !main || !clear {
		t.Fatalf("the main window made transparent reports %v, the panel asked to change %v", main, clear)
	}
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Dark: true})
	if !clear || plain || !pet || !main {
		t.Fatalf("after a new environment the transparent panel reports %v, the other %v, the transparent window %v and the main window %v", clear, plain, pet, main)
	}
	desktop.SetWindowTransparent(mainScope, false)
	app.Settle()
	if main {
		t.Fatal("the main window framed again reports it is transparent")
	}
}

// Steps act on the window SetMainView opens, not on one the app opened before it, and on the next one once it closes and the app shows its view again.
func TestStepsFollowTheMainWindow(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var show func()
	app := StartApp(t, func(cx *core.Scope) {
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Settings"}, func(cx *core.Scope) core.Node {
			return core.Text{Content: "settings", TestID: "settings"}
		})
		show = func() {
			cx.SetMainView(func(cx *core.Scope) core.Node { return core.Text{Content: "main", TestID: "main"} })
		}
		show()
	}, Environment(core.Environment{OS: core.OSMacOS}))
	app.Find("id:main")
	if len(app.Query("id:settings")) != 0 {
		t.Fatal("steps reach the window the app opened first")
	}
	if !app.CloseWindow() {
		t.Fatal("the main window did not close")
	}
	app.Post(show)
	app.Settle()
	app.Find("id:main")
}

// SetWindowEnvironment changes one window's environment, the main window's for "" or one the app opened by its title, while the app's own surface and its other windows keep the app's; the main window's Minimize changes only it; SetEnvironment sets every window's again.
func TestOneWindowsEnvironment(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var app, main, settings *core.Env
	a := StartApp(t, func(cx *core.Scope) {
		app = cx.Env()
		desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "Window", Items: []desktop.MenuItem{{Role: core.MenuMinimize}}}})
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Settings"}, func(cx *core.Scope) core.Node {
			settings = cx.Env()
			return core.Text{Content: "settings"}
		})
		cx.SetMainView(func(cx *core.Scope) core.Node {
			main = cx.Env()
			return core.Text{Content: "main", TestID: "main"}
		})
	}, Environment(core.Environment{OS: core.OSMacOS}))
	a.Find("id:main")

	a.SetWindowEnvironment("", func(env *core.Environment) { env.Lifecycle, env.Minimized = core.LifecycleBackground, true })
	if main.Lifecycle() != core.LifecycleBackground || !main.Minimized() {
		t.Fatalf("the main window is %v, minimized %v; want it in the background", main.Lifecycle(), main.Minimized())
	}
	if settings.Lifecycle() != core.LifecycleActive || settings.Minimized() || app.Lifecycle() != core.LifecycleActive {
		t.Fatalf("settings %v, minimized %v, app %v; want them active while only the main window is away", settings.Lifecycle(), settings.Minimized(), app.Lifecycle())
	}

	a.SetWindowEnvironment("Settings", func(env *core.Environment) { env.Dark = true })
	if !settings.Dark() || main.Dark() || main.Lifecycle() != core.LifecycleBackground {
		t.Fatalf("settings dark %v, main dark %v, main %v; want the change on Settings alone, the main window's kept", settings.Dark(), main.Dark(), main.Lifecycle())
	}

	a.SetEnvironment(core.Environment{OS: core.OSMacOS})
	if main.Lifecycle() != core.LifecycleActive || main.Minimized() || settings.Dark() {
		t.Fatalf("after SetEnvironment main %v, minimized %v, settings dark %v; want every window's the app's", main.Lifecycle(), main.Minimized(), settings.Dark())
	}

	a.ChooseMenu("Window", "Minimize")
	if !main.Minimized() || main.Lifecycle() != core.LifecycleBackground || settings.Minimized() || settings.Lifecycle() != core.LifecycleActive {
		t.Fatalf("Minimize left the main window minimized %v and %v, Settings minimized %v and %v; want the main window alone in the background", main.Minimized(), main.Lifecycle(), settings.Minimized(), settings.Lifecycle())
	}
}

// A native window handle set with SetEnvironment reaches no window, as each window's is its own, and SetWindowEnvironment gives one window its handle alone (#2827).
func TestNativeWindowHandleIsEachWindowsOwn(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var app, main, settings *core.Scope
	a := StartApp(t, func(cx *core.Scope) {
		app = cx
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Settings"}, func(cx *core.Scope) core.Node {
			settings = cx
			return core.Text{Content: "settings"}
		})
		cx.SetMainView(func(cx *core.Scope) core.Node {
			main = cx
			return core.Text{Content: "main", TestID: "main"}
		})
	}, Environment(core.Environment{OS: core.OSMacOS}))
	a.Find("id:main")

	a.SetEnvironment(core.Environment{OS: core.OSMacOS, NativeWindow: desktop.NativeHandle{Kind: desktop.NativeHandleAppKit, Handle: 7}})
	for name, cx := range map[string]*core.Scope{"the app's own scope": app, "the main window": main, "Settings": settings} {
		if h, ok := desktop.NativeWindow(cx); ok {
			t.Errorf("%s reports %+v from the app's environment", name, h)
		}
	}

	handle := desktop.NativeHandle{Kind: desktop.NativeHandleAppKit, Handle: 9}
	a.SetWindowEnvironment("Settings", func(env *core.Environment) { env.NativeWindow = handle })
	if h, ok := desktop.NativeWindow(settings); !ok || h != handle {
		t.Errorf("Settings reports %+v, %v; want %+v", h, ok, handle)
	}
	if h, ok := desktop.NativeWindow(main); ok {
		t.Errorf("the main window reports Settings' handle %+v", h)
	}

	a.SetEnvironment(core.Environment{OS: core.OSLinux, PortalParent: "wayland:app-only"})
	for name, cx := range map[string]*core.Scope{"the app's own scope": app, "the main window": main, "Settings": settings} {
		if got := desktop.PortalParent(cx); got != "" {
			t.Errorf("%s reports portal parent %q from the app's environment", name, got)
		}
	}

	const parent = "wayland:settings-handle"
	a.SetWindowEnvironment("Settings", func(env *core.Environment) { env.PortalParent = parent })
	if got := desktop.PortalParent(settings); got != parent {
		t.Errorf("Settings reports portal parent %q, want %q", got, parent)
	}
	if got := desktop.CurrentWindow(settings).PortalParent(); got != parent {
		t.Errorf("Settings Window.PortalParent() = %q, want %q", got, parent)
	}
	if got := desktop.PortalParent(main); got != "" {
		t.Errorf("the main window reports Settings' portal parent %q", got)
	}
}

// A window the app opens transparent, shadowless and off the taskbar is recorded so, and the main window's changes to them reach Window.
func TestTransparentWindowsAreRecorded(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var main *core.Scope
	app := StartApp(t, func(cx *core.Scope) {
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 120, Height: 90, Transparent: true, NoShadow: true, SkipTaskbar: true},
			func(cx *core.Scope) core.Node { return core.View{} })
		cx.SetMainView(func(cx *core.Scope) core.Node {
			main = cx
			return core.Text{Content: "main", TestID: "main"}
		})
	}, Environment(core.Environment{OS: core.OSWindows}))
	if len(app.Opened) != 2 {
		t.Fatalf("opened %+v", app.Opened)
	}
	if pet := app.Opened[0]; !pet.Transparent || !pet.NoShadow || !pet.SkipTaskbar || pet.Width != 120 {
		t.Fatalf("the pet's window opened as %+v", pet)
	}
	if w := app.Opened[1]; w.Transparent || w.NoShadow || w.SkipTaskbar {
		t.Fatalf("the main window opened as %+v", w)
	}
	desktop.SetWindowTransparent(main, true)
	desktop.SetWindowShadow(main, false)
	desktop.SetSkipTaskbar(main, true)
	app.Settle()
	want := []WindowRequest{{Action: WindowSetTransparent, On: true}, {Action: WindowSetShadow},
		{Action: WindowSetSkipTaskbar, On: true}}
	if !slices.Equal(app.Window, want) {
		t.Fatalf("the main window was sent %+v; want %+v", app.Window, want)
	}
}

// A window tells whether it can be transparent and skip the taskbar as the environment says: neither on Wayland without a compositor's alpha, both on Windows.
func TestTransparentWindowCapabilities(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	app := StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			text := func(s string) func(*core.Scope) core.Node {
				return func(*core.Scope) core.Node { return core.Text{Content: s} }
			}
			return core.View{Children: []core.Node{
				core.Show{When: func() bool { return desktop.CanMakeWindowsTransparent(cx) }, Then: text("see-through"), Else: text("opaque")},
				core.Show{When: func() bool { return desktop.CanSkipTaskbar(cx) }, Then: text("off the taskbar"), Else: text("on the taskbar")},
			}}
		})
	}, Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	app.Find("text:opaque")
	app.Find("text:on the taskbar")
	app.SetEnvironment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop, CanMakeWindowsTransparent: true, CanSkipTaskbar: true})
	app.Find("text:see-through")
	app.Find("text:off the taskbar")
}

func TestLiteralPlusShortcutAndHeldKey(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var zooms int
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.OnKey("Mod + +", func() { zooms++ })
		return core.Text{ContentFunc: func() string {
			switch {
			case core.KeyHeld(cx, "mod++"):
				return "zoom chord held"
			case core.KeyHeld(cx, "+"):
				return "plus held"
			default:
				return "no plus held"
			}
		}}
	}, Environment(core.Environment{OS: core.OSWindows}))
	app.KeyDown("+")
	app.Find("text:plus held")
	app.KeyUp("+")
	app.Find("text:no plus held")
	app.KeyDown("ctrl")
	app.Find("text:no plus held")
	if zooms != 0 {
		t.Fatalf("plus and Control pressed separately ran the shortcut %d times", zooms)
	}
	app.KeyDown("+")
	app.Find("text:zoom chord held")
	app.KeyUp("+")
	app.Find("text:no plus held")
	app.KeyUp("ctrl")
	app.Key("ctrl++")
	app.Find("text:no plus held")
	if zooms != 2 {
		t.Fatalf("two presses of Control+Plus ran the shortcut %d times", zooms)
	}
}

func TestMenuShortcutSpellingMatchesDesktop(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var got string
	app := StartApp(t, func(cx *core.Scope) {
		desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "View", Items: []desktop.MenuItem{
			{Label: "Ctrl", Shortcut: "ctrl+r", OnSelect: func() { got = "ctrl" }},
			{Label: "Mod", Shortcut: "mod+r", OnSelect: func() { got = "mod" }},
		}}})
		cx.SetMainView(func(*core.Scope) core.Node { return core.Text{Content: "main"} })
	}, Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	app.Key("ctrl+r")
	if got != "mod" {
		t.Fatalf("ctrl+r chose %q, want mod spelling", got)
	}
}

// Another window's shortcuts and menu bar leave the main window's, which Key and ChooseMenu reach, and a context menu any window shows chooses on that window.
func TestOtherWindowsKeepTheirShortcutsAndMenus(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var got []string
	app := StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			cx.OnKey("mod+s", func() { got = append(got, "save") })
			desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "File", Items: []desktop.MenuItem{{Label: "New", OnSelect: func() { got = append(got, "new") }}}}})
			return core.Text{Content: "main", TestID: "main"}
		})
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Other"}, func(cx *core.Scope) core.Node {
			cx.OnKey("escape", func() { got = append(got, "escape") })
			desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "Other"}})
			desktop.PopupMenu(cx, []desktop.MenuItem{{Label: "Copy", OnSelect: func() { got = append(got, "copy") }}}, core.Point{}, func() { got = append(got, "closed") })
			return core.Text{Content: "other"}
		})
	}, Environment(core.Environment{OS: core.OSWindows}))
	if strings.Join(app.Keymap, " ") != "mod+s" {
		t.Fatalf("keymap %v, want the main window's", app.Keymap)
	}
	app.Key("mod+s")
	app.ChooseMenu("File", "New")
	app.ChoosePopup("Copy")
	if want := "save new copy closed"; strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", strings.Join(got, " "), want)
	}
}

// On macOS the application menu is the one the main window or the app's own surface sent last, in either order, as the core reads it for YieldsToMenu bindings: Key gives the binding a key only an earlier menu has, and once the last surface restores the platform's menu, none of the earlier one's items take a key.
func TestMacOSApplicationMenuFollowsTheLastSurface(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless macOS menu model")
	}
	var got []string
	choose := func(label, key string) []desktop.MenuItem {
		return []desktop.MenuItem{{Label: label, Shortcut: key, OnSelect: func() { got = append(got, label) }}}
	}
	mac := Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop})
	app := StartApp(t, func(cx *core.Scope) {
		desktop.SetApplicationMenu(cx, choose("app", "mod+r"))
		cx.SetMainView(func(cx *core.Scope) core.Node {
			desktop.SetApplicationMenu(cx, choose("main", "mod+m"))
			cx.OnKeyWith("mod+r", core.KeyOptions{YieldsToMenu: true}, func() { got = append(got, "binding") })
			return core.Text{Content: "main"}
		})
	}, mac)
	app.ChooseMenu("main")
	app.Key("mod+r")
	if want := "main binding"; strings.Join(got, " ") != want {
		t.Fatalf("main window last: got %q, want %q", strings.Join(got, " "), want)
	}

	got = nil
	var appScope *core.Scope
	app = StartApp(t, func(cx *core.Scope) {
		appScope = cx
		cx.SetMainView(func(cx *core.Scope) core.Node {
			desktop.SetApplicationMenu(cx, choose("main", "mod+r"))
			cx.OnKeyWith("mod+r", core.KeyOptions{YieldsToMenu: true}, func() { got = append(got, "binding") })
			return core.Text{Content: "main"}
		})
	}, mac)
	app.Post(func() { desktop.SetApplicationMenu(appScope, choose("app", "mod+a")) })
	app.Settle()
	app.ChooseMenu("app")
	app.Key("mod+r")
	if want := "app binding"; strings.Join(got, " ") != want {
		t.Fatalf("app surface last: got %q, want %q", strings.Join(got, " "), want)
	}

	got = nil
	app.Post(func() { desktop.SetApplicationMenu(appScope, nil) })
	app.Settle()
	if app.Menu != nil {
		t.Fatalf("after the app surface restored the platform's menu, Menu is %v", app.Menu)
	}
	app.Key("mod+r")
	if want := "binding"; strings.Join(got, " ") != want {
		t.Fatalf("platform's menu last: got %q, want %q", strings.Join(got, " "), want)
	}
}

// The app icon's menu is the app's, the one a surface set last: ChooseDockMenu chooses on that surface, though the surfaces number their items alike, and the menu goes with the window that set it.
func TestDockMenuIsTheApps(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var got []string
	var other *desktop.Window
	var open func()
	app := StartApp(t, func(cx *core.Scope) {
		desktop.SetDockMenu(cx, []desktop.MenuItem{{Label: "New Window", OnSelect: func() { got = append(got, "app") }}})
		cx.SetMainView(func(cx *core.Scope) core.Node {
			desktop.SetApplicationMenu(cx, []desktop.MenuItem{{Label: "File", Items: []desktop.MenuItem{{Label: "New", OnSelect: func() { got = append(got, "menu") }}}}})
			return core.Text{Content: "main", TestID: "main"}
		})
		open = func() {
			other = desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Library"}, func(cx *core.Scope) core.Node {
				desktop.SetDockMenu(cx, []desktop.MenuItem{{Label: "Next Library", OnSelect: func() { got = append(got, "library") }}})
				return core.Text{Content: "library"}
			})
		}
	}, Environment(core.Environment{OS: core.OSMacOS}))
	app.Find("id:main")
	app.ChooseDockMenu("New Window")
	app.Post(open)
	app.Settle()
	if len(app.DockMenu) != 1 || app.DockMenu[0].Label != "Next Library" {
		t.Fatalf("dock menu %+v, want the library window's", app.DockMenu)
	}
	app.ChooseDockMenu("Next Library")
	app.Post(other.Close)
	app.Settle()
	if app.DockMenu != nil {
		t.Fatalf("dock menu %+v after its window closed", app.DockMenu)
	}
	if want := "app library"; strings.Join(got, " ") != want {
		t.Fatalf("got %q, want %q", strings.Join(got, " "), want)
	}
}

// Answering an alert by its place, as the automation does, answers it to the surface that showed it, though the surfaces number their alerts alike.
func TestAnswerAtReachesTheAlertsSurface(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var answers []string
	app := StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			cx.ShowAlert(core.AlertConfig{Title: "Main?", Actions: []core.AlertAction{{Label: "Yes"}}}, func(int) { answers = append(answers, "main") })
			return core.Text{Content: "main"}
		})
		desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100}, func(cx *core.Scope) core.Node {
			cx.ShowAlert(core.AlertConfig{Title: "Other?", Actions: []core.AlertAction{{Label: "Yes"}}}, func(int) { answers = append(answers, "other") })
			return core.Text{Content: "other"}
		})
	}, Environment(core.Environment{OS: core.OSLinux}), PendingAlerts())
	alerts := app.Alerts()
	if len(alerts) != 2 || alerts[0].ID != alerts[1].ID {
		t.Fatalf("alerts %+v, want two numbered alike", alerts)
	}
	want := map[string]string{"Main?": "main", "Other?": "other"}[alerts[1].Title]
	app.answerAt(1, 0)
	if len(answers) != 1 || answers[0] != want {
		t.Fatalf("answering %q reached %v", alerts[1].Title, answers)
	}
}

func TestClosingWindowRemovesOnlyItsPendingAlerts(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var otherWin *desktop.Window
	var answers []string
	app := StartApp(t, func(cx *core.Scope) {
		cx.SetMainView(func(cx *core.Scope) core.Node {
			cx.ShowAlert(core.AlertConfig{Title: "Main?", Actions: []core.AlertAction{{Label: "OK"}}}, func(int) { answers = append(answers, "main") })
			return core.Text{Content: "main"}
		})
		otherWin = desktop.OpenWindow(cx, desktop.WindowOptions{Width: 200, Height: 100, Title: "Other"}, func(cx *core.Scope) core.Node {
			cx.ShowAlert(core.AlertConfig{Title: "Other?", Actions: []core.AlertAction{{Label: "OK"}}}, func(int) { answers = append(answers, "other") })
			return core.Text{Content: "other"}
		})
	}, Environment(core.Environment{OS: core.OSMacOS}), PendingAlerts())
	if len(app.Alerts()) != 2 {
		t.Fatalf("alerts = %+v, want 2", app.Alerts())
	}
	app.Post(otherWin.Close)
	app.Settle()
	if len(app.Alerts()) != 1 || app.Alerts()[0].Title != "Main?" {
		t.Fatalf("alerts after closing Other = %+v, want [Main?]", app.Alerts())
	}
	app.Answer(0)
	if !slices.Equal(answers, []string{"main"}) {
		t.Fatalf("answers = %v, want [main]", answers)
	}
}

func TestWindowConstraintsAreRecorded(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	app := Start(t, func(cx *core.Scope) core.Node {
		desktop.SetWindowConstraints(cx, desktop.WindowConstraints{MinWidth: 240, MaxWidth: 200, NoResize: true})
		return core.View{}
	}, Environment(core.Environment{OS: core.OSMacOS}))
	want := WindowRequest{
		Action:      WindowSetConstraints,
		Constraints: desktop.WindowConstraints{MinWidth: 240, MaxWidth: 240, NoResize: true, NoMaximize: true},
	}
	if !slices.Contains(app.Window, want) {
		t.Fatalf("window requests = %+v, want %+v", app.Window, want)
	}
}

// The window commands a test reads hold where the app lets the pointer through its window.
func TestWindowPointerEventsReachTheWindow(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.View{TestID: "pass", Style: core.Style{Width: core.Pt(100), Height: core.Pt(100)}, OnPress: func(core.PressEvent) { desktop.SetWindowPointerEvents(cx, desktop.WindowPointerPainted) }}
	}, Environment(core.Environment{OS: core.OSMacOS}))
	app.Press("id:pass")
	if n := len(app.Window); n == 0 || app.Window[n-1].Action != WindowSetPointerEvents ||
		app.Window[n-1].PointerEvents != desktop.WindowPointerPainted {
		t.Fatalf("the window was sent %+v", app.Window)
	}
}

// OpenLinks delivers links as the system does: a handler hears them, one that registers later hears those that came before it, and the app routes them where it chooses.
func TestOpenLinksReachTheApp(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	app := Start(t, func(cx *core.Scope) core.Node {
		shown := core.NewSignal(cx, "home")
		desktop.OnOpenLinks(cx, func(links []string) {
			if u, err := url.Parse(links[0]); err == nil && u.Scheme == "umapp" {
				shown.Set(u.Host)
			}
		})
		return core.Text{ContentFunc: shown.Get, TestID: "page"}
	}, Environment(core.Environment{OS: core.OSWindows}))
	app.OpenLinks("umapp://settings/desktop")
	if got := app.Find("id:page").Text; got != "settings" {
		t.Fatalf("page %q after a link, want settings", got)
	}
	app.OpenLinks("https://example.com")
	if got := app.Find("id:page").Text; got != "settings" {
		t.Fatalf("page %q after another scheme's link, want settings", got)
	}
}

func TestDiskSpace(t *testing.T) {
	space := core.DiskSpace{Total: 1 << 41, Available: 1 << 35, Opportunistic: 1 << 33}
	for _, tc := range []struct {
		name string
		opts []Option
		want string
	}{
		{"pinned", []Option{DiskSpace(space, nil)}, fmt.Sprint(space)},
		{"undeclared", []Option{DiskSpace(core.DiskSpace{}, core.ErrNotDeclared)}, core.ErrNotDeclared.Error()},
		{"unavailable", nil, core.ErrDiskSpaceUnavailable.Error()},
	} {
		t.Run(tc.name, func(t *testing.T) {
			app := Start(t, func(cx *core.Scope) core.Node {
				status := core.NewSignal(cx, "waiting")
				cx.DiskSpace(func(space core.DiskSpace, err error) {
					if err != nil {
						status.Set(err.Error())
					} else {
						status.Set(fmt.Sprint(space))
					}
				})
				if status.Get() != "waiting" {
					panic("DiskSpace answered inline")
				}
				return core.Text{ContentFunc: status.Get}
			}, tc.opts...)
			app.Find("text:" + tc.want)
		})
	}
}

func TestUserDirs(t *testing.T) {
	t.Run("temporary", func(t *testing.T) {
		var got []string
		Start(t, func(cx *core.Scope) core.Node {
			for d := desktop.DocumentsDir; d <= desktop.VideosDir; d++ {
				path, err := desktop.UserDir(cx, d)
				if err != nil {
					if runtime.GOOS == "js" && errors.Is(err, core.ErrUserDirUnavailable) {
						continue
					}
					t.Errorf("UserDir(%d): %v", d, err)
				}
				got = append(got, path)
			}
			return core.Text{Content: "ready"}
		})
		home, _ := os.UserHomeDir()
		for _, path := range got {
			if info, err := os.Stat(path); err != nil || !info.IsDir() || !filepath.IsAbs(path) {
				t.Errorf("folder %q is no directory: %v", path, err)
			}
			if home != "" && filepath.Dir(path) == home {
				t.Errorf("folder %q is the user's", path)
			}
		}
	})
	t.Run("pinned", func(t *testing.T) {
		app := Start(t, func(cx *core.Scope) core.Node {
			music, err := desktop.UserDir(cx, desktop.MusicDir)
			_, missing := desktop.UserDir(cx, desktop.VideosDir)
			return core.Text{Content: fmt.Sprint(music, err, errors.Is(missing, core.ErrUserDirUnavailable)), TestID: "dirs"}
		}, UserDirs(map[core.StandardDir]string{core.MusicDir: "/srv/music"}))
		if got := app.Find("id:dirs").Text; got != "/srv/music<nil> true" {
			t.Errorf("pinned folders: %q", got)
		}
	})
}

func TestVerticalBarEdgeOptionAndSetter(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.Text{ContentFunc: func() string {
			return cx.Env().VerticalBarEdge().String() + ":" + string(cx.Env().OS())
		}, TestID: "edge"}
	}, VerticalBarEdge(core.VerticalBarTrailing), Environment(core.Environment{OS: core.OSIOS, Dark: true}))

	if got := app.VerticalBarEdge(); got != core.VerticalBarTrailing {
		t.Fatalf("app.VerticalBarEdge() = %v, want trailing", got)
	}
	if got := app.Find("id:edge").Text; got != "trailing:ios" {
		t.Fatalf("initial text = %q, want trailing:ios", got)
	}
	app.SetVerticalBarEdge(core.VerticalBarLeading)
	if got := app.VerticalBarEdge(); got != core.VerticalBarLeading {
		t.Fatalf("after SetVerticalBarEdge(leading): %v", got)
	}
	if got := app.Find("id:edge").Text; got != "leading:ios" {
		t.Fatalf("updated text = %q, want leading:ios (preserving OS)", got)
	}
	app.SetVerticalBarEdge(core.VerticalBarUnspecified)
	if got := app.VerticalBarEdge(); got != core.VerticalBarUnspecified {
		t.Fatalf("after SetVerticalBarEdge(unspecified): %v", got)
	}
	if got := app.Find("id:edge").Text; got != "unspecified:ios" {
		t.Fatalf("reset text = %q, want unspecified:ios", got)
	}
}

func TestInterfaceOrientationOptionAndSetter(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.Text{ContentFunc: func() string {
			return cx.Env().InterfaceOrientation().String() + ":" + string(cx.Env().OS())
		}, TestID: "orient"}
	}, InterfaceOrientation(core.OrientationLandscapeLeft), Environment(core.Environment{OS: core.OSIOS, Dark: true, InterfaceOrientation: core.OrientationPortrait}))

	if got := app.InterfaceOrientation(); got != core.OrientationLandscapeLeft {
		t.Fatalf("app.InterfaceOrientation() = %v, want landscape-left", got)
	}
	if got := app.Find("id:orient").Text; got != "landscape-left:ios" {
		t.Fatalf("initial text = %q, want landscape-left:ios", got)
	}
	app.SetInterfaceOrientation(core.OrientationLandscapeRight)
	if got := app.InterfaceOrientation(); got != core.OrientationLandscapeRight {
		t.Fatalf("after SetInterfaceOrientation(landscape-right): %v", got)
	}
	if got := app.Find("id:orient").Text; got != "landscape-right:ios" {
		t.Fatalf("updated text = %q, want landscape-right:ios (preserving OS)", got)
	}
	app.SetInterfaceOrientation(core.OrientationPortraitUpsideDown)
	if got := app.Find("id:orient").Text; got != "portrait-upside-down:ios" {
		t.Fatalf("upside-down text = %q, want portrait-upside-down:ios", got)
	}
	app.SetInterfaceOrientation(0)
	if got := app.InterfaceOrientation(); got != 0 {
		t.Fatalf("after SetInterfaceOrientation(0): %v", got)
	}
	if got := app.Find("id:orient").Text; got != "unknown:ios" {
		t.Fatalf("reset text = %q, want unknown:ios", got)
	}
}

func TestAdvanceRespectsPreferredFrameRate(t *testing.T) {
	var frames []time.Time
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.SetPreferredFrameRate(core.FrameRateRange{Preferred: 30})
		var next func(time.Time)
		next = func(at time.Time) {
			frames = append(frames, at)
			cx.RequestAnimationFrame(next)
		}
		cx.RequestAnimationFrame(next)
		return core.View{}
	})
	app.Advance(6 * driver.FrameInterval)
	if len(frames) != 3 {
		t.Fatalf("the app received %d frames, want 3", len(frames))
	}
	for i := 1; i < len(frames); i++ {
		if gap := frames[i].Sub(frames[i-1]); gap != 2*driver.FrameInterval {
			t.Errorf("frame %d followed the previous frame by %s", i, gap)
		}
	}
}

// TestHeadlessScreenInsets checks that the headless backend reports EventScreenInsets for native screens and updates them when the environment's safe area or a host modal's insets change.
func TestHeadlessScreenInsets(t *testing.T) {
	var opaque, transparent, hidden, inModal core.Edges
	env := core.Environment{
		OS:                core.OSIOS,
		SafeArea:          core.Edges{Top: 44, Right: 8, Bottom: 34, Left: 8},
		HeaderHeight:      44,
		LargeHeaderHeight: 96,
	}
	app := Start(t, func(cx *core.Scope) core.Node {
		watch := func(dst *core.Edges) core.Node {
			return core.Func(func(cx *core.Scope) core.Node {
				cx.Effect(func() { *dst = core.Insets(cx) })
				return core.View{}
			})
		}
		return core.View{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
			core.Stack{Style: core.Style{Height: core.Pt(150)}, Children: []core.Node{
				core.Screen{Title: "Opaque", TestID: "opaque", Children: []core.Node{watch(&opaque)}},
			}},
			core.Stack{Style: core.Style{Height: core.Pt(150)}, Children: []core.Node{
				core.Screen{Title: "Clear", TestID: "clear", HeaderTransparent: true, Children: []core.Node{watch(&transparent)}},
			}},
			core.Stack{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
				core.Screen{TestID: "hidden", HeaderHidden: true, Children: []core.Node{watch(&hidden)}},
			}},
			core.Modal{TestID: "sheet", Presentation: core.ModalPageSheet, Animation: core.ModalNone, Children: []core.Node{
				core.Stack{Style: core.Style{FlexGrow: 1}, Children: []core.Node{
					core.Screen{TestID: "modal-screen", HeaderHidden: true, Children: []core.Node{watch(&inModal)}},
				}},
			}},
		}}
	}, Size(390, 844), Environment(env))

	if want := (core.Edges{Top: 0, Right: 8, Bottom: 0, Left: 8}); opaque != want {
		t.Errorf("opaque screen insets = %+v, want %+v", opaque, want)
	}
	if want := (core.Edges{Top: 44, Right: 8, Bottom: 0, Left: 8}); transparent != want {
		t.Errorf("transparent screen insets = %+v, want %+v", transparent, want)
	}
	if want := (core.Edges{Top: 0, Right: 8, Bottom: 34, Left: 8}); hidden != want {
		t.Errorf("bottom hidden-header screen insets = %+v, want %+v", hidden, want)
	}

	// Updating the sheet's presented size and insets updates the screen inside it.
	app.PresentModal("id:sheet", driver.Size{Width: 390, Height: 600}, driver.Edges{Bottom: 20})
	if want := (core.Edges{Bottom: 20}); inModal != want {
		t.Errorf("modal screen insets = %+v, want %+v", inModal, want)
	}

	// Changing the environment's safe area updates screens automatically.
	env.SafeArea.Bottom = 50
	app.SetEnvironment(env)
	if want := (core.Edges{Top: 0, Right: 8, Bottom: 50, Left: 8}); hidden != want {
		t.Errorf("hidden screen insets after safe-area update = %+v, want %+v", hidden, want)
	}
}

// SetFullScreen is recorded with its On and the display it asks for, and every action the core can send has a name (#2258).
func TestWindowRecordsSetFullScreen(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() {
			desktop.SetFullScreen(cx, true, "display-2")
			desktop.SetFullScreen(cx, false)
		})
		return core.View{}
	}, Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	want := []WindowRequest{
		{Action: WindowSetFullScreen, On: true, DisplayID: "display-2"},
		{Action: WindowSetFullScreen},
	}
	if !slices.Equal(app.Window, want) {
		t.Fatalf("window requests = %+v; want %+v", app.Window, want)
	}
	for a := driver.WindowSetTitleBar; a <= driver.WindowSetExcludedFromCapture; a++ {
		if _, ok := windowActions[a]; !ok {
			t.Errorf("driver window action %d has no WindowAction name", a)
		}
	}
}

// SetMaximized is recorded with the state it asks for (#2816).
func TestWindowRecordsSetMaximized(t *testing.T) {
	app := Start(t, func(cx *core.Scope) core.Node {
		cx.Effect(func() {
			desktop.SetMaximized(cx, true)
			desktop.SetMaximized(cx, false)
		})
		return core.View{}
	}, Environment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop}))
	if want := []WindowRequest{{Action: WindowSetMaximized, On: true}, {Action: WindowSetMaximized}}; !slices.Equal(app.Window, want) {
		t.Fatalf("window requests = %+v; want %+v", app.Window, want)
	}
}

// A window opened with a hidden title bar is recorded with its style and height, and the main window with the system's (#2851).
func TestWindowRecordsOpeningTitleBar(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var bar core.Edges
	app := StartApp(t, func(cx *core.Scope) {
		desktop.OpenWindow(cx, desktop.WindowOptions{Title: "arena", TitleBar: desktop.TitleBarHidden, TitleBarHeight: 44},
			func(cx *core.Scope) core.Node {
				bar = desktop.TitleBar(cx)
				return core.View{}
			})
		cx.SetMainView(func(cx *core.Scope) core.Node { return core.View{} })
	}, Environment(core.Environment{OS: core.OSWindows, Idiom: core.IdiomDesktop}))
	if len(app.Opened) != 2 {
		t.Fatalf("opened %+v", app.Opened)
	}
	if arena := app.Opened[0]; arena.Title != "arena" || arena.TitleBar != core.TitleBarHidden || arena.TitleBarHeight != 44 {
		t.Fatalf("the arena opened as %+v", arena)
	}
	if main := app.Opened[1]; main.TitleBar != core.TitleBarDefault || main.TitleBarHeight != 0 {
		t.Fatalf("the main window opened as %+v", main)
	}
	if bar != (core.Edges{Top: 44}) {
		t.Fatalf("the arena mounted reading TitleBar %+v, want its bar's height on top", bar)
	}
}

// FrameAt stamps the waiting frame with the time a display will show it, without moving the clock, and runs nothing when no frame waits (#2256).
func TestFrameAtStampsTheWaitingFrame(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lead  time.Duration
		frame bool
	}{
		{"ahead", driver.FrameInterval, true},
		{"before the clock", -2 * driver.FrameInterval, true},
		{"with none waiting", driver.FrameInterval, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var times []time.Time
			app := Start(t, func(cx *core.Scope) core.Node {
				if tc.frame {
					cx.RequestAnimationFrame(func(at time.Time) { times = append(times, at) })
				}
				return core.View{}
			})
			now := app.Clock.Now()
			stamp := now.Add(tc.lead)
			app.FrameAt(stamp)
			if tc.frame {
				if len(times) != 1 || !times[0].Equal(stamp) {
					t.Fatalf("frames = %v, want one stamped %v", times, stamp)
				}
			} else if len(times) != 0 {
				t.Fatalf("a frame ran with none waiting: %v", times)
			}
			if !app.Clock.Now().Equal(now) {
				t.Fatalf("clock moved to %v, want %v", app.Clock.Now(), now)
			}
		})
	}
}

// A shader view records the images the core sent it, so a test can see which pixel versions reached the platform (#2251).
func TestShaderRecordsImages(t *testing.T) {
	prog, err := core.CompileWGSL("fn shade(uv: vec2f) -> vec4f { return vec4f(uv, 0.0, 1.0); }")
	if err != nil {
		t.Fatal(err)
	}
	src := core.ImageSource{URI: "frame.png", Pixels: image.NewRGBA(image.Rect(0, 0, 2, 2)), Version: 3}
	app := Start(t, func(cx *core.Scope) core.Node {
		return core.Shader{TestID: "shader", Program: prog, Images: []core.ImageSource{src},
			Style: core.Style{Width: core.Pt(64), Height: core.Pt(64)}}
	})
	sh := app.Find("id:shader").Shader
	if sh == nil || len(sh.Images) != 1 {
		t.Fatalf("shader images = %+v", sh)
	}
	if got := sh.Images[0]; got.Version != 3 || got.Pixels == nil || got.URI != "frame.png" {
		t.Fatalf("shader image = %+v, want frame.png at version 3", got)
	}
}

// A shader's recorded images follow ImagesFunc: a new pixel version sends a new shader item with it, and an unchanged version does not (#2251).
func TestShaderImagesFollowImagesFunc(t *testing.T) {
	prog, err := core.CompileWGSL("fn shade(uv: vec2f) -> vec4f { return vec4f(uv, 0.0, 1.0); }")
	if err != nil {
		t.Fatal(err)
	}
	pixels := image.NewRGBA(image.Rect(0, 0, 2, 2))
	var version, other *core.Signal[int]
	app := Start(t, func(cx *core.Scope) core.Node {
		version = core.NewSignal(cx, 1)
		other = core.NewSignal(cx, 0)
		return core.View{Children: []core.Node{
			core.Shader{TestID: "shader", Program: prog, Style: core.Style{Width: core.Pt(64), Height: core.Pt(64)},
				ImagesFunc: func() []core.ImageSource {
					return []core.ImageSource{{URI: "frame", Pixels: pixels, Version: uint64(version.Get())}}
				}},
			core.Text{TestID: "other", ContentFunc: func() string { return fmt.Sprint(other.Get()) }},
		}}
	})
	first := app.Find("id:shader").Shader
	if first == nil || len(first.Images) != 1 || first.Images[0].Version != 1 {
		t.Fatalf("the first commit recorded %+v", first)
	}
	// Another view's change commits the tree without touching the shader's image.
	other.Set(1)
	app.Settle()
	if got := app.Find("id:shader").Shader; got != first {
		t.Fatal("an unchanged image version sent a new shader item")
	}
	version.Set(2)
	app.Settle()
	second := app.Find("id:shader").Shader
	if second == first || len(second.Images) != 1 || second.Images[0].Version != 2 {
		t.Fatalf("a new version recorded %+v, want version 2", second)
	}
}

// A window and a panel opened out of captures are recorded so, SetWindowExcludedFromCapture is recorded with the state it asks for, and CanExcludeWindowsFromCapture follows the environment (#2826).
func TestWindowExcludedFromCaptureIsRecorded(t *testing.T) {
	if Target() != "" {
		t.Skip("checks the headless model")
	}
	var main *core.Scope
	app := StartApp(t, func(cx *core.Scope) {
		desktop.OpenPanel(cx, desktop.PanelOptions{Width: 220, Height: 48, NoActivate: true, ExcludeFromCapture: true},
			func(cx *core.Scope) core.Node { return core.View{} })
		cx.SetMainView(func(cx *core.Scope) core.Node {
			main = cx
			return core.Show{When: func() bool { return desktop.CanExcludeWindowsFromCapture(cx) },
				Then: func(*core.Scope) core.Node { return core.Text{Content: "hidden from recordings"} },
				Else: func(*core.Scope) core.Node { return core.Text{Content: "recorded"} }}
		})
	}, Environment(core.Environment{OS: core.OSLinux, Idiom: core.IdiomDesktop}))
	if len(app.Opened) != 2 {
		t.Fatalf("opened %+v", app.Opened)
	}
	if hud := app.Opened[0]; hud.Kind != SurfacePanel || !hud.ExcludeFromCapture {
		t.Fatalf("the HUD opened as %+v", hud)
	}
	if w := app.Opened[1]; w.ExcludeFromCapture {
		t.Fatalf("the main window opened as %+v", w)
	}
	app.Find("text:recorded")
	app.SetEnvironment(core.Environment{OS: core.OSMacOS, Idiom: core.IdiomDesktop, CanExcludeFromCapture: true})
	app.Find("text:hidden from recordings")
	desktop.SetWindowExcludedFromCapture(main, true)
	desktop.SetWindowExcludedFromCapture(main, false)
	app.Settle()
	want := []WindowRequest{{Action: WindowSetExcludedFromCapture, On: true}, {Action: WindowSetExcludedFromCapture}}
	if !slices.Equal(app.Window, want) {
		t.Fatalf("the main window was sent %+v; want %+v", app.Window, want)
	}
}

// WindowBackground is the color the default title bar takes, following the top of the content, and stays out of the app's window requests; TitleBarSystem is recorded as the app asked (#2852).
func TestWindowBackgroundFollowsContent(t *testing.T) {
	var dark *core.Signal[bool]
	var scope *core.Scope
	app := Start(t, func(cx *core.Scope) core.Node {
		scope, dark = cx, core.NewSignal(cx, false)
		return core.View{StyleFunc: func() core.Style {
			bg := core.RGB(0xf6f6f6)
			if dark.Get() {
				bg = core.RGB(0x1e2030)
			}
			return core.Style{FlexGrow: 1, Background: bg}
		}, Children: []core.Node{core.Text{Content: "content"}}}
	})
	app.Find("text:content")
	if app.WindowBackground != core.RGB(0xf6f6f6) {
		t.Fatalf("WindowBackground = %08x", uint32(app.WindowBackground))
	}
	dark.Set(true)
	app.Settle()
	if app.WindowBackground != core.RGB(0x1e2030) {
		t.Fatalf("WindowBackground after the change = %08x", uint32(app.WindowBackground))
	}
	desktop.SetTitleBar(scope, desktop.TitleBarSystem, 0)
	app.Settle()
	if want := []WindowRequest{{Action: WindowSetTitleBar, TitleBar: desktop.TitleBarSystem}}; !slices.Equal(app.Window, want) {
		t.Fatalf("window requests = %+v; want %+v", app.Window, want)
	}
}

// Locale, Idiom and VerticalBarEdge change their part of the environment alone: the rest stays the default, drawings included, or the Environment option's in either order.
func TestLocaleOptionChangesOnlyTheLocale(t *testing.T) {
	root := func(cx *core.Scope) core.Node {
		return core.Text{TestID: "env", ContentFunc: func() string {
			e := cx.Env()
			return fmt.Sprintf("locale=%q dark=%v drawings=%v", e.Locale(), e.Dark(), e.CanRenderDrawings())
		}}
	}
	read := func(opts ...Option) string { return Start(t, root, opts...).Find("id:env").Text }
	drawings := canRenderDrawings()
	if got, want := read(Locale("zh-CN")), fmt.Sprintf(`locale="zh-CN" dark=false drawings=%v`, drawings); got != want {
		t.Errorf("with Locale = %s, want %s", got, want)
	}
	for _, opt := range []Option{Idiom(core.IdiomDesktop), VerticalBarEdge(core.VerticalBarTrailing), InterfaceOrientation(core.OrientationPortrait)} {
		if got, want := read(opt), fmt.Sprintf(`locale="" dark=false drawings=%v`, drawings); got != want {
			t.Errorf("with another part's option = %s, want %s", got, want)
		}
	}
	env := Environment(core.Environment{Dark: true, Locale: "fr-FR"})
	want := `locale="ja-JP" dark=true drawings=false`
	if got := read(env, Locale("ja-JP")); got != want {
		t.Errorf("Environment then Locale = %s, want %s", got, want)
	}
	if got := read(Locale("ja-JP"), env); got != want {
		t.Errorf("Locale then Environment = %s, want %s", got, want)
	}
	if got, want := read(env), `locale="fr-FR" dark=true drawings=false`; got != want {
		t.Errorf("Environment reused after Locale = %s, want %s", got, want)
	}
}

func TestStartRemovesAppDataDirAfterSubtestCleanup(t *testing.T) {
	var (
		dataDir  string
		writeErr error
		cleaned  bool
	)
	t.Run("subtest", func(t *testing.T) {
		app := Start(t, func(cx *core.Scope) core.Node {
			dataDir = cx.DataDir()
			cx.Cleanup(func() {
				cleaned = true
				if dataDir != "" {
					writeErr = os.WriteFile(filepath.Join(dataDir, "shutdown.txt"), []byte("ok"), 0o600)
				}
			})
			return core.Text{Content: "hello"}
		})
		app.Settle()
	})
	if !cleaned {
		t.Fatal("app cleanup did not run when subtest finished")
	}
	if writeErr != nil {
		t.Fatalf("writing DataDir during shutdown failed: %v", writeErr)
	}
	if dataDir == "" {
		return
	}
	if _, err := os.Stat(dataDir); !os.IsNotExist(err) {
		t.Fatalf("DataDir %q still exists after subtest cleanup: %v", dataDir, err)
	}
	parent := filepath.Dir(dataDir)
	if strings.HasPrefix(filepath.Base(parent), "nsgo-test-") {
		if _, err := os.Stat(parent); !os.IsNotExist(err) {
			t.Fatalf("nsgo-test directory %q still exists after subtest cleanup: %v", parent, err)
		}
	}
}
