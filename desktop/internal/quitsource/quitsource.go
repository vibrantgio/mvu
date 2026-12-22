// Go does not support cgo in test files, so the quit's sender is native code
// in an internal package, and nothing outside this module can see it.
package quitsource

// Quit sends the quit Apple event, as the Dock's Quit does. False means that
// the platform knows no such application or did not send the event.
func Quit(pid int) bool { return quit(pid) }

// PressQuit puts Cmd-Q in the event queue of the calling process. AppKit then
// runs the quit inside the handling of a key event, which the Apple event does
// not. False means that the process has no window on screen.
//
// Any goroutine except one on the main thread.
func PressQuit() bool { return pressQuit() }

// HoldView keeps the view, which a view event names, until the process ends,
// as AppKit keeps the key window's view during Cmd-Q.
func HoldView(view uintptr) { holdView(view) }
