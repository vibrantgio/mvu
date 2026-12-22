// The runtime opens and ends the runs, and mvu/desktop's quit hook closes
// them. The package is internal, because an application that waits for
// CloseAll in its update never ends: the runs wait for the update.
package runs

import "sync"

// The platform's quit concerns every window of the process, so the runs are
// the process's, not a window's.
var all struct {
	sync.Mutex
	open map[*Run]struct{}
	// Nil unless CloseAll waits for the runs to end.
	ended chan struct{}
}

type Run struct{ closing chan struct{} }

func Open() *Run {
	r := &Run{closing: make(chan struct{})}
	all.Lock()
	defer all.Unlock()
	if all.open == nil {
		all.open = make(map[*Run]struct{})
	}
	all.open[r] = struct{}{}
	// A window can open after the quit asked the others to close, and the
	// quit waits for it too.
	if all.ended != nil {
		close(r.closing)
	}
	return r
}

// The result closes when the quit asks the run's window to close. It is a
// channel, so nothing of the window runs on the platform's main thread, which
// calls CloseAll.
func (r *Run) Closing() <-chan struct{} { return r.closing }

// The caller waits for the result before its Render ends: an application ends
// its process when its main window's Render ends, and at a quit the messages
// of its other windows must reach the update first. A second call for one run
// changes nothing.
func (r *Run) End() <-chan struct{} {
	all.Lock()
	defer all.Unlock()
	delete(all.open, r)
	ended := all.ended
	if ended == nil {
		return closed()
	}
	if len(all.open) == 0 {
		all.ended = nil
		close(ended)
	}
	return ended
}

// It never blocks. The result closes when no run is open, and is closed
// already when none was.
func CloseAll() <-chan struct{} {
	all.Lock()
	defer all.Unlock()
	if all.ended != nil {
		return all.ended
	}
	if len(all.open) == 0 {
		return closed()
	}
	all.ended = make(chan struct{})
	for r := range all.open {
		close(r.closing)
	}
	return all.ended
}

func closed() <-chan struct{} {
	c := make(chan struct{})
	close(c)
	return c
}
