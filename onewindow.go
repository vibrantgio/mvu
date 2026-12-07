package mvu

import (
	"log"
	"sync"

	"gioui.org/app"
)

// OneWindow keeps at most one window of a kind open, as an application keeps
// one Settings window. [OneWindow.Show] opens the window when none is open,
// and brings the open window to the front otherwise. The user closes the
// window with its close button, its run ends, and the next Show opens a new
// window. The application's other windows stay in use while it is open.
//
// Declare it once, beside the main window. The Settings item posts a
// message, and the application's update function calls Show when the
// message arrives:
//
//	settings := mvu.NewOneWindow(func(w *mvu.Window) error {
//		return w.Render(layers...).Wait()
//	}, app.Title("Settings"))
//	desktop.SettingsItem(OpenSettings{})
//
//	// In the update function:
//	case OpenSettings:
//		settings.Show()
type OneWindow struct {
	options []app.Option
	run     func(*Window) error

	mu   sync.Mutex
	open *Window
	runs int

	// raise brings w to the front. It is [Window.Raise]; a test replaces it.
	raise func(w *Window)
}

// NewOneWindow returns a OneWindow that has no window open. Each window it
// opens is a new [Window] with options, and run draws it: run returns when
// the window is destroyed, as [Window.Render]'s Wait and [Run] return.
func NewOneWindow(run func(w *Window) error, options ...app.Option) *OneWindow {
	return &OneWindow{
		options: append([]app.Option(nil), options...),
		run:     run,
		raise:   (*Window).Raise,
	}
}

// Show opens the window when none is open, and brings the open window to the
// front otherwise. It never blocks: run gets a goroutine of its own, and the
// raise does not wait for the platform. Two calls before the first window
// draws open one window.
func (o *OneWindow) Show() {
	o.mu.Lock()
	if w := o.open; w != nil {
		o.mu.Unlock()
		o.raise(w)
		return
	}
	w := NewWindow(o.options...)
	w.endOnClose = true
	o.open = w
	o.runs++
	o.mu.Unlock()
	go func() {
		if err := o.run(w); err != nil {
			log.Printf("mvu: the window's run ended with %v", err)
		}
		o.mu.Lock()
		if o.open == w {
			o.open = nil
		}
		o.mu.Unlock()
	}()
}

// Window returns the open window, or nil when no window is open.
func (o *OneWindow) Window() *Window {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.open
}
