package engine

import (
	"os"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/testhost"
)

// TestPin is the environment a test pins over the platform's, which it
// may change while the app runs.
type TestPin struct {
	mu    sync.Mutex
	value testhost.EnvironmentPin
}

// Set replaces the test's environment overrides.
func (p *TestPin) Set(value testhost.EnvironmentPin) {
	p.mu.Lock()
	p.value = value
	p.mu.Unlock()
}

// Apply overlays the test's current overrides on the platform's environment.
func (p *TestPin) Apply(env driver.Environment) driver.Environment {
	p.mu.Lock()
	defer p.mu.Unlock()
	return testhost.Pin(env, p.value)
}

// UseTest sets what a test host opens an app with over o: the test's size,
// storage and observers, pin's environment over the platform's, and data
// and cache directories of its own, so a test never sees the app's.
func (o *Options) UseTest(t testhost.Options, pin *TestPin) {
	o.CheckCommits = t.CheckCommits
	o.TestCleanup = t.Cleanup
	o.Updater = driver.UpdaterState{Managed: driver.UpdateManaged(t.Updater.Managed), Store: t.Updater.Store, NativePreferences: t.Updater.NativePreferences,
		AutomaticChecks: t.Updater.AutomaticChecks, AutomaticDownloads: t.Updater.AutomaticDownloads, Channel: t.Updater.Channel, Available: t.Updater.Available, Notes: t.Updater.Notes,
		LastCheck: t.Updater.LastCheck, CheckInterval: t.Updater.CheckInterval}
	if t.Size.Width > 0 && t.Size.Height > 0 {
		// A geometry measured at the surface's size is not the test's.
		o.Size, o.Geometry = t.Size, driver.Geometry{}
	}
	o.Observe, o.Event, o.FrameRate = t.Observe, t.Event, t.FrameRate
	o.TakePhoto, o.ScanCode = t.TakePhoto, t.ScanCode
	o.Answer = t.Answer
	o.DiskSpace = &t.DiskSpace
	o.LogPerf = t.FPS
	o.PerfMark = t.PerfMark
	// The machine's clipboard is never the test's, and its clock is.
	o.Clipboard = &driver.MemoryClipboard{}
	if t.Clock != nil {
		o.Clock = t.Clock
	}
	o.TransitionEnds = t.TransitionEnds
	o.StepFrame = t.StepFrame
	pin.Set(t.Environment)
	o.Pin = func(env driver.Environment) driver.Environment {
		env = pin.Apply(env)
		env.ClipboardItems = true
		return env
	}
	o.Storage = t.Storage
	// Nor is its keychain.
	o.Secrets = t.Secrets
	if o.Secrets == nil {
		o.Secrets = &driver.MemorySecrets{}
	}
	o.Host.Channel = t.Host
	dir, err := os.MkdirTemp("", "nsgo-test-")
	if err == nil {
		o.TestTempDir = dir
		o.DataDir, o.CacheDir, o.LogsDir, o.ConfigDir = dir+"/data", dir+"/cache", dir+"/logs", dir+"/config"
		if t.Cleanup != nil {
			// Registered before engine.Start adds its own close cleanup so
			// LIFO cleanup runs removal after the engine exits, and still
			// cleans up if platform setup fails before engine.Start.
			t.Cleanup(func() { _ = os.RemoveAll(dir) })
		}
	} else {
		o.TestTempDir = ""
		o.DataDir, o.CacheDir, o.LogsDir, o.ConfigDir = "", "", "", ""
	}
	// Nor are the user's folders.
	dirs := t.UserDirs
	if dirs == nil && err == nil {
		dirs = testhost.MakeUserDirs(dir + "/user")
	}
	o.UserDir = func(d core.StandardDir) string { return dirs[d] }
}
