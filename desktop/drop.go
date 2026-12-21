package desktop

import (
	"log"
	"os"
	"sync"

	"gioui.org/app"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/mvu"
)

// 64 is far more than a human hover produces between pipeline reads.
const rawBuffer = 64

// The tracker owns its goroutine and may block here briefly; the buffer only
// smooths bursts.
const msgBuffer = 16

// Construct it with [NewDropTarget] before the window starts rendering and
// merge [DropTarget.Messages] into the application's message stream. Windows
// never share a DropTarget: each window gets its own, with its own ZoneGroup.
type DropTarget struct {
	w     *mvu.Window
	zones *ZoneGroup
	kinds []string

	raw  chan dragEvent
	msgs chan mvu.Message

	closeOnce sync.Once

	mu   sync.Mutex
	view uintptr // 0 while detached
}

// A kind this package does not implement panics, so an unsupported kind
// fails at construction rather than as silently refused drags. zones must
// not be nil; an application that wants window-level drops records a single
// zone covering the window. Call it once per window, before the window
// starts rendering: the target subscribes the window's ViewEvents stream,
// which is single-subscriber, so the application must not subscribe it as
// well.
func NewDropTarget(w *mvu.Window, zones *ZoneGroup, kinds ...string) *DropTarget {
	if zones == nil {
		panic("desktop: NewDropTarget requires a ZoneGroup (record one zone covering the window for window-level drops)")
	}
	if len(kinds) == 0 {
		kinds = []string{FileURLs}
	}
	for _, k := range kinds {
		if k != FileURLs {
			panic("desktop: unsupported drop kind " + k + " (desktop.FileURLs is the one kind registered today)")
		}
	}
	d := &DropTarget{
		w:     w,
		zones: zones,
		kinds: kinds,
		raw:   make(chan dragEvent, rawBuffer),
		msgs:  make(chan mvu.Message, msgBuffer),
	}
	go d.track()
	w.ViewEvents().Subscribe(rx.GoroutineContext(), func(e app.ViewEvent, err error, done bool) {
		if done {
			d.close()
			return
		}
		d.handleViewEvent(e)
	})
	return d
}

// Subscribe it once: it is backed by a per-target channel, and two
// subscriptions would compete for the same messages.
func (d *DropTarget) Messages() rx.Observable[mvu.Message] {
	return rx.Recv(d.msgs)
}

func (d *DropTarget) track() {
	tr := newHoverTracker(d.zones.Hit)
	for ev := range d.raw {
		msgs := tr.step(ev)
		if ev.kind == dragDrop && len(msgs) == 0 {
			debugf("desktop: drop of %d path(s) at %v outside every zone — silence by design", len(ev.paths), ev.pos)
		}
		for _, m := range msgs {
			d.msgs <- m
		}
	}
	close(d.msgs)
}

// The callbacks run on the platform's UI thread, where blocking freezes the
// compositor mid-drag. On a full buffer the oldest event goes, never the
// newest: buffered hover events are superseded by every later one, and the
// newest event may be the drop itself. Events reach the loop through this
// channel, never through a frame operation: a frame op recorded outside its
// own frame is dropped silently, and a drag callback has no frame at all.
func (d *DropTarget) sendRaw(ev dragEvent) {
	for {
		select {
		case d.raw <- ev:
			return
		default:
		}
		select {
		case <-d.raw:
		default:
		}
	}
}

// The platform side guarantees no native callback can reach sendRaw after
// release returns.
func (d *DropTarget) close() {
	d.closeOnce.Do(func() {
		d.release()
		close(d.raw)
	})
}

// Read lazily so an application can set either variable early in main,
// before any window exists.
var debugEnabled = sync.OnceValue(func() bool {
	return os.Getenv("VGIO_DESKTOP_DEBUG") != "" || os.Getenv("VGIO_DROP_DEBUG") != ""
})

// Off by default: a library logs nothing unasked.
func debugf(format string, args ...any) {
	if debugEnabled() {
		log.Printf(format, args...)
	}
}
