// A drag cannot be driven from a Go test, and Go does not support cgo in test
// files. So the stand-in drag source is native code in an internal package,
// and nothing outside this module can see it.
//
// Measured on macOS 26: draggingEntered:, draggingExited: and
// performDragOperation: answer a stand-in exactly as they answer a real drag.
// The fulfilment of a file promise cannot be driven: a promise written to the
// drag pasteboard in the receiving process asks the provider for its file
// name and then never asks for the file, because the writing belongs to a
// live drag session that no stand-in has. So a promised file's bytes arrive
// only from a real drag out of a real application.
package dropsource

type Promise struct {
	Name  string
	Bytes []byte
}

// url is empty for none, and promise is nil for none. One drag stands at a
// time: a second Begin replaces the first.
//
// Call Begin, Enter, Exit and Drop on the platform's main thread: they touch
// AppKit throughout.
func Begin(url string, promise *Promise) error { return begin(url, promise) }

// The frontmost window's content view gets the call, at x, y in window
// coordinates.
func Enter(x, y float64) (bool, error) { return send(enterDrag, x, y) }

func Exit() error { _, err := send(exitDrag, 0, 0); return err }

// x, y are in window coordinates.
func Drop(x, y float64) (bool, error) { return send(dropDrag, x, y) }

type call int

const (
	enterDrag call = iota
	exitDrag
	dropDrag
)
