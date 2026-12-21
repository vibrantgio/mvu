//go:build !darwin

package desktop

import "testing"

func TestTheMenuSeamIsInertOffMacOS(t *testing.T) {
	m := NewMenuBar(testWindow(t),
		MenuItem{Menu: "File", Title: "New Chat", Key: "n", Msg: menuNew{}},
		MenuItem{Title: "Settings…", Key: ",", Msg: menuSettings{}},
	)
	m.install()

	if got := len(m.items); got != 2 {
		t.Fatalf("the bar remembered %d items, want the 2 declared", got)
	}
	select {
	case msg := <-m.msgs:
		t.Fatalf("the inert seam posted %T", msg)
	default:
	}
}
