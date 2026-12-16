package core

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// ErrAudioOutputUnsupported is audio.ErrUnsupported, returned where the platform has no pull PCM output.
var ErrAudioOutputUnsupported = driver.ErrAudioOutputUnsupported

// ErrAudioNoDevice is audio.ErrNoDevice, returned when an output device ID is not listed by AudioOutputDevices.
var ErrAudioNoDevice = driver.ErrAudioNoDevice

// ErrAudioRouteUnsupported is audio.ErrRouteUnsupported, returned where the platform has no mobile voice-call output route controls.
var ErrAudioRouteUnsupported = driver.ErrAudioRouteUnsupported

// AudioOutputDevice is an audio output device the system can play to: the core's part of audio.OutputDevice, which apps use.
type AudioOutputDevice struct {
	ID      string
	Name    string
	Default bool
}

// AudioOutputRoute selects the preferred voice-call audio output route on mobile platforms: the core's part of audio.OutputRoute, which apps use.
type AudioOutputRoute uint8

const (
	// AudioOutputRouteDefault is audio.OutputRouteDefault: let the system choose the voice-call route.
	AudioOutputRouteDefault AudioOutputRoute = iota
	// AudioOutputRouteSpeaker is audio.OutputRouteSpeaker: route voice-call audio to the loudspeaker.
	AudioOutputRouteSpeaker
	// AudioOutputRouteEarpiece is audio.OutputRouteEarpiece: route voice-call audio to the earpiece/receiver.
	AudioOutputRouteEarpiece
	// AudioOutputRouteBluetooth is audio.OutputRouteBluetooth: prefer a connected Bluetooth communication headset.
	AudioOutputRouteBluetooth
)

// String returns "default", "speaker", "earpiece", or "bluetooth".
func (r AudioOutputRoute) String() string {
	switch r {
	case AudioOutputRouteSpeaker:
		return "speaker"
	case AudioOutputRouteEarpiece:
		return "earpiece"
	case AudioOutputRouteBluetooth:
		return "bluetooth"
	}
	return "default"
}

// AudioOutputConfig is the core's part of audio.OutputConfig.
type AudioOutputConfig struct {
	// SampleRate is the client's sample rate in hertz. Channels is 1 or 2.
	SampleRate, Channels int
	// Latency is a buffer duration hint. A zero value chooses the device's defaults.
	Latency time.Duration
	// Device is the ID of the output device from audio.OutputDevices; empty uses the system's default output. Platforms that do not support per-stream output device selection return audio.ErrNoDevice for a non-empty ID.
	Device string
	// Session sets the platform audio session policy while the output plays (default Ambient on iOS; AudioSessionPlayback for background playback, AudioSessionMixWithOthers to mix, AudioSessionVoiceChat for bidirectional voice calls).
	Session AudioSession
	// Render fills interleaved Float32 samples in [-1, 1] and returns the number of frames written. It runs on the audio thread, never concurrently with itself. It must not block, allocate, use the graph or call Output methods. The buffer belongs to the callback. If Render returns fewer frames, the remainder is silent and the output counts one underrun.
	Render func(buf []float32) int
	// OnInterrupt reports a paused output after an interruption, route change or device error. It runs on the engine goroutine. Start resumes output.
	OnInterrupt func(error)
}

// audioOutputSet holds the live pull PCM outputs owned by one scope so Close
// can detach from any goroutine without mutating Scope.cleanups.
type audioOutputSet struct {
	mu      sync.Mutex
	outputs map[*AudioOutput]struct{}
}

func (s *audioOutputSet) add(o *AudioOutput) {
	s.mu.Lock()
	if s.outputs == nil {
		s.outputs = map[*AudioOutput]struct{}{}
	}
	s.outputs[o] = struct{}{}
	s.mu.Unlock()
}

func (s *audioOutputSet) remove(o *AudioOutput) {
	s.mu.Lock()
	delete(s.outputs, o)
	if len(s.outputs) == 0 {
		s.outputs = nil
	}
	s.mu.Unlock()
}

func (s *audioOutputSet) closeAll() {
	s.mu.Lock()
	outputs := s.outputs
	s.outputs = nil
	s.mu.Unlock()
	for o := range outputs {
		o.Close()
	}
}

func (st *audioState) registerOutput(owner *Scope, o *AudioOutput) {
	if owner.closing() {
		o.Close()
		return
	}
	if st.outputSets == nil {
		st.outputSets = map[*Scope]*audioOutputSet{}
	}
	set := st.outputSets[owner]
	if set == nil {
		set = &audioOutputSet{}
		st.outputSets[owner] = set
		cl := owner.addCleanup(func() {
			if st.outputSets[owner] == set {
				delete(st.outputSets, owner)
			}
			set.closeAll()
		})
		owner.annotateCleanup(cl, "audio-output")
	}
	o.set.Store(set)
	set.add(o)
}

// AudioOutput is the core's part of audio.Output. The scope that opened it closes it on disposal.
type AudioOutput struct {
	backend   driver.AudioOutput
	closed    atomic.Bool
	closeOnce sync.Once
	set       atomic.Pointer[audioOutputSet]
}

// NewAudioOutput opens a paused PCM stream for audio.NewOutput.
func (cx *Scope) NewAudioOutput(conf AudioOutputConfig) (*AudioOutput, error) {
	var empty AudioSource
	if _, err := audioRefusal(cx, &empty); err != nil {
		return nil, err
	}
	t := cx.tree()
	if t == nil {
		return nil, ErrAudioOutputUnsupported
	}
	factory, ok := t.text.(driver.AudioOutputFactory)
	if !ok {
		return nil, ErrAudioOutputUnsupported
	}
	if conf.SampleRate <= 0 || conf.Channels < 1 || conf.Channels > 2 || conf.Render == nil || conf.Latency < 0 {
		return nil, audioFail(AudioNotSupported, "PCM output requires a positive sample rate, one or two channels, a render callback and nonnegative latency")
	}
	owner := cx.current()
	o := &AudioOutput{}
	var interrupt func(error)
	if conf.OnInterrupt != nil {
		onInterrupt := conf.OnInterrupt
		interrupt = func(err error) {
			owner.Post(func() {
				if !o.closed.Load() {
					onInterrupt(err)
				}
			})
		}
	}
	render := conf.Render
	if conf.Channels == 2 {
		st := cx.rt.audioState()
		orig := conf.Render
		render = func(buf []float32) int {
			n := orig(buf)
			if st.mono.Load() {
				limit := min(n*2, len(buf))
				for i := 0; i+1 < limit; i += 2 {
					m := 0.5 * (buf[i] + buf[i+1])
					buf[i], buf[i+1] = m, m
				}
			}
			return n
		}
	}
	enableService(t, driver.AudioEnabler.EnableAudio)
	backend, err := factory.OpenAudioOutput(driver.AudioOutputConfig{
		SampleRate: conf.SampleRate, Channels: conf.Channels, Latency: conf.Latency,
		Device: conf.Device, Session: conf.Session, Render: render, Interrupt: interrupt,
	})
	if err != nil {
		return nil, err
	}
	o.backend = backend
	cx.rt.audioState().registerOutput(owner, o)
	return o, nil
}

// Start starts or resumes the output. It returns an error if the device cannot start.
func (o *AudioOutput) Start() error {
	if o.closed.Load() {
		return errors.New("nsgo: audio: PCM output is closed")
	}
	return o.backend.Start()
}

// Pause stops rendering until Start.
func (o *AudioOutput) Pause() { o.backend.Pause() }

// Close stops rendering and releases the output. Calling it again has no effect.
func (o *AudioOutput) Close() {
	if o == nil {
		return
	}
	if set := o.set.Swap(nil); set != nil {
		set.remove(o)
	}
	o.closed.Store(true)
	o.closeOnce.Do(func() {
		o.backend.Close()
	})
}

// Flush discards frames the renderer produced that have not reached the device and reports how many were discarded. Position never counts the discarded frames.
func (o *AudioOutput) Flush() int { return o.backend.Flush() }

// Position returns the monotonic number of frames that reached the device and the corresponding host time. The time is zero before the first frame.
func (o *AudioOutput) Position() (frames int64, at time.Time) { return o.backend.Position() }

// Latency reports the buffer latency the backend is using, or zero before it renders.
func (o *AudioOutput) Latency() time.Duration { return o.backend.Latency() }

// Underruns counts callbacks whose Render filled fewer frames than requested.
func (o *AudioOutput) Underruns() int { return o.backend.Underruns() }

// AudioOutputDevices is the core's part of audio.OutputDevices, which apps use: it lists the available audio output devices on platforms that support output device enumeration, and tracks device changes reactively when read inside an Effect or Memo.
func (cx *Scope) AudioOutputDevices() []AudioOutputDevice {
	if cx == nil || cx.rt == nil || cx.denied(serviceAudio, "") {
		return nil
	}
	cx.observeAudio()
	st := cx.rt.audioState()
	st.enableOutputDeviceReader()
	_ = st.outputDevicesRev.Get()
	return st.snapshotOutputDevices(cx.tree())
}

// OnAudioOutputDevicesChange is the core's part of audio.OnOutputDevicesChange, which apps use: fn runs on the engine's goroutine while cx lives whenever the system's output devices or default output change.
func (cx *Scope) OnAudioOutputDevicesChange(fn func([]AudioOutputDevice)) {
	if fn == nil || cx == nil || cx.Disposed() || cx.denied(serviceAudio, "") {
		return
	}
	cx.observeAudio()
	st := cx.rt.audioState()
	st.enableOutputDeviceReader()
	h := &audioOutputDevicesHandler{owner: cx, fn: fn}
	st.outputDeviceHandlers = append(st.outputDeviceHandlers, h)
	cx.addCleanup(func() {
		st.outputDeviceHandlers = slices.DeleteFunc(st.outputDeviceHandlers, func(e *audioOutputDevicesHandler) bool { return e == h })
	})
}

// SetAudioOutputDevice is the core's part of audio.SetOutputDevice, which apps use: it selects the preferred output device ID for the engine's sounds and players ("" resets to the system default). Unknown IDs fail with ErrAudioNoDevice.
func (cx *Scope) SetAudioOutputDevice(deviceID string) error {
	if cx == nil || cx.rt == nil || cx.denied(serviceAudio, "") {
		return audioFail(AudioNotAllowed, "audio output device selection is not allowed")
	}
	t := cx.tree()
	if t == nil || !Untracked(cx, cx.Env().CanPlayAudio) {
		return AudioUnavailable
	}
	st := cx.rt.audioState()
	st.enableOutputDeviceReader()
	if deviceID != "" {
		devices := st.snapshotOutputDevices(t)
		if !slices.ContainsFunc(devices, func(d AudioOutputDevice) bool { return d.ID == deviceID }) {
			return ErrAudioNoDevice
		}
	}
	st.outputDevice = deviceID
	st.sendOutputDevice(t, deviceID)
	for other, sent := range st.outputDeviceTrees {
		if sent != deviceID {
			st.sendOutputDevice(other, deviceID)
		}
	}
	return nil
}

// SetAudioOutputRoute is the core's part of audio.SetOutputRoute, which apps use: it selects the preferred mobile voice-call output route (default, speaker, earpiece, or Bluetooth) on iOS and Android, returning ErrAudioRouteUnsupported elsewhere.
func (cx *Scope) SetAudioOutputRoute(route AudioOutputRoute) error {
	if cx == nil || cx.rt == nil || cx.denied(serviceAudio, "") {
		return audioFail(AudioNotAllowed, "audio output route control is not allowed")
	}
	t := cx.tree()
	if t == nil {
		return ErrAudioRouteUnsupported
	}
	ctrl, ok := t.text.(driver.AudioRouteController)
	if !ok {
		ctrl, ok = unwrapPlatform(t.text).(driver.AudioRouteController)
	}
	if !ok {
		return ErrAudioRouteUnsupported
	}
	enableService(t, driver.AudioEnabler.EnableAudio)
	return ctrl.SetAudioOutputRoute(driver.AudioOutputRoute(route))
}

func fromDriverOutputDevices(in []driver.AudioOutputDevice) []AudioOutputDevice {
	if len(in) == 0 {
		return nil
	}
	out := make([]AudioOutputDevice, len(in))
	for i, d := range in {
		out[i] = AudioOutputDevice{ID: d.ID, Name: d.Name, Default: d.Default}
	}
	return out
}

func (st *audioState) enableOutputDeviceReader() {
	if st.readOutputDevices != nil {
		return
	}
	st.readOutputDevices = func(t *Tree) []AudioOutputDevice {
		if t != nil {
			provider, ok := t.text.(driver.AudioDeviceProvider)
			if !ok {
				provider, ok = unwrapPlatform(t.text).(driver.AudioDeviceProvider)
			}
			if ok {
				if list := provider.AudioOutputDevices(); list != nil || !st.hasPushedDevices {
					return fromDriverOutputDevices(list)
				}
			}
		}
		if st.hasPushedDevices {
			return slices.Clone(st.pushedOutputDevices)
		}
		return nil
	}
}

func (st *audioState) snapshotOutputDevices(t *Tree) []AudioOutputDevice {
	if st.readOutputDevices != nil {
		return st.readOutputDevices(t)
	}
	if st.hasPushedDevices {
		return slices.Clone(st.pushedOutputDevices)
	}
	return nil
}

func (st *audioState) handleOutputDevicesChanged(pushed []driver.AudioOutputDevice) {
	if pushed != nil {
		st.pushedOutputDevices = fromDriverOutputDevices(pushed)
		st.hasPushedDevices = true
	}
	devices := st.snapshotOutputDevices(st.rt.tree)
	// Backends report any HAL device change, such as macOS voice processing adding a hidden aggregate device, even when the output list stays the same.
	if st.rt.tree != nil && st.hasLastOutputDevices && slices.Equal(devices, st.lastOutputDevices) {
		return
	}
	st.lastOutputDevices, st.hasLastOutputDevices = devices, st.rt.tree != nil
	st.outputDevicesRev.Set(st.outputDevicesRev.GetUntracked() + 1)
	if st.rt.tree == nil || len(st.outputDeviceHandlers) == 0 {
		return
	}
	for _, h := range slices.Clone(st.outputDeviceHandlers) {
		if !h.owner.Disposed() {
			list := slices.Clone(devices)
			st.rt.tree.within(h.owner, func() { h.fn(list) })
		}
	}
}

func (st *audioState) syncOutputDevice(t *Tree) {
	if t == nil || t.root.Disposed() {
		return
	}
	sent, ok := st.outputDeviceTrees[t]
	if !ok {
		if st.outputDeviceTrees == nil {
			st.outputDeviceTrees = map[*Tree]string{}
		}
		st.outputDeviceTrees[t] = ""
		t.root.addCleanup(func() { delete(st.outputDeviceTrees, t) })
	}
	if st.outputDevice != sent {
		st.sendOutputDevice(t, st.outputDevice)
	}
}

func (st *audioState) sendOutputDevice(t *Tree, deviceID string) {
	if t == nil || t.root.Disposed() {
		return
	}
	if st.outputDeviceTrees == nil {
		st.outputDeviceTrees = map[*Tree]string{}
	}
	if _, ok := st.outputDeviceTrees[t]; !ok {
		t.root.addCleanup(func() { delete(st.outputDeviceTrees, t) })
	}
	enableService(t, driver.AudioEnabler.EnableAudio)
	st.outputDeviceTrees[t] = deviceID
	t.sendAudio(0, driver.AudioRequest{Command: driver.AudioSetOutputDevice, Device: deviceID})
}
