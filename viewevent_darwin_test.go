//go:build darwin

package mvu

import "gioui.org/app"

// Real platform events: app.ViewEvent's unexported method keeps test fakes
// out of the interface.

// id must be nonzero, or the event is the invalid zero value.
func makeViewEvent(id uintptr) app.ViewEvent {
	return app.AppKitViewEvent{View: id, Layer: 0x2}
}

func invalidViewEvent() app.ViewEvent {
	return app.AppKitViewEvent{}
}

func viewIDOf(ev app.ViewEvent) uintptr {
	return ev.(app.AppKitViewEvent).View
}
