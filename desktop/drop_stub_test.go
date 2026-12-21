//go:build !darwin

package desktop

import (
	"testing"

	"gioui.org/app"

	"github.com/vibrantgio/mvu"
)

func TestDropSeamInertOffMacOS(t *testing.T) {
	w := mvu.NewWindow(app.Title("drop stub test"))
	d := NewDropTarget(w, &ZoneGroup{})
	d.handleViewEvent(nil)
	d.release()
	d.close()
}
