//go:build darwin

package desktop_test

import (
	"strings"
	"testing"
)

// displayAsleep reports whether a window child's output is Gio's failure
// to open a window while the display sleeps. Gio then fails to create its
// display link, releases the new view in (*window).init, and the release
// panics on the view's empty handle. A window test skips on this output
// only. Every other exit, a panic from another stack included, fails.
func displayAsleep(out []byte) bool {
	s := string(out)
	return strings.Contains(s, "panic: runtime/cgo: misuse of an invalid Handle") &&
		strings.Contains(s, "gioui.org/app.(*window).init(")
}

// The skip takes Gio's display-link panic only: the same panic from
// another stack, and a panic of a test's own code, fail.
func TestOnlyTheDisplayLinkPanicSkips(t *testing.T) {
	asleep := `panic: runtime/cgo: misuse of an invalid Handle

goroutine 1 [running, locked to thread]:
runtime/cgo.Handle.Value(0x3a48a66f78b8?)
	/usr/local/go/src/runtime/cgo/handle.go:130 +0x60
gioui.org/app.windowFor(...)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:392
gioui.org/app.gio_onDestroy(0x0)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:996 +0x24
gioui.org/app._Cfunc_CFRelease(0x8c0dcc000)
	_cgo_gotypes.go:176 +0x2c
gioui.org/app.(*window).init.func3(...)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:1076
gioui.org/app.(*window).init(0x3a48a673a000, 0x60?)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:1076 +0xd4
`
	otherStack := `panic: runtime/cgo: misuse of an invalid Handle

goroutine 1 [running, locked to thread]:
runtime/cgo.Handle.Value(0x3a48a66f78b8?)
	/usr/local/go/src/runtime/cgo/handle.go:130 +0x60
gioui.org/app.windowFor(...)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:392
gioui.org/app.gio_onDestroy(0x0)
	/Users/x/go/pkg/mod/gioui.org@v0.10.2/app/os_macos.go:996 +0x24
`
	ownPanic := `panic: runtime error: invalid memory address or nil pointer dereference
[signal SIGSEGV: segmentation violation]
`
	for _, c := range []struct {
		name string
		out  string
		want bool
	}{
		{"the display-link panic", asleep, true},
		{"the same panic from another stack", otherStack, false},
		{"a panic of the test's own code", ownPanic, false},
		{"a child that printed its own failure", "no first frame\n", false},
	} {
		if got := displayAsleep([]byte(c.out)); got != c.want {
			t.Errorf("%s: displayAsleep = %v, want %v", c.name, got, c.want)
		}
	}
}
