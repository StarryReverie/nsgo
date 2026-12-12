package core

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/internal/logging"
)

// StorageQuota is the most an app may keep, in UTF-8 bytes of its keys and
// values.
const StorageQuota = 5 << 20

// StorageFullError refuses a value that would grow the storage past its
// quota: StorageQuota, or a partition's (Scope.ProvideStorage).
type StorageFullError struct {
	// Bytes is what the storage would have held, and Quota the most it
	// may.
	Bytes, Quota int
}

func (e *StorageFullError) Error() string {
	return fmt.Sprintf("storage is full: %d bytes would exceed the quota of %d", e.Bytes, e.Quota)
}

// partitionMark starts the keys of partitions, which the app's own
// Storage does not list or clear.
const partitionMark = "\x00"

// errInvalidStorageKey refuses storage keys containing partitionMark, which
// would otherwise collide with keys in other partitions.
var errInvalidStorageKey = errors.New("core: storage key must not contain NUL")

// StorageOp says what a StorageChange does.
type StorageOp uint8

const (
	// StorageSet sets Key to Value.
	StorageSet StorageOp = iota
	// StorageRemove removes Key.
	StorageRemove
	// StorageClear removes every entry.
	StorageClear
)

// StorageChange is a change to the entries, for the backend to keep.
type StorageChange struct {
	Op         StorageOp
	Key, Value string
}

// StorageBackend keeps a host's entries for NewStore.
type StorageBackend interface {
	// Load returns the entries kept, read once when the store is first used.
	// An error leaves the store unreadable and prevents changes to it.
	Load() (map[string]string, error)
	// Write keeps change. Calls are serialized in change order, on the
	// goroutine that made each change. Legacy backends may queue writes.
	Write(change StorageChange)
}

// StorageBackendWithErrors optionally replaces Write with a checked write.
// WriteErr must keep the change before it returns nil. A failed change
// is not applied to the store or reported to its watchers.
type StorageBackendWithErrors interface {
	StorageBackend
	WriteErr(change StorageChange) error
}

// Store holds an app's entries in memory, loaded from its backend on first
// use. Graphs given the same Store share its entries and quota, and each
// sees the others' changes through its signals. Hosts make one per app
// with NewStore and pass it in RootOptions.
type Store struct {
	mu       sync.Mutex
	backend  StorageBackend
	entries  map[string]string
	bytes    int
	quota    int
	loadErr  error
	writeErr error
	watchers []*storageWatch
}

// NewStore returns a store kept by backend, or only in memory when backend
// is nil.
func NewStore(backend StorageBackend) *Store { return &Store{backend: backend} }

// NewStoreWithQuota configures a store's quota in UTF-8 bytes of its keys
// and values. A nonpositive quota uses StorageQuota.
func NewStoreWithQuota(backend StorageBackend, quota int) *Store {
	return &Store{backend: backend, quota: quota}
}

func (s *Store) limit() int {
	if s.quota > 0 {
		return s.quota
	}
	return StorageQuota
}

func (s *Store) err() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if s.loadErr != nil {
		return s.loadErr
	}
	return s.writeErr
}

// load reads the backend's entries once. The caller holds mu.
func (s *Store) load() {
	if s.entries != nil {
		return
	}
	s.entries = map[string]string{}
	if s.backend == nil {
		return
	}
	entries, err := s.backend.Load()
	if err != nil {
		s.loadErr = err
		logging.Errorf("nsgo: the app's storage could not be read: %v", err)
		return
	}
	for k, v := range entries {
		s.entries[k] = v
		s.bytes += len(k) + len(v)
	}
}

func (s *Store) get(key string) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	v, ok := s.entries[key]
	return v, ok
}

// keys are the keys of the partition prefix names, without it; the
// app's own ("") leaves out every partition's, and a partition leaves out
// any nested sub-partitions'.
func (s *Store) keys(prefix string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	keys := make([]string, 0, len(s.entries))
	for k := range s.entries {
		if rest, ok := strings.CutPrefix(k, prefix); ok && !strings.Contains(rest, partitionMark) {
			keys = append(keys, rest)
		}
	}
	slices.Sort(keys)
	return keys
}

// bytes is what the keys of partition prefix and their values hold. The
// caller holds mu.
func (s *Store) partitionBytes(prefix string) int {
	n := 0
	for k, v := range s.entries {
		if strings.HasPrefix(k, prefix) {
			n += len(k) - len(prefix) + len(v)
		}
	}
	return n
}

// change persists c, applies it and tells the graphs watching, all under
// mu so every graph and the backend see changes in one order.
func (s *Store) change(c StorageChange, from *runtime, part partition) (bool, []string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.load()
	if s.loadErr != nil {
		return false, nil, s.loadErr
	}
	s.writeErr = nil
	if c.Op == StorageClear && (part.prefix != "" || s.partitioned()) {
		removed, err := s.clearPart(part.prefix, from)
		return len(removed) != 0, removed, err
	}
	switch c.Op {
	case StorageSet:
		old, had := s.entries[c.Key]
		if had && old == c.Value {
			return false, nil, nil
		}
		n := s.bytes + len(c.Key) + len(c.Value)
		if had {
			n -= len(c.Key) + len(old)
		}
		if quota := s.limit(); n > quota {
			return false, nil, &StorageFullError{Bytes: n, Quota: quota}
		}
		for p := &part; p != nil && p.prefix != ""; p = p.parent {
			if p.quota <= 0 {
				continue
			}
			used := s.partitionBytes(p.prefix) + len(c.Key) - len(p.prefix) + len(c.Value)
			if had {
				used -= len(c.Key) - len(p.prefix) + len(old)
			}
			if used > p.quota {
				return false, nil, &StorageFullError{Bytes: used, Quota: p.quota}
			}
		}
		if err := s.persist(c); err != nil {
			return false, nil, err
		}
		s.entries[c.Key], s.bytes = c.Value, n
	case StorageRemove:
		old, had := s.entries[c.Key]
		if !had {
			return false, nil, nil
		}
		if err := s.persist(c); err != nil {
			return false, nil, err
		}
		delete(s.entries, c.Key)
		s.bytes -= len(c.Key) + len(old)
	case StorageClear:
		if len(s.entries) == 0 {
			return false, nil, nil
		}
		if err := s.persist(c); err != nil {
			return false, nil, err
		}
		clear(s.entries)
		s.bytes = 0
	}
	s.tell(c, from)
	return true, nil, nil
}

// persist hands c to the backend. The caller holds mu.
func (s *Store) persist(c StorageChange) error {
	if backend, ok := s.backend.(StorageBackendWithErrors); ok {
		s.writeErr = backend.WriteErr(c)
		return s.writeErr
	}
	if s.backend != nil {
		s.backend.Write(c)
	}
	return nil
}

// tell reports c to the other graphs watching. The caller holds mu.
func (s *Store) tell(c StorageChange, from *runtime) {
	for _, w := range s.watchers {
		if w.rt != from {
			w.post(c)
		}
	}
}

// partitioned reports whether a partition holds entries. The caller
// holds mu.
func (s *Store) partitioned() bool {
	for k := range s.entries {
		if strings.HasPrefix(k, partitionMark) {
			return true
		}
	}
	return false
}

// clearPart removes the entries of the partition prefix names, the app's
// own when "", one by one, leaving nested sub-partitions intact and
// returning the keys committed so far. The caller holds mu.
func (s *Store) clearPart(prefix string, from *runtime) ([]string, error) {
	var gone []string
	for k := range s.entries {
		if rest, ok := strings.CutPrefix(k, prefix); ok && !strings.Contains(rest, partitionMark) {
			gone = append(gone, k)
		}
	}
	slices.Sort(gone)
	for i, k := range gone {
		c := StorageChange{Op: StorageRemove, Key: k}
		if err := s.persist(c); err != nil {
			return gone[:i], err
		}
		s.bytes -= len(k) + len(s.entries[k])
		delete(s.entries, k)
		s.tell(c, from)
	}
	return gone, nil
}

func (s *Store) watch(w *storageWatch) {
	s.mu.Lock()
	s.watchers = append(s.watchers, w)
	s.mu.Unlock()
}

func (s *Store) unwatch(w *storageWatch) {
	s.mu.Lock()
	s.watchers = slices.DeleteFunc(s.watchers, func(x *storageWatch) bool { return x == w })
	s.mu.Unlock()
}

// storageWatch is one graph's signals over a store: a version per key read
// and one for the set of keys.
type storageWatch struct {
	rt   *runtime
	post func(StorageChange)
	keys map[string]*storageKeyWatch
	all  *Signal[uint64]
}

type storageKeyWatch struct {
	ver     *Signal[uint64]
	readers int
}

// track subscribes the running computation, if any, to changes of k, and drops
// the key's signal once every reader has been disposed or rerun without reading it.
func (w *storageWatch) track(k string) {
	reader := w.rt.observer
	if reader == nil || reader.Disposed() {
		return
	}
	e := w.keys[k]
	if e == nil {
		e = &storageKeyWatch{
			ver: &Signal[uint64]{rt: w.rt, equal: func(a, b uint64) bool { return a == b }},
		}
		w.keys[k] = e
	}
	e.readers++
	// The reader's cleanups run as it runs again or goes, so a key nothing reads leaves the map.
	reader.addCleanup(func() {
		if e.readers--; e.readers == 0 && w.keys[k] == e {
			delete(w.keys, k)
		}
	})
	e.ver.Get()
}

// changed bumps the signals c affects; it runs on the watching graph.
func (w *storageWatch) changed(c StorageChange) {
	w.rt.root.Batch(func() {
		w.all.Update(func(n uint64) uint64 { return n + 1 })
		if c.Op == StorageClear {
			for _, e := range w.keys {
				e.ver.Update(func(n uint64) uint64 { return n + 1 })
			}
			return
		}
		if e := w.keys[c.Key]; e != nil {
			e.ver.Update(func(n uint64) uint64 { return n + 1 })
		}
	})
}

// removed bumps only the keys cleared from a partition, and the key set.
func (w *storageWatch) removed(keys []string) {
	w.rt.root.Batch(func() {
		w.all.Update(func(n uint64) uint64 { return n + 1 })
		for _, k := range keys {
			if e := w.keys[k]; e != nil {
				e.ver.Update(func(n uint64) uint64 { return n + 1 })
			}
		}
	})
}

// Storage is the app's key-value storage: strings by string key, kept on
// the device and shared by every graph of the app. Reads are served from
// memory after the first use loads the store. Reading in a computation
// subscribes it to changes. Use Storage where the app's code runs:
// components, handlers, effects and posted functions.
type Storage struct {
	store *Store
	watch *storageWatch
	part  partition
}

// partition is a part of a store: the keys starting with prefix, which
// hold at most quota bytes, and any enclosing parent partition whose
// quota also bounds it.
type partition struct {
	prefix string
	quota  int
	parent *partition
}

// storageKey is where ProvideStorage keeps an owner's partition.
type storageKey struct{}

// storagePartitionOf returns the storage partition nearest o, or false if none.
func storagePartitionOf(o *Scope) (partition, bool) {
	if o == nil || !o.rt.storageScoped {
		return partition{}, false
	}
	for s := o; s != nil; s = s.parent {
		if p, ok := s.values[storageKey{}]; ok {
			return p.(partition), true
		}
	}
	return partition{}, false
}

// escapeStoragePartition percent-encodes '%' and partitionMark so distinct
// partition chains can never collide while plain names remain unchanged.
func escapeStoragePartition(name string) string {
	if !strings.ContainsAny(name, "%"+partitionMark) {
		return name
	}
	var b strings.Builder
	b.Grow(len(name) + 4)
	for i := range len(name) {
		switch name[i] {
		case '%':
			b.WriteString("%25")
		case 0:
			b.WriteString("%00")
		default:
			b.WriteByte(name[i])
		}
	}
	return b.String()
}

// ProvideStorage gives the current owner and what it owns a partition of
// the app's storage, name's, in place of the whole: its keys are only
// theirs, the app's own Storage neither lists nor clears them, and they
// hold at most quota bytes, 0 for no quota of their own; they count
// against the app store's quota too. A host app gives code it did not
// write a partition of its own this way, as a sandbox host does.
//
// ProvideStorage is monotonic: when an enclosing scope already holds a
// partition, a nested call strictly nests under it and cannot widen a
// non-zero outer quota (passing 0 or a larger quota keeps the outer
// quota); an empty name keeps the outer partition intact.
func (cx *Scope) ProvideStorage(name string, quota int) {
	if quota < 0 {
		quota = 0
	}
	o := cx.current()
	outer, hasOuter := storagePartitionOf(o)
	if hasOuter && name == "" {
		return
	}
	escaped := escapeStoragePartition(name)
	p := partition{prefix: partitionMark + escaped + partitionMark, quota: quota}
	if hasOuter {
		outerCopy := outer
		p.prefix = outer.prefix + escaped + partitionMark
		p.parent = &outerCopy
		if outer.quota > 0 && (p.quota == 0 || p.quota > outer.quota) {
			p.quota = outer.quota
		}
	}
	if o.values == nil {
		o.values = map[any]any{}
	}
	o.values[storageKey{}] = p
	cx.rt.storageScoped = true
}

// Storage returns the app's storage: the host's Store, or one in memory
// for the graph's life when the host gave none.
func (cx *Scope) Storage() Storage {
	rt := cx.rt
	if rt.storage == nil {
		if rt.store == nil {
			rt.store = NewStore(nil)
		}
		w := &storageWatch{rt: rt, keys: map[string]*storageKeyWatch{}}
		w.all = &Signal[uint64]{rt: rt, equal: func(a, b uint64) bool { return a == b }}
		if rt.post != nil {
			w.post = func(c StorageChange) { rt.root.Post(func() { w.changed(c) }) }
		} else {
			w.post = func(StorageChange) {}
		}
		rt.store.watch(w)
		store := rt.store
		rt.root.addCleanup(func() { store.unwatch(w) })
		rt.storage = w
	}
	st := Storage{store: rt.store, watch: rt.storage}
	if rt.storageScoped {
		o := cx.current()
		if p, ok := storagePartitionOf(o); ok {
			st.part = p
		} else if o != cx {
			if p, ok := storagePartitionOf(cx); ok {
				st.part = p
			}
		}
	}
	return st
}

// Store returns the graph's Store, the host's or the one in memory Storage makes, which a host may pass to another root's RootOptions.Storage so its graphs share the app's entries, quota and persistence. It is the whole store, not the partition ProvideStorage gives the current owner, and is refused (returning nil) to restricted scopes.
func (cx *Scope) Store() *Store {
	if cx.denied(serviceStore, "") {
		return nil
	}
	rt := cx.rt
	if rt.store == nil {
		rt.store = NewStore(nil)
	}
	return rt.store
}

// GetItem returns the value of key and whether it has one. Keys containing
// NUL are rejected and return ("", false).
func (s Storage) GetItem(key string) (string, bool) {
	if strings.Contains(key, partitionMark) {
		return "", false
	}
	key = s.part.prefix + key
	if s.watch != nil {
		s.watch.track(key)
	}
	return s.store.get(key)
}

// Err loads storage if necessary and reports a load failure or the
// persistence error from the most recent mutation. A load failure lasts
// for the life of the store and prevents all mutations.
func (s Storage) Err() error { return s.store.err() }

// SetItem sets key to value. It fails if key contains NUL, if storage
// could not be loaded or written, or with a *StorageFullError if it would
// grow past the quota. On failure it leaves the previous value intact.
func (s Storage) SetItem(key, value string) error {
	if strings.Contains(key, partitionMark) {
		return errInvalidStorageKey
	}
	return s.apply(StorageChange{Op: StorageSet, Key: s.part.prefix + key, Value: value})
}

// RemoveItem removes key. Check Err immediately after it for a failure.
// Keys containing NUL are ignored.
func (s Storage) RemoveItem(key string) {
	if strings.Contains(key, partitionMark) {
		return
	}
	s.apply(StorageChange{Op: StorageRemove, Key: s.part.prefix + key})
}

// Keys returns every key, sorted.
func (s Storage) Keys() []string {
	if s.watch != nil {
		s.watch.all.Get()
	}
	return s.store.keys(s.part.prefix)
}

// Clear removes every entry in this storage. Check Err immediately after
// it for a failure. A clear that removes keys individually stops at the
// first failed removal, keeping that key and those not yet removed.
func (s Storage) Clear() {
	s.apply(StorageChange{Op: StorageClear})
}

func (s Storage) apply(c StorageChange) error {
	var from *runtime
	if s.watch != nil {
		from = s.watch.rt
	}
	changed, removed, err := s.store.change(c, from, s.part)
	if s.watch != nil {
		if len(removed) != 0 {
			s.watch.removed(removed)
		} else if changed {
			s.watch.changed(c)
		}
	}
	return err
}

// DataDir returns the directory the app keeps its files in: Application
// Support on Apple platforms, %APPDATA% on Windows, the files directory on
// Android and HarmonyOS, each with a directory of the app's own. It is "" on the web,
// which has none.
func (cx *Scope) DataDir() string { return cx.rt.dataDir }

// CacheDir returns the directory for files the app can make again, which
// the system may delete when space runs low; "" on the web.
func (cx *Scope) CacheDir() string { return cx.rt.cacheDir }

// LogsDir returns the directory for the app's log files, where the platform's tools look for them: ~/Library/Logs/<id> on macOS, %LOCALAPPDATA%\<id>\Logs on Windows (inside CacheDir, so an app that empties its cache must spare Logs), $XDG_STATE_HOME/<id> on Linux (~/.local/state by default), and logs in DataDir on Android, iOS and watchOS. A host's data directory and nsgotest move it with DataDir. It is "" on the web, which has none. Standalone release builds keep crash reports under crashes in this directory.
func (cx *Scope) LogsDir() string { return cx.rt.logsDir }

// ConfigDir returns the directory for the app's settings, which the user may keep or share apart from its data: $XDG_CONFIG_HOME/<id> on Linux (~/.config by default), following the XDG Base Directory specification, and DataDir on the platforms that keep no settings apart from data, macOS, iOS, Windows and Android among them. A host's data directory and nsgotest move it with DataDir. It is "" on the web, which has none.
func (cx *Scope) ConfigDir() string { return cx.rt.configDir }
