package desktop

import "image"

// The one AppKit call that cannot leave Objective-C is the window-to-view
// point conversion. So the native side ships the raw components across, and
// the math is here, where a table test can see it. The native side reads the
// scale from the window on every event, because a window can move between
// displays of different scale mid-drag.
//
// The flip happens in points and the scale multiplies last, (viewHeight - y)
// * scale, as Gio's own mouse-event path does, so drops land exactly where
// clicks do.
//
// Truncation gives the pixel cell that contains the drop location, which
// integer-rectangle hit-testing needs; sub-pixel accuracy is meaningless for
// a cursor-sized gesture.
func gioPoint(x, y, viewHeight, scale float64) image.Point {
	return image.Point{
		X: int(x * scale),
		Y: int((viewHeight - y) * scale),
	}
}
