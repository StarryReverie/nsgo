//go:build darwin

package apple

import (
	"container/list"
	"hash/maphash"
	"math"
	"os"
	"sync"

	"github.com/nsgo-dev/nsgo/internal/driver"
	"github.com/nsgo-dev/nsgo/internal/platform/imageload"
)

const decodedCacheMaxEntries = 256

type decodedCacheKey struct {
	uri      string
	dataHash uint64
	dataLen  int
	version  uint64
	mode     driver.ResizeMode
	sampling driver.ImageSampling
	still    bool
	limit    int
	viewW    int
	viewH    int
	ratio    int
}

type decodedCacheEntry struct {
	key      decodedCacheKey
	img      decoded
	bytes    int64
	elem     *list.Element
	filePath string
	fileSize int64
	modTime  int64
}

type decodedImageCache struct {
	mu      sync.Mutex
	entries map[decodedCacheKey]*decodedCacheEntry
	order   *list.List
	bytes   int64
	limit   int64
}

func newDecodedImageCache(limit int64) *decodedImageCache {
	if limit < 0 {
		limit = 0
	}
	return &decodedImageCache{
		entries: make(map[decodedCacheKey]*decodedCacheEntry, 64),
		order:   list.New(),
		limit:   limit,
	}
}

var decodedDataSeed = maphash.MakeSeed()
var decodedCache = newDecodedImageCache(driver.DefaultImageCacheLimit)

func bucketPixels(points, ratio float64) int {
	px := points * max(ratio, 1)
	if px <= 0 {
		return 0
	}
	return int(math.Ceil(px/64.0)) * 64
}

func makeDecodedKey(src driver.ImageSource, r request) (decodedCacheKey, bool) {
	hasURI, hasData := src.URI != "", len(src.Data) > 0
	if hasURI == hasData || src.Compressed != nil || src.Pixels != nil || src.Offscreen != nil || driver.ImageSourceCheck(src) != nil {
		return decodedCacheKey{}, false
	}
	if r.blur > 0 {
		return decodedCacheKey{}, false
	}
	key := decodedCacheKey{
		uri:      src.URI,
		version:  src.Version,
		sampling: r.sampling,
		still:    r.still,
	}
	if hasData {
		key.dataLen = len(src.Data)
		key.dataHash = maphash.Bytes(decodedDataSeed, src.Data)
	}
	if r.sampling == driver.ImageSamplingNearest {
		return key, true
	}
	ratio := max(r.ratio, 1)
	key.mode = r.mode
	key.limit = r.limit
	key.ratio = int(math.Round(ratio * 10))
	if r.mode != driver.Center && r.view.Width > 0 && r.view.Height > 0 {
		key.viewW = bucketPixels(r.view.Width, ratio)
		key.viewH = bucketPixels(r.view.Height, ratio)
	}
	return key, true
}

func (c *decodedImageCache) get(key decodedCacheKey) (decoded, bool) {
	c.mu.Lock()
	e, ok := c.entries[key]
	if !ok || e.img.image == 0 {
		c.mu.Unlock()
		return decoded{}, false
	}
	fp, fsize, fmtime := e.filePath, e.fileSize, e.modTime
	if fp == "" {
		c.order.MoveToFront(e.elem)
		out := e.img
		out.image = Retain(e.img.image)
		out.alpha = nil
		c.mu.Unlock()
		return out, true
	}
	c.mu.Unlock()

	info, err := os.Stat(fp)
	if err != nil || !info.Mode().IsRegular() || info.Size() != fsize || info.ModTime().UnixNano() != fmtime {
		c.mu.Lock()
		if cur, ok := c.entries[key]; ok && cur == e {
			c.removeLocked(cur)
		}
		c.mu.Unlock()
		return decoded{}, false
	}

	c.mu.Lock()
	defer c.mu.Unlock()
	cur, ok := c.entries[key]
	if !ok || cur != e || cur.img.image == 0 {
		return decoded{}, false
	}
	c.order.MoveToFront(cur.elem)
	out := cur.img
	out.image = Retain(cur.img.image)
	out.alpha = nil
	return out, true
}

func (c *decodedImageCache) put(key decodedCacheKey, d decoded) {
	c.putWithFile(key, d, "", 0, 0)
}

func (c *decodedImageCache) putFile(key decodedCacheKey, d decoded, lf imageload.LocalFile) {
	c.putWithFile(key, d, lf.Path, lf.Size, lf.ModTime)
}

func (c *decodedImageCache) putWithFile(key decodedCacheKey, d decoded, filePath string, fileSize, modTime int64) {
	if d.image == 0 || len(d.frames) > 1 {
		return
	}
	w, h := cgImageGetWidth(d.image), cgImageGetHeight(d.image)
	if w <= 0 || h <= 0 {
		return
	}
	sz := int64(w) * int64(h) * 4
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.limit == 0 || sz > c.limit/4 {
		return
	}
	if old, ok := c.entries[key]; ok {
		c.removeLocked(old)
	}
	stored := d
	stored.image = Retain(d.image)
	stored.frames = nil
	stored.delays = nil
	stored.alpha = nil
	e := &decodedCacheEntry{
		key:      key,
		img:      stored,
		bytes:    sz,
		filePath: filePath,
		fileSize: fileSize,
		modTime:  modTime,
	}
	e.elem = c.order.PushFront(e)
	c.entries[key] = e
	c.bytes += sz
	c.evictLocked()
}

func (c *decodedImageCache) setLimit(maxBytes int64) {
	if maxBytes < 0 {
		maxBytes = 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.limit = maxBytes
	c.evictLocked()
}

func (c *decodedImageCache) removeLocked(e *decodedCacheEntry) {
	delete(c.entries, e.key)
	c.order.Remove(e.elem)
	c.bytes -= e.bytes
	Release(e.img.image)
	e.img.image = 0
}

func (c *decodedImageCache) evictLocked() {
	for (c.bytes > c.limit || len(c.entries) > decodedCacheMaxEntries || (c.limit == 0 && len(c.entries) > 0)) && c.order.Len() > 0 {
		back := c.order.Back()
		if back == nil {
			break
		}
		c.removeLocked(back.Value.(*decodedCacheEntry))
	}
}

func (c *decodedImageCache) clear() {
	c.mu.Lock()
	defer c.mu.Unlock()
	for _, e := range c.entries {
		Release(e.img.image)
		e.img.image = 0
	}
	clear(c.entries)
	c.order.Init()
	c.bytes = 0
}

// TrimImageCache drops unkept entries from imageload's encoded byte cache and
// clears Apple's decoded CGImage view cache without changing their budgets.
func TrimImageCache() {
	imageload.Trim()
	decodedCache.clear()
}
