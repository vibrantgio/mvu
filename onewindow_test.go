package mvu

import (
	"sync"
	"testing"
	"time"
)

// oneWindowProbe is a OneWindow whose run waits until the test closes the
// window, and whose raise counts. No window opens: a Window with no run
// loop has no native window.
type oneWindowProbe struct {
	o *OneWindow

	mu      sync.Mutex
	started []*Window
	raised  []*Window
	closes  map[*Window]chan struct{}
	ended   chan *Window
}

func newOneWindowProbe() *oneWindowProbe {
	p := &oneWindowProbe{closes: map[*Window]chan struct{}{}, ended: make(chan *Window, 4)}
	p.o = NewOneWindow(func(w *Window) error {
		p.mu.Lock()
		closed := make(chan struct{})
		p.started = append(p.started, w)
		p.closes[w] = closed
		p.mu.Unlock()
		<-closed
		p.ended <- w
		return nil
	})
	p.o.raise = func(w *Window) {
		p.mu.Lock()
		p.raised = append(p.raised, w)
		p.mu.Unlock()
	}
	return p
}

// close ends the run of w, as the platform's close does, and waits until
// the OneWindow has let it go.
func (p *oneWindowProbe) close(t *testing.T, w *Window) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		p.mu.Lock()
		c := p.closes[w]
		p.mu.Unlock()
		if c != nil {
			close(c)
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("the window's run never started")
		}
		time.Sleep(time.Millisecond)
	}
	select {
	case <-p.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("the window's run did not end")
	}
	for p.o.Window() == w {
		if time.Now().After(deadline) {
			t.Fatal("the OneWindow still holds the closed window")
		}
		time.Sleep(time.Millisecond)
	}
}

func (p *oneWindowProbe) counts() (started, raised int) {
	p.mu.Lock()
	defer p.mu.Unlock()
	return len(p.started), len(p.raised)
}

// The first Show opens one window, and a second Show brings that window to
// the front and opens no other.
func TestShowOpensOneWindowAndRaisesIt(t *testing.T) {
	p := newOneWindowProbe()
	if p.o.Window() != nil {
		t.Fatal("a new OneWindow has a window open")
	}
	p.o.Show()
	w := p.o.Window()
	if w == nil {
		t.Fatal("Show opened no window")
	}
	if !w.endOnClose {
		t.Fatal("the window's close does not end its run")
	}
	p.o.Show()
	if got := p.o.Window(); got != w {
		t.Fatal("the second Show opened another window")
	}
	_, raised := p.counts()
	if raised != 1 || p.raised[0] != w {
		t.Fatalf("the second Show raised %d windows, want the open one once", raised)
	}
	p.close(t, w)
	if started, _ := p.counts(); started != 1 {
		t.Fatalf("two Shows ran %d windows, want 1", started)
	}
}

// Two Shows before the first window draws open one window.
func TestTwoShowsBeforeTheFirstFrameOpenOneWindow(t *testing.T) {
	p := newOneWindowProbe()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); p.o.Show() }()
	}
	wg.Wait()
	w := p.o.Window()
	p.close(t, w)
	if started, raised := p.counts(); started != 1 || raised != 1 {
		t.Fatalf("two Shows ran %d windows and raised %d, want 1 and 1", started, raised)
	}
}

// After the user closes the window, the next Show opens a new window.
func TestShowAfterTheCloseOpensANewWindow(t *testing.T) {
	p := newOneWindowProbe()
	p.o.Show()
	first := p.o.Window()
	p.close(t, first)
	if p.o.Window() != nil {
		t.Fatal("the closed window is still open")
	}
	p.o.Show()
	second := p.o.Window()
	if second == nil || second == first {
		t.Fatal("the Show after the close opened no new window")
	}
	p.close(t, second)
	if started, raised := p.counts(); started != 2 || raised != 0 {
		t.Fatalf("ran %d windows and raised %d, want 2 and 0", started, raised)
	}
}

// Two raises of a window whose run has not read an event do not race.
// The run's goroutine performs the raise; a raise asks for it and waits
// for nothing.
func TestTwoRaisesOfAWindowDoNotRace(t *testing.T) {
	w := NewWindow()
	var wg sync.WaitGroup
	for range 2 {
		wg.Add(1)
		go func() { defer wg.Done(); w.Raise() }()
	}
	wg.Wait()
	time.Sleep(50 * time.Millisecond)
}
