//go:build darwin

package mvu

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework CoreGraphics

#include "frame_darwin.h"
*/
import "C"

import (
	"sync/atomic"
	"unsafe"

	"gioui.org/unit"
)

// Gio's app.Config carries a size and no origin, so on macOS the origin comes
// from the native window.

// A machine with more screens is read to this depth only; the restore
// decision needs one screen to land on.
const frameDisplays = 16

// Package-level state: the notification re-enters Go through a plain C
// function, which carries no instance and no closure. One window at a time,
// matching the one watch of the Objective-C side.
var reporter atomic.Pointer[frameMemory]

func platformOwnsPosition() bool { return true }

// Quartz answers from any thread, so [RememberFrame] can decide before the
// event loop exists.
func platformScreens() []Frame {
	var buf [frameDisplays]C.VgioFrame
	n := int(C.vgio_frame_displays((*C.VgioFrame)(unsafe.Pointer(&buf[0])), C.int(len(buf))))
	if n <= 0 {
		return nil
	}
	screens := make([]Frame, 0, n)
	for _, d := range buf[:n] {
		screens = append(screens, Frame{
			X:      dpOf(d.x),
			Y:      dpOf(d.y),
			Width:  dpOf(d.width),
			Height: dpOf(d.height),
		})
	}
	return screens
}

// AppKit is touched from the main thread only. It runs on a goroutine of its
// own (see [Window.rememberFrame]): the window's Run blocks until the main
// thread takes the work, and the main thread is still finishing the first
// frame.
func platformRememberFrame(w *Window, memory *frameMemory, remembered Frame, restore bool) {
	reporter.Store(memory)
	w.Window().Run(func() {
		if restore {
			C.vgio_frame_set(
				C.double(remembered.X),
				C.double(remembered.Y),
				C.double(remembered.Width),
				C.double(remembered.Height),
			)
		}
		C.vgio_frame_observe()
	})
}

// So that a notification during teardown writes nothing.
func platformForgetFrame() { reporter.Store(nil) }

// Called on the AppKit main thread, with the frame in top-left space and in
// points, which equal dp. It changes nothing on the main thread: the window's
// goroutine records the frame.
//
//export vgioFrameChanged
func vgioFrameChanged(x, y, width, height C.double) {
	if memory := reporter.Load(); memory != nil {
		memory.report(Frame{
			X:      roundDp(float64(x)),
			Y:      roundDp(float64(y)),
			Width:  roundDp(float64(width)),
			Height: roundDp(float64(height)),
		})
	}
}

// The real-window test calls it.
func platformMoveWindow(w *Window, f Frame) {
	w.Window().Run(func() {
		C.vgio_frame_set(C.double(f.X), C.double(f.Y), C.double(f.Width), C.double(f.Height))
	})
}

func dpOf(v C.double) unit.Dp { return roundDp(float64(v)) }
