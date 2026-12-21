//go:build darwin

package mvu

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/unit"
)

// The scenario runs in a child process. A window needs app.Main on the
// process's main goroutine, and app.Main never returns, so the child is
// this binary run again with oneWindowChildEnv set.
const oneWindowChildEnv = "VGIO_MVU_ONE_WINDOW_CHILD"

// oneWindowFrameEnv names the file the child's main window keeps its frame in.
const oneWindowFrameEnv = "VGIO_MVU_ONE_WINDOW_FRAME"

// What the child's exit statuses mean to the parent.
const (
	oneWindowChildPassed   = 0
	oneWindowChildFailed   = 1
	oneWindowChildNoWindow = 3 // no window drew in time; a Go panic exits 2
)

// How long the child waits for each step. A first frame needs a cold
// process and a GPU surface; the rest is one main-queue turn each.
const (
	oneWindowFirstFrame = 20 * time.Second
	oneWindowStep       = 5 * time.Second
)

// The titles of the scenario's two windows.
const (
	oneWindowMain = "mvu one window test: main"
	oneWindowOne  = "mvu one window test: settings"
)

// TestMain runs a child's scenario in the child, and the tests otherwise.
func TestMain(m *testing.M) {
	switch {
	case os.Getenv(oneWindowChildEnv) != "":
		go oneWindowChild()
	case os.Getenv(fixSizeChildEnv) != "":
		go fixSizeChild()
	default:
		os.Exit(m.Run())
	}
	app.Main()
}

// oneWindowChild opens a main window, moves it and waits for the moved
// frame in the frame file. Then it opens the OneWindow's window,
// raises the main window, shows the OneWindow again, closes its window
// and shows it once more. It reports through its exit status.
func oneWindowChild() {
	fail := func(format string, args ...any) {
		fmt.Printf(format+"\n", args...)
		os.Exit(oneWindowChildFailed)
	}
	// await polls cond until it holds or the step's time is over.
	await := func(d time.Duration, cond func() bool) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return cond()
	}
	size := app.Size(unit.Dp(320), unit.Dp(200))

	mainWin := NewWindow(app.Title(oneWindowMain), size)
	framePath := os.Getenv(oneWindowFrameEnv)
	if err := RememberFrame(mainWin, "mvu-test", FrameOptions{Path: framePath, Delay: 100 * time.Millisecond}); err != nil {
		fail("RememberFrame: %v", err)
	}
	go mainWin.Render().Wait()
	if !await(oneWindowFirstFrame, func() bool { return frontWindow() == oneWindowMain }) {
		fmt.Println("the main window never came on screen")
		os.Exit(oneWindowChildNoWindow)
	}

	// The platform's move notification alone brings the moved frame to the
	// file: the window's goroutine records it, with no other input.
	memory := mainWin.frame.Load()
	if !await(oneWindowStep, func() bool {
		memory.mu.Lock()
		defer memory.mu.Unlock()
		return memory.haveCurrent
	}) {
		fail("the window's goroutine never recorded the frame the window opened with")
	}
	moved := Frame{X: 140, Y: 160, Width: 320, Height: 200}
	platformMoveWindow(mainWin, moved)
	if !await(oneWindowStep, func() bool {
		f, ok := loadFrame(framePath)
		return ok && f == moved
	}) {
		f, _ := loadFrame(framePath)
		fail("the moved frame did not reach the file; the file holds %+v, want %+v", f, moved)
	}

	runs := make(chan *Window, 4)
	ended := make(chan *Window, 4)
	o := NewOneWindow(func(w *Window) error {
		runs <- w
		err := w.Render().Wait()
		ended <- w
		return err
	}, app.Title(oneWindowOne), size)

	o.Show()
	first := <-runs
	if !await(oneWindowFirstFrame, func() bool { return frontWindow() == oneWindowOne }) {
		fail("Show did not open the window in front; the front window is %q", frontWindow())
	}

	mainWin.Raise()
	if !await(oneWindowStep, func() bool { return frontWindow() == oneWindowMain }) {
		fail("the main window did not come to the front; the front window is %q", frontWindow())
	}
	// The run of a window closed in its first ~100 ms ends by itself, so
	// the close below waits for a window that has been up a moment.
	time.Sleep(time.Second)

	o.Show()
	if !await(oneWindowStep, func() bool { return frontWindow() == oneWindowOne }) {
		fail("the second Show did not bring the window to the front; the front window is %q", frontWindow())
	}
	select {
	case w := <-runs:
		fail("the second Show opened a second window %p", w)
	default:
	}

	closeWindowTitled(oneWindowOne)
	select {
	case w := <-ended:
		if w != first {
			fail("the wrong window's run ended")
		}
	case <-time.After(oneWindowStep):
		fail("the window closed and its run is still in its event loop")
	}
	if !await(oneWindowStep, func() bool { return o.Window() == nil }) {
		fail("the OneWindow still holds the closed window")
	}

	o.Show()
	select {
	case w := <-runs:
		if w == first {
			fail("the Show after the close ran the closed window again")
		}
	case <-time.After(oneWindowStep):
		fail("the Show after the close opened no window")
	}
	if !await(oneWindowFirstFrame, func() bool { return frontWindow() == oneWindowOne }) {
		fail("the new window is not in front; the front window is %q", frontWindow())
	}
	fmt.Println("one window opened, raised, closed and opened again")
	os.Exit(oneWindowChildPassed)
}

// A OneWindow opens one real window, brings it to the front on the second
// Show, ends its run when the user closes it, and opens a new window on the
// next Show.
func TestOneWindowOnRealWindows(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(),
		3*oneWindowFirstFrame+4*oneWindowStep+15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), oneWindowChildEnv+"=1",
		oneWindowFrameEnv+"="+filepath.Join(t.TempDir(), "window.json"))
	out, err := cmd.CombinedOutput()
	t.Logf("child: %s", out)
	if err == nil {
		return
	}
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("running the child failed: %v", err)
	}
	if displayAsleep(out) {
		t.Skip("the display sleeps, so Gio opens no window: nothing here can be verified")
	}
	t.Fatalf("the child exited %d, want %d", exit.ExitCode(), oneWindowChildPassed)
}
