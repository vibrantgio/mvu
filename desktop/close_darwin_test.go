//go:build darwin

package desktop_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"sync"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// A window needs app.Main on the process's main goroutine, and app.Main
// never returns, so a test binary that opens one would run every other test
// with an NSApplication behind it. The child is this same binary
// re-executed with closeChildEnv set.
const closeChildEnv = "VGIO_DESKTOP_CLOSE_CHILD"

const (
	closeChildEnded    = 0
	closeChildNoWindow = 4 // no window drew in time; a Go panic exits 2
	closeChildStuck    = 3
)

// Opening a window is the slow half: a cold process, a GPU surface, the
// first frame. A close is one notification and one main-queue turn, so a close that has
// not landed within a second of its own bound has not landed at all. The
// settle waits ten times the ~200 ms after which a closed window is no
// longer deallocated by its own close.
const (
	closeChildFirstFrame = 20 * time.Second
	closeChildSettle     = 1 * time.Second
	closeChildDestroy    = 5 * time.Second
)

func TestMain(m *testing.M) {
	switch {
	case os.Getenv(closeChildEnv) != "":
		go closeChild()
	case os.Getenv(dropChildEnv) != "":
		go dropChild()
	case os.Getenv(menuChildEnv) != "":
		go menuChild()
	case os.Getenv(quitChildEnv) != "":
		go quitChild()
	default:
		os.Exit(m.Run())
	}
	app.Main()
}

func closeChild() {
	w := mvu.NewWindow(append(desktop.FullSizeContent(),
		app.Title("desktop close test"),
		app.Size(unit.Dp(360), unit.Dp(200)),
	)...)
	desktop.ShowWindowButtons(w)

	// The configuration notification fires once the window has delivered its
	// first frame, the first moment there is a native window for a close to
	// find.
	drawn := make(chan struct{})
	var once sync.Once
	w.OnConfigure(func() { once.Do(func() { close(drawn) }) })

	ended := make(chan error, 1)
	go func() { ended <- w.Render().Wait() }()

	select {
	case <-drawn:
	case err := <-ended:
		fmt.Printf("the run ended before the window drew: %v\n", err)
		os.Exit(closeChildNoWindow)
	case <-time.After(closeChildFirstFrame):
		fmt.Println("no first frame")
		os.Exit(closeChildNoWindow)
	}
	time.Sleep(closeChildSettle)

	desktop.Close(w)

	select {
	case err := <-ended:
		if err != nil {
			fmt.Printf("the run ended with an error: %v\n", err)
			os.Exit(closeChildStuck)
		}
		fmt.Println("the run ended with the destroy event")
		os.Exit(closeChildEnded)
	case <-time.After(closeChildDestroy):
		fmt.Println("the window closed and the run is still in its event loop")
		os.Exit(closeChildStuck)
	}
}

// mvu's Render returns when and only when the window emits
// app.DestroyEvent, so a Render that has returned without an error is that
// event having arrived. AppKit closes the window either way.
func TestTheCloseEndsTheRun(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(),
		closeChildFirstFrame+closeChildSettle+closeChildDestroy+15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), closeChildEnv+"=1")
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
	t.Fatalf("the child exited %d, want %d — desktop.Close did not end the run",
		exit.ExitCode(), closeChildEnded)
}
