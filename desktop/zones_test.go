package desktop

import (
	"image"
	"testing"

	"gioui.org/layout"
	"gioui.org/op"
)

// The frame boundary itself is the only information Update consumes.
func zeroGtx() layout.Context {
	return layout.Context{Ops: new(op.Ops)}
}

func TestResolve(t *testing.T) {
	left := ZoneRect{Index: 0, Rect: image.Rect(10, 10, 110, 210)}
	right := ZoneRect{Index: 1, Rect: image.Rect(150, 10, 250, 210)}
	sideBySide := []ZoneRect{left, right}

	tests := []struct {
		name  string
		rects []ZoneRect
		p     image.Point
		want  int
	}{
		{"hit left", sideBySide, image.Pt(50, 100), 0},
		{"hit right", sideBySide, image.Pt(200, 100), 1},
		{"dead space between", sideBySide, image.Pt(130, 100), -1},
		{"miss above", sideBySide, image.Pt(50, 5), -1},
		{"miss outside all", sideBySide, image.Pt(500, 500), -1},
		{"empty set", nil, image.Pt(50, 100), -1},

		{"min corner is inside", sideBySide, image.Pt(10, 10), 0},
		{"max corner is outside", sideBySide, image.Pt(110, 210), -1},
		{"right edge is outside", sideBySide, image.Pt(110, 100), -1},

		// Index values deliberately disagree with recording order so the test
		// cannot pass by accident.
		{
			"overlap, last recorded wins",
			[]ZoneRect{
				{Index: 7, Rect: image.Rect(0, 0, 100, 100)},
				{Index: 3, Rect: image.Rect(50, 50, 150, 150)},
			},
			image.Pt(75, 75),
			3,
		},
		{
			"overlap, point only in the earlier zone",
			[]ZoneRect{
				{Index: 7, Rect: image.Rect(0, 0, 100, 100)},
				{Index: 3, Rect: image.Rect(50, 50, 150, 150)},
			},
			image.Pt(25, 25),
			7,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := resolve(tc.rects, tc.p); got != tc.want {
				t.Errorf("resolve(%v) = %d, want %d", tc.p, got, tc.want)
			}
		})
	}
}

func TestZoneGroupFrameBuffering(t *testing.T) {
	var z ZoneGroup

	if got := z.Hit(image.Pt(5, 5)); got != -1 {
		t.Fatalf("Hit before any completed frame = %d, want -1", got)
	}

	z.Record(0, image.Rect(0, 0, 10, 10))
	if got := z.Hit(image.Pt(5, 5)); got != -1 {
		t.Fatalf("Hit sees the in-progress frame: got %d, want -1", got)
	}

	z.Update(zeroGtx())
	if got := z.Hit(image.Pt(5, 5)); got != 0 {
		t.Fatalf("Hit after frame 1 completed = %d, want 0", got)
	}
	z.Record(0, image.Rect(100, 100, 110, 110))
	if got := z.Hit(image.Pt(5, 5)); got != 0 {
		t.Fatalf("Hit switched to the in-progress frame 2: got %d, want 0", got)
	}
	if got := z.Hit(image.Pt(105, 105)); got != -1 {
		t.Fatalf("Hit sees frame 2's unpromoted rect: got %d, want -1", got)
	}

	z.Update(zeroGtx())
	if got := z.Hit(image.Pt(5, 5)); got != -1 {
		t.Fatalf("Hit still sees frame 1 after two Updates: got %d, want -1", got)
	}
	if got := z.Hit(image.Pt(105, 105)); got != 0 {
		t.Fatalf("Hit after frame 2 completed = %d, want 0", got)
	}

	z.Update(zeroGtx())
	if got := z.Hit(image.Pt(105, 105)); got != -1 {
		t.Fatalf("Hit after an empty frame = %d, want -1", got)
	}
}
