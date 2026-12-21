package desktop

import (
	"image"

	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"
)

// Measured from live captures on current macOS: the buttons are the
// system's to draw, and so is their size. They are untyped so that they
// compose with dp expressions in layout pixels and in [unit.Dp].
const (
	WindowButtonDiameter = 14

	// Nothing but the leading inset moves when the group moves.
	WindowButtonPitch = 23
)

type ButtonRun struct {
	Leading unit.Dp

	// Anything else in the band centres on this line if the band is to read as
	// one row.
	Center unit.Dp

	Diameter unit.Dp

	// It is not a substitute for [LeadingInset]'s measurement.
	Trailing unit.Dp
}

// The platform's own windows centre the buttons in the band, with the
// leading inset equal to the top inset. The platform's toolbar windows
// measured 19 leading, 19 top, 14 across, 23 between centres, 79 to the far
// edge of the third circle. The result is exact rather than rounded: the
// platform's own coordinates hold halves.
func ButtonRunIn(band unit.Dp) ButtonRun {
	return ButtonRunAt((band - WindowButtonDiameter) / 2)
}

func ButtonRunAt(inset unit.Dp) ButtonRun {
	return ButtonRun{
		Leading:  inset,
		Center:   inset + WindowButtonDiameter/2,
		Diameter: WindowButtonDiameter,
		Trailing: inset + 2*WindowButtonPitch + WindowButtonDiameter,
	}
}

// A band that spaces its content passes its own spacing step as gap.
func BandLead(gap, gutter unit.Dp) unit.Dp {
	return BandLeadFrom(LeadingInset(), gap, gutter)
}

func BandLeadFrom(buttonsEnd, gap, gutter unit.Dp) unit.Dp {
	if buttonsEnd > 0 {
		return buttonsEnd + gap
	}
	return gutter
}

// The result reports the full size it was given, so the layer it wraps
// still measures as the whole window. height is a function because
// [TopInset] changes when the window's geometry does. The minimum height
// follows the maximum down, so a layer that fills what it is given ends
// flush with the bottom of the window. [AvailableRoomAt] states the room in
// w's own coordinates, so a floating surface in w is placed against the
// window, not one inset lower.
func InsetTop(height func() unit.Dp, w layout.Widget) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		inset := gtx.Dp(height())
		if inset <= 0 {
			return w(gtx)
		}
		size := gtx.Constraints.Max
		defer op.Offset(image.Pt(0, inset)).Push(gtx.Ops).Pop()
		gtx = AvailableRoomAt(gtx, image.Pt(0, inset))
		gtx.Constraints.Max.Y -= inset
		if gtx.Constraints.Min.Y > gtx.Constraints.Max.Y {
			gtx.Constraints.Min.Y = gtx.Constraints.Max.Y
		}
		w(gtx)
		return layout.Dimensions{Size: size}
	}
}
