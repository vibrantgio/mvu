package mvu

import (
	"slices"
	"sync"
	"testing"
	"time"

	"gioui.org/app"

	"github.com/reactivego/rx"
)

// Render's FrameEvent arm calls notifyFirstFrame, so these tests call it in
// place of a real OS window. app.Window.Option is safe headless: with no
// driver it only records the options.

func TestOptionNotifiesRegistrantsInOrder(t *testing.T) {
	w := NewWindow(app.Title("seam"))

	var order []string
	w.OnConfigure(func() { order = append(order, "first") })
	w.OnConfigure(func() { order = append(order, "second") })

	if len(order) != 0 {
		t.Fatalf("registration before the first frame fired %v; want no calls", order)
	}

	w.Option(app.Title("changed"))

	want := []string{"first", "second"}
	if len(order) != len(want) || order[0] != want[0] || order[1] != want[1] {
		t.Fatalf("after one Option call, notifications = %v; want %v", order, want)
	}

	w.Option(app.Title("changed again"))

	if len(order) != 4 {
		t.Fatalf("after two Option calls, %d notifications; want 4 (every call notifies)", len(order))
	}
}

func TestFirstFrameNotifiesExactlyOnce(t *testing.T) {
	w := NewWindow(app.Title("seam"))

	calls := 0
	w.OnConfigure(func() { calls++ })

	w.notifyFirstFrame()
	if calls != 1 {
		t.Fatalf("first frame fired %d notifications; want 1", calls)
	}

	w.notifyFirstFrame() // every subsequent frame is a no-op on this path
	w.notifyFirstFrame()
	if calls != 1 {
		t.Fatalf("repeated frames fired %d notifications; want still 1 (first frame only)", calls)
	}

	w.Option(app.Title("changed"))
	if calls != 2 {
		t.Fatalf("Option after first frame fired %d notifications; want 2", calls)
	}
}

func TestLateRegistrationFiresImmediately(t *testing.T) {
	w := NewWindow(app.Title("seam"))
	w.notifyFirstFrame()

	calls := 0
	w.OnConfigure(func() { calls++ })
	if calls != 1 {
		t.Fatalf("late registration fired %d notifications; want 1 immediate call", calls)
	}

	w.Option(app.Title("changed"))
	if calls != 2 {
		t.Fatalf("Option after late registration fired %d notifications; want 2", calls)
	}
}

func TestRawHandleBypassesNotification(t *testing.T) {
	w := NewWindow(app.Title("seam"))

	calls := 0
	w.OnConfigure(func() { calls++ })

	raw := w.Window()
	if raw == nil {
		t.Fatal("Window() returned nil; the raw handle must stay reachable")
	}
	raw.Option(app.Title("changed behind the seam's back"))

	if calls != 0 {
		t.Fatalf("raw-handle Option fired %d notifications; want 0 (documented bypass)", calls)
	}
}

func TestRegistrantMayRegisterDuringNotification(t *testing.T) {
	w := NewWindow(app.Title("seam"))

	lateCalls := 0
	registered := false
	w.OnConfigure(func() {
		if !registered {
			registered = true
			w.OnConfigure(func() { lateCalls++ })
		}
	})

	w.Option(app.Title("changed")) // must not deadlock; new registrant not in this round
	if lateCalls != 0 {
		t.Fatalf("registrant added during notification ran %d times in the same round; want 0", lateCalls)
	}

	w.Option(app.Title("changed again"))
	if lateCalls != 1 {
		t.Fatalf("registrant added during a previous notification ran %d times; want 1", lateCalls)
	}
}

// Render's app.ViewEvent arm calls forwardViewEvent, so these tests call it
// in place of a real OS window, with events from makeViewEvent in the
// viewevent_*_test.go files.

func collectViewEvents(t *testing.T, w *Window) (func() []app.ViewEvent, rx.Subscription) {
	t.Helper()
	var mu sync.Mutex
	var seen []app.ViewEvent
	sub := w.ViewEvents().Subscribe(rx.GoroutineContext(), func(next app.ViewEvent, err error, done bool) {
		if !done {
			mu.Lock()
			seen = append(seen, next)
			mu.Unlock()
		}
	})
	snapshot := func() []app.ViewEvent {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
	return snapshot, sub
}

func awaitViewEvents(t *testing.T, snapshot func() []app.ViewEvent, cond func([]app.ViewEvent) bool) []app.ViewEvent {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if seen := snapshot(); cond(seen) {
			return seen
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met before timeout; view events seen: %v", snapshot())
	return nil
}

func TestViewEventsBuffersInitialEventForLateSubscriber(t *testing.T) {
	w := NewWindow(app.Title("seam"))
	initial := makeViewEvent(0x1)

	w.forwardViewEvent(initial) // Render's arm fires before anyone subscribes

	snapshot, sub := collectViewEvents(t, w)
	defer sub.Unsubscribe()

	seen := awaitViewEvents(t, snapshot, func(seen []app.ViewEvent) bool { return len(seen) > 0 })
	if seen[0] != initial {
		t.Fatalf("late subscriber received %v; want the buffered initial event %v", seen[0], initial)
	}
}

func TestViewEventsKeepsLatestOnOverflow(t *testing.T) {
	w := NewWindow(app.Title("seam"))
	capacity := cap(w.viewEvents)
	total := capacity + 3
	for i := 1; i <= total; i++ {
		w.forwardViewEvent(makeViewEvent(uintptr(i)))
	}

	snapshot, sub := collectViewEvents(t, w)
	defer sub.Unsubscribe()

	seen := awaitViewEvents(t, snapshot, func(seen []app.ViewEvent) bool { return len(seen) >= capacity })
	first, lastEv := viewIDOf(seen[0]), viewIDOf(seen[len(seen)-1])
	if want := uintptr(total - capacity + 1); first != want {
		t.Fatalf("oldest surviving event has id %#x; want %#x (evict-oldest)", first, want)
	}
	if lastEv != uintptr(total) {
		t.Fatalf("latest event has id %#x; want %#x (the newest event must never be dropped)", lastEv, uintptr(total))
	}
}

func TestViewEventsDeliversInOrderWhileSubscribed(t *testing.T) {
	w := NewWindow(app.Title("seam"))
	snapshot, sub := collectViewEvents(t, w)
	defer sub.Unsubscribe()

	attach := makeViewEvent(0x1)
	detach := invalidViewEvent()
	w.forwardViewEvent(attach)
	w.forwardViewEvent(detach)

	seen := awaitViewEvents(t, snapshot, func(seen []app.ViewEvent) bool { return len(seen) >= 2 })
	if got := seen[0]; got != attach || !got.Valid() {
		t.Fatalf("first event = %v (Valid()=%t); want the valid attach event", got, got.Valid())
	}
	if got := seen[1]; got != detach || got.Valid() {
		t.Fatalf("second event = %v (Valid()=%t); want the invalid detach event", got, got.Valid())
	}
}

// The window's Option notifies the registrants, so the count of notifications
// is the count of applied sizes.
func TestFixSizeAppliesTheNewestRequestOnce(t *testing.T) {
	w := NewWindow()
	var applied int
	w.OnConfigure(func() { applied++ })
	w.FixSize(400, 80)
	w.FixSize(400, 120)
	if s := w.fixed.Load(); s == nil || s.height != 120 {
		t.Fatalf("the held request is %v, want the newest, 400 × 120", s)
	}
	w.afterEvent(false)
	w.afterEvent(false)
	if applied != 1 {
		t.Fatalf("two events applied %d sizes, want 1", applied)
	}
	if w.fixed.Load() != nil {
		t.Fatal("the request stays after Render's goroutine applied it")
	}
}
