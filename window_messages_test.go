package mvu

import (
	"testing"
	"time"

	"github.com/reactivego/rx"
)

func isClosed(c <-chan struct{}) bool {
	select {
	case <-c:
		return true
	default:
		return false
	}
}

type windowGone struct{}

func TestRenderWaitsUntilTheUpdateHandledTheLastMessage(t *testing.T) {
	w := NewWindow()
	menu := make(chan Message) // never completes, as a menu bar's stream
	handled := make(chan struct{})
	update := func(n int, msg Message) (int, Command) {
		if _, ok := msg.(windowGone); ok {
			time.Sleep(100 * time.Millisecond)
			close(handled)
		}
		return n + 1, DoNothing()
	}
	models, runner := Loop(rx.Merge(w.Messages().EndWith(Message(windowGone{})), rx.Recv(menu)),
		func() (int, Command) { return 0, DoNothing() }, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	w.messageOps <- MessageOp{Message: "first"}
	await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 1 })

	close(w.messageOps)
	w.awaitReaders()
	if !isClosed(handled) {
		t.Fatal("the wait ended before the update handled the message added after the window's stream")
	}
}

func TestRenderDoesNotWaitForAReaderThatHasNotStarted(t *testing.T) {
	w := NewWindow()
	reads := w.Messages().Subscribe(rx.SchedulerContextWith(t.Context(), rx.NewScheduler()),
		func(Message, error, bool) {})
	close(w.messageOps)
	done := make(chan struct{})
	go func() { w.awaitReaders(); close(done) }()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the wait never ends: the reader's scheduler runs only when its owner waits")
	}
	if err := reads.Wait(); err != nil {
		t.Fatalf("the reader ended with %v", err)
	}
}
