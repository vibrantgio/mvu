package runs

import "testing"

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

func TestTheRunsEndTogetherOnceTheQuitHasAsked(t *testing.T) {
	if !isClosed(CloseAll()) {
		t.Fatal("with no run open, the result is not closed")
	}

	first, second := Open(), Open()
	if isClosed(first.Closing()) {
		t.Fatal("a window was asked to close before the quit")
	}
	ended := CloseAll()
	if CloseAll() != ended {
		t.Fatal("a second quit gave a second result")
	}
	late := Open()
	for i, r := range []*Run{first, second, late} {
		if !isClosed(r.Closing()) {
			t.Fatalf("window %d was not asked to close", i)
		}
	}

	mayEnd := first.End()
	first.End()
	late.End()
	if isClosed(mayEnd) || isClosed(ended) {
		t.Fatal("the first run may end while the second is open")
	}
	second.End()
	if !isClosed(mayEnd) || !isClosed(ended) {
		t.Fatal("each run ended, and the first may still not end")
	}

	if !isClosed(Open().End()) {
		t.Fatal("a run without a quit waits for something")
	}
}
