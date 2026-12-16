package audio_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/nsgo-dev/nsgo/audio"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/nsgotest"
)

type denyAudioAccess struct{}

func (denyAudioAccess) Allows(core.AccessRequest) bool { return false }
func (denyAudioAccess) WebHosts() []string             { return nil }

func TestNewOutputUnsupportedHeadless(t *testing.T) {
	var err error
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		_, err = audio.NewOutput(cx, audio.OutputConfig{
			SampleRate: 48000,
			Channels:   2,
			Render:     func([]float32) int { return 0 },
		})
		return core.View{}
	}, playsAudio)
	if !errors.Is(err, audio.ErrUnsupported) {
		t.Fatalf("NewOutput headless = %v, want ErrUnsupported", err)
	}
}

func TestNewOutputRefusedWithoutAudioAccess(t *testing.T) {
	var err error
	nsgotest.Start(t, func(cx *core.Scope) core.Node {
		child := cx.Child()
		child.ProvideAccess(denyAudioAccess{})
		_, err = audio.NewOutput(child, audio.OutputConfig{
			SampleRate: 48000,
			Channels:   2,
			Render:     func([]float32) int { return 0 },
		})
		return core.View{}
	}, playsAudio)
	if !errors.Is(err, audio.NotAllowed) {
		t.Fatalf("NewOutput without AccessAudio = %v, want NotAllowed", err)
	}
}

func TestOutputDevicesAndSelection(t *testing.T) {
	var root *core.Scope
	var seen [][]audio.OutputDevice
	var reactiveRuns int
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		audio.OnOutputDevicesChange(cx, func(list []audio.OutputDevice) {
			seen = append(seen, list)
		})
		cx.Effect(func() {
			_ = audio.OutputDevices(cx)
			reactiveRuns++
		})
		return core.View{}
	}, playsAudio)

	initial := []audio.OutputDevice{
		{ID: "speakers", Name: "Built-in Speakers", Default: true},
		{ID: "headphones", Name: "Studio Headphones"},
	}
	app.SetAudioOutputDevices(initial)
	if len(seen) != 1 || !slices.Equal(seen[0], initial) {
		t.Fatalf("OnOutputDevicesChange = %+v, want %+v", seen, initial)
	}
	if reactiveRuns < 2 {
		t.Fatalf("reactive OutputDevices effect ran %d times, want >= 2", reactiveRuns)
	}

	runs := reactiveRuns
	app.SetAudioOutputDevices(slices.Clone(initial))
	if len(seen) != 1 || reactiveRuns != runs {
		t.Fatalf("unchanged device list woke readers: handler calls %d, effect runs %d, want 1 and %d", len(seen), reactiveRuns, runs)
	}

	var setErr, badErr, resetErr error
	app.PostTest(func() {
		got := audio.OutputDevices(root)
		if !slices.Equal(got, initial) {
			t.Errorf("OutputDevices = %+v, want %+v", got, initial)
		}
		setErr = audio.SetOutputDevice(root, "headphones")
		badErr = audio.SetOutputDevice(root, "missing-device")
	})
	app.Settle()
	if setErr != nil {
		t.Fatalf("SetOutputDevice(headphones) = %v", setErr)
	}
	if app.AudioOutputDevice != "headphones" {
		t.Fatalf("AudioOutputDevice = %q, want headphones", app.AudioOutputDevice)
	}
	if !errors.Is(badErr, audio.ErrNoDevice) {
		t.Fatalf("SetOutputDevice(missing) = %v, want ErrNoDevice", badErr)
	}

	app.PostTest(func() {
		resetErr = audio.SetOutputDevice(root, "")
	})
	app.Settle()
	if resetErr != nil || app.AudioOutputDevice != "" {
		t.Fatalf("reset output device: err=%v device=%q", resetErr, app.AudioOutputDevice)
	}
}

func TestOutputRouteControls(t *testing.T) {
	var root *core.Scope
	app := nsgotest.Start(t, func(cx *core.Scope) core.Node {
		root = cx
		return core.View{}
	}, playsAudio)

	for _, route := range []audio.OutputRoute{
		audio.OutputRouteSpeaker,
		audio.OutputRouteEarpiece,
		audio.OutputRouteBluetooth,
		audio.OutputRouteDefault,
	} {
		var err error
		app.PostTest(func() { err = audio.SetOutputRoute(root, route) })
		app.Settle()
		if err != nil {
			t.Fatalf("SetOutputRoute(%v) = %v", route, err)
		}
		if app.AudioOutputRoute != route {
			t.Fatalf("AudioOutputRoute = %v, want %v", app.AudioOutputRoute, route)
		}
	}

	app.AudioRouteUnsupported = true
	var unsupportedErr error
	app.PostTest(func() { unsupportedErr = audio.SetOutputRoute(root, audio.OutputRouteSpeaker) })
	app.Settle()
	if !errors.Is(unsupportedErr, audio.ErrRouteUnsupported) {
		t.Fatalf("SetOutputRoute when unsupported = %v, want ErrRouteUnsupported", unsupportedErr)
	}
}
