//go:build !darwin

package desktop_test

import (
	"testing"

	"github.com/vibrantgio/mvu/desktop"
)

func TestFullSizeContentReturnsNothing(t *testing.T) {
	if opts := desktop.FullSizeContent(); len(opts) != 0 {
		t.Fatalf("FullSizeContent() returned %d options, want none", len(opts))
	}
}

func TestLeadingInsetIsZero(t *testing.T) {
	if got := desktop.LeadingInset(); got != 0 {
		t.Fatalf("LeadingInset() = %v on a platform without window buttons, want 0", got)
	}
}
