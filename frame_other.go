//go:build !darwin

package mvu

// On these platforms neither Gio's [app.Config] nor any window option carries
// a window's position, so a remembered position is loaded and ignored.

func platformOwnsPosition() bool { return false }

func platformScreens() []Frame { return nil }

// Unreachable: [Window.rememberFrame] starts it only where the platform owns the position.
func platformRememberFrame(*Window, *frameMemory, Frame, bool) {}

func platformForgetFrame(*frameMemory) {}

func platformHoldFixedSize() {}

// Never called: only a platform that owns the position holds a window.
func platformHideWindow(*Window) {}

func platformPlaceWindow(*Window, Frame, bool) {}

func platformShowWindow(*Window, *frameMemory) {}
