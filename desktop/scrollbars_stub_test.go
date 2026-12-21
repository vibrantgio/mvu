//go:build !darwin

package desktop

import "testing"

func TestScrollBarsStub(t *testing.T) {
	if got := ScrollBars(); got != ScrollBarsWhenScrolling {
		t.Errorf("ScrollBars() = %v, want %v", got, ScrollBarsWhenScrolling)
	}
}
