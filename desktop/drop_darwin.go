//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include "drop_darwin.h"
*/
import "C"

import (
	"image"
	"strings"
	"sync"
	"unsafe"

	"gioui.org/app"
)

// Gio's windows all share one view class, so adding the drag selectors to it
// is per-class, process-global and permanent: exactly once per process,
// however many windows and drop targets exist.
var addDropMethodsOnce sync.Once

// The drag callbacks re-enter Go from Objective-C carrying nothing but the
// view's `self` pointer, so a pointer-keyed registry behind a mutex is the
// only bridge. dispatchRaw holds viewMu across lookup AND delivery so that
// release can guarantee no callback still touches a target after the entry
// is gone.
var (
	viewMu      sync.Mutex
	viewTargets = map[uintptr]*DropTarget{}
)

// Registration is per view instance, so EVERY valid event registers again.
// The invalid event is a real event, not an error: every native reference
// taken from the previous event is dead, and any other code holding one
// must drop it.
func (d *DropTarget) handleViewEvent(e app.ViewEvent) {
	ake, ok := e.(app.AppKitViewEvent)
	if !ok {
		return
	}
	if ake.Valid() {
		d.adopt(ake.View)
		d.register(ake.View)
	} else {
		d.release()
	}
}

// An attach of a different view supersedes the old entry so nothing leaks.
func (d *DropTarget) adopt(view uintptr) {
	d.mu.Lock()
	old := d.view
	d.view = view
	d.mu.Unlock()

	viewMu.Lock()
	if old != 0 && old != view {
		delete(viewTargets, old)
	}
	viewTargets[view] = d
	viewMu.Unlock()
}

// A retained stale view pointer is a use-after-free waiting for a window
// close. No AppKit call is made, not even an unregister, because touching
// the view on its way out is exactly the hazard. Holding viewMu for the
// delete guarantees that once release returns, no drag callback can reach
// this target again.
func (d *DropTarget) release() {
	d.mu.Lock()
	view := d.view
	d.view = 0
	d.mu.Unlock()
	if view == 0 {
		return
	}
	viewMu.Lock()
	if viewTargets[view] == d {
		delete(viewTargets, view)
	}
	viewMu.Unlock()
	debugf("desktop: drop target released view %#x", view)
}

// The window's Run is the only sanctioned door to the native event-loop
// thread; calling AppKit from any other goroutine appears to work and then
// fails intermittently.
func (d *DropTarget) register(view uintptr) {
	d.w.Window().Run(func() {
		addDropMethodsOnce.Do(func() {
			n := C.vgio_drop_add_methods(C.uintptr_t(view))
			debugf("desktop: drop selectors added to the shared view class (%d added)", int(n))
		})
		C.vgio_drop_register(C.uintptr_t(view))
		debugf("desktop: drop target registered for view %#x", view)
	})
}

// An unknown view delivers nowhere, silently: the window it belonged to is
// gone or leaving. sendRaw never blocks, so holding the lock across the
// delivery does not hold up the AppKit main thread.
func dispatchRaw(view uintptr, ev dragEvent) {
	viewMu.Lock()
	defer viewMu.Unlock()
	if d := viewTargets[view]; d != nil {
		d.sendRaw(ev)
	}
}

// Called from draggingEntered:, draggingUpdated: and draggingExited: on the
// AppKit main thread. scale is re-read for this very event, because a window
// can move between displays of different scale mid-drag. For an exit the
// coordinates are meaningless and ignored by the tracker.
//
//export vgioDropUpdate
func vgioDropUpdate(view C.uintptr_t, kind C.int, x, y, viewHeight, scale C.double) {
	dispatchRaw(uintptr(view), dragEvent{
		kind: dragKind(kind),
		pos:  gioPoint(float64(x), float64(y), float64(viewHeight), float64(scale)),
	})
}

// Called from performDragOperation: on the AppKit main thread for a drop
// whose files all exist already. paths holds count NUL-terminated UTF-8
// paths laid end to end; NUL is the one byte a POSIX path cannot contain.
//
//export vgioDropPaths
func vgioDropPaths(view C.uintptr_t, paths *C.char, length, count C.int, x, y, viewHeight, scale C.double) {
	dispatchRaw(uintptr(view), dragEvent{
		kind:  dragDrop,
		pos:   gioPoint(float64(x), float64(y), float64(viewHeight), float64(scale)),
		paths: dropPaths(paths, length, count),
	})
}

// An empty buffer is no paths at all, not one empty path: a drop of
// promises alone arrives that way.
func dropPaths(paths *C.char, length, count C.int) []string {
	if count <= 0 || length <= 0 {
		return nil
	}
	raw := C.GoBytes(unsafe.Pointer(paths), length)
	split := strings.Split(strings.TrimSuffix(string(raw), "\x00"), "\x00")
	if len(split) != int(count) {
		debugf("desktop: drop path count mismatch: got %d, expected %d", len(split), int(count))
	}
	return split
}

// Called from performDragOperation: on the AppKit main thread for a drop
// that carries file promises.
//
//export vgioDropPromiseBegin
func vgioDropPromiseBegin(view C.uintptr_t, paths *C.char, length, count, promised C.int, x, y, viewHeight, scale C.double) C.uint64_t {
	return C.uint64_t(beginPromisedDrop(uintptr(view),
		gioPoint(float64(x), float64(y), float64(viewHeight), float64(scale)),
		dropPaths(paths, length, count), int(promised)))
}

// Called from a promise reader, on the package's queue rather than the main
// thread. Exactly one of path and failure is set. Reaching Go from that
// queue is safe: the view registry is behind a mutex and the hand-off to the
// window's stream never blocks.
//
//export vgioDropPromiseFile
func vgioDropPromiseFile(drop C.uint64_t, path, failure *C.char) {
	if path != nil {
		addPromisedFile(uint64(drop), C.GoString(path))
		return
	}
	reason := ""
	if failure != nil {
		reason = C.GoString(failure)
	}
	debugf("desktop: a promised file did not arrive: %s", reason)
	addPromisedFile(uint64(drop), "")
}

// A drop that carries promises completes after the drag is over, once the
// last reader has run. The table is package-level for the same reason the
// view registry is: the reader calls re-enter Go carrying nothing but the
// id. A window destroyed mid-receiving leaves the drop routed nowhere.
var (
	promiseMu    sync.Mutex
	promiseLast  uint64
	promiseDrops = map[uint64]*promisedDrop{}
)

// received grows in the order the files were written, which is an order
// rather than a race because the package's queue runs one reader at a time.
type promisedDrop struct {
	view      uintptr
	pos       image.Point
	plain     []string
	received  []string
	remaining int
}

// The hover ends here: the drag is over the moment the drop is taken, and a
// zone left to be un-highlighted by the delivery would stay highlighted for
// as long as writing the files takes.
func beginPromisedDrop(view uintptr, pos image.Point, plain []string, promised int) uint64 {
	promiseMu.Lock()
	promiseLast++
	drop := promiseLast
	promiseDrops[drop] = &promisedDrop{
		view: view, pos: pos, plain: plain, remaining: promised,
	}
	promiseMu.Unlock()

	dispatchRaw(view, dragEvent{kind: dragExit})
	return drop
}

// A failed promise costs its own file and nothing else, because a source
// that promises five files and writes four has still handed the application
// four. A drop that received nothing is silent: a message with no paths
// would say a drop happened and hand the application nothing.
func addPromisedFile(drop uint64, path string) {
	promiseMu.Lock()
	d := promiseDrops[drop]
	if d == nil {
		promiseMu.Unlock()
		debugf("desktop: a promised file arrived for drop %d, which is not being received", drop)
		return
	}
	if path != "" {
		d.received = append(d.received, path)
	}
	d.remaining--
	if d.remaining > 0 {
		promiseMu.Unlock()
		return
	}
	delete(promiseDrops, drop)
	promiseMu.Unlock()

	paths := make([]string, 0, len(d.plain)+len(d.received))
	paths = append(paths, d.plain...)
	paths = append(paths, d.received...)
	if len(paths) == 0 {
		debugf("desktop: a drop of promises alone delivered no file")
		return
	}
	dispatchRaw(d.view, dragEvent{kind: dragDrop, pos: d.pos, paths: paths})
}
