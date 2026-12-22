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
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"
)

// The value is the path of the kept place.
const placeChildEnv = "VGIO_MVU_PLACE_CHILD"

const placeWindow = "mvu place test"

func placeChild() {
	fail := func(format string, args ...any) {
		fmt.Printf(format+"\n", args...)
		os.Exit(oneWindowChildFailed)
	}
	await := func(d time.Duration, cond func() bool) bool {
		for end := time.Now().Add(d); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
			if cond() {
				return true
			}
		}
		return cond()
	}
	path := os.Getenv(placeChildEnv)
	const width, height = 300, 260

	fix := make(chan unit.Dp)
	runs, ended := make(chan *Window, 2), make(chan struct{}, 2)
	o := NewOneWindow(func(w *Window) error {
		// The delay never ends in this test, so only the close writes the place.
		if err := RememberFrame(w, "", FrameOptions{Path: path, Delay: time.Hour, PlaceOnly: true}); err != nil {
			fail("RememberFrame: %v", err)
		}
		runs <- w
		layer := rx.Defer(func() rx.Observable[layout.Widget] {
			asked := unit.Dp(0)
			return rx.Map(rx.Recv(fix), func(height unit.Dp) layout.Widget {
				return func(gtx layout.Context) layout.Dimensions {
					if height != asked {
						asked = height
						w.FixSize(width, height)
					}
					return layout.Dimensions{Size: gtx.Constraints.Max}
				}
			})
		})
		err := w.Render(layer).Wait()
		ended <- struct{}{}
		return err
	}, app.Title(placeWindow), app.Size(unit.Dp(120), unit.Dp(40)))

	open := func(want Frame) *Window {
		o.Show()
		w := <-runs
		time.Sleep(500 * time.Millisecond)
		if _, seen := platformReadFrame(w); seen {
			fail("the user sees the window before it has its size")
		}
		fix <- height
		if !await(oneWindowFirstFrame, func() bool { _, seen := platformReadFrame(w); return seen }) {
			fmt.Println("the window was not shown")
			os.Exit(oneWindowChildNoWindow)
		}
		// The title bar adds to the content's height.
		if f, _ := platformReadFrame(w); f.X != want.X || f.Y != want.Y || f.Width != width || f.Height < height {
			fail("the window appears at %+v, want the place %+v and a content of %d × %d", f, want, width, height)
		}
		return w
	}

	w := open(Frame{X: 220, Y: 240})
	f, _ := platformReadFrame(w)
	f.X, f.Y = 340, 180
	platformMoveWindow(w, f)
	time.Sleep(time.Second)
	closeWindowTitled(placeWindow)
	select {
	case <-ended:
	case <-time.After(oneWindowStep):
		fail("the window closed and its run did not end")
	}
	if !await(oneWindowStep, func() bool { return o.Window() == nil }) {
		fail("the OneWindow still holds the closed window")
	}
	w = open(f)
	fix <- height + 120
	grown := f
	grown.Height += 120
	if !await(oneWindowStep, func() bool { got, _ := platformReadFrame(w); return got == grown }) {
		got, seen := platformReadFrame(w)
		fail("the open window grew to %+v (seen %v), want %+v", got, seen, grown)
	}
	fmt.Println("the window appeared at its kept place and size, again where it was moved, and grew downwards")
	os.Exit(oneWindowChildPassed)
}

func TestAPlaceOnlyWindowAppearsAtItsPlaceAndSize(t *testing.T) {
	path := filepath.Join(t.TempDir(), "window.json")
	if err := os.WriteFile(path, []byte(`{"x":220,"y":240,"width":900,"height":700}`), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 2*oneWindowFirstFrame+4*oneWindowStep)
	defer cancel()
	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), placeChildEnv+"="+path)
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
