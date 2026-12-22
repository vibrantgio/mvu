# mvu

`mvu` is a small Go library for building [Gio](https://gioui.org/) applications with a Model-View-Update architecture and reactive rendering primitives.

It wraps Gio's window/event loop in a lightweight runtime that lets you describe your application as:

- a **model**: the current application state,
- **messages**: values that describe something that happened,
- an **update function**: pure-ish state transition logic that reacts to messages,
- a **view function**: a Gio component derived from the current model, and
- **commands**: asynchronous or deferred work that can emit more messages.

The library is intentionally minimal. It does not prescribe a component toolkit, styling system, or message hierarchy. A message is simply `any`, a view is a standard `layout.Widget`, and rendered layers are reactive `rx.Observable[layout.Widget]` values.

## Why use it?

Gio gives you immediate-mode UI primitives and direct access to the application event loop. `mvu` adds a thin coordination layer for applications that benefit from unidirectional data flow:

1. the runtime receives a message,
2. `Update` produces the next model and an optional command,
3. the model is mapped to a `View`,
4. the window is invalidated and rendered,
5. commands can emit more messages back into the loop.

This keeps state changes explicit while preserving the flexibility of Gio components and operations.

## Features

- Generic `Run` and `Loop` functions for typed application state.
- Elm-style `Init`, `Update`, and `View` functions.
- `Command` abstraction backed by `github.com/reactivego/rx` observables.
- Helpers for no-op, sequential, and concurrent commands.
- `MessageOp` for emitting messages from inside Gio layout code.
- `stream.Value`, the one observable primitive for state several consumers watch.
- Reactive window renderer that composes one or more observable component layers.
- Direct access to the underlying `*app.Window` when needed.
- Compatible with Gio `v0.10.2`.

## Installation

```sh
go get github.com/vibrantgio/mvu
```

## Quick start

The following example creates a simple counter. Clicking the button emits an `Increment` message from the view. The runtime passes that message to `Update`, which returns the next model.

```go
package main

import (
	"fmt"
	"log"
	"os"

	"gioui.org/app"
	"gioui.org/layout"
	"gioui.org/widget"
	"gioui.org/widget/material"

	"github.com/vibrantgio/mvu"
)

type Model struct {
	Count int
}

type Increment struct{}

var button widget.Clickable
var theme = material.NewTheme()

func main() {
	go run()
	app.Main()
}

func run() {
	w := mvu.NewWindow(app.Title("MVU Counter"))

	update := func(model Model, message mvu.Message) (Model, mvu.Command) {
		switch message.(type) {
		case Increment:
			model.Count++
		}
		return model, mvu.DoNothing()
	}

	view := func(model Model) layout.Widget {
		return func(gtx layout.Context) layout.Dimensions {
			for button.Clicked(gtx) {
				mvu.MessageOp{Message: Increment{}}.Add(gtx.Ops)
			}

			return layout.Center.Layout(gtx,
				material.Button(theme, &button, fmt.Sprintf("Count: %d", model.Count)).Layout,
			)
		}
	}

	init := func() (Model, mvu.Command) {
		return Model{}, mvu.DoNothing()
	}

	if err := mvu.Run(w, init, update, view); err != nil {
		log.Fatal(err)
	}
	os.Exit(0)
}
```

Run it with:

```sh
go run .
```

## Core concepts

### Messages

A message is any Go value:

```go
type Message = any
```

Applications usually define small concrete message types:

```go
type Loaded struct {
	Items []Item
}

type Failed struct {
	Err error
}
```

Messages can come from several places:

- Gio layout code, via `mvu.MessageOp{Message: ...}.Add(gtx.Ops)`.
- Commands, by returning a non-nil message from `mvu.Do`.
- The window event stream exposed by `Window.Messages()`.

### Model

Your model is the typed application state carried through the loop. It can be a struct, primitive value, pointer, or any other Go type.

```go
type Model struct {
	Loading bool
	Items   []Item
	Err     error
}
```

### Init

`Init` creates the seed model and an initial command; it is passed to `Run` or `Loop` alongside `update`, and called once when the loop starts. Use `mvu.DoNothing()` when there is no startup work. (At package level the name `init` is reserved by Go, so use `Init` or a local closure.)

```go
func Init() (Model, mvu.Command) {
	return Model{Loading: true}, loadItems()
}

err := mvu.Run(w, Init, update, view)
```

### Update

`Update` receives the current model and the next message. It returns the new model and a command to execute.

```go
func update(model Model, message mvu.Message) (Model, mvu.Command) {
	switch msg := message.(type) {
	case Loaded:
		model.Loading = false
		model.Items = msg.Items
	case Failed:
		model.Loading = false
		model.Err = msg.Err
	}
	return model, mvu.DoNothing()
}
```

### View

`View` maps the model to a Gio `layout.Widget`.

```go
func view(model Model) layout.Widget {
	return func(gtx layout.Context) layout.Dimensions {
		// Draw using regular Gio operations and components.
		return layout.Dimensions{Size: gtx.Constraints.Max}
	}
}
```

When the view needs to notify the runtime about user interaction, add a `MessageOp` to the current `op.Ops`:

```go
mvu.MessageOp{Message: UserClicked{}}.Add(gtx.Ops)
```

The window renderer collects message operations during the frame and sends them into the runtime after the frame is submitted.

### Commands

A `Command` represents work that can emit messages. Commands are implemented as reactive observables, so they can be combined or sequenced.

Create a command with `mvu.Do`:

```go
func loadItems() mvu.Command {
	return mvu.Do(func() (mvu.Message, error) {
		items, err := fetchItems()
		if err != nil {
			return Failed{Err: err}, nil
		}
		return Loaded{Items: items}, nil
	})
}
```

Available helpers:

- `mvu.Do(fn)` runs a function and emits its returned message when non-nil.
- `mvu.DoNothing()` returns a command that completes without emitting a message.
- `mvu.DoConcurrent(cmds...)` merges multiple commands so they can run concurrently.
- `mvu.DoSequence(cmds...)` concatenates commands so they run in order.
- `cmd.Trace(name)` logs command start, completion, and failure information.

Command errors are caught by the loop and printed as `Command Error: ...`. If you want errors to affect the model, return an error message value instead of returning a non-nil Go error.

## Rendering without the MVU loop

You can also use `Window` directly when you only need reactive rendering and do not need the full MVU loop.

```go
package main

import (
	"os"

	"gioui.org/app"
	"gioui.org/layout"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/mvu"
)

func main() {
	go func() {
		window := mvu.NewWindow(app.Title("MVU - Minimal"))
		layer := rx.Of[layout.Widget](func(gtx layout.Context) layout.Dimensions {
			return layout.Dimensions{Size: gtx.Constraints.Max}
		})

		window.Render(layer).Wait()
		os.Exit(0)
	}()
	app.Main()
}
```

`Window.Render` accepts any number of `rx.Observable[layout.Widget]` layers. The current value of each layer is rendered every frame, in the order passed to `Render`.

## API overview

### `Run` and `Loop`

```go
func Run[Model any](w *Window,
	init func() (Model, Command),
	update func(Model, Message) (Model, Command),
	view func(Model) layout.Widget,
	layers ...rx.Observable[layout.Widget]) error

func Loop[Model any](messages rx.Observable[Message],
	init func() (Model, Command),
	update func(Model, Message) (Model, Command),
) (models rx.Observable[Model], runner rx.Subscription)
```

- `Run` starts the MVU loop on a window and renders the view mapped over the models after any additional layers. Additional layers are useful for persistent backgrounds, overlays, animations, or debug UI that are driven by independent observables.
- `Loop` is the message/command loop alone, for apps that own their rendering. It returns the models observable — a replay-latest multicast, so any number of consumers may subscribe at any time and each observes the model in force, with no consumer count to keep — and the command runner subscription (`defer func() { runner.Unsubscribe(); runner.Wait() }()`). Commands returned by `update` — including long-running streams — emit messages that feed back into the loop; a command error is contained to that command.

### `Window`

- `NewWindow(options ...app.Option) *Window` creates a Gio window wrapper.
- `Window() *app.Window` returns the underlying Gio window.
- `Messages() rx.Observable[Message]` exposes messages emitted by `MessageOp` during frames.
- `Render(layers ...rx.Observable[layout.Widget]) rx.Subscription` drives the Gio event loop until the window is destroyed.
- `Raise()` brings the window to the front of the application's windows. It never blocks.
- `FixSize(width, height unit.Dp)` asks for a content of that size that the user does not resize. Layout may call it; the window's goroutine applies the newest request after the current event. It never blocks.

### `RememberFrame`

- `RememberFrame(w *Window, appName string, options ...FrameOptions) error` keeps the frame of the application's main window between launches, in `window.json` in the application's folder of the user's configuration directory. Call it once, before the window renders. The window opens at the kept size, and on macOS also at the kept place. A frame that lands on no screen is not used. The runtime writes a change after a short delay. It also writes at the window's close and at Quit.
- `FrameOptions.Window` names a second window. Its file is `window-<name>.json`.
- `FrameOptions.PlaceOnly` keeps the place of a window that asks for its size with `FixSize`. The size is never written and never read. On macOS the user sees the window only when it has its size and its place, so its frame does not change after it appears. A window that never calls `FixSize` never appears. The window opens at the kept place. Without a kept place, or when the title bar would be off every screen, it opens at the centre of the screen of the application's main window. The centre is the middle of the part that the menu bar and the Dock leave. With an empty `appName` and no `Path` the window opens at the centre each time and nothing is kept. On the other platforms `PlaceOnly` does nothing.

### `OneWindow`

- `NewOneWindow(run func(*Window) error, options ...app.Option) *OneWindow` keeps at most one window of a kind open, as an application keeps one Settings window.
- `Show()` opens the window when none is open, and brings the open window to the front otherwise. The user's close of the window ends its run, and the next `Show` opens a new window.
- `Window() *Window` returns the open window, or nil.

### `MessageOp`

```go
type MessageOp struct{ Message }
```

Call `Add(gtx.Ops)` during layout to enqueue a message for the runtime/window message stream.

```go
mvu.MessageOp{Message: SomeMessage{}}.Add(gtx.Ops)
```

### `stream`

`mvu/stream` holds one function. `Value[T](seed)` returns the two sides of a
current-value stream: an `rx.Observer[T]` the producer writes through, and an
`rx.Observable[T]` any number of consumers may subscribe to and unsubscribe
from over the life of the process. A consumer sees the current value the
moment it subscribes, then follows.

```go
send, obs := stream.Value(preferences.Default)
```

Use it when a slow-changing value is watched by several places —
persisted preferences, the OS theme — and never for events, because it
conflates: a consumer that falls behind converges on the newest value instead
of replaying the ones it missed. Events belong in the message loop.

It exists because a bare `rx.Subject` is the wrong spelling for this: it leaks
a subscription slot on every `Unsubscribe`, so the 33rd subscriber on one
Subject fails, and the departed subscriber's frozen cursor eventually blocks
the producer forever. `stream.Value` composes `rx.Behavior` instead, whose
subscriber set is a map and whose write never blocks. One arrival cycle costs
1.3 µs against a bare Subject's 51.8 µs on an M1 Max, and an idle stream costs
no goroutine at all.

### `desktop`

`mvu/desktop` is a nested module, `github.com/vibrantgio/mvu/desktop`, that
adjusts the native window Gio creates for a `Window`, in place. Every entry
point compiles on every platform and has no native effect away from macOS,
where `Download` answers that nothing is in the cloud and `ScrollBars`
reports `ScrollBarsWhenScrolling`; the macOS side is Objective-C reached
through cgo.

- Window chrome: `FullSizeContent` extends the content behind a transparent
  title bar and `ShowWindowButtons` shows the three standard window buttons
  over it; `PlaceWindowButtons` and `PlaceWindowButtonsAt` put the buttons on
  a line the application picks. `TopInset` and `LeadingInset` measure the
  title-bar strip and the run the buttons take; `ButtonRunIn`, `ButtonRunAt`,
  `BandLead`, `InsetTop` and `CapTop` are the geometry of a row drawn at the
  top of the window; `DragBand`, `DragRun` and `DragTop` let the window be
  dragged by a part of that row.
- `Close` closes the window and ends its run.
- File drops: a `ZoneGroup` records the drop zones during layout, and a
  `DropTarget` from `NewDropTarget` delivers `FilesEntered`, `FilesExited` and
  `FilesDropped` messages resolved against them.
- The menu bar: `NewMenuBar` adds `MenuItem` values to the application's menu
  bar, and choosing an item posts its message. `MenuBar.Set` changes an
  item's title and disabled state. A key equivalent can add Control and
  Option, and `UpArrow` and `DownArrow` are the arrow keys. An item with
  "+" takes the key with Shift and without it. An item changes nothing by
  itself: a library that ships an item ships its message type and a
  handler, and the application's update function gives the message to the
  handler. `SettingsItem` takes the Settings item's message. `MenuBar.Item` returns an item as the bar holds it now. A submenu item holds a
  submenu of items, and `MenuBar.SetItems` replaces those items while the
  application runs. A submenu item is disabled as the application sets it.
  A disabled item in a menu or a submenu that the bar creates gives its key
  equivalent to the window, and so does each item under a disabled submenu
  item.
- `Download` is a command that asks the platform for the contents of a file
  it keeps in the cloud and answers one `Downloaded` message.
- `ScrollBars` reports the system's scroll bar setting.

The package documentation in `desktop/doc.go` has the threading and lifecycle
rules of the native half.

## Examples

The `example` module contains small Gio programs demonstrating direct window rendering and reactive layers, including:

- `example/01-minimal` — minimal window setup.
- `example/04-hello` — layered rendering with a backdrop and text.
- `example/edit` — Gio editor components inside reactive layers.
- `example/tweening` — animated color transitions driven by observables.

To run an example:

```sh
cd example/04-hello
go run .
```

## Design notes

- Gio's frame protocol is handled on a single goroutine inside `Window.Render`, which avoids deadlocks around `FrameEvent` handling.
- Layer observables are subscribed concurrently and stored as an atomic snapshot. Updating a layer invalidates the window so Gio schedules a new frame.
- `MessageOp` collection is scoped to the frame's `op.Ops`, allowing view code to emit messages without direct access to the loop.
- `mvu` deliberately keeps messages untyped at the boundary. Use concrete message structs and type switches in your application for clarity.

## Requirements

- Go `1.25.1` or newer for the root module.
- Gio `v0.10.2`.
- `github.com/reactivego/rx` `v0.3.0`.

## License

MIT — see [LICENSE](./LICENSE).
