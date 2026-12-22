package mvu

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/unit"
)

// These tests need no real window. A real window adds only the source of the
// frames, and both sources go into frameMemory.record, which the tests call
// directly.

// A counter in place of the file: a file looks the same after one write and
// after ten.
type countingWrites struct {
	mu    sync.Mutex
	calls int
	last  Frame
}

func (c *countingWrites) write(f Frame) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.calls++
	c.last = f
	return nil
}

func (c *countingWrites) state() (int, Frame) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.calls, c.last
}

func TestFrameRoundTripsThroughAFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "nested", "window.json")
	want := Frame{X: -320, Y: 96, Width: 1200, Height: 800}

	if err := saveFrame(path, want); err != nil {
		t.Fatalf("saveFrame: %v", err)
	}
	got, ok := loadFrame(path)
	if !ok {
		t.Fatalf("loadFrame(%q) refused the frame it had just written", path)
	}
	if got != want {
		t.Fatalf("round trip = %+v; want %+v", got, want)
	}
}

func TestRememberedFrameFallsBackToDefaults(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name    string
		content string // "" means write no file at all
	}{
		{name: "missing"},
		{name: "corrupt", content: "{not json at all"},
		{name: "wrong shape", content: `["1200","800"]`},
		{name: "collapsed", content: `{"x":10,"y":10,"width":0,"height":0}`},
		{name: "too small to grab", content: `{"x":10,"y":10,"width":12,"height":12}`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(dir, c.name+".json")
			if c.content != "" {
				if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
					t.Fatalf("writing the case file: %v", err)
				}
			}
			if got, ok := rememberedFrame(path, nil); ok {
				t.Fatalf("rememberedFrame accepted %+v; want the defaults left alone", got)
			}
		})
	}
}

func TestRememberedFrameRejectsAFrameOffEveryScreen(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	frame := Frame{X: 2000, Y: 100, Width: 1200, Height: 800}
	if err := saveFrame(path, frame); err != nil {
		t.Fatalf("saveFrame: %v", err)
	}
	// The second screen is where the frame was written; only the first is
	// still attached.
	primary := Frame{X: 0, Y: 0, Width: 1920, Height: 1080}

	if _, ok := rememberedFrame(path, []Frame{primary}); ok {
		t.Fatalf("rememberedFrame restored %+v onto screens it no longer lands on", frame)
	}
	second := Frame{X: 1920, Y: 0, Width: 1920, Height: 1080}
	got, ok := rememberedFrame(path, []Frame{primary, second})
	if !ok {
		t.Fatalf("rememberedFrame refused %+v with the screen it lands on attached", frame)
	}
	if got != frame {
		t.Fatalf("rememberedFrame = %+v; want %+v", got, frame)
	}
}

func TestFrameOnScreenMeasuresOverlap(t *testing.T) {
	screens := []Frame{{X: 0, Y: 0, Width: 1920, Height: 1080}}
	cases := []struct {
		name string
		f    Frame
		want bool
	}{
		{"wholly on", Frame{X: 100, Y: 100, Width: 800, Height: 600}, true},
		{"hanging off the right edge", Frame{X: 1800, Y: 100, Width: 800, Height: 600}, true},
		{"barely on", Frame{X: 1900, Y: 100, Width: 800, Height: 600}, false},
		{"above the top", Frame{X: 100, Y: -600, Width: 800, Height: 600}, false},
		{"wholly off", Frame{X: 4000, Y: 100, Width: 800, Height: 600}, false},
		{"no screens at all", Frame{X: 100, Y: 100, Width: 800, Height: 600}, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			list := screens
			if c.name == "no screens at all" {
				list = nil
			}
			if got := frameOnScreen(c.f, list); got != c.want {
				t.Fatalf("frameOnScreen(%+v) = %v; want %v", c.f, got, c.want)
			}
		})
	}
}

func TestFrameMemoryWritesOnceForABurst(t *testing.T) {
	writes := new(countingWrites)
	memory := &frameMemory{delay: 60 * time.Millisecond, write: writes.write}
	memory.wake = memory.takeReports // the window's goroutine, as a timer wakes it

	memory.record(Frame{X: 100, Y: 100, Width: 1200, Height: 800}) // the baseline
	last := Frame{}
	for i := 1; i <= 8; i++ {
		last = Frame{X: 100, Y: 100, Width: unit.Dp(1200 + i), Height: 800}
		memory.record(last)
	}

	if calls, _ := writes.state(); calls != 0 {
		t.Fatalf("the burst wrote %d times before the delay had passed; want 0", calls)
	}
	waitForWrites(t, writes, 1)
	calls, got := writes.state()
	if calls != 1 {
		t.Fatalf("the burst wrote %d times; want exactly 1", calls)
	}
	if got != last {
		t.Fatalf("the burst wrote %+v; want the frame it ended on, %+v", got, last)
	}
}

func TestFrameMemoryWritesNothingUntilTheFirstChange(t *testing.T) {
	writes := new(countingWrites)
	memory := &frameMemory{delay: 10 * time.Millisecond, write: writes.write}
	memory.wake = memory.takeReports // the window's goroutine, as a timer wakes it

	opened := Frame{X: 100, Y: 100, Width: 1200, Height: 800}
	for range 5 {
		memory.record(opened)
	}
	time.Sleep(80 * time.Millisecond)
	if calls, _ := writes.state(); calls != 0 {
		t.Fatalf("an unchanged window wrote %d times; want 0", calls)
	}

	moved := Frame{X: 240, Y: 100, Width: 1200, Height: 800}
	memory.record(moved)
	waitForWrites(t, writes, 1)
	if _, got := writes.state(); got != moved {
		t.Fatalf("the first change wrote %+v; want %+v", got, moved)
	}
}

func TestFrameMemoryWritesWhatIsPendingOnStop(t *testing.T) {
	writes := new(countingWrites)
	memory := &frameMemory{delay: time.Hour, write: writes.write}

	memory.record(Frame{X: 100, Y: 100, Width: 1200, Height: 800})
	resized := Frame{X: 100, Y: 100, Width: 1400, Height: 900}
	memory.record(resized)

	memory.stop()
	calls, got := writes.state()
	if calls != 1 {
		t.Fatalf("stop wrote %d times; want exactly 1", calls)
	}
	if got != resized {
		t.Fatalf("stop wrote %+v; want %+v", got, resized)
	}

	// Nothing is pending any more, so a second stop writes nothing.
	memory.stop()
	if calls, _ := writes.state(); calls != 1 {
		t.Fatalf("a second stop wrote again, %d writes in total; want 1", calls)
	}
}

// No native window: the test hands the change to the memory that the call
// attached.
func TestRememberFrameReachesTheFileItWasGiven(t *testing.T) {
	path := filepath.Join(t.TempDir(), "vaultview", "window.json")
	w := NewWindow(app.Title("frame memory"))
	if err := RememberFrame(w, "", FrameOptions{Path: path, Delay: time.Hour}); err != nil {
		t.Fatalf("RememberFrame: %v", err)
	}
	memory := w.frame.Load()
	if memory == nil {
		t.Fatal("RememberFrame attached no frame memory to the window")
	}

	memory.record(Frame{X: 10, Y: 10, Width: 1200, Height: 800}) // the baseline
	moved := Frame{X: 300, Y: 220, Width: 1024, Height: 768}
	memory.record(moved)
	w.stopFrameMemory()

	got, ok := loadFrame(path)
	if !ok {
		t.Fatalf("nothing readable at %q after the window was destroyed", path)
	}
	if got != moved {
		t.Fatalf("the file holds %+v; want %+v", got, moved)
	}
	if w.frame.Load() != nil {
		t.Fatal("the destroyed window still holds its frame memory")
	}
}

func TestRememberFrameRefusesWhatItCannotResolve(t *testing.T) {
	w := NewWindow(app.Title("frame memory"))
	if err := RememberFrame(w, ""); err == nil {
		t.Fatal("RememberFrame with no application name and no path returned no error")
	}
	if err := RememberFrame(w, "vaultview", FrameOptions{}, FrameOptions{}); err == nil {
		t.Fatal("RememberFrame with two FrameOptions returned no error")
	}
	if err := RememberFrame(nil, "vaultview"); err == nil {
		t.Fatal("RememberFrame with no window returned no error")
	}
}

func TestFramePathSitsUnderTheApplicationName(t *testing.T) {
	got, err := framePath("vaultview", "")
	if err != nil {
		t.Fatalf("framePath: %v", err)
	}
	dir, err := os.UserConfigDir()
	if err != nil {
		t.Skipf("no OS config directory here: %v", err)
	}
	want := filepath.Join(dir, "vaultview", "window.json")
	if got != want {
		t.Fatalf("framePath = %q; want %q", got, want)
	}
	second, err := framePath("vaultview", "settings")
	if want := filepath.Join(dir, "vaultview", "window-settings.json"); err != nil || second != want {
		t.Fatalf("framePath of a second window = %q, %v; want %q", second, err, want)
	}
}

func TestAPlaceIsReadWithoutASize(t *testing.T) {
	for _, c := range []struct {
		name, content string
		want          Frame
		ok            bool
	}{
		{"a place", `{"x":120,"y":-80}`, Frame{X: 120, Y: -80}, true},
		{"a place with a size", `{"x":120,"y":80,"width":900,"height":700}`, Frame{X: 120, Y: 80}, true},
		{"no place", `{"width":900,"height":700}`, Frame{}, false},
		{"corrupt", `{not json`, Frame{}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "window.json")
			if err := os.WriteFile(path, []byte(c.content), 0o644); err != nil {
				t.Fatal(err)
			}
			if got, ok := loadPlace(path); got != c.want || ok != c.ok {
				t.Fatalf("loadPlace = %+v, %v; want %+v, %v", got, ok, c.want, c.ok)
			}
		})
	}
}

func TestAPlaceOnlyMemoryWritesAMoveAndNoSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	memory := &frameMemory{path: path, delay: time.Hour, placeOnly: true}
	memory.write = func(f Frame) error { return saveFrame(path, f) }
	memory.record(Frame{X: 100, Y: 100, Width: 400, Height: 200})
	memory.record(Frame{X: 100, Y: 100, Width: 400, Height: 300})
	memory.stop()
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("a window that only grew wrote a file (%v)", err)
	}
	memory.record(Frame{X: 240, Y: 100, Width: 400, Height: 300})
	memory.stop()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if want := "{\n  \"x\": 240,\n  \"y\": 100\n}"; string(data) != want {
		t.Fatalf("the file holds %s, want %s", data, want)
	}
}

func TestTitleBarOnScreen(t *testing.T) {
	below := Frame{X: 0, Y: 25, Width: 1920, Height: 1000}
	above := Frame{X: 0, Y: -1080, Width: 1920, Height: 1080}
	const bar = 32
	for _, c := range []struct {
		name    string
		x, y    unit.Dp
		screens []Frame
		want    bool
	}{
		{"wholly on", 100, 100, []Frame{below}, true},
		{"hanging off the right edge", 1920 - 64, 100, []Frame{below}, true},
		{"too little at the right edge", 1920 - 63, 100, []Frame{below}, false},
		{"half the title bar at the bottom", 100, 1025 - bar/2, []Frame{below}, true},
		{"below the bottom", 100, 1025 - bar/2 + 1, []Frame{below}, false},
		{"the title bar on a screen that is gone", 100, -60, []Frame{below}, false},
		{"the title bar on the screen above", 100, -60, []Frame{below, above}, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := titleBarOnScreen(Frame{X: c.x, Y: c.y, Width: 400, Height: 300}, bar, c.screens); got != c.want {
				t.Fatalf("titleBarOnScreen = %v; want %v", got, c.want)
			}
		})
	}
}

func TestCentredOn(t *testing.T) {
	screen := Frame{X: 1000, Y: -200, Width: 1600, Height: 900}
	if got, want := centredOn(Frame{Width: 400, Height: 300}, screen), (Frame{X: 1600, Y: 100, Width: 400, Height: 300}); got != want {
		t.Fatalf("centredOn = %+v; want %+v", got, want)
	}
	if got := centredOn(Frame{Width: 400, Height: 1200}, screen); got.Y != screen.Y {
		t.Fatalf("a window taller than the screen starts at %v; want the screen's top, %v", got.Y, screen.Y)
	}
}

func TestFrameFromPixelsConvertsWithTheMetric(t *testing.T) {
	got := frameFromPixels(2400, 1600, unit.Metric{PxPerDp: 2})
	want := Frame{Width: 1200, Height: 800}
	if got != want {
		t.Fatalf("frameFromPixels at 2x = %+v; want %+v", got, want)
	}
	// A metric that has not been filled in yet must not divide the size away.
	if got := frameFromPixels(1200, 800, unit.Metric{}); got != want {
		t.Fatalf("frameFromPixels with an empty metric = %+v; want %+v", got, want)
	}
}

// Rather than a fixed sleep, which a loaded machine can overrun.
func waitForWrites(t *testing.T, writes *countingWrites, want int) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if calls, _ := writes.state(); calls >= want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	calls, _ := writes.state()
	t.Fatalf("waited for %d writes, saw %d", want, calls)
}

func TestFrameMemoryTakesThePlatformsReportsOnTheWindowsGoroutine(t *testing.T) {
	writes := new(countingWrites)
	wakes := make(chan struct{}, 8)
	memory := &frameMemory{delay: 10 * time.Millisecond, write: writes.write,
		wake: func() { wakes <- struct{}{} }}

	opened := Frame{X: 100, Y: 100, Width: 1200, Height: 800}
	moved := Frame{X: 300, Y: 100, Width: 1200, Height: 800}
	memory.report(opened)
	memory.report(Frame{X: 200, Y: 100, Width: 1200, Height: 800})
	memory.report(moved)
	for range 3 {
		select {
		case <-wakes:
		case <-time.After(time.Second):
			t.Fatal("a report did not wake the window")
		}
	}
	memory.mu.Lock()
	have := memory.haveCurrent
	memory.mu.Unlock()
	if have {
		t.Fatal("a report recorded a frame before the window's goroutine took it")
	}

	memory.takeReports()
	time.Sleep(40 * time.Millisecond)
	if calls, _ := writes.state(); calls != 0 {
		t.Fatalf("the timer's goroutine wrote %d times; want 0, the window's goroutine writes", calls)
	}
	memory.takeReports()
	if calls, got := writes.state(); calls != 1 || got != moved {
		t.Fatalf("the reports wrote %d times, last %+v; want 1 write of %+v", calls, got, moved)
	}
	memory.takeReports()
	time.Sleep(40 * time.Millisecond)
	if calls, _ := writes.state(); calls != 1 {
		t.Fatalf("taking no new report wrote again, %d writes; want 1", calls)
	}
}
