package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/filelock"
	"github.com/nsgo-dev/nsgo/internal/logging"
)

// AppDirs returns app id's data, cache and logs directories on this system: Application Support, Caches and, on macOS, Logs in Library on Apple platforms, %APPDATA%, %LOCALAPPDATA% and its Logs on Windows, XDG_DATA_HOME, XDG_CACHE_HOME and XDG_STATE_HOME on Linux, each ignored where it is relative, as the XDG Base Directory specification has it, each with a directory named by id, or "default" when id names no directory. Android's runtime supplies the app's data and cache directories. On iOS, watchOS and Android, logs go in the data directory. All are "" on the web.
func AppDirs(id string) (data, cache, logs string) {
	return appDirs(runtime.GOOS, id, os.Getenv)
}

// AppGroupDirs returns an iOS app's directories with persistent data and
// logs in the App Group container shared with its App Clip. The cache
// stays in the bundle's sandbox, so purging it cannot discard shared data.
func AppGroupDirs(id, container string) (data, cache, logs string) {
	_, cache, _ = AppDirs(id)
	data = filepath.Join(container, "Library", "Application Support", "NSGo")
	return data, cache, filepath.Join(data, "logs")
}

func appDirs(goos, id string, env func(string) string) (data, cache, logs string) {
	home := env("HOME")
	under := func(dir, rest string) string {
		if dir == "" {
			return ""
		}
		return filepath.Join(dir, rest)
	}
	switch goos {
	case "android":
		data, cache = env("NSGO_DATA_DIR"), env("NSGO_CACHE_DIR")
		return data, cache, under(data, "logs")
	case "js":
		return "", "", ""
	case "darwin", "ios":
		data, cache = under(home, "Library/Application Support"), under(home, "Library/Caches")
		if goos == "darwin" {
			logs = under(home, "Library/Logs")
		}
	case "windows":
		data, cache = env("APPDATA"), env("LOCALAPPDATA")
	default:
		// The XDG Base Directory specification has a relative path, which would follow the directory the app starts in, ignored, as is a relative HOME.
		home = absolutePOSIX(home)
		data, cache, logs = absolutePOSIX(env("XDG_DATA_HOME")), absolutePOSIX(env("XDG_CACHE_HOME")), absolutePOSIX(env("XDG_STATE_HOME"))
		if data == "" {
			data = under(home, ".local/share")
		}
		if cache == "" {
			cache = under(home, ".cache")
		}
		if logs == "" {
			logs = under(home, ".local/state")
		}
	}
	name := appDirName(id)
	data, cache, logs = under(data, name), under(cache, name), under(logs, name)
	switch goos {
	case "windows":
		// Local, not roaming: logs stay on the machine that wrote them.
		logs = under(cache, "Logs")
	case "ios":
		// Not under Caches, which the system purges.
		logs = under(data, "logs")
	}
	return data, cache, logs
}

// absolutePOSIX is path, or "" where it is not an absolute POSIX path.
// Using POSIX rules rather than filepath.IsAbs keeps appDirs("linux", ...)
// independent of the host OS when tested on Windows.
func absolutePOSIX(path string) string {
	if !strings.HasPrefix(path, "/") {
		return ""
	}
	return path
}

// appDirName is the directory of app id: the id, or "default" for an id
// that is empty or would leave the directory it is joined to.
func appDirName(id string) string {
	if id == "" || id == "." || id == ".." || strings.ContainsAny(id, "/\\\x00") {
		return "default"
	}
	return id
}

// NewStorage returns a store kept by backend, for platforms that keep the
// app's entries themselves, such as in the browser's localStorage.
func NewStorage(backend driver.StorageBackend) *core.Store {
	return NewStorageWithQuota(backend, 0)
}

// NewStorageWithQuota is NewStorage with an app quota in bytes.
func NewStorageWithQuota(backend driver.StorageBackend, quota int) *core.Store {
	if backend == nil {
		return core.NewStoreWithQuota(nil, quota)
	}
	return core.NewStoreWithQuota(storageBackend{backend}, quota)
}

// storageBackend adapts the platform's private persistence messages to the
// host-facing contract core owns.
type storageBackend struct {
	driver.StorageBackend
}

func (b storageBackend) Write(c core.StorageChange) {
	_ = b.WriteErr(c)
}

func (b storageBackend) WriteErr(c core.StorageChange) error {
	var op driver.StorageOp
	switch c.Op {
	case core.StorageSet:
		op = driver.StorageSet
	case core.StorageRemove:
		op = driver.StorageRemove
	case core.StorageClear:
		op = driver.StorageClear
	default:
		return nil
	}
	change := driver.StorageChange{Op: op, Key: c.Key, Value: c.Value}
	if checked, ok := b.StorageBackend.(driver.StorageBackendWithErrors); ok {
		return checked.WriteErr(change)
	}
	b.StorageBackend.Write(change)
	return nil
}

// OpenFileStorage returns the store kept in dir/storage.json: the one
// already open in this process, so every engine of the app shares it, or
// a new one. The directory is made on the first write.
func OpenFileStorage(dir string) *core.Store {
	path := filepath.Join(dir, "storage.json")
	openMu.Lock()
	defer openMu.Unlock()
	if s := open[path]; s != nil {
		return s
	}
	f := &fileStorage{path: path}
	s := NewStorage(f)
	open[path] = s
	files = append(files, f)
	return s
}

var (
	openMu sync.Mutex
	open   = map[string]*core.Store{}
	files  []*fileStorage
)

// SyncStorage waits until every change made so far to the stores
// OpenFileStorage returned is written. Platforms call it as the process
// ends, which would otherwise cut an in-flight write short.
func SyncStorage() {
	openMu.Lock()
	all := slices.Clone(files)
	openMu.Unlock()
	for _, f := range all {
		f.mu.Lock()
		f.mu.Unlock()
	}
}

// fileStorage keeps the entries as one JSON object, written atomically under a
// cross-process advisory lock on storage.json.lock. Each write reloads the
// latest on-disk file under the lock and applies its single change so
// concurrent processes mutating disjoint keys do not clobber each other.
type fileStorage struct {
	path string
	mu   sync.Mutex
}

var _ driver.StorageBackendWithErrors = (*fileStorage)(nil)

func (f *fileStorage) lockPath() string {
	return f.path + ".lock"
}

func (f *fileStorage) Load() (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	var entries map[string]string
	err := filelock.WithLockIfWritable(f.lockPath(), func() error {
		var rerr error
		entries, rerr = f.readLocked()
		return rerr
	})
	if err != nil {
		return nil, err
	}
	return entries, nil
}

// readLocked returns the file's entries while the caller holds any cross-process
// lock. A file that reads but does not parse is set aside as storage.json.corrupt
// rather than left for the next write to replace. Only a successfully quarantined
// file can start an empty store.
func (f *fileStorage) readLocked() (map[string]string, error) {
	data, err := os.ReadFile(f.path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	entries, err := decodeStringMap(data)
	if err != nil {
		aside := f.path + ".corrupt"
		if rerr := filelock.ReplaceFile(f.path, aside); rerr != nil {
			return nil, fmt.Errorf("%s: %w; it could not be set aside (%v)", f.path, err, rerr)
		}
		_ = filelock.SyncDir(filepath.Dir(f.path))
		logging.Errorf("nsgo: the app's storage could not be parsed: %v; it was set aside as %s", err, aside)
		return nil, nil
	}
	return entries, nil
}

func (f *fileStorage) Write(c driver.StorageChange) {
	if err := f.WriteErr(c); err != nil {
		logging.Errorf("nsgo: the app's storage could not be written: %v", err)
	}
}

// WriteErr persists c atomically under a cross-process advisory lock, reloading
// the latest on-disk entries first so concurrent processes mutating disjoint
// keys preserve each other's updates.
func (f *fileStorage) WriteErr(c driver.StorageChange) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	dir := filepath.Dir(f.path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	filelock.TightenDir(dir)

	return filelock.WithLock(f.lockPath(), func() error {
		entries, err := f.readLocked()
		if err != nil {
			return err
		}
		if entries == nil {
			entries = map[string]string{}
		}
		switch c.Op {
		case driver.StorageSet:
			entries[c.Key] = c.Value
		case driver.StorageRemove:
			delete(entries, c.Key)
		case driver.StorageClear:
			clear(entries)
		}
		return writeFile(f.path, encodeStringMap(entries))
	})
}

func writeFile(path string, data []byte) error {
	dir := filepath.Dir(path)
	file, err := os.CreateTemp(dir, ".storage-*.tmp")
	if err != nil {
		return err
	}
	tmp := file.Name()
	keep := false
	defer func() {
		if !keep {
			_ = os.Remove(tmp)
		}
	}()
	if err := filelock.ChmodFile(file, 0o600); err != nil {
		_ = file.Close()
		return err
	}
	if _, err := file.Write(data); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := filelock.ReplaceFile(tmp, path); err != nil {
		return err
	}
	keep = true
	return filelock.SyncDir(dir)
}

// SetDirs sets the app's directories and keeps its storage in a file in
// data, unless data is "". Its configuration directory is data until the
// platform sets ConfigDir (AppConfigDir).
func (o *Options) SetDirs(data, cache, logs string) {
	o.DataDir, o.CacheDir, o.LogsDir, o.ConfigDir = data, cache, logs, data
	if data != "" {
		o.Storage = OpenFileStorage(data)
	}
}

// AppConfigDir returns app id's configuration directory: XDG_CONFIG_HOME, else ~/.config, with a directory named by id on Linux and other XDG systems, ignoring a relative path as AppDirs does, and data, the app's data directory, on the platforms that keep no configuration apart from data, macOS, iOS, Windows, Android and the web among them.
func AppConfigDir(id, data string) string {
	return appConfigDir(runtime.GOOS, id, data, os.Getenv)
}

func appConfigDir(goos, id, data string, env func(string) string) string {
	switch goos {
	case "android", "js", "darwin", "ios", "windows", "wasip1":
		return data
	}
	config := absolutePOSIX(env("XDG_CONFIG_HOME"))
	if config == "" {
		home := absolutePOSIX(env("HOME"))
		if home == "" {
			return ""
		}
		config = filepath.Join(home, ".config")
	}
	return filepath.Join(config, appDirName(id))
}
