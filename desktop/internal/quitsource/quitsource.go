// Go does not support cgo in test files, so the quit's sender is native code
// in an internal package, and nothing outside this module can see it.
package quitsource

// Quit sends the quit Apple event, as the Dock's Quit does. False means that
// the platform knows no such application or did not send the event.
func Quit(pid int) bool { return quit(pid) }
