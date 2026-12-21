//go:build (linux && !android) || freebsd || openbsd

package mvu

import "gioui.org/app"

// Real platform events: app.ViewEvent's unexported method keeps test fakes
// out of the interface.

// id must be nonzero, or the event is the invalid zero value.
func makeViewEvent(id uintptr) app.ViewEvent {
	return app.X11ViewEvent{Window: id}
}

func invalidViewEvent() app.ViewEvent {
	return app.X11ViewEvent{}
}

func viewIDOf(ev app.ViewEvent) uintptr {
	return ev.(app.X11ViewEvent).Window
}
