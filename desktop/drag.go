package desktop

import (
	"image"

	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op/clip"
	"gioui.org/unit"
)

// The full-size-content treatment takes the native title bar's strip, and
// the drag leaves with it: a window that claims nothing back cannot be moved
// by its top edge. A move action swallows the press before any control under
// it sees one, so declare the band first and draw the things that stand in it
// afterwards. The platform's own window buttons are controls of this kind,
// and the run they stand in is nobody's to claim. An empty or inverted
// rectangle claims nothing, so a band asked for a run it has no room for
// records no degenerate area.
func DragBand(gtx layout.Context, r image.Rectangle) {
	if r.Dx() <= 0 || r.Dy() <= 0 {
		return
	}
	defer clip.Rect(r).Push(gtx.Ops).Pop()
	system.ActionInputOp(system.ActionMove).Add(gtx.Ops)
}

// The depth is the row's whole height, because the run a hand aims for is
// the one it can see. A run with no height claims nothing and still reports
// its width, so a row measured at nothing keeps its horizontal arrangement.
func DragRun(gtx layout.Context, w int) layout.Dimensions {
	h := gtx.Constraints.Max.Y
	if w <= 0 || h <= 0 {
		return layout.Dimensions{Size: image.Pt(max(w, 0), 0)}
	}
	DragBand(gtx, image.Rect(0, 0, w, h))
	return layout.Dimensions{Size: image.Pt(w, h)}
}

// Pass the same height function that [InsetTop] is given. The claim starts
// past the window's control buttons, at [LeadingInset], since the run they
// stand in is not the strip's to give away.
func DragTop(gtx layout.Context, height func() unit.Dp) {
	DragBand(gtx, dragTopRect(gtx, LeadingInset(), height()))
}

// The arithmetic is separate from [DragTop] so that a test can state a strip
// and a button run it has no window to take.
func dragTopRect(gtx layout.Context, buttonsEnd, height unit.Dp) image.Rectangle {
	return image.Rect(gtx.Dp(buttonsEnd), 0, gtx.Constraints.Max.X, gtx.Dp(height))
}
