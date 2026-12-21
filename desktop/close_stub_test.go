//go:build !darwin

package desktop

import (
	"testing"
	"time"
)

// Away from macOS the close is Gio's own close action, so the window leaving
// the screen and the destroy event are Gio's own, verified where Gio is. Gio
// keeps an action asked for before there is a window and performs it when
// the window arrives.
func TestTheCloseIsHandedToGio(t *testing.T) {
	w := testWindow(t)

	done := make(chan struct{})
	go func() {
		closeWindow(w)
		closeWindow(w) // asking twice is the application's right
		close(done)
	}()

	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("closeWindow blocked; the stub must hand the ask over and return")
	}
}
