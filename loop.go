package mvu

import (
	"fmt"

	"gioui.org/layout"

	"github.com/reactivego/rx"
)

// init is called once, when Loop is; its command runs when the runner starts.
// The scan connects, and messages start to drain, when the first consumer
// subscribes.
//
// Models replays the current model to each subscriber, however late: a
// consumer that flattens an observable of observables subscribes again on
// each outer emission. Do not wrap models in a Publish().AutoConnect(N): a
// count too low leaves later consumers with no model, and a count too high
// never connects, so the window stops painting and nothing logs it.
//
// Models conflates. A fact whose every occurrence matters belongs in a
// message, not in the model stream.
//
// Stop the loop with:
//
//	defer func() { runner.Unsubscribe(); runner.Wait() }()
func Loop[Model any](
	messages rx.Observable[Message],
	init func() (Model, Command),
	update func(Model, Message) (Model, Command),
) (models rx.Observable[Model], runner rx.Subscription) {
	seed, initial := init()
	feedback := make(chan Message, 1)
	type state struct {
		model   Model
		command Command
	}
	updater := rx.Scan(rx.Merge(messages, rx.Recv(feedback)), state{model: seed},
		func(s state, message Message) state {
			model, command := update(s.model, message)
			return state{model: model, command: command}
		}).Publish().AutoConnect(2)
	models = rx.Map(updater, func(s state) Model { return s.model }).Behavior(seed).RefCount()
	commands := rx.Map(updater, func(s state) Command { return s.command }).StartWith(initial)
	runner = rx.MergeMap(commands, func(cmd Command) rx.Observable[any] {
		return cmd.Pipe(
			rx.Send(feedback),
			rx.CatchError(func(err error, caught rx.Observable[any]) rx.Observable[any] {
				fmt.Println("Command Error:", err)
				return rx.Empty[any]()
			}),
		)
	}).Go()
	return models, runner
}

// Run blocks until the window is destroyed. app.Main must be the last call on
// the main goroutine, so start Run on a goroutine before it.
func Run[Model any](
	w *Window,
	init func() (Model, Command),
	update func(Model, Message) (Model, Command),
	view func(Model) layout.Widget,
	layers ...rx.Observable[layout.Widget],
) error {
	models, runner := Loop(w.Messages(), init, update)
	defer func() { runner.Unsubscribe(); runner.Wait() }()
	return w.Render(append(layers, rx.Map(models, view))...).Wait()
}
