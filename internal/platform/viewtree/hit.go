// Package viewtree traverses the self-drawn view trees on Windows and Linux.
package viewtree

import (
	"slices"

	"github.com/nsgo-dev/nsgo/internal/driver"
)

// Node gives the traversal access to a backend's current view geometry.
type Node[V any] interface {
	comparable
	PointerVisibility() (hidden, transparent bool)
	PointerReach(p driver.Point) (local driver.Point, self, children bool)
	PointerChildren(local driver.Point) (content driver.Point, children []V)
	ScrollbarContains(local driver.Point) bool
	PointerModal() bool
}

// Hit returns the topmost matching view. The point is in the parent's
// content coordinates. An unmatched normal view lets the search continue
// below it, while a modal blocks pointer events from reaching views behind it.
func Hit[V Node[V]](v V, p driver.Point, match func(V) bool) V {
	hit, _ := hitIn(v, p, match)
	return hit
}

func hitIn[V Node[V]](v V, p driver.Point, match func(V) bool) (V, bool) {
	var none V
	if hidden, _ := v.PointerVisibility(); hidden {
		return none, false
	}
	local, self, children := v.PointerReach(p)
	if children {
		content, kids := v.PointerChildren(local)
		for _, child := range slices.Backward(kids) {
			hit, blocked := hitIn(child, content, match)
			if hit != none || blocked {
				return hit, true
			}
		}
	}
	if self && match(v) {
		return v, true
	}
	return none, self && v.PointerModal()
}

// ViewsAt appends matching views along the frontmost pointer path, outermost
// first. It reports whether the subtree takes the pointer, even if none of
// its reachable views match. Hidden and fully transparent views pass through.
func ViewsAt[V Node[V]](v V, p driver.Point, match func(V) bool, out []V) ([]V, bool) {
	hidden, transparent := v.PointerVisibility()
	if hidden || transparent {
		return out, false
	}
	local, self, children := v.PointerReach(p)
	if self && match(v) {
		out = append(out, v)
	}
	if children {
		content, kids := v.PointerChildren(local)
		for _, child := range slices.Backward(kids) {
			var took bool
			out, took = ViewsAt(child, content, match, out)
			if took {
				return out, true
			}
		}
	}
	return out, self
}

// ViewAt returns the innermost matching view along the frontmost pointer path
// at p. Unlike Hit, an unmatched frontmost view that takes the pointer stops
// the search instead of letting events punch through to siblings behind it.
func ViewAt[V Node[V]](v V, p driver.Point, match func(V) bool) V {
	under, _ := ViewsAt(v, p, match, nil)
	if len(under) == 0 {
		var none V
		return none
	}
	return under[len(under)-1]
}

// BarAt returns the innermost reachable scrollbar and the point in its view's
// coordinates. If there is no scrollbar at the point, it returns p unchanged.
func BarAt[V Node[V]](v V, p driver.Point) (V, driver.Point) {
	hit, at, _ := barIn(v, p)
	return hit, at
}

func barIn[V Node[V]](v V, p driver.Point) (V, driver.Point, bool) {
	var none V
	hidden, transparent := v.PointerVisibility()
	if hidden || transparent {
		return none, p, false
	}
	local, self, children := v.PointerReach(p)
	took := self
	if children {
		content, kids := v.PointerChildren(local)
		for _, child := range slices.Backward(kids) {
			hit, at, childTook := barIn(child, content)
			if hit != none {
				return hit, at, true
			}
			if childTook {
				took = true
				break
			}
		}
	}
	if self && v.ScrollbarContains(local) {
		return v, local, true
	}
	return none, p, took
}

// Find returns the first node in v's subtree for which match reports true.
func Find[V Node[V]](v V, match func(V) bool) (V, bool) {
	if match(v) {
		return v, true
	}
	_, kids := v.PointerChildren(driver.Point{})
	for _, child := range kids {
		if found, ok := Find(child, match); ok {
			return found, true
		}
	}
	var none V
	return none, false
}

// ScrollsAt appends the scroll views along the frontmost pointer path,
// outermost first. When a view on the path names a scroll target through
// target, the ancestor walk redirects to that target, keeping inner scroll
// views ahead of the redirected target.
func ScrollsAt[V Node[V]](v V, p driver.Point, isScroll func(V) bool, target func(V) (V, bool), parent func(V) (V, bool), out []V) []V {
	hit, _ := ViewsAt(v, p, func(n V) bool {
		if isScroll(n) {
			return true
		}
		_, ok := target(n)
		return ok
	}, nil)
	if len(hit) == 0 {
		return out
	}
	hasTarget := false
	for _, n := range hit {
		if !isScroll(n) {
			hasTarget = true
			break
		}
	}
	if !hasTarget {
		return append(out, hit...)
	}
	var rev []V
	seen := map[V]bool{}
	for _, n := range slices.Backward(hit) {
		if seen[n] {
			continue
		}
		seen[n] = true
		if isScroll(n) {
			rev = append(rev, n)
			continue
		}
		if next, ok := target(n); ok && !seen[next] {
			cur := next
			for !seen[cur] {
				seen[cur] = true
				if isScroll(cur) {
					rev = append(rev, cur)
				} else if chained, ok := target(cur); ok && !seen[chained] {
					cur = chained
					continue
				}
				p, hasParent := parent(cur)
				if !hasParent {
					break
				}
				cur = p
			}
			break
		}
	}
	for _, r := range slices.Backward(rev) {
		out = append(out, r)
	}
	return out
}
