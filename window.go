package mvu

import (
	"context"
	"log"
	"slices"
	"sync"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/io/event"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu/internal/runs"
)

type Window struct {
	window     *app.Window
	messageOps chan MessageOp
	viewEvents chan app.ViewEvent

	configMu    sync.Mutex
	onConfigure []func()
	configured  bool

	// Atomic: Render's goroutine reads it on every frame, and the caller of
	// RememberFrame writes it once.
	frame atomic.Pointer[frameMemory]

	// RememberFrame sets it before the run starts.
	held *heldWindow

	// A [OneWindow] sets it before the run starts.
	endOnClose bool

	// Raise sets it from any goroutine, and Render's goroutine performs it: Gio's
	// Perform is safe only on the goroutine that reads the window's events.
	raise atomic.Bool

	// Render's goroutine applies it, for the reason that raise gives.
	fixed atomic.Pointer[fixedSize]

	// view is a native handle that Gio does not retain for the window. Gio
	// sends the event that ends it and waits until Render's goroutine has taken
	// it, so the handle is valid while viewMu is held. The exception is a
	// native window that Gio closes itself after a GPU error.
	viewMu  sync.Mutex
	view    app.ViewEvent
	closing bool

	readersMu sync.Mutex
	readers   []<-chan struct{}
}

type fixedSize struct {
	width, height unit.Dp
}

// View events come in attach/detach pairs, so four holds two full cycles
// before a subscriber attaches.
const viewEventBuffer = 4

func NewWindow(options ...app.Option) *Window {
	w := new(app.Window)
	w.Option(options...)
	return &Window{
		window:     w,
		messageOps: make(chan MessageOp, 1),
		viewEvents: make(chan app.ViewEvent, viewEventBuffer),
	}
}

// Options applied through this handle bypass [Window.OnConfigure], so
// native-window adjustments can disappear. Use [Window.Option].
func (w *Window) Window() *app.Window {
	return w.window
}

// Applying options makes Gio rebuild the native window's configuration, which
// can undo adjustments made directly to the native window. The notification
// lets registrants apply them again.
func (w *Window) Option(options ...app.Option) {
	w.window.Option(options...)
	w.notifyConfigure()
}

// f runs after the first frame, after every [Window.Option] call, and at once
// when the first frame has already passed. There is no unregistration. f must
// be idempotent and may run before the native window exists. f runs on the
// goroutine that triggered it; a registrant that needs a platform thread
// dispatches to it itself.
func (w *Window) OnConfigure(f func()) {
	w.configMu.Lock()
	w.onConfigure = append(w.onConfigure, f)
	configured := w.configured
	w.configMu.Unlock()
	if configured {
		f()
	}
}

// The funcs run outside the mutex, so a registrant may call OnConfigure or
// Option without a deadlock.
func (w *Window) notifyConfigure() {
	w.configMu.Lock()
	registered := slices.Clone(w.onConfigure)
	w.configMu.Unlock()
	for _, f := range registered {
		f()
	}
}

// Gio configures the native window before any caller can register, so Render
// calls this from its FrameEvent arm; only the first call notifies.
func (w *Window) notifyFirstFrame() {
	w.configMu.Lock()
	if w.configured {
		w.configMu.Unlock()
		return
	}
	w.configured = true
	registered := slices.Clone(w.onConfigure)
	w.configMu.Unlock()
	for _, f := range registered {
		f()
	}
}

// It never blocks. The wake runs on a goroutine of its own: Gio's Invalidate
// takes the window's lock, and on the platform's main thread that lock can
// deadlock.
func (w *Window) Raise() {
	w.raise.Store(true)
	go w.window.Invalidate()
}

// An Invalidate cannot carry the request: Gio drops an Invalidate while it
// still handles an earlier one, and a minimized window can get no later event.
func (w *Window) requestClose() {
	w.viewMu.Lock()
	defer w.viewMu.Unlock()
	w.closing = true
	if w.view != nil {
		platformClose(w.view)
	}
}

// A close that was requested before the native view existed happens here.
func (w *Window) recordView(e app.ViewEvent) {
	w.viewMu.Lock()
	defer w.viewMu.Unlock()
	w.view = nil
	if e != nil && e.Valid() {
		w.view = e
		if w.closing {
			platformClose(e)
		}
	}
}

// For a window whose view has left it. Gio sends its destroy event only when
// the platform frees the view. A quit can start inside a platform event that
// keeps the view, as Cmd-Q does, and that event ends only after the quit. So
// at a quit the run ends without the destroy event, and the result is false.
//
// The events have one reader at a time, as Gio needs: the caller waits for the
// goroutine, and after false it must not read again. The goroutine reads on
// then, because Gio's main thread waits until each event is read. It stops at
// the destroy event: a later Window.Event would open a new window.
func (w *Window) eventOrQuit(closing <-chan struct{}) (event.Event, bool) {
	next := make(chan event.Event, 1)
	go func() { next <- w.window.Event() }()
	select {
	case e := <-next:
		return e, true
	case <-closing:
	}
	// The destroy event carries the error of the run, and the select above
	// chooses at random when both are ready.
	select {
	case e := <-next:
		return e, true
	default:
	}
	go func() {
		e := <-next
		for {
			if _, ok := e.(app.DestroyEvent); ok {
				return
			}
			e = w.window.Event()
		}
	}()
	return nil, false
}

// Runs on Render's goroutine after each event; after a frame event, once the
// frame is given to Gio.
func (w *Window) afterEvent(drew bool) {
	if memory := w.frame.Load(); memory != nil {
		memory.takeReports()
	}
	if w.raise.Swap(false) {
		w.window.Perform(system.ActionRaise)
	}
	s := w.fixed.Swap(nil)
	if s != nil {
		w.Option(app.Size(s.width, s.height), app.MinSize(s.width, s.height), app.MaxSize(s.width, s.height))
	}
	w.settleHeld(s != nil, drew)
}

// The window's layout calls it, on the window's goroutine, only when the size
// changes: each request makes Gio draw a frame again. A request from another
// goroutine waits for the window's next event.
func (w *Window) FixSize(width, height unit.Dp) {
	w.fixed.Store(&fixedSize{width: width, height: height})
}

// The stream completes when the window closes. [Window.Render] ends only after
// each subscriber has handled the last message, and also what the subscriber
// adds after the window's stream, for example with EndWith: an application
// ends its process when Render ends. So a subscriber must not wait for
// Render, and must not add a stream that never completes. A subscriber that
// only passes the messages on to a goroutine of its own has handled them when
// it has passed them on. Render does not wait for a subscriber on a serial
// scheduler.
//
// At a quit Gio can destroy the window while the update handles the last
// messages. A call of [Window.Option] for the closing window, or of Run on
// [Window.Window], can then wait forever.
func (w *Window) Messages() rx.Observable[Message] {
	messages := rx.Map(rx.Recv(w.messageOps), func(msgOp MessageOp) Message { return msgOp.Message })
	return func(observe rx.Observer[Message], scheduler rx.Scheduler, subscriber rx.Subscriber) {
		// A serial scheduler runs nothing until its owner waits for it, and
		// the owner can do that after Render, so Render does not wait for it.
		if scheduler.IsConcurrent() {
			read := make(chan struct{})
			w.readersMu.Lock()
			w.readers = append(w.readers, read)
			w.readersMu.Unlock()
			// The completion of this stream is too early: EndWith sends its
			// values after it, on another goroutine. The subscriber ends when
			// the whole stream that it reads has completed.
			subscriber.OnUnsubscribe(func() { close(read) })
		}
		messages(observe, scheduler, subscriber)
	}
}

func (w *Window) awaitReaders() {
	w.readersMu.Lock()
	readers := w.readers
	w.readers = nil
	w.readersMu.Unlock()
	for _, read := range readers {
		<-read
	}
}

// Subscribe it once: two subscriptions compete for the same channel. The first
// view event arrives before the first frame, and a buffer of four holds it;
// subscribing before [Window.Render] starts makes an overflow unreachable. An
// invalid event means the native view left its window: drop every handle
// taken from the previous event.
func (w *Window) ViewEvents() rx.Observable[app.ViewEvent] {
	return rx.Recv(w.viewEvents)
}

// It never blocks the render goroutine: a subscriber may not exist. On a full
// buffer it drops the OLDEST event: Gio keeps a view event's handles only
// until the next view event, so a stale handle is a use-after-free. Eviction
// happens only when nothing is subscribed, so it cannot race a delivery.
func (w *Window) forwardViewEvent(e app.ViewEvent) {
	for {
		select {
		case w.viewEvents <- e:
			return
		default:
		}
		select {
		case <-w.viewEvents:
		default:
		}
	}
}

// Gio's frame protocol is synchronous: if the flush is delivered before Frame
// is called, the next Frame deadlocks. So events are read and Frame is called
// on one goroutine. Never call Gio from a goroutine of your own. The one
// exception is eventOrQuit, which keeps one reader at a time.
func (w *Window) Render(layers ...rx.Observable[layout.Widget]) rx.Subscription {
	blank := func(gtx layout.Context) layout.Dimensions {
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
	initial := make([]layout.Widget, len(layers))
	for i := range layers {
		layers[i] = layers[i].StartWith(blank)
		initial[i] = blank
	}

	var current atomic.Pointer[[]layout.Widget]
	current.Store(&initial)

	var layersSub rx.Subscription
	if len(layers) > 0 {
		layersSub = rx.CombineLatest(layers...).Subscribe(rx.GoroutineContext(), func(next []layout.Widget, err error, done bool) {
			if !done && next != nil {
				cp := make([]layout.Widget, len(next))
				copy(cp, next)
				current.Store(&cp)
				w.window.Invalidate()
			}
		})
	}

	loop := rx.Observable[struct{}](func(observe rx.Observer[struct{}], scheduler rx.Scheduler, subscriber rx.Subscriber) {
		ops := new(op.Ops)
		var run *runs.Run
		viewLeft := false
		end := func(err error) {
			w.recordView(nil)
			w.stopFrameMemory()
			if w.messageOps != nil {
				close(w.messageOps)
				w.messageOps = nil
			}
			// The layers stay subscribed until the last message is
			// handled: the loop writes each model to them, and a layer
			// that stops reading would block the loop.
			w.awaitReaders()
			if layersSub != nil {
				layersSub.Unsubscribe()
			}
			if w.viewEvents != nil {
				close(w.viewEvents)
				w.viewEvents = nil
			}
			<-run.End()
			observe(struct{}{}, err, true)
		}
		scheduler.ScheduleRecursive(func(again func()) {
			if !subscriber.Subscribed() {
				return
			}
			if run == nil {
				run = runs.Open()
				subscriber.OnUnsubscribe(func() { run.End() })
				go func() {
					select {
					case <-run.Closing():
						w.requestClose()
					case <-subscriber.Context().Done():
					}
				}()
			}
			var e event.Event
			if viewLeft {
				next, ok := w.eventOrQuit(run.Closing())
				if !ok {
					end(nil)
					return
				}
				e = next
			} else {
				e = w.window.Event()
			}
			if kLogEvents {
				log.Printf("event: %[1]T %[1]v\n", e)
			}
			drew := false
			switch e := e.(type) {
			case app.DestroyEvent:
				end(e.Err)
				return
			case app.FrameEvent:
				w.notifyFirstFrame()
				w.recordFrame(e.Size.X, e.Size.Y, e.Metric)
				gtx := app.NewContext(ops, e)
				var frameMessages []MessageOp
				registerCollector(ops, &frameMessages)
				snapshot := *current.Load()
				for _, layer := range snapshot {
					layer(gtx)
				}
				unregisterCollector(ops)
				e.Frame(gtx.Ops)
				drew = true
				for _, msgOp := range frameMessages {
					w.messageOps <- msgOp
				}
			case app.ViewEvent:
				// app.ViewEvent is an interface, so this arm matches every
				// platform's concrete type.
				if w.endOnClose {
					platformEndOnClose(e)
				}
				viewLeft = !e.Valid()
				w.recordView(e)
				platformHoldFixedSize()
				if w.held != nil && !w.held.shown && !viewLeft {
					platformHideWindow(w)
				}
				w.forwardViewEvent(e)
			}
			w.afterEvent(drew)
			again()
		})
	})

	return loop.Subscribe(context.Background(), func(struct{}, error, bool) {})
}
