package mvu

import (
	"log"
	"sync"

	"gioui.org/app"
)

// Declare it once, beside the main window. The application's update calls
// Show when the Settings item's message arrives.
type OneWindow struct {
	options []app.Option
	run     func(*Window) error

	mu   sync.Mutex
	open *Window
	runs int

	// A test replaces it.
	raise func(w *Window)
}

// run must return when the window is destroyed, as [Window.Render]'s Wait and
// [Run] return.
func NewOneWindow(run func(w *Window) error, options ...app.Option) *OneWindow {
	return &OneWindow{
		options: append([]app.Option(nil), options...),
		run:     run,
		raise:   (*Window).Raise,
	}
}

// It never blocks: run gets a goroutine of its own, and the raise does not
// wait for the platform.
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

func (o *OneWindow) Window() *Window {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.open
}
