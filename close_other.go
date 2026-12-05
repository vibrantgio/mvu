//go:build !darwin

package mvu

import "gioui.org/app"

// platformEndOnClose does nothing here: Gio's close of a window raises the
// destroy event on these platforms, and the event ends the run.
func platformEndOnClose(app.ViewEvent) {}
