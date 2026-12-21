package mvu

import (
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/reactivego/rx"
)

type Add struct{ N int }

func collect(models rx.Observable[int]) (func() []int, rx.Subscription) {
	var mu sync.Mutex
	var seen []int
	sub := models.Subscribe(rx.GoroutineContext(), func(next int, err error, done bool) {
		if !done {
			mu.Lock()
			seen = append(seen, next)
			mu.Unlock()
		}
	})
	snapshot := func() []int {
		mu.Lock()
		defer mu.Unlock()
		return slices.Clone(seen)
	}
	return snapshot, sub
}

func await(t *testing.T, snapshot func() []int, cond func([]int) bool) []int {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if seen := snapshot(); cond(seen) {
			return seen
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("condition not met before timeout; models seen: %v", snapshot())
	return nil
}

func last(seen []int) int { return seen[len(seen)-1] }

func TestLoopEmitsSeedFirst(t *testing.T) {
	in := make(chan Message, 1)
	update := func(m int, msg Message) (int, Command) { return m, DoNothing() }

	init := func() (int, Command) { return 42, DoNothing() }
	models, runner := Loop(rx.Recv(in), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	seen := await(t, snapshot, func(seen []int) bool { return len(seen) > 0 })
	if seen[0] != 42 {
		t.Fatalf("first emission = %d, want seed 42", seen[0])
	}
}

func TestLoopReducesExternalMessages(t *testing.T) {
	in := make(chan Message, 8)
	update := func(m int, msg Message) (int, Command) {
		if add, ok := msg.(Add); ok {
			return m + add.N, DoNothing()
		}
		return m, DoNothing()
	}

	init := func() (int, Command) { return 0, DoNothing() }
	models, runner := Loop(rx.Recv(in), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	in <- Add{N: 1}
	in <- Add{N: 2}

	seen := await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 3 })
	if last(seen) != 3 {
		t.Fatalf("model = %d, want 3", last(seen))
	}
}

func TestLoopRunsInitialCommand(t *testing.T) {
	in := make(chan Message, 1)
	update := func(m int, msg Message) (int, Command) {
		if add, ok := msg.(Add); ok {
			return m + add.N, DoNothing()
		}
		return m, DoNothing()
	}
	initial := Do(func() (Message, error) { return Add{N: 7}, nil })

	init := func() (int, Command) { return 0, initial }
	models, runner := Loop(rx.Recv(in), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 7 })
}

// The chain 1 → 10 → 100 ends when update stops returning commands.
func TestLoopFeedsBackUpdateCommands(t *testing.T) {
	in := make(chan Message, 1)
	update := func(m int, msg Message) (int, Command) {
		add, ok := msg.(Add)
		if !ok {
			return m, DoNothing()
		}
		next := m + add.N
		if add.N < 100 {
			chained := add.N * 10
			return next, Do(func() (Message, error) { return Add{N: chained}, nil })
		}
		return next, DoNothing()
	}

	init := func() (int, Command) { return 0, DoNothing() }
	models, runner := Loop(rx.Recv(in), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	in <- Add{N: 1}

	await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 111 })
}

func TestLoopSurvivesCommandError(t *testing.T) {
	in := make(chan Message, 8)
	update := func(m int, msg Message) (int, Command) {
		if add, ok := msg.(Add); ok {
			return m + add.N, DoNothing()
		}
		return m, DoNothing()
	}
	initial := Do(func() (Message, error) { return nil, errors.New("boom") })

	init := func() (int, Command) { return 0, initial }
	models, runner := Loop(rx.Recv(in), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	in <- Add{N: 5}

	await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 5 })
}

// Loop's Publish().AutoConnect(2), models and commands, must subscribe the
// messages exactly once. Too high never connects, and the await times out;
// too low double-subscribes. A new subscriber path inside Loop keeps this test
// passing; it does not change the expected count.
func TestLoopSubscribesMessagesExactlyOnce(t *testing.T) {
	in := make(chan Message, 8)
	var subscriptions atomic.Int32
	base := rx.Recv(in)
	counted := rx.Observable[Message](func(observe rx.Observer[Message], scheduler rx.Scheduler, subscriber rx.Subscriber) {
		subscriptions.Add(1)
		base(observe, scheduler, subscriber)
	})
	update := func(m int, msg Message) (int, Command) {
		if add, ok := msg.(Add); ok {
			return m + add.N, DoNothing()
		}
		return m, DoNothing()
	}

	init := func() (int, Command) { return 0, DoNothing() }
	models, runner := Loop(counted, init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	snapshot, sub := collect(models)
	defer sub.Unsubscribe()

	in <- Add{N: 3}

	// A reduced message proves the loop connected and is draining.
	await(t, snapshot, func(seen []int) bool { return len(seen) > 0 && last(seen) == 3 })

	if got := subscriptions.Load(); got != 1 {
		t.Fatalf("Loop subscribed its messages input %d times; want exactly 1 (AutoConnect arithmetic drifted)", got)
	}
}
