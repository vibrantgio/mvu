package desktop

import (
	"gioui.org/app"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
)

// On macOS app.Decorated(false) also hides the three standard window
// buttons, which [ShowWindowButtons] brings back. On every other platform it
// returns no options: there Decorated(false) means a truly borderless window.
// Keep app.Title in the option list: the treatment hides the title text, but
// Mission Control, the Dock and VoiceOver still read it.
func FullSizeContent() []app.Option {
	return fullSizeContent()
}

// Gio re-hides the buttons every time it rebuilds the native window's
// configuration, so a single unhide cannot hold: the handler re-asserts them
// after the window's first frame and after every Option call on w. Call it
// once, right after constructing w. A resize the user drives raises no
// configuration notification, so the first re-assertion also subscribes to
// the window's own resize notification. Options applied through
// w.Window().Option bypass the notification: Gio re-hides the buttons and
// nothing re-asserts them, so route post-construction options through
// w.Option. The treatment addresses the application's one window, found as
// its first titled window; several windows are beyond its contract.
func ShowWindowButtons(w *mvu.Window) {
	showWindowButtons(w)
}

// Pass the vertical centre of the row the buttons are to sit in: a 28 dp row
// at the top of the window asks for 14. A center of 0 leaves the buttons
// where macOS puts them. Call it after [ShowWindowButtons]; a placement asked
// for before there is a window is applied to the first re-assertion that
// finds one.
func PlaceWindowButtons(center unit.Dp) {
	placeWindowButtons(center)
}

// Zero means the system's own placement, per axis and independently. Each
// call states the complete placement; the two functions set the same state,
// and the last call wins. Moving the leading edge alone claims no row, so
// [TopInset] stays the native strip an application must clear.
func PlaceWindowButtonsAt(leading, center unit.Dp) {
	placeWindowButtonsAt(leading, center)
}

// Gio reports no top inset on macOS, so content runs under the title-bar
// strip. The value is 0 once [PlaceWindowButtons] has placed the buttons,
// because a caller that has taken the buttons into a row of its own has
// taken the row; AppKit goes on reporting the same strip. It is measured,
// never a constant: the strip stands at 32 dp on current macOS where
// folklore says 28, and a hardcoded value clips content. It is 0 until the
// window's first frame and on platforms other than macOS. The Gio view wins
// the hit test throughout the strip except over the window buttons, which
// keep a few dp of slop around them, so the
// title-bar view never sees the press and the window cannot be moved by its
// top edge until the application claims a region with system.ActionMove.
func TopInset() unit.Dp {
	return topInset()
}

// It is measured rather than assumed, because the button metrics are the
// system's to change. It includes no breathing room after the buttons, so a
// caller placing content beside them adds its own spacing. It is relative to
// the leading edge of the content area, the space layout works in. It
// reports 0 until the window's first frame and on every platform other than
// macOS.
func LeadingInset() unit.Dp {
	return leadingInset()
}

// An application that quits on a message of its own calls Close from its
// update and lets main return when Render does. The platform's Quit, from the
// application menu, the Dock or a log-out, needs no call: on macOS it closes
// every window of the application, and each window's run ends as it does
// here. The process ends after the update has handled the messages that each
// window's stream gave it. No Render ends before that, and the process can
// end as soon as Render does, so work that must happen at a quit belongs in
// the update. On macOS Gio's own close action goes through performClose:,
// which AppKit documents as beeping instead of closing when the window has no
// close button. Close does nothing while the application has no window yet. A
// window treated with [FullSizeContent] and [ShowWindowButtons] ends its run
// from its own close button too, from its first frame onwards.
func Close(w *mvu.Window) {
	closeWindow(w)
}
