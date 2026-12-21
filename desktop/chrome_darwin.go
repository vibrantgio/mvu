//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include "chrome_darwin.h"
*/
import "C"

import (
	"gioui.org/app"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
)

func fullSizeContent() []app.Option {
	return []app.Option{app.Decorated(false)}
}

// The registered func runs on whatever goroutine triggered the notification,
// and during the first-frame notification the main thread is parked inside
// Gio's frame handoff, so a synchronous hop to the main queue would deadlock.
// The asynchronous hop cannot lose the race against Gio's own re-hide:
// Window.Option waits for Configure on the main thread, so the re-assert
// lands after the re-hide.
func showWindowButtons(w *mvu.Window) {
	w.OnConfigure(func() {
		C.vgio_desktop_reassert()
	})
}

func placeWindowButtons(center unit.Dp) {
	placeWindowButtonsAt(0, center)
}

func placeWindowButtonsAt(leading, center unit.Dp) {
	C.vgio_desktop_place_buttons(C.double(leading), C.double(center))
}

func topInset() unit.Dp {
	return unit.Dp(C.vgio_desktop_top_inset())
}

func leadingInset() unit.Dp {
	return unit.Dp(C.vgio_desktop_leading_inset())
}

// The hop is asynchronous: the caller is a loop goroutine, the main thread
// may be parked inside Gio's frame handoff, and a synchronous hop would
// deadlock there.
func closeWindow(*mvu.Window) {
	C.vgio_desktop_close()
}
