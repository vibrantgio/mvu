//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include "quit_darwin.h"
*/
import "C"

import "github.com/vibrantgio/mvu/internal/runs"

// In an init, so that an application gets the ordered quit without a call,
// and the method is there before Gio gives its delegate to AppKit.
func init() {
	C.vgio_quit_install()
}

// AppKit calls it on the main thread, so it must not wait: the windows close
// on that thread.
//
//export vgioQuitAsked
func vgioQuitAsked() C.int {
	ended := runs.CloseAll()
	select {
	case <-ended:
		return 1
	default:
	}
	go func() {
		<-ended
		// An application whose main does not end the process after its last
		// window would otherwise wait for the reply forever.
		C.vgio_quit_reply()
	}()
	return 0
}
