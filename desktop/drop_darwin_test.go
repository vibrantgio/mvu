//go:build darwin

package desktop

import (
	"image"
	"slices"
	"testing"

	"gioui.org/app"

	"github.com/vibrantgio/mvu"
)

// adopt and release are split from the AppKit half so that this can be
// tested headless; the AppKit half needs a live window.

// The constructor's view-event subscription is left out, so a test controls
// the lifecycle by hand. The tracker goroutine is not started; raw is
// drained directly.
func bareTarget() *DropTarget {
	return &DropTarget{
		w:     mvu.NewWindow(app.Title("routing test")),
		zones: &ZoneGroup{},
		raw:   make(chan dragEvent, rawBuffer),
	}
}

func rawEvents(d *DropTarget) []dragEvent {
	var evs []dragEvent
	for {
		select {
		case ev := <-d.raw:
			evs = append(evs, ev)
		default:
			return evs
		}
	}
}

func hasTarget(view uintptr) bool {
	viewMu.Lock()
	defer viewMu.Unlock()
	return viewTargets[view] != nil
}

func TestDispatchRoutesPerView(t *testing.T) {
	a, b := bareTarget(), bareTarget()
	const viewA, viewB, viewUnknown = 0xA10, 0xB20, 0xC30
	a.adopt(viewA)
	b.adopt(viewB)
	defer a.release()
	defer b.release()

	dispatchRaw(viewA, dragEvent{kind: dragEnter, pos: image.Pt(1, 1)})
	dispatchRaw(viewB, dragEvent{kind: dragDrop, pos: image.Pt(2, 2), paths: []string{"/tmp/b"}})
	dispatchRaw(viewUnknown, dragEvent{kind: dragDrop, pos: image.Pt(3, 3), paths: []string{"/tmp/lost"}})

	evsA, evsB := rawEvents(a), rawEvents(b)
	if len(evsA) != 1 || evsA[0].kind != dragEnter {
		t.Fatalf("target A received %#v, want its one enter event", evsA)
	}
	if len(evsB) != 1 || evsB[0].kind != dragDrop || evsB[0].paths[0] != "/tmp/b" {
		t.Fatalf("target B received %#v, want its one drop event", evsB)
	}
}

func TestAdoptIsIdempotentAndSupersedes(t *testing.T) {
	d := bareTarget()
	const viewOld, viewNew = 0xD40, 0xD50

	d.adopt(viewOld)
	d.adopt(viewOld)
	if !hasTarget(viewOld) {
		t.Fatal("repeated adopt lost the entry")
	}

	d.adopt(viewNew)
	if hasTarget(viewOld) {
		t.Fatal("adopting a new view leaked the old entry")
	}
	if !hasTarget(viewNew) {
		t.Fatal("adopting a new view did not store it")
	}

	d.release()
	if hasTarget(viewNew) {
		t.Fatal("release leaked the entry")
	}
}

func TestReleaseStopsDeliveryAndLeaksNothing(t *testing.T) {
	d := bareTarget()
	const view = 0xE60
	d.adopt(view)
	d.release()
	d.release() // idempotent

	dispatchRaw(view, dragEvent{kind: dragDrop, pos: image.Pt(1, 1), paths: []string{"/tmp/late"}})
	if evs := rawEvents(d); len(evs) != 0 {
		t.Fatalf("released target still received %#v", evs)
	}
	if hasTarget(view) {
		t.Fatal("released view still in the routing map")
	}
}

// The register call routes through Window.Run, which without a driver would
// run AppKit code on this goroutine, so a valid event must not be sent here;
// only the invalid one is safe headless.
func TestHandleViewEventLifecycle(t *testing.T) {
	d := bareTarget()
	const view = 0xF70
	d.adopt(view) // stands in for the valid event's state half

	d.handleViewEvent(app.AppKitViewEvent{})
	if hasTarget(view) {
		t.Fatal("invalid view event did not release the view")
	}
}

// The receiving itself cannot be driven from a test, so the counting and
// assembly are driven directly.

func beginPromisedDropAfterExit(t *testing.T, d *DropTarget, view uintptr, pos image.Point, plain []string, promised int) uint64 {
	t.Helper()
	drop := beginPromisedDrop(view, pos, plain, promised)
	evs := rawEvents(d)
	if len(evs) != 1 || evs[0].kind != dragExit {
		t.Fatalf("a drop taken for its promises delivered %v, want the hover's exit", evs)
	}
	return drop
}

func promisedDropCount() int {
	promiseMu.Lock()
	defer promiseMu.Unlock()
	return len(promiseDrops)
}

func TestPromisedDropDeliversOnceTheLastFileIsIn(t *testing.T) {
	d := bareTarget()
	const view = 0xD10
	d.adopt(view)
	defer d.release()

	drop := beginPromisedDropAfterExit(t, d, view, image.Pt(7, 9), nil, 2)
	addPromisedFile(drop, "/tmp/mvu-desktop/one/first.m4a")
	if evs := rawEvents(d); len(evs) != 0 {
		t.Fatalf("the drop crossed with one file still promised: %v", evs)
	}
	addPromisedFile(drop, "/tmp/mvu-desktop/one/second.m4a")

	evs := rawEvents(d)
	if len(evs) != 1 {
		t.Fatalf("got %d events, want the one drop: %v", len(evs), evs)
	}
	if evs[0].kind != dragDrop {
		t.Fatalf("got kind %v, want dragDrop", evs[0].kind)
	}
	if evs[0].pos != image.Pt(7, 9) {
		t.Fatalf("got pos %v, want (7,9)", evs[0].pos)
	}
	want := []string{"/tmp/mvu-desktop/one/first.m4a", "/tmp/mvu-desktop/one/second.m4a"}
	if !slices.Equal(evs[0].paths, want) {
		t.Fatalf("got paths %v, want %v", evs[0].paths, want)
	}
	if promisedDropCount() != 0 {
		t.Fatal("the delivered drop is still being received")
	}
}

func TestPromisedDropCarriesPlainURLsFirst(t *testing.T) {
	d := bareTarget()
	const view = 0xD20
	d.adopt(view)
	defer d.release()

	drop := beginPromisedDropAfterExit(t, d, view, image.Pt(1, 2), []string{"/Users/someone/exists.txt"}, 1)
	addPromisedFile(drop, "/tmp/mvu-desktop/two/promised.m4a")

	evs := rawEvents(d)
	if len(evs) != 1 {
		t.Fatalf("got %d events, want one drop carrying both: %v", len(evs), evs)
	}
	want := []string{"/Users/someone/exists.txt", "/tmp/mvu-desktop/two/promised.m4a"}
	if !slices.Equal(evs[0].paths, want) {
		t.Fatalf("got paths %v, want %v", evs[0].paths, want)
	}
}

func TestFailedPromiseDeliversWhatArrived(t *testing.T) {
	d := bareTarget()
	const view = 0xD30
	d.adopt(view)
	defer d.release()

	drop := beginPromisedDropAfterExit(t, d, view, image.Pt(0, 0), []string{"/Users/someone/exists.txt"}, 2)
	addPromisedFile(drop, "/tmp/mvu-desktop/three/arrived.m4a")
	addPromisedFile(drop, "") // the promise the source did not fulfil

	evs := rawEvents(d)
	if len(evs) != 1 {
		t.Fatalf("got %d events, want the drop with what arrived: %v", len(evs), evs)
	}
	want := []string{"/Users/someone/exists.txt", "/tmp/mvu-desktop/three/arrived.m4a"}
	if !slices.Equal(evs[0].paths, want) {
		t.Fatalf("got paths %v, want %v", evs[0].paths, want)
	}
}

func TestEveryPromiseFailedDeliversNothing(t *testing.T) {
	d := bareTarget()
	const view = 0xD40
	d.adopt(view)
	defer d.release()

	addPromisedFile(beginPromisedDropAfterExit(t, d, view, image.Pt(0, 0), nil, 1), "")

	if evs := rawEvents(d); len(evs) != 0 {
		t.Fatalf("a drop with no file crossed anyway: %v", evs)
	}
	if promisedDropCount() != 0 {
		t.Fatal("the empty drop is still being received")
	}
}

func TestPromisedFilesAfterTheDropAreIgnored(t *testing.T) {
	d := bareTarget()
	const view = 0xD50
	d.adopt(view)
	defer d.release()

	drop := beginPromisedDropAfterExit(t, d, view, image.Pt(0, 0), nil, 1)
	addPromisedFile(drop, "/tmp/mvu-desktop/four/only.m4a")
	addPromisedFile(drop, "/tmp/mvu-desktop/four/late.m4a") // after the drop landed

	if evs := rawEvents(d); len(evs) != 1 {
		t.Fatalf("got %d events, want one: %v", len(evs), evs)
	}
}

func TestPromisedDropEndsTheHoverAtOnce(t *testing.T) {
	d := bareTarget()
	const view = 0xD60
	d.adopt(view)
	defer d.release()

	drop := beginPromisedDrop(view, image.Pt(3, 4), nil, 1)

	evs := rawEvents(d)
	if len(evs) != 1 {
		t.Fatalf("got %d events, want the hover's exit alone: %v", len(evs), evs)
	}
	if evs[0].kind != dragExit {
		t.Fatalf("got kind %v, want dragExit", evs[0].kind)
	}

	addPromisedFile(drop, "/tmp/mvu-desktop/five/arrived.m4a")
	evs = rawEvents(d)
	if len(evs) != 1 || evs[0].kind != dragDrop {
		t.Fatalf("got %v, want the drop once its file was in", evs)
	}
}
