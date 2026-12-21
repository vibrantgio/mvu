package desktop

import (
	"image"

	"github.com/vibrantgio/mvu"
)

type dragKind int

const (
	dragEnter dragKind = iota
	dragMove
	dragExit
	dragDrop
)

// pos is already in Gio pixels: the transform is applied at the callback
// boundary. paths is set for dragDrop only.
type dragEvent struct {
	kind  dragKind
	pos   image.Point
	paths []string
}

// It lives outside the application's update, so the model stays a pure fold
// over messages. It runs on the drop pipeline's single goroutine, so it needs
// no lock.
type hoverTracker struct {
	hit func(image.Point) int
	cur int // -1 for none
}

func newHoverTracker(hit func(image.Point) int) *hoverTracker {
	return &hoverTracker{hit: hit, cur: -1}
}

func (t *hoverTracker) step(ev dragEvent) []mvu.Message {
	var msgs []mvu.Message
	switch ev.kind {
	case dragEnter, dragMove:
		z := t.hit(ev.pos)
		if z != t.cur {
			if t.cur >= 0 {
				msgs = append(msgs, FilesExited{Zone: t.cur})
			}
			if z >= 0 {
				msgs = append(msgs, FilesEntered{Zone: z})
			}
			t.cur = z
		}
	case dragExit:
		if t.cur >= 0 {
			msgs = append(msgs, FilesExited{Zone: t.cur})
			t.cur = -1
		}
	case dragDrop:
		// The exit precedes the delivery, so a model that tracks the
		// highlight from Entered and Exited alone is left clean. The drop is
		// resolved at the drop point, not at the last hovered zone: the two
		// differ when the pointer moved in the final instant.
		if t.cur >= 0 {
			msgs = append(msgs, FilesExited{Zone: t.cur})
			t.cur = -1
		}
		if z := t.hit(ev.pos); z >= 0 {
			msgs = append(msgs, FilesDropped{Zone: z, Paths: ev.paths, Pos: ev.pos})
		}
	}
	return msgs
}
