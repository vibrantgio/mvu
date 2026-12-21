//go:build !darwin

package desktop

import (
	"gioui.org/app"
	"gioui.org/io/system"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
)

// Away from macOS the treatment returns no options: the borderless-window
// option behind it would remove the whole window frame on Linux or Windows.
// Gio's own close action closes the window and raises the destroy event on
// these platforms, so the close is handed to it.

func fullSizeContent() []app.Option { return nil }

func showWindowButtons(*mvu.Window) {}

func placeWindowButtons(unit.Dp) {}

func placeWindowButtonsAt(_, _ unit.Dp) {}

func topInset() unit.Dp { return 0 }

func leadingInset() unit.Dp { return 0 }

func closeWindow(w *mvu.Window) {
	w.Window().Perform(system.ActionClose)
}
