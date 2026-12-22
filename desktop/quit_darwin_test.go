//go:build darwin

package desktop_test

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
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
	"github.com/vibrantgio/mvu/desktop/internal/quitsource"
)

// The value names the child's windows, separated by commas. The first one is
// the main window.
const quitChildEnv = "VGIO_DESKTOP_QUIT_CHILD"

// A window of this name is minimized before the quit.
const quitChildMinimized = "minimized"

// Set for a main that does not end the process after the main window's run.
const quitChildStaysEnv = "VGIO_DESKTOP_QUIT_CHILD_STAYS"

// Set for a child that gets Cmd-Q instead of the quit Apple event.
const quitChildKeyEnv = "VGIO_DESKTOP_QUIT_CHILD_KEY"

// Set for a child that shows the window buttons, keeps its frame and reads its
// view events, as an application with a native open panel does. The value is
// the directory of the kept frame.
const quitChildPartsEnv = "VGIO_DESKTOP_QUIT_CHILD_PARTS"

// Set for a child whose main window closes before the quit while something
// keeps its view, so that Gio's destroy event never comes.
const quitChildHeldEnv = "VGIO_DESKTOP_QUIT_CHILD_HELD"

const (
	quitChildReady = "ready"
	// Far longer than a process needs to end, so an update that the process
	// does not wait for prints nothing.
	quitChildUpdate = 300 * time.Millisecond
	quitChildEnd    = 15 * time.Second
)

type quitWindowClosed struct{ name string }

// The child ends as the applications end: os.Exit follows the main window's
// Render.
func quitChild() {
	names := strings.Split(os.Getenv(quitChildEnv), ",")
	var windows []*mvu.Window
	var streams []rx.Observable[mvu.Message]
	var drawn sync.WaitGroup
	for _, name := range names {
		// FullSizeContent hides the window buttons, and nothing shows them
		// again here: no window of the child has a close button.
		w := mvu.NewWindow(append(desktop.FullSizeContent(),
			app.Title(name), app.Size(unit.Dp(360), unit.Dp(200)))...)
		drawn.Add(1)
		var once sync.Once
		w.OnConfigure(func() { once.Do(drawn.Done) })
		windows = append(windows, w)
		streams = append(streams, w.Messages().EndWith(mvu.Message(quitWindowClosed{name})))
	}
	if dir := os.Getenv(quitChildPartsEnv); dir != "" {
		os.Setenv("HOME", dir)
		if err := mvu.RememberFrame(windows[0], "quit test"); err != nil {
			fmt.Println("the frame is not kept:", err)
		}
		desktop.ShowWindowButtons(windows[0])
	}
	held := os.Getenv(quitChildHeldEnv) != ""
	var view atomic.Uintptr
	if held || os.Getenv(quitChildPartsEnv) != "" {
		windows[0].ViewEvents().Subscribe(rx.GoroutineContext(), func(e app.ViewEvent, _ error, done bool) {
			if ae, ok := e.(app.AppKitViewEvent); ok && !done {
				view.Store(ae.View)
			}
		})
	}
	bar := desktop.NewMenuBar(windows[0], desktop.MenuItem{Menu: "Test", Title: "Item", Msg: drawAgain{}})
	streams = append(streams, bar.Messages())

	update := func(n int, msg mvu.Message) (int, mvu.Command) {
		if m, ok := msg.(quitWindowClosed); ok {
			time.Sleep(quitChildUpdate)
			fmt.Println("handled", m.name)
		}
		return n, mvu.DoNothing()
	}
	models, runner := mvu.Loop(rx.Merge(streams...),
		func() (int, mvu.Command) { return 0, mvu.DoNothing() }, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()

	for _, w := range windows[1:] {
		go w.Render().Wait()
	}
	go func() {
		drawn.Wait()
		time.Sleep(closeChildSettle)
		for i, w := range windows {
			if names[i] == quitChildMinimized {
				w.Option(app.Minimized.Option())
				time.Sleep(closeChildSettle)
			}
		}
		if held {
			quitsource.HoldView(view.Load())
			desktop.Close(windows[0])
			time.Sleep(closeChildSettle)
		}
		fmt.Println(quitChildReady)
		if os.Getenv(quitChildKeyEnv) != "" && !quitsource.PressQuit() {
			fmt.Println("no window took Cmd-Q")
			os.Exit(1)
		}
	}()
	layer := rx.Map(models, func(int) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	})
	if err := windows[0].Render(layer).Wait(); err != nil {
		fmt.Println("the run ended with an error:", err)
		os.Exit(1)
	}
	if os.Getenv(quitChildStaysEnv) != "" {
		select {}
	}
	os.Exit(0)
}

func TestAQuitEndsAfterTheUpdateHandledEachClose(t *testing.T) {
	for _, c := range []struct {
		name    string
		windows []string
		env     []string
	}{
		{name: "one window", windows: []string{"main"}},
		{name: "two windows", windows: []string{"main", "second"}},
		{name: "a minimized window", windows: []string{"main", quitChildMinimized}},
		{name: "a main that stays", windows: []string{"main", "second"}, env: []string{quitChildStaysEnv + "=1"}},
		{name: "the parts of an application", windows: []string{"main"}, env: []string{quitChildPartsEnv + "=" + t.TempDir()}},
		{name: "a closed window whose view is kept", windows: []string{"main"}, env: []string{quitChildHeldEnv + "=1"}},
		{name: "Cmd-Q", windows: []string{"main"}, env: []string{quitChildKeyEnv + "=1"}},
		{name: "Cmd-Q with two windows", windows: []string{"main", "second"}, env: []string{quitChildKeyEnv + "=1"}},
		{name: "Cmd-Q with a minimized window", windows: []string{"main", quitChildMinimized}, env: []string{quitChildKeyEnv + "=1"}},
		{name: "Cmd-Q and a main that stays", windows: []string{"main", "second"}, env: []string{quitChildKeyEnv + "=1", quitChildStaysEnv + "=1"}},
		{name: "Cmd-Q and the parts of an application", windows: []string{"main"}, env: []string{quitChildKeyEnv + "=1", quitChildPartsEnv + "=" + t.TempDir()}},
	} {
		t.Run(c.name, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(),
				closeChildFirstFrame+closeChildSettle+quitChildEnd)
			defer cancel()

			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
			cmd.Env = append(append(os.Environ(), quitChildEnv+"="+strings.Join(c.windows, ",")), c.env...)
			var errs strings.Builder
			cmd.Stderr = &errs
			out, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}

			lines := bufio.NewReader(out)
			first, _ := lines.ReadString('\n')
			ready := strings.TrimSpace(first) == quitChildReady
			byKey := slices.Contains(c.env, quitChildKeyEnv+"=1")
			sent := ready && (byKey || quitsource.Quit(cmd.Process.Pid))
			asked := time.Now()
			if ready && !sent {
				cancel()
			}
			rest, _ := io.ReadAll(lines)
			err = cmd.Wait()
			t.Logf("the child ended %v after the quit: %v\n%s%s%s",
				time.Since(asked).Round(time.Millisecond), err, first, rest, errs.String())
			if !ready {
				if displayAsleep([]byte(errs.String())) {
					t.Skip("the display sleeps, so Gio opens no window: nothing here can be verified")
				}
				t.Fatal("the child's windows never drew")
			}
			if !sent {
				t.Fatal("the platform did not send the quit")
			}
			if err != nil {
				t.Fatalf("the child ended with %v, want a clean end", err)
			}
			got := strings.Split(strings.TrimSpace(string(rest)), "\n")
			slices.Sort(got)
			var want []string
			for _, name := range c.windows {
				want = append(want, "handled "+name)
			}
			if !slices.Equal(got, want) {
				t.Fatalf("the update handled %q before the process ended, want %q", got, want)
			}
		})
	}
}
