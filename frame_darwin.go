//go:build darwin

package mvu

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit -framework CoreGraphics

#include "frame_darwin.h"
*/
import "C"

import (
	"sync"
	"sync/atomic"
	"unsafe"

	"gioui.org/app"
	"gioui.org/unit"
)

// Gio's app.Config carries a size and no origin, so on macOS the origin comes
// from the native window.

// A machine with more screens is read to this depth only; the restore
// decision needs one screen to land on.
const frameDisplays = 16

// Package-level state: the notification re-enters Go through a plain C
// function, which carries no instance and no closure, only the watch's number.
// A number and not a pointer, because a notification can come after the
// window's run has ended.
var (
	frameWatches   sync.Map // uintptr to *frameMemory
	lastFrameWatch atomic.Uintptr
)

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
		screens = append(screens, frameOf(d))
	}
	return screens
}

// AppKit is touched from the main thread only. It runs on a goroutine of its
// own (see [Window.rememberFrame]): the window's Run blocks until the main
// thread takes the work, and the main thread is still finishing the first
// frame.
func platformRememberFrame(w *Window, memory *frameMemory, remembered Frame, restore bool) {
	watch := watchFrame(memory)
	// The window can have closed before the watch was stored.
	if w.frame.Load() != memory {
		platformForgetFrame(memory)
		return
	}
	w.onNativeView(func(view C.uintptr_t) {
		if restore {
			C.vgio_frame_set(view,
				C.double(remembered.X),
				C.double(remembered.Y),
				C.double(remembered.Width),
				C.double(remembered.Height),
			)
		}
		C.vgio_frame_observe(view, watch)
	})
}

func watchFrame(memory *frameMemory) C.uintptr_t {
	watch := lastFrameWatch.Add(1)
	frameWatches.Store(watch, memory)
	return C.uintptr_t(watch)
}

// So that a notification during teardown writes nothing.
func platformForgetFrame(memory *frameMemory) {
	frameWatches.Range(func(watch, m any) bool {
		if m == memory {
			frameWatches.Delete(watch)
		}
		return true
	})
}

// f runs on the main thread, and it does not run when the window has no view.
// The view can be freed already when Gio closed the window after a GPU error,
// so the native side compares it and does not read it. The exception is the
// hide, which runs while the view is new. Then Gio can also have
// no window left, and it runs f on this goroutine: the native side does
// nothing there.
func (w *Window) onNativeView(f func(view C.uintptr_t)) {
	w.window.Run(func() {
		w.viewMu.Lock()
		e, ok := w.view.(app.AppKitViewEvent)
		w.viewMu.Unlock()
		if ok && e.View != 0 {
			f(C.uintptr_t(e.View))
		}
	})
}

// It runs in the arm of each view event. The first one comes before Gio gives
// the window its delegate (see [platformHideWindow]).
func platformHoldFixedSize() { C.vgio_frame_install_zoom() }

// It runs in the arm of the first view event. Gio sends that event while it
// makes the window and waits until the arm has ended, so the window is hidden
// before Gio puts it on the screen.
func platformHideWindow(w *Window) {
	w.onNativeView(func(view C.uintptr_t) { C.vgio_frame_hide(view) })
}

func platformPlaceWindow(w *Window, kept Frame, haveKept bool) {
	w.onNativeView(func(view C.uintptr_t) {
		var in C.VgioPlacing
		if C.vgio_frame_placing(view, &in) == 0 {
			return
		}
		screens := make([]Frame, 0, frameDisplays)
		for _, s := range in.screens[:in.count] {
			screens = append(screens, frameOf(s))
		}
		f := frameOf(in.window)
		kept.Width, kept.Height = f.Width, f.Height
		if haveKept && titleBarOnScreen(kept, dpOf(in.titleBar), screens) {
			f = kept
		} else {
			f = centredOn(f, frameOf(in.home))
		}
		C.vgio_frame_move(view, C.double(f.X), C.double(f.Y))
	})
}

// The watch starts here, so that the place the window opens at is the
// baseline and is not written.
func platformShowWindow(w *Window, memory *frameMemory) {
	w.onNativeView(func(view C.uintptr_t) {
		C.vgio_frame_show(view)
		if memory != nil {
			C.vgio_frame_observe(view, watchFrame(memory))
		}
	})
}

// Called on the AppKit main thread, with the frame in top-left space and in
// points, which equal dp. It changes nothing on the main thread: the window's
// goroutine records the frame.
//
//export vgioFrameChanged
func vgioFrameChanged(watch C.uintptr_t, x, y, width, height C.double) {
	if memory, ok := frameWatches.Load(uintptr(watch)); ok {
		memory.(*frameMemory).report(Frame{
			X:      roundDp(float64(x)),
			Y:      roundDp(float64(y)),
			Width:  roundDp(float64(width)),
			Height: roundDp(float64(height)),
		})
	}
}

// The real-window test calls it.
func platformMoveWindow(w *Window, f Frame) {
	w.onNativeView(func(view C.uintptr_t) {
		C.vgio_frame_set(view, C.double(f.X), C.double(f.Y), C.double(f.Width), C.double(f.Height))
	})
}

// Test only. seen is false while the window is hidden.
func platformReadFrame(w *Window) (f Frame, seen bool) {
	w.onNativeView(func(view C.uintptr_t) {
		var in C.VgioPlacing
		if C.vgio_frame_placing(view, &in) != 0 {
			f, seen = frameOf(in.window), C.vgio_frame_test_seen(view) != 0
		}
	})
	return f, seen
}

func frameOf(f C.VgioFrame) Frame {
	return Frame{X: dpOf(f.x), Y: dpOf(f.y), Width: dpOf(f.width), Height: dpOf(f.height)}
}

func dpOf(v C.double) unit.Dp { return roundDp(float64(v)) }
