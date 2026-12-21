package desktop_test

import (
	"testing"

	"gioui.org/app"
	"gioui.org/unit"

	"github.com/vibrantgio/mvu"
	"github.com/vibrantgio/mvu/desktop"
)

// Without a live native window there is nothing to assert against. What the
// re-assertion does to real window chrome needs a real window.
func TestSeamInertWithoutNativeWindow(t *testing.T) {
	w := mvu.NewWindow(append(desktop.FullSizeContent(), app.Title("desktop test"))...)
	desktop.ShowWindowButtons(w)

	// Fires the OnConfigure notification, and with it the re-assertion, on
	// this goroutine.
	w.Option(app.Title("desktop test retitled"))

	if got := desktop.TopInset(); got != 0 {
		t.Fatalf("TopInset() = %v before any native window exists, want 0", got)
	}
	if got := desktop.LeadingInset(); got != 0 {
		t.Fatalf("LeadingInset() = %v before any native window exists, want 0", got)
	}
}

func TestPlaceWindowButtonsInertWithoutNativeWindow(t *testing.T) {
	w := mvu.NewWindow(append(desktop.FullSizeContent(), app.Title("desktop test"))...)
	desktop.ShowWindowButtons(w)

	desktop.PlaceWindowButtons(14)
	defer desktop.PlaceWindowButtons(0)

	if got := desktop.TopInset(); got != 0 {
		t.Fatalf("TopInset() = %v after a placement with no native window, want 0", got)
	}
	if got := desktop.LeadingInset(); got != 0 {
		t.Fatalf("LeadingInset() = %v after a placement with no native window, want 0", got)
	}
}

func TestPlaceWindowButtonsZeroIsAccepted(t *testing.T) {
	desktop.PlaceWindowButtons(0)

	if got := desktop.TopInset(); got != 0 {
		t.Fatalf("TopInset() = %v with no placement and no native window, want 0", got)
	}
}

func TestPlaceWindowButtonsAtInertWithoutNativeWindow(t *testing.T) {
	w := mvu.NewWindow(append(desktop.FullSizeContent(), app.Title("desktop test"))...)
	desktop.ShowWindowButtons(w)

	for _, c := range []struct{ leading, center int }{
		{25, 22},
		{25, 0},
		{0, 22},
		{0, 0},
	} {
		desktop.PlaceWindowButtonsAt(unit.Dp(c.leading), unit.Dp(c.center))
		if got := desktop.TopInset(); got != 0 {
			t.Fatalf("TopInset() = %v after PlaceWindowButtonsAt(%d, %d) with no native window, want 0",
				got, c.leading, c.center)
		}
		if got := desktop.LeadingInset(); got != 0 {
			t.Fatalf("LeadingInset() = %v after PlaceWindowButtonsAt(%d, %d) with no native window, want 0",
				got, c.leading, c.center)
		}
	}
}
