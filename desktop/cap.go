package desktop

import (
	"gioui.org/layout"
	"gioui.org/unit"
)

// The claim is recorded before the page, so a page that reaches back up
// keeps its own presses. A region recorded after this call over the whole
// window shadows the claim, so a window that lays such a region over its
// page says [DragTop] again on top of it, over the same height. A window
// sets the room above the cap and makes no correction for the strip. A
// window whose own regions stand in the strip has no cap to make: it claims
// what is left of the strip with [DragTop] or [DragRun] directly.
func CapTop(height func() unit.Dp, w layout.Widget) layout.Widget {
	inset := InsetTop(height, w)
	return func(gtx layout.Context) layout.Dimensions {
		DragTop(gtx, height)
		return inset(gtx)
	}
}
