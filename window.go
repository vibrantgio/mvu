package mvu

import (
	"context"
	"log"
	"slices"
	"sync"
	"sync/atomic"

	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/layout"
	"gioui.org/op"
	"gioui.org/unit"

	"github.com/reactivego/rx"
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

	// A [OneWindow] sets it before the run starts.
	endOnClose bool

	// Raise sets it from any goroutine, and Render's goroutine performs it: Gio's
	// Perform is safe only on the goroutine that reads the window's events.
	raise atomic.Bool

	// Render's goroutine applies it, for the reason that raise gives.
	fixed atomic.Pointer[fixedSize]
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

// Runs on Render's goroutine after each event; after a frame event, once the
// frame is given to Gio.
func (w *Window) afterEvent() {
	if memory := w.frame.Load(); memory != nil {
		memory.takeReports()
	}
	if w.raise.Swap(false) {
		w.window.Perform(system.ActionRaise)
	}
	if s := w.fixed.Swap(nil); s != nil {
		w.Option(app.Size(s.width, s.height), app.MinSize(s.width, s.height), app.MaxSize(s.width, s.height))
	}
}

// The window's layout calls it, on the window's goroutine, only when the size
// changes: each request makes Gio draw a frame again. A request from another
// goroutine waits for the window's next event.
func (w *Window) FixSize(width, height unit.Dp) {
	w.fixed.Store(&fixedSize{width: width, height: height})
}

func (w *Window) Messages() rx.Observable[Message] {
	return rx.Map(rx.Recv(w.messageOps), func(msgOp MessageOp) Message { return msgOp.Message })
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
// on one goroutine. Never call Gio from a goroutine of your own.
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
		scheduler.ScheduleRecursive(func(again func()) {
			if !subscriber.Subscribed() {
				return
			}
			e := w.window.Event()
			if kLogEvents {
				log.Printf("event: %[1]T %[1]v\n", e)
			}
			switch e := e.(type) {
			case app.DestroyEvent:
				w.stopFrameMemory()
				if layersSub != nil {
					layersSub.Unsubscribe()
				}
				if w.messageOps != nil {
					close(w.messageOps)
					w.messageOps = nil
				}
				if w.viewEvents != nil {
					close(w.viewEvents)
					w.viewEvents = nil
				}
				observe(struct{}{}, e.Err, true)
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
				for _, msgOp := range frameMessages {
					w.messageOps <- msgOp
				}
			case app.ViewEvent:
				// app.ViewEvent is an interface, so this arm matches every
				// platform's concrete type.
				if w.endOnClose {
					platformEndOnClose(e)
				}
				w.forwardViewEvent(e)
			}
			w.afterEvent()
			again()
		})
	})

	return loop.Subscribe(context.Background(), func(struct{}, error, bool) {})
}
