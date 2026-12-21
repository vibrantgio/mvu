package stream_test

import (
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/mvu/stream"
)

// Both sends are non-blocking, so a caller that stops reading never wedges the receiver.
func observe[T any](obs rx.Observable[T]) (rx.Subscription, <-chan T, <-chan error) {
	values := make(chan T, 64)
	errs := make(chan error, 1)
	sub := obs.Subscribe(rx.GoroutineContext(), func(next T, err error, done bool) {
		if err != nil {
			select {
			case errs <- err:
			default:
			}
			return
		}
		if !done {
			select {
			case values <- next:
			default:
			}
		}
	})
	return sub, values, errs
}

func await[T any](t *testing.T, what string, values <-chan T, errs <-chan error) T {
	t.Helper()
	select {
	case v := <-values:
		return v
	case err := <-errs:
		t.Fatalf("%s: subscription failed: %v", what, err)
	case <-time.After(3 * time.Second):
		t.Fatalf("%s: timed out waiting for delivery", what)
	}
	var zero T
	return zero
}

func TestASubscriberSeesTheSeed(t *testing.T) {
	_, obs := stream.Value("seed")

	sub, values, errs := observe(obs)
	defer sub.Unsubscribe()
	if got := await(t, "the seed", values, errs); got != "seed" {
		t.Errorf("got %q, want %q", got, "seed")
	}
}

func TestALateSubscriberSeesTheCurrentValue(t *testing.T) {
	send, obs := stream.Value("seed")

	send("saved", nil, false)

	sub, values, errs := observe(obs)
	defer sub.Unsubscribe()
	if got := await(t, "the late subscriber", values, errs); got != "saved" {
		t.Errorf("got %q, want %q", got, "saved")
	}
}

// Through an rx.Subject or rx.Multicast source the same loop delivers the
// previous value first.
func TestTheWriteIsSynchronous(t *testing.T) {
	for i := range 200 {
		send, obs := stream.Value(-1)
		send(i, nil, false)

		sub, values, errs := observe(obs)
		if got := await(t, "immediately after the write", values, errs); got != i {
			t.Fatalf("iteration %d: got %d, want %d", i, got, i)
		}
		sub.Unsubscribe()
	}
}

// The loop runs far past any ceiling with one live subscription at a time:
// that is the shape of a long-running application, where windows open and
// close.
func TestUnsubscribeReleasesEverything(t *testing.T) {
	send, obs := stream.Value(-1)

	before := runtime.NumGoroutine()
	for i := range 300 {
		send(i, nil, false)
		sub, values, errs := observe(obs)
		if got := await(t, "iteration", values, errs); got != i {
			t.Fatalf("iteration %d: got %d", i, got)
		}
		sub.Unsubscribe()
	}

	// A released subscription releases its goroutine too, or the leak has
	// merely moved.
	deadline := time.Now().Add(3 * time.Second)
	for runtime.NumGoroutine() > before+2 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Errorf("goroutines went %d -> %d over 300 subscribe/unsubscribe cycles", before, after)
	}
}

func TestTheProducerRunsFreeBehindAWedgedConsumer(t *testing.T) {
	send, obs := stream.Value(-1)

	sub, values, errs := observe(obs)
	send(0, nil, false)
	await(t, "priming delivery", values, errs)
	sub.Unsubscribe()

	block := make(chan struct{})
	wedged := obs.Subscribe(rx.GoroutineContext(), func(int, error, bool) { <-block })
	defer func() { close(block); wedged.Unsubscribe() }()
	time.Sleep(50 * time.Millisecond)

	done := make(chan struct{})
	go func() {
		defer close(done)
		for i := range 10000 {
			send(i, nil, false)
		}
	}()
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		t.Fatal("the producer blocked behind a consumer that stopped draining")
	}
}

func TestThereIsNoSubscriberCeiling(t *testing.T) {
	const n = 200
	send, obs := stream.Value(0)

	subs := make([]rx.Subscription, 0, n)
	values := make([]<-chan int, 0, n)
	errs := make([]<-chan error, 0, n)
	for range n {
		sub, v, e := observe(obs)
		subs = append(subs, sub)
		values = append(values, v)
		errs = append(errs, e)
	}
	defer func() {
		for _, s := range subs {
			s.Unsubscribe()
		}
	}()

	send(7, nil, false)
	for i := range n {
		// Each consumer sees the seed and then 7, or conflates straight to 7.
		if got := await(t, "fan-out", values[i], errs[i]); got == 0 {
			got = await(t, "fan-out after the seed", values[i], errs[i])
			if got != 7 {
				t.Fatalf("subscriber %d: got %d, want 7", i, got)
			}
		} else if got != 7 {
			t.Fatalf("subscriber %d: got %d, want 7", i, got)
		}
	}
}

// A hand-rolled replay reads the current value and then attaches, and a write
// between the two leaves the subscriber with a stale value. rx.Behavior's
// receiver reads the cell after it is registered.
func TestAWriteRacingASubscriptionIsNotLost(t *testing.T) {
	for range 200 {
		send, obs := stream.Value(0)

		var wg sync.WaitGroup
		wg.Add(1)
		go func() { defer wg.Done(); send(1, nil, false) }()

		sub, values, errs := observe(obs)
		for got := 0; got != 1; {
			got = await(t, "convergence on the racing write", values, errs)
		}
		sub.Unsubscribe()
		wg.Wait()
	}
}

func TestCompletionReachesEverySubscriber(t *testing.T) {
	send, obs := stream.Value(0)

	const n = 3
	dones := make([]chan error, n)
	subs := make([]rx.Subscription, n)
	for i := range n {
		done := make(chan error, 1)
		dones[i] = done
		subs[i] = obs.Subscribe(rx.GoroutineContext(), func(_ int, err error, complete bool) {
			if complete {
				select {
				case done <- err:
				default:
				}
			}
		})
	}
	defer func() {
		for _, s := range subs {
			s.Unsubscribe()
		}
	}()

	sentinel := errors.New("producer finished")
	send(0, sentinel, true)

	for i := range n {
		select {
		case err := <-dones[i]:
			if !errors.Is(err, sentinel) {
				t.Errorf("subscriber %d completed with %v, want %v", i, err, sentinel)
			}
		case <-time.After(3 * time.Second):
			t.Fatalf("subscriber %d never completed", i)
		}
	}

	late := make(chan error, 1)
	lateSub := obs.Subscribe(rx.GoroutineContext(), func(_ int, err error, complete bool) {
		if complete {
			select {
			case late <- err:
			default:
			}
		}
	})
	defer lateSub.Unsubscribe()
	select {
	case err := <-late:
		if !errors.Is(err, sentinel) {
			t.Errorf("late subscriber completed with %v, want %v", err, sentinel)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("a subscriber arriving after completion was left hanging")
	}
}

func TestUnsubscribeDeliversNoCompletion(t *testing.T) {
	_, obs := stream.Value(0)

	completed := make(chan struct{}, 1)
	sub := obs.Subscribe(rx.GoroutineContext(), func(_ int, _ error, complete bool) {
		if complete {
			select {
			case completed <- struct{}{}:
			default:
			}
		}
	})
	time.Sleep(50 * time.Millisecond)
	sub.Unsubscribe()

	select {
	case <-completed:
		t.Fatal("Unsubscribe delivered a completion to the observer")
	case <-time.After(250 * time.Millisecond):
	}
}

func TestAnIdleStreamCostsNoGoroutine(t *testing.T) {
	runtime.GC()
	time.Sleep(100 * time.Millisecond)
	before := runtime.NumGoroutine()

	keep := make([]rx.Observable[int], 0, 50)
	for range 50 {
		_, obs := stream.Value(0)
		keep = append(keep, obs)
	}
	time.Sleep(200 * time.Millisecond)

	if after := runtime.NumGoroutine(); after > before+1 {
		t.Errorf("50 idle streams cost %d goroutines", after-before)
	}
	runtime.KeepAlive(keep)
}

// The README quotes this number: publish, deliver, and the consumer's read.
func BenchmarkArrival(b *testing.B) {
	send, obs := stream.Value(0)
	got := make(chan int, 1)
	sub := obs.Subscribe(rx.GoroutineContext(), func(v int, _ error, done bool) {
		if !done {
			select {
			case got <- v:
			default:
			}
		}
	})
	defer sub.Unsubscribe()
	<-got

	b.ReportAllocs()
	b.ResetTimer()
	for i := 1; b.Loop(); i++ {
		send(i, nil, false)
		<-got
	}
}

func BenchmarkWrite(b *testing.B) {
	send, obs := stream.Value(0)
	sub := obs.Subscribe(rx.GoroutineContext(), func(int, error, bool) {})
	defer sub.Unsubscribe()

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; b.Loop(); i++ {
		send(i, nil, false)
	}
}
