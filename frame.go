package mvu

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"gioui.org/app"
	"gioui.org/unit"
)

// X and Y measure from the top-left corner of the primary screen, y downwards.
// The unit is dp on every platform, so a remembered frame survives a move
// between screens of different pixel densities.
type Frame struct {
	X      unit.Dp `json:"x"`
	Y      unit.Dp `json:"y"`
	Width  unit.Dp `json:"width,omitempty"`
	Height unit.Dp `json:"height,omitempty"`
}

type FrameOptions struct {
	// Empty means the OS config path from the application name; a test points
	// this at a temporary directory.
	Path string
	// Zero means the default delay. It exists so a test does not wait out the real one.
	Delay time.Duration
	// A second window's name gives its frame a file of its own. Empty means the
	// application's main window.
	Window string
	// PlaceOnly keeps the window's place and never its size, for a window that
	// asks for its size with [Window.FixSize]. Where the platform gives a window
	// its place, as macOS does, the window is not seen before the frame that
	// follows its first FixSize, so a window that never calls FixSize is never
	// seen. It opens at its kept place. When it has none, or its title bar would
	// be off every screen, it opens at the centre of the screen of the
	// application's main window. With no Path and no application name it keeps
	// nothing and opens at the centre. Elsewhere PlaceOnly does nothing.
	PlaceOnly bool
}

// A drag of a window's edge produces a change per frame. Half a second is past
// the end of a drag, and a quit inside it still writes, because the window's
// destruction flushes what is pending.
const frameDelay = 500 * time.Millisecond

// Enough of the window on a screen to see it and to grab it with the pointer.
// A remembered frame smaller than this is damaged, not obeyed.
const frameMinVisible = unit.Dp(64)

// Call it once at window construction, before the window renders. At most
// one FrameOptions is allowed; more is a programming error.
func RememberFrame(w *Window, appName string, options ...FrameOptions) error {
	if w == nil {
		return errors.New("mvu: RememberFrame needs a window")
	}
	if len(options) > 1 {
		return fmt.Errorf("mvu: RememberFrame takes at most one FrameOptions, got %d", len(options))
	}
	var opts FrameOptions
	if len(options) == 1 {
		opts = options[0]
	}
	path := opts.Path
	var err error
	if path == "" && !(opts.PlaceOnly && appName == "") {
		path, err = framePath(appName, opts.Window)
	}
	if opts.PlaceOnly && platformOwnsPosition() {
		// A window that can keep no place still opens at the centre.
		w.held = &heldWindow{}
	}
	if err != nil || path == "" {
		return err
	}
	delay := opts.Delay
	if delay <= 0 {
		delay = frameDelay
	}

	memory := &frameMemory{path: path, delay: delay, placeOnly: opts.PlaceOnly, wake: w.window.Invalidate}
	memory.write = func(f Frame) error { return saveFrame(memory.path, f) }

	if opts.PlaceOnly {
		if w.held != nil {
			w.held.kept, w.held.haveKept = loadPlace(path)
			w.frame.Store(memory)
		}
		return nil
	}

	remembered, restore := rememberedFrame(path, platformScreens())
	if restore {
		// Applied before the event loop starts, so Gio folds it into the window's
		// initial configuration and the first frame has the remembered size, with no
		// visible jump.
		w.Option(app.Size(remembered.Width, remembered.Height))
	}
	w.rememberFrame(memory, remembered, restore)
	return nil
}

func framePath(appName, window string) (string, error) {
	if appName == "" {
		return "", errors.New("mvu: RememberFrame needs an application name")
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		return "", err
	}
	// The prefix keeps a window's file apart from the application's own files.
	file := "window.json"
	if window != "" {
		file = "window-" + window + ".json"
	}
	return filepath.Join(dir, appName, file), nil
}

// An empty screens list means the platform cannot say where the screens are,
// and the position is taken on trust: those platforms never restore a
// position.
func rememberedFrame(path string, screens []Frame) (Frame, bool) {
	f, ok := loadFrame(path)
	if !ok {
		return Frame{}, false
	}
	if len(screens) > 0 && !frameOnScreen(f, screens) {
		return Frame{}, false
	}
	return f, true
}

func loadFrame(path string) (Frame, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Frame{}, false
	}
	var f Frame
	if err := json.Unmarshal(data, &f); err != nil {
		return Frame{}, false
	}
	if !f.plausible() {
		return Frame{}, false
	}
	return f, true
}

// A size in the file is not read: a window that keeps its place only takes no
// size from a file.
func loadPlace(path string) (Frame, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return Frame{}, false
	}
	// Pointers, because a file that names no place must not mean the corner.
	var place struct{ X, Y *unit.Dp }
	if err := json.Unmarshal(data, &place); err != nil || place.X == nil || place.Y == nil {
		return Frame{}, false
	}
	return Frame{X: *place.X, Y: *place.Y}, true
}

func saveFrame(path string, f Frame) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, data, 0o644)
}

func (f Frame) plausible() bool {
	for _, v := range []unit.Dp{f.X, f.Y, f.Width, f.Height} {
		if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
			return false
		}
	}
	return f.Width >= frameMinVisible && f.Height >= frameMinVisible
}

// Overlap rather than containment: a window that the user hangs off an edge
// comes back. The threshold keeps a window that a departed screen took with
// it from coming back invisible.
func frameOnScreen(f Frame, screens []Frame) bool {
	if !f.plausible() {
		return false
	}
	for _, s := range screens {
		wide := min(f.X+f.Width, s.X+s.Width) - max(f.X, s.X)
		high := min(f.Y+f.Height, s.Y+s.Height) - max(f.Y, s.Y)
		if wide >= frameMinVisible && high >= frameMinVisible {
			return true
		}
	}
	return false
}

// The user takes a window by its title bar, so the title bar decides, and not
// the window's area: a window can cover a screen with its title bar above it.
// Half of the bar's height is enough to take it, for a window that the user
// left against the Dock.
func titleBarOnScreen(f Frame, bar unit.Dp, screens []Frame) bool {
	for _, s := range screens {
		wide := min(f.X+f.Width, s.X+s.Width) - max(f.X, s.X)
		high := min(f.Y+bar, s.Y+s.Height) - max(f.Y, s.Y)
		if wide >= min(frameMinVisible, f.Width) && high >= bar/2 {
			return true
		}
	}
	return false
}

// A window that is taller than the screen starts at the screen's top, so that
// its title bar is on the screen.
func centredOn(f, screen Frame) Frame {
	f.X = roundDp(float64(screen.X + (screen.Width-f.Width)/2))
	f.Y = max(roundDp(float64(screen.Y+(screen.Height-f.Height)/2)), screen.Y)
	return f
}

// Changes arrive on macOS from the native window's notifications and elsewhere
// from each frame event. The window's goroutine records both, so the debounce
// is here rather than at either source.
type frameMemory struct {
	path      string
	delay     time.Duration
	placeOnly bool
	// A field, so that a test can count the writes of a burst without a file system.
	write func(Frame) error

	// The platform's reports wait here until the window's goroutine takes them
	// (see [frameMemory.report]). opened holds the first report, the baseline.
	due      atomic.Bool
	reported atomic.Bool
	opened   atomic.Pointer[Frame]
	latest   atomic.Pointer[Frame]
	wake     func()

	// The window's goroutine is the one writer; a test reads from its own goroutine.
	mu          sync.Mutex
	current     Frame
	haveCurrent bool
	pending     bool
	timer       *time.Timer
}

// The first frame is the baseline and writes nothing: it is what the file
// holds or the application's default. Frames arrive per rendered frame on
// some platforms, so most repeat and write nothing.
func (m *frameMemory) record(f Frame) {
	if m.placeOnly {
		// A window that grows with its content has not left its place.
		f.Width, f.Height = 0, 0
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if !m.haveCurrent {
		m.current, m.haveCurrent = f, true
		return
	}
	if f == m.current {
		return
	}
	m.current = f
	m.pending = true
	if m.timer == nil {
		m.timer = time.AfterFunc(m.delay, m.elapse)
		return
	}
	m.timer.Reset(m.delay)
}

// Called on the platform's main thread. It wakes the window from a goroutine
// of its own, because Gio's Invalidate takes the window's lock, and on the
// main thread that lock can deadlock. Each wake costs the window one frame,
// so a drag that moves the window draws it.
func (m *frameMemory) report(f Frame) {
	if m.reported.Swap(true) {
		m.latest.Store(&f)
	} else {
		m.opened.Store(&f)
	}
	if m.wake != nil {
		go m.wake()
	}
}

// Runs on the timer's goroutine. It writes nothing: the window's goroutine
// writes the file.
func (m *frameMemory) elapse() {
	m.due.Store(true)
	if m.wake != nil {
		m.wake()
	}
}

// Runs on the window's goroutine. It reads latest before opened: report
// writes opened before any latest, so the baseline is recorded first.
func (m *frameMemory) takeReports() {
	latest := m.latest.Swap(nil)
	if opened := m.opened.Swap(nil); opened != nil {
		m.record(*opened)
	}
	if latest != nil {
		m.record(*latest)
	}
	if m.due.Swap(false) {
		m.flush()
	}
}

// Runs on the window's goroutine. A failed write is dropped and not tried
// again.
func (m *frameMemory) flush() {
	m.mu.Lock()
	pending, f := m.pending, m.current
	m.pending = false
	m.mu.Unlock()
	if !pending {
		return
	}
	_ = m.write(f)
}

// A resize that the user made inside the delay is the change they most expect
// to find again.
func (m *frameMemory) stop() {
	m.mu.Lock()
	if m.timer != nil {
		m.timer.Stop()
	}
	m.mu.Unlock()
	m.flush()
}

// Sub-dp differences are a pixel grid showing through, not a change the user
// made; writing on them would defeat the debounce.
func frameFromPixels(width, height int, metric unit.Metric) Frame {
	scale := metric.PxPerDp
	if scale <= 0 {
		scale = 1
	}
	return Frame{
		Width:  roundDp(float64(width) / float64(scale)),
		Height: roundDp(float64(height) / float64(scale)),
	}
}

func roundDp(v float64) unit.Dp {
	return unit.Dp(math.Round(v))
}

// A window that is not seen before it has its place and its size. The window's
// goroutine owns it once Render runs.
type heldWindow struct {
	kept     Frame
	haveKept bool

	placed, shown bool
}

// Runs on the window's goroutine after each event. A new size can come before
// the window is shown, and the centre depends on the size, so each one places
// the window again. The window is shown after a frame at its size, so the user
// sees no frame of an earlier size.
func (w *Window) settleHeld(resized, drew bool) {
	h := w.held
	if h == nil || h.shown {
		return
	}
	switch {
	case resized:
		platformPlaceWindow(w, h.kept, h.haveKept)
		h.placed = true
	case drew && h.placed:
		h.shown = true
		platformShowWindow(w, w.frame.Load())
	}
}

// The first configuration notification is the earliest moment the native
// window exists. The goroutine is required: during that notification the main
// thread is parked in Gio's frame handoff, and a synchronous hop deadlocks.
func (w *Window) rememberFrame(memory *frameMemory, remembered Frame, restore bool) {
	w.frame.Store(memory)
	if !platformOwnsPosition() {
		return
	}
	var once sync.Once
	w.OnConfigure(func() {
		once.Do(func() { go platformRememberFrame(w, memory, remembered, restore) })
	})
}

// It runs on every frame of every window, so the nil check comes first. Where
// the platform reports the whole frame, a size with no position would
// overwrite the remembered position with a zero.
func (w *Window) recordFrame(width, height int, metric unit.Metric) {
	memory := w.frame.Load()
	if memory == nil || platformOwnsPosition() {
		return
	}
	memory.record(frameFromPixels(width, height, metric))
}

// It detaches the memory so a late report finds nothing.
func (w *Window) stopFrameMemory() {
	if memory := w.frame.Swap(nil); memory != nil {
		platformForgetFrame(memory)
		memory.takeReports()
		memory.stop()
	}
}
