//go:build windows

package windows

import (
	"container/list"
	"hash/maphash"
	"runtime"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// sharedPicture is a decode the views showing it share through
// pictureCache: its native pixels, freed when no view shows it and the
// cache no longer keeps it. Each view holds a picture of its own over it,
// so an animation shows its own frame in each. The window thread alone
// counts its holders.
type sharedPicture struct {
	native *nativePixels
	refs   int
	entry  *pictureEntry // its place in pictureCache, or nil
}

func (d *sharedPicture) hold() {
	d.refs++
	if d.refs == 1 && d.entry != nil {
		pictures.unheld -= d.entry.bytes
	}
}

// release drops a view's hold on d. The last one frees d, or, while
// pictureCache keeps it, makes it the cache's most recent decode no view
// shows, evicting older ones over the budget.
func (d *sharedPicture) release() {
	d.refs--
	if d.refs > 0 {
		return
	}
	if d.entry != nil {
		pictures.unshown(d.entry)
		return
	}
	d.native.free()
}

// pictureKey names a decode by its bytes' content, not their slice: an app
// that hands over the same picture in another slice, as one reading it
// again from its own cache does, finds the decode.
type pictureKey struct {
	sum   uint64
	n     int
	still bool
}

type pictureEntry struct {
	key   pictureKey
	pic   *picture
	bytes int64
	elem  *list.Element
}

// pictureCache keeps recent decodes of inline bytes, so a view that mounts
// again, as a list's rows do, shows its picture at once without a blank
// frame, as Apple's decodedCache and Linux's pictureCache do. Only decodes
// no view shows count against driver.DefaultImageCacheLimit. The window
// thread alone uses it.
type pictureCache struct {
	entries map[pictureKey]*pictureEntry
	order   list.List // most recently shown or decoded first
	unheld  int64
}

var (
	pictures    = &pictureCache{entries: map[pictureKey]*pictureEntry{}}
	pictureSeed = maphash.MakeSeed()
)

// pictureCacheKey returns the key of src's decode, and false for a source
// that is not inline bytes.
func pictureCacheKey(src driver.ImageSource, still bool) (pictureKey, bool) {
	if len(src.Data) == 0 || src.URI != "" || src.Pixels != nil || src.Offscreen != nil || src.Compressed != nil {
		return pictureKey{}, false
	}
	return pictureKey{sum: maphash.Bytes(pictureSeed, src.Data), n: len(src.Data), still: still}, true
}

// get returns a picture over the decode under key for a view to show, or
// nil.
func (c *pictureCache) get(key pictureKey) *picture {
	e := c.entries[key]
	if e == nil {
		return nil
	}
	c.order.MoveToFront(e.elem)
	return e.pic.view()
}

// put keeps pic under key and returns a picture over it for the view that
// decoded it: over the decode already kept when another view's decode of
// the same arrived first, freeing pic.
func (c *pictureCache) put(key pictureKey, pic *picture) *picture {
	if have := c.get(key); have != nil {
		pic.free()
		return have
	}
	pic.share()
	e := &pictureEntry{key: key, pic: pic, bytes: pictureBytes(pic)}
	pic.shared.entry = e
	e.elem = c.order.PushFront(e)
	c.entries[key] = e
	c.unheld += e.bytes
	return pic.view()
}

func (c *pictureCache) unshown(e *pictureEntry) {
	c.order.MoveToFront(e.elem)
	c.unheld += e.bytes
	c.evict(driver.DefaultImageCacheLimit)
}

// evict drops the least recent decodes no view shows until those left take
// at most limit bytes.
func (c *pictureCache) evict(limit int64) {
	for el := c.order.Back(); el != nil && c.unheld > limit; {
		e := el.Value.(*pictureEntry)
		el = el.Prev()
		if e.pic.shared.refs > 0 {
			continue
		}
		c.order.Remove(e.elem)
		delete(c.entries, e.key)
		c.unheld -= e.bytes
		e.pic.shared.entry = nil
		e.pic.shared.native.free()
	}
}

// share moves p's native pixels into a sharedPicture, which frees them once
// no picture over it is reachable.
func (p *picture) share() {
	if p.shared != nil {
		return
	}
	p.shared = &sharedPicture{native: p.native}
	if p.native != nil {
		p.cleanup.Stop()
		runtime.AddCleanup(p.shared, func(n *nativePixels) { n.free() }, p.native)
	}
}

// view returns a copy of shared picture p that one view holds.
func (p *picture) view() *picture {
	v := *p
	v.cleanup = runtime.Cleanup{}
	v.shared.hold()
	return &v
}

// pictureBytes is how many bytes pic's frames take.
func pictureBytes(p *picture) int64 {
	return int64(p.width) * int64(p.height) * 4 * int64(max(len(p.frames), 1))
}
