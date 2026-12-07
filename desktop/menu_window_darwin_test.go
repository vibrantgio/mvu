//go:build darwin

package desktop_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"
	"github.com/reactivego/rx"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// menuChildEnv routes this binary, re-executed, to the menu scenario. The
// scenario needs app.Main on the main goroutine, as the close scenario does.
const menuChildEnv = "VGIO_DESKTOP_MENU_CHILD"

// What the menu child's exit statuses mean to the parent. A Go panic exits 2.
const (
	menuChildRan      = 0 // the window drew again and the main thread returned
	menuChildStuck    = 3 // the window did not draw again, or the main thread did not return
	menuChildNoWindow = 4 // no window drew in time
)

// The scenario's durations. The first frame and the settle are the close
// scenario's. A new frame takes far less than a second, so a window that
// has not drawn again within five seconds hangs.
const (
	menuChildFirstFrame = closeChildFirstFrame
	menuChildSettle     = closeChildSettle
	menuChildAction     = 5 * time.Second
)

// drawAgain is the menu child's one message.
type drawAgain struct{}

// menuChild opens a window with a menu item whose message asks that window
// to draw again. The application's update function takes the message, as a
// library's handler takes its own: it changes a value outside the model and
// asks the window to draw again. The child chooses the item on the main
// thread, as a person chooses it. It reports through its exit status whether
// the window drew the new value and the main thread returned.
func menuChild() {
	w := mvu.NewWindow(app.Title("desktop menu test"), app.Size(unit.Dp(360), unit.Dp(200)))
	bar := desktop.NewMenuBar(w, desktop.MenuItem{Menu: "Test", Title: "Draw Again", Msg: drawAgain{}})

	var chosen atomic.Int32
	drewAgain := make(chan struct{})
	var drewOnce sync.Once
	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		if _, ok := msg.(drawAgain); ok {
			chosen.Add(1)
			w.Window().Invalidate()
		}
		return n, mvu.DoNothing()
	}
	models, runner := mvu.Loop(rx.Merge(w.Messages(), bar.Messages()),
		func() (int, mvu.Command) { return 0, mvu.DoNothing() }, update)
	defer runner.Unsubscribe()
	layer := rx.Map(models, func(int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			if chosen.Load() > 0 {
				drewOnce.Do(func() { close(drewAgain) })
			}
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	})

	drawn := make(chan struct{})
	var once sync.Once
	w.OnConfigure(func() { once.Do(func() { close(drawn) }) })

	ended := make(chan error, 1)
	go func() { ended <- w.Render(layer).Wait() }()

	select {
	case <-drawn:
	case err := <-ended:
		fmt.Printf("the run ended before the window drew: %v\n", err)
		os.Exit(menuChildNoWindow)
	case <-time.After(menuChildFirstFrame):
		fmt.Println("no first frame")
		os.Exit(menuChildNoWindow)
	}
	time.Sleep(menuChildSettle)

	desktop.ChooseOnMainThread(bar, 0)

	deadline := time.After(menuChildAction)
	select {
	case <-drewAgain:
	case <-deadline:
		_, state := desktop.MainThreadChoice()
		fmt.Printf("the window did not draw again: %s\n", state)
		os.Exit(menuChildStuck)
	}
	for {
		done, state := desktop.MainThreadChoice()
		if done {
			fmt.Println("the window drew again and the main thread returned")
			os.Exit(menuChildRan)
		}
		select {
		case <-deadline:
			fmt.Printf("the window drew again and the main thread did not return: %s\n", state)
			os.Exit(menuChildStuck)
		case <-time.After(10 * time.Millisecond):
		}
	}
}

// A menu item whose action asks its window to draw again does not hang,
// when a person chooses it on the main thread of a real window. Gio's
// Window.Invalidate holds the window's lock while it runs the main
// thread's event flush, and the flush takes the same lock. So an action
// that runs on the main thread and calls Invalidate hangs the main thread.
// The item posts a message, and the application's update function calls
// Invalidate on the loop's goroutine. Nothing replaces the redraw.
func TestAnItemThatAsksItsWindowToDrawAgainDoesNotHang(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(),
		menuChildFirstFrame+menuChildSettle+menuChildAction+15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), menuChildEnv+"=1")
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
	t.Fatalf("the child exited %d, want %d: the menu item's action hangs",
		exit.ExitCode(), menuChildRan)
}
