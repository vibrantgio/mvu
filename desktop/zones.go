package desktop

// No build tag: hit-testing is integer arithmetic over rectangles with no
// AppKit in it, and an application written against zones keeps the same shape
// when drop support for further platforms arrives.

import (
	"image"
	"sync"

	"gioui.org/layout"
	"gioui.org/op"
)

// Allocate one per window and hand it to [NewDropTarget]. Zones are
// identified by plain index, because nothing round-trips through Gio's event
// router.
//
// [ZoneGroup.Hit] resolves against the last completed frame's set: a drop
// arrives out-of-band, mid-frame at worst, and must see a complete,
// consistent set.
//
// The mutex is there because recording happens on the render goroutine while
// Hit is called from the drop pipeline.
type ZoneGroup struct {
	mu   sync.Mutex
	last []ZoneRect
	cur  []ZoneRect
}

// The rectangle is in Gio pixels, window coordinates, the same space a drop
// point arrives in, so [ZoneGroup.Hit] needs no further conversion.
type ZoneRect struct {
	Index int
	Rect  image.Rectangle
}

// Call it once per frame, before any Zone call. The context is accepted for
// call-site symmetry with the frame it belongs to.
func (z *ZoneGroup) Update(layout.Context) {
	z.mu.Lock()
	z.last, z.cur = z.cur, z.last[:0]
	z.mu.Unlock()
}

// Call it after the frame's [ZoneGroup.Update]. origin is the zone's absolute
// position in Gio pixels: a layout.Context carries no transform, so w cannot
// learn its own absolute rectangle. Call Zone from the root coordinate
// system, because the offset it pushes composes with any transform already in
// effect while the recorded rectangle does not.
func (z *ZoneGroup) Zone(gtx layout.Context, i int, origin image.Point, w layout.Widget) layout.Dimensions {
	defer op.Offset(origin).Push(gtx.Ops).Pop()
	dims := w(gtx)
	z.Record(i, image.Rectangle{Min: origin, Max: origin.Add(dims.Size)})
	return dims
}

// r is the zone's absolute rectangle in Gio pixels.
func (z *ZoneGroup) Record(i int, r image.Rectangle) {
	z.mu.Lock()
	z.cur = append(z.cur, ZoneRect{Index: i, Rect: r})
	z.mu.Unlock()
}

// Safe to call from any goroutine.
func (z *ZoneGroup) Hit(p image.Point) int {
	z.mu.Lock()
	defer z.mu.Unlock()
	return resolve(z.last, p)
}

// The topmost zone wins, and topmost means recorded last: zones are recorded
// in the order they are laid out, and in Gio later ops paint over earlier
// ones. So the zone drawn on top is the one the user believes they are
// dropping on.
func resolve(rects []ZoneRect, p image.Point) int {
	for i := len(rects) - 1; i >= 0; i-- {
		if p.In(rects[i].Rect) {
			return rects[i].Index
		}
	}
	return -1
}
