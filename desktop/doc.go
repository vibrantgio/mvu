// Package desktop adjusts the native desktop window that Gio creates for a
// [github.com/vibrantgio/mvu.Window] — in place, without forking Gio. It has
// four tenants behind the same seam: the macOS full-size-content window
// chrome (content extending behind a transparent title bar, the three
// standard window buttons floating over it, and the close those buttons and
// the application share), OS file drops, the application's menu bar, and the
// download of a file the platform keeps in the cloud — the last three
// delivered into the application's message loop as ordinary messages.
//
// The package is safe to call from platform-neutral code: every entry point
// compiles everywhere and quietly does nothing away from macOS.
//
//	w := mvu.NewWindow(append(desktop.FullSizeContent(),
//		app.Title("Notes"),
//		app.Size(unit.Dp(800), unit.Dp(600)),
//	)...)
//	desktop.ShowWindowButtons(w)
//
// Note the title: keep passing app.Title even though the treatment hides the
// title text — Mission Control, the Dock and VoiceOver read it all the same.
//
// # Re-assertion, not configuration
//
// Gio rebuilds the native window's configuration on every option change, and
// each rebuild re-hides the standard window buttons, so a one-shot unhide is
// wrong by construction. [ShowWindowButtons] therefore registers a handler with
// [github.com/vibrantgio/mvu.Window.OnConfigure] and re-asserts the buttons
// after the window's first frame and after every
// [github.com/vibrantgio/mvu.Window.Option] call. That only covers options
// routed through the mvu window: options applied to the raw Gio handle, as in
// w.Window().Option(...), bypass the notification, and whatever Gio's rebuild
// undid stays undone until the next routed call. Route post-construction
// option changes through the mvu window's Option method, always.
//
// # The title-bar strip
//
// Gio reports no top inset on macOS, so content runs under the title-bar
// strip. Query the strip's height with [TopInset] and pad content down by it —
// the value is measured from the native window, never assumed — and keep the
// leading run of the row clear for the window buttons, which [LeadingInset]
// measures rather than guesses.
//
// The strip does not have to stay the system's. [PlaceWindowButtons] centres
// the buttons on a line the caller picks, which lets one row the application
// draws itself carry the buttons and the application's own controls together;
// with a placement in force [TopInset] reports 0, because the row at the top
// of the window is then the caller's. [PlaceWindowButtonsAt] states the
// buttons' leading edge as well as their line, for a surface whose own edge
// stands somewhere the system's x was never chosen for; zero on either axis
// keeps the system's placement on that axis.
//
// The arithmetic around such a row is the same wherever it is drawn, so it
// lives here rather than in each window that draws one. [ButtonRunIn] derives
// where the buttons go from the height of the band they are to sit in, by the
// platform's own rule — centred in whatever band the window has, leading inset
// equal to top inset — and [ButtonRunAt] derives the same run from an inset
// already decided. [BandLead] answers where a band's own content may start,
// past the buttons where the platform draws them in the content area and at
// the band's own gutter where it does not. [InsetTop] is the other side of
// that coin: it pads a layer down past a strip the application has not
// claimed, reading the height afresh each frame. All four are geometry in dp
// and nothing else — a band's background and its type belong to the packages that
// know about colour, which are above this one.
//
// Two things measured about that row, both easy to assume wrongly. The Gio
// view spans the whole window frame and wins the hit test throughout the
// strip, so components drawn there do receive clicks — everywhere except over the
// buttons, which keep a few dp of slop around them. And precisely because the
// native title-bar view never sees the press, the window can no longer be
// dragged by its top edge: the drag leaves with the strip, and the region that
// caps the window hands a run of itself back to get it. [DragBand] is that
// claim over a rectangle, [DragRun] over a run of a row being laid out, and
// [DragTop] over the strip a page starts below — the same
// system.ActionMove an undecorated window would use anywhere else, said once
// for the three shapes the top of a window comes in.
//
// The last of those three shapes is the plain one, and it is always the same
// two calls over the same height: the strip claimed, the page held down past
// it. [CapTop] is that pair, so a window with no row of its own at the top
// states its strip once and gets both halves of it.
//
// The chrome treatment addresses the application's one window — the native
// window is found as the application's first titled window, which the
// treatment's borderless option still is on macOS. Applications with several
// windows are beyond the chrome's contract. File drops carry no such limit:
// a [DropTarget] is per window, and every window gets its own.
//
// # The window's close
//
// A window that closes must also end its run, and on macOS that does not
// follow from the close. Gio raises its destroy event — the event that ends
// an mvu run — from its view's dealloc alone, and a closed window goes on
// holding that view, so the run can sit in its event loop with nothing on
// screen. [Close] closes the window and drops that hold, so the view is
// deallocated and the run ends; [ShowWindowButtons] arranges the same for
// every other way the window closes, the window's own close button included,
// from the window's first frame onwards.
//
// A close is not a quit. It ends one window's run and leaves the process to
// the application, which quits when its own main returns. The platform's
// Quit — the application menu's item, the Dock's, a log-out — reaches
// nothing here.
//
// # File drops
//
// A window accepts files dragged in from another application by pairing a
// [ZoneGroup] — the registry of drop-target rectangles, recorded each frame
// during layout — with a [DropTarget], which performs the native registration
// and delivers [FilesEntered], [FilesExited] and [FilesDropped] messages
// resolved against those zones:
//
//	zones := &desktop.ZoneGroup{}
//	drops := desktop.NewDropTarget(w, zones)
//	models, runner := mvu.Loop(rx.Merge(w.Messages(), drops.Messages()), Init, Update)
//
// and in the view, each frame: zones.Update(gtx), then zones.Zone(gtx, i,
// origin, component) for every target. Payload kinds are MIME-shaped, with
// [FileURLs] the one kind registered today; drops of anything else are
// refused at the window edge by the OS itself.
//
// Sources offer files in two shapes and a window accepts both. The Finder
// drags a URL naming a file that exists. An application that keeps its files
// in a library of its own drags a promise instead, and the file exists only
// once the drop asks the promise to be fulfilled — so the drop is read, the
// files are written, and the one [FilesDropped] follows when the last of them
// is in, carrying the plain URLs and the received files together. Promised
// files are written under the system's temporary directory, in a folder named
// for this package, with a fresh subfolder per drop; the package deletes
// nothing it writes there, so an application copies what it means to keep. A
// promise the source fails to fulfil costs its own file alone: the message
// still arrives with the files that did.
//
// Construct the DropTarget before the window starts rendering. It subscribes
// the window's ViewEvents stream — which mvu documents as single-subscriber —
// so constructing a target claims that stream for the window.
//
// # Downloads out of the cloud
//
// A file the platform keeps in the cloud has no contents on this machine
// until something asks for them, and reading it is then a refusal or a wait
// nobody asked for. [Download] makes the ask explicit: it is a command that
// answers one [Downloaded] when the file is at its path or the download
// failed.
//
//	case OpenNote:
//		model.Fetching = rel
//		return model, desktop.Download(filepath.Join(root, rel))
//	case desktop.Downloaded:
//		model.Fetching = ""
//		if m.Err != "" { ... }
//
// Whether the item is in the cloud at all is the platform's to decide: the
// ask is made at the path given, and a path the platform keeps no cloud
// item for is refused there — a refusal the message carries, so an
// application never has to guess which of its files are in a cloud. Exactly
// one message answers every ask, so a window that put up a waiting state
// always has the message that takes it down.
//
// The command waits on the goroutine the loop subscribes it on; nothing of
// it reaches the window's own thread. Away from macOS it answers at once
// that nothing is in the cloud.
//
// # The application menu
//
// Gio builds a fixed menu bar — one application menu holding Hide and Quit —
// in its own darwin glue, before the run loop starts, and offers no way to
// add to it. NSApp's main menu is an ordinary mutable menu all the same, so
// [NewMenuBar] amends it in place: [MenuItem] values declare a menu, a title,
// a one-character chord with the command modifier implied (an uppercase
// letter adds Shift, [MenuItem.Control] adds Control and [MenuItem.Option]
// adds Option), and the message choosing the item posts. [UpArrow] and
// [DownArrow] are the arrow keys. An item with "+" takes the key with
// Shift and without it, as a US keyboard types "+" with Shift-=.
//
//	menu := desktop.NewMenuBar(w,
//		desktop.MenuItem{Menu: "File", Title: "New Note", Key: "n", Msg: NewNote{}},
//		desktop.MenuItem{Title: "Settings…", Key: ",", Msg: OpenSettings{}},
//	)
//	models, runner := mvu.Loop(rx.Merge(w.Messages(), menu.Messages()), Init, Update)
//
// [ApplicationMenu] — the empty menu title, as the Settings item above — puts
// an item at the top of the application's own menu, above Hide and Quit and
// under a rule of its own; every other title names a menu of that name beside
// it, created on the item that first names it and filled in declaration
// order.
//
// [MenuBar.Set] gives an item a new title and disabled state, so an item can
// follow the application's model, as "Undo Delete Card" names the last
// change and Undo is disabled when there is nothing to undo. The bar reads
// the state when the platform validates the item: when its menu opens, and
// when its key equivalent is pressed.
//
// A submenu item holds a submenu of its [MenuItem.Items].
// [MenuBar.SetItems] replaces those items while the application runs, so a
// submenu lists the application's own things, as a list of columns follows
// a file. The bar takes the new items in one step when the platform next
// updates the submenu or searches it for a key equivalent.
//
// A menu that [NewMenuBar] creates answers its key equivalents from the
// declaration, and so does each submenu in it. An enabled item takes its
// key. A disabled item does not, and the key goes to the window. So an
// application disables Undo while a text field holds the keyboard, and the
// field gets Cmd-Z for its own text. A submenu item is disabled as the
// application sets it, and no item under a disabled submenu item takes its
// key.
//
// The bar is the application's, not the window's: macOS draws one bar per
// process whatever it has open, so a MenuBar is a process-wide declaration
// that takes a window only to learn when there is an application to amend.
// Declaring a second bar supersedes the first.
//
// An enabled item's chord and an in-window accelerator on the same chord do
// not both fire — the menu bar answers a key equivalent before the key
// reaches the window — so declaring both is right rather than redundant: away from macOS
// the declaration is inert and the in-window chord is what carries the
// action.
//
// # How the tenants share the seam
//
// The chrome and the drop target repair different kinds of native state, and
// they deliberately listen on different notifications. The window buttons are
// window-level state that Gio's own configuration rebuild un-does, so the
// chrome re-asserts on the OnConfigure notification — after the first frame
// and after every routed Option call. Drop registration is per-view-instance
// state on the native view object itself: Gio's rebuild does not touch it,
// but the view can leave its window and a replacement can appear, so the
// drop target re-registers on the window's view events — registering on
// every valid event (attach) and dropping every native reference on the
// invalid one (detach). Neither tenant registers a handler on the other's
// notification, and neither needs to: window-level state re-asserts on
// configuration, view-instance state re-registers its handler on attachment. The
// raw-handle warning above is the chrome's alone — drop registration does
// not depend on how options are applied.
//
// The download is the tenant that listens on nothing. It holds no native
// state to repair and needs no window: it is one ask about one path, made
// when the application makes it and answered once. That is why it is a plain
// command rather than a per-window object like the other three.
//
// The menu is neither: it is application-level state that nothing un-does, so
// it would need no notification at all were it not for timing. It listens on
// the chrome's, for one reason — at the moment an application declares its
// menu there is often no NSApplication yet, the application goroutine having
// run ahead of app.Main, and the configuration notification is the first
// moment this package is told there certainly is one. Every amendment is the
// same idempotent rebuild, so listening on a notification that fires more
// often than it must costs nothing.
//
// # Threading and lifecycle, for anyone touching the native half
//
// These rules are collected here because each one is silent when violated.
//
//   - AppKit is called on its main thread only, reached through the
//     window's Run; the package does this itself, and callbacks arriving
//     FROM AppKit run on that thread too.
//   - A menu callback changes no state and asks no window to draw again.
//     It posts the chosen item's message, and the application's update
//     function performs the action. Gio's Window.Invalidate on the main
//     thread hangs that thread: it holds the window's lock while it runs
//     the event flush, and the flush takes the same lock.
//   - A drag callback never blocks — blocking freezes the compositor
//     mid-drag. Events cross to the pipeline through a buffered channel with
//     a non-blocking send; on overflow the oldest event is evicted, never
//     the newest, because stale hover positions are superseded and the
//     newest event may be the drop itself.
//   - The drop is accepted before the application has processed it: the
//     native callback's affirmative answer means "the payload was read",
//     never "the application handled it".
//   - The class augmentation that installs the drag callbacks is per-class,
//     process-global and permanent; it runs once however many windows
//     exist. Per-view registration is the repeated half.
//   - The invalid view event is a real event, not an error: the native view
//     left its window, and every handle from the previous event is dead.
//     The package drops all of its references when it arrives; so must any
//     other code holding one.
//   - The display's backing scale is re-read on every drag event, because a
//     window can move between displays of different scale mid-drag.
//   - Messages reach the loop through the channel path, never through a
//     frame operation: a frame op recorded outside its own frame is dropped
//     silently, and a drag callback has no frame at all.
//   - A download's state is read off a URL built afresh for every poll.
//     NSURL caches the resource values it has read, so a URL kept across
//     polls answers the first poll's state for the rest of the download.
//
// # What is verified where
//
// An OS drag cannot be automated. The unit tests cover everything around it
// — the coordinate transform at both display scales, zone hit-testing and
// its frame double-buffering, hover tracking, per-view routing and teardown
// — and continuous integration compiles what it can, on every platform it
// can, but never fakes a drag. The drag path itself is verified by a manual
// script run on a Mac; treat any change to the native half as unverified
// until that script has been run again.
//
// The close is verified on a real window, because that is where the thing it
// repairs lives: a child process opens a treated window, lets it settle past
// the point where AppKit would have deallocated it on its own, asks the
// close, and reports whether the run ended. It runs in a child because a
// window takes the process's main goroutine for app.Main and never gives it
// back. Without a window server it reports that instead, and the test skips.
//
// The download is verified against the real service, where it has one. The
// darwin test writes a file into iCloud Drive, waits for the service to take
// it, evicts it with brctl so the machine holds no contents for it, asks for
// it back and reads it — and it says which piece of the machine is missing
// rather than passing without it. The platform's refusal of a path outside
// every file provider is held in a second test, on an ordinary temporary
// file, which needs nothing of iCloud. Away from macOS the stub's test holds
// that the answer comes back at once.
//
// The menu bar is the same shape of claim. A test binary has no
// NSApplication and therefore no menu bar, so the tests cover the
// declaration, the tag routing and the message stream, and prove the darwin
// path compiles, links and stays silent without an application behind it.
// That the items appear in the bar and fire is verified by running the
// application.
//
// # cgo
//
// The macOS side is Objective-C reached through cgo. This is a nested
// module rather than part of the mvu root so that the root does not depend on
// it: only applications that want native window chrome, file drops, a menu
// bar or a download out of the cloud require this module.
package desktop
