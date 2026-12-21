package stream

import "github.com/reactivego/rx"

// Write with send(v, nil, false). Complete with send(zero, err, true): every
// live consumer and every later subscriber receives the completion.
// Unsubscribing is not a completion.
func Value[T any](seed T) (rx.Observer[T], rx.Observable[T]) {
	// The source only hands its observer back, and the producer writes
	// rx.Behavior's cell directly and synchronously. A real source (rx.Subject,
	// rx.Multicast) adds a forwarding goroutine per stream and makes a subscriber
	// just after a write see the previous value first.
	//
	// send is written by the source and read after Connect returns, both on this
	// goroutine, because rx.Connectable.Connect calls its connector synchronously.
	// The panic below asserts it; nothing here would be safe otherwise.
	var send rx.Observer[T]
	source := rx.Observable[T](func(observe rx.Observer[T], _ rx.Scheduler, _ rx.Subscriber) {
		send = observe
	})
	connectable := source.Behavior(seed)
	connectable.Connector.Connect()
	if send == nil {
		panic("mvu/stream: rx.Connectable.Connect did not subscribe its source synchronously")
	}
	return send, connectable.Observable
}
