package desktop

import (
	"image"
	"maps"

	"gioui.org/layout"
)

const availableRoomKey = "github.com/vibrantgio/mvu/desktop.AvailableRoom"

// A window sets it to its content area before it lays out what it holds.
//
// The room is passed on the context because Gio offers no readback of the
// transform an ancestor pushed. Every layout between the window and a
// floating surface moves the room by the offset it pushes, with
// [AvailableRoomAt]. gtx.Values is cloned rather than written, so the
// caller's context keeps the room it had. r is in gtx's own coordinates.
func WithAvailableRoom(gtx layout.Context, r image.Rectangle) layout.Context {
	values := maps.Clone(gtx.Values)
	if values == nil {
		values = make(map[string]any, 1)
	}
	values[availableRoomKey] = r
	gtx.Values = values
	return gtx
}

// The room is in gtx's own coordinates.
func AvailableRoom(gtx layout.Context) (image.Rectangle, bool) {
	r, ok := gtx.Values[availableRoomKey].(image.Rectangle)
	return r, ok
}

// A layout calls it with the offset it pushes before it lays the child out.
func AvailableRoomAt(gtx layout.Context, off image.Point) layout.Context {
	if off == (image.Point{}) {
		return gtx
	}
	if r, ok := AvailableRoom(gtx); ok {
		return WithAvailableRoom(gtx, r.Sub(off))
	}
	return gtx
}

// A layout calls it for a child whose offset it decides only after it
// measures the child: the room cannot be moved by that offset yet. gtx.Values
// is cloned rather than written.
func WithoutAvailableRoom(gtx layout.Context) layout.Context {
	if _, ok := gtx.Values[availableRoomKey]; !ok {
		return gtx
	}
	values := maps.Clone(gtx.Values)
	delete(values, availableRoomKey)
	gtx.Values = values
	return gtx
}
