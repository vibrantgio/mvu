//go:build !darwin

package mvu

import "gioui.org/app"

// Gio's close of a window raises the destroy event on these platforms, and the
// event ends the run.
func platformEndOnClose(app.ViewEvent) {}

// Only the quit hook of mvu/desktop asks for it, and the hook is on macOS alone.
func platformClose(app.ViewEvent) {}
