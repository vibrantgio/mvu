//go:build darwin

package mvu

import (
	"context"
	"errors"
	"fmt"
	"image"
	"math"
	"os"
	"os/exec"
	"sync/atomic"
	"testing"
	"time"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/unit"

	"github.com/reactivego/rx"
)

// fixSizeChildEnv routes this binary, run again, to the FixSize scenario.
const fixSizeChildEnv = "VGIO_MVU_FIX_SIZE_CHILD"

// fixSizeChild opens a window whose layout asks for the size in each value
// of its layer: first the size it opens at, then a larger size and then a
// smaller one. The window's
// content must take each size. It reports through its exit status.
func fixSizeChild() {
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

	w := NewWindow(app.Title("mvu fix size test"), app.Size(unit.Dp(200), unit.Dp(120)))
	wants := make(chan image.Point, 1)
	var width, height, frames atomic.Int32
	layer := rx.Map(rx.Recv(wants), func(want image.Point) layout.Widget {
		// Each request makes Gio draw a frame again, so the layout asks
		// once for each value.
		asked := false
		return func(gtx layout.Context) layout.Dimensions {
			if !asked {
				asked = true
				w.FixSize(unit.Dp(want.X), unit.Dp(want.Y))
			}
			width.Store(int32(math.Round(float64(gtx.Constraints.Max.X) / float64(gtx.Metric.PxPerDp))))
			height.Store(int32(math.Round(float64(gtx.Constraints.Max.Y) / float64(gtx.Metric.PxPerDp))))
			frames.Add(1)
			return layout.Dimensions{Size: gtx.Constraints.Max}
		}
	})
	// Render draws a blank frame until the layer gives its first value.
	wants <- image.Point{X: 200, Y: 120}
	go w.Render(layer).Wait()
	if !await(oneWindowFirstFrame, func() bool { return frames.Load() > 0 }) {
		fmt.Println("the window drew no frame")
		os.Exit(oneWindowChildNoWindow)
	}

	for _, want := range []image.Point{{X: 320, Y: 260}, {X: 240, Y: 140}} {
		wants <- want
		if !await(oneWindowStep, func() bool {
			return width.Load() == int32(want.X) && height.Load() == int32(want.Y)
		}) {
			fail("the layout asked for %d × %d dp, and the window's content is %d × %d dp",
				want.X, want.Y, width.Load(), height.Load())
		}
	}
	fmt.Println("the window grew and shrank to the sizes that its layout asked for")
	os.Exit(oneWindowChildPassed)
}

// A real window takes the size that its layout asks for with FixSize: a
// larger size, and then a smaller one.
func TestFixSizeGrowsAndShrinksARealWindow(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(),
		oneWindowFirstFrame+2*oneWindowStep+15*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^$")
	cmd.Env = append(os.Environ(), fixSizeChildEnv+"=1")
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
