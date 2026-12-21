package desktop

import (
	"reflect"
	"sync"
	"unicode/utf8"

	"github.com/reactivego/rx"
	"github.com/vibrantgio/mvu"
)

// It is the empty string deliberately: the menu is not titled by the
// application, so there is no title to state, and an item that says nothing
// about which menu it belongs to belongs to the application's.
const ApplicationMenu = ""

// As the menu files of Notes and Reminders hold it, with the ellipsis
// character U+2026.
const SettingsTitle = "Settings…"

// The application's update function opens the application's one Settings
// window when msg arrives, or brings it to the front when it is open. The
// application menu takes the item's key equivalent while the item is enabled,
// by the platform's own rules, so Cmd-comma never reaches a window. msg is a
// message, never a function: a func value panics.
func SettingsItem(msg mvu.Message) MenuItem {
	return MenuItem{Menu: ApplicationMenu, Title: SettingsTitle, Key: ",", Msg: msg}
}

// This platform's NSUpArrowFunctionKey and NSDownArrowFunctionKey characters.
const (
	UpArrow   = "\uF700"
	DownArrow = "\uF701"
)

// Menu choices arrive at the speed of a hand, and the loop drains them as
// fast as any other message; the buffer only covers the moment before the
// loop is running.
const menuBuffer = 16

type MenuItem struct {
	Menu string

	// It is required: an item with no title is a bug, not a separator.
	Title string

	// One character, with this platform's command modifier implied; an
	// uppercase letter adds Shift.
	//
	// AppKit by itself takes only the shifted key for "+", so this package
	// gives the item the key "=" while the platform searches the menu for an
	// unshifted "=".
	//
	// An enabled item answers its key equivalent before the key reaches the
	// window, so an item and an in-window accelerator on the same chord do
	// not both fire. Declare both when the action must survive a platform
	// whose bar this package does not amend: they post the same message, and
	// exactly one of them posts it.
	//
	// A disabled item in a menu that this package creates does not take its
	// key equivalent. In [ApplicationMenu], the platform's own rules apply.
	Key string

	Control bool

	Option bool

	// A disabled submenu item opens no submenu, and no item of its submenu
	// takes its key equivalent.
	Disabled bool

	// The same value is posted on every choice, and [MenuBar] never mutates
	// it. Msg is never a function: [NewMenuBar] and [MenuBar.SetItems] panic
	// on a func value, because the item posts Msg and calls nothing.
	Msg mvu.Message

	// A submenu item has no Key and no Msg. An item of Items names no Menu
	// and is no submenu itself.
	Submenu bool
	Items   []MenuItem
}

// Declare it once, beside the window, and merge [MenuBar.Messages] into the
// application's message stream. macOS draws one bar for the process, so a
// MenuBar is a process-wide declaration that takes a window only to know when
// the application can be amended. Declaring a second MenuBar supersedes the
// first.
//
// Away from macOS no message is ever posted, so an application declares its
// menu unconditionally.
type MenuBar struct {
	w       *mvu.Window
	items   []MenuItem
	tags    []int
	subTags [][]int

	msgs chan mvu.Message
}

type menuAction struct {
	bar *MenuBar
	msg mvu.Message
}

// It must be package-level state: the menu callback re-enters Go from
// Objective-C carrying nothing but the chosen item's integer tag, so no
// instance, closure or argument can carry the owning bar across. Tags are
// never reused, so a stale callback for a superseded bar's item posts into a
// stream nobody reads rather than into another bar's.
var (
	menuMu      sync.Mutex
	menuActions = map[int]menuAction{}
	menuNextTag int
)

// Every item must carry a Title, and a Key must be a single character or
// empty; either violation panics. Call it once, right after constructing w
// and before the window starts rendering.
func NewMenuBar(w *mvu.Window, items ...MenuItem) *MenuBar {
	m := &MenuBar{
		w:       w,
		items:   make([]MenuItem, len(items)),
		tags:    make([]int, len(items)),
		subTags: make([][]int, len(items)),
		msgs:    make(chan mvu.Message, menuBuffer),
	}
	copy(m.items, items)
	for i, it := range m.items {
		checkItem(it, false)
		m.items[i].Items = append([]MenuItem(nil), it.Items...)
	}

	menuMu.Lock()
	for i, it := range m.items {
		m.tags[i] = m.newTag(it)
		if it.Submenu {
			m.subTags[i] = m.newTags(it.Items)
		}
	}
	menuMu.Unlock()

	m.install()
	return m
}

func checkItem(it MenuItem, inSubmenu bool) {
	if it.Title == "" {
		panic("desktop: MenuItem needs a Title (an item with no title is a bug, not a separator)")
	}
	if it.Key != "" && utf8.RuneCountInString(it.Key) != 1 {
		panic("desktop: MenuItem Key " + it.Key + " must be a single character or empty")
	}
	if inSubmenu && (it.Submenu || it.Menu != "") {
		panic("desktop: MenuItem " + it.Title + " in a submenu names no Menu and is no submenu")
	}
	if !it.Submenu && len(it.Items) > 0 {
		panic("desktop: MenuItem " + it.Title + " holds Items but is no Submenu")
	}
	if it.Submenu && (it.Key != "" || it.Control || it.Option || it.Msg != nil) {
		panic("desktop: submenu item " + it.Title + " has no Key and no Msg")
	}
	if it.Msg != nil && reflect.TypeOf(it.Msg).Kind() == reflect.Func {
		panic("desktop: MenuItem " + it.Title + " takes a message value, as Msg: Chosen{}, " +
			"not a function, as Msg: func() { ... }: the item posts its message, and the application's update performs the action")
	}
	for _, sub := range it.Items {
		checkItem(sub, true)
	}
}

// menuMu is held.
func (m *MenuBar) newTag(it MenuItem) int {
	menuNextTag++
	menuActions[menuNextTag] = menuAction{bar: m, msg: it.Msg}
	return menuNextTag
}

// menuMu is held.
func (m *MenuBar) newTags(items []MenuItem) []int {
	tags := make([]int, len(items))
	for j, it := range items {
		tags[j] = m.newTag(it)
	}
	return tags
}

// Subscribe it once: it is backed by a per-bar channel, and two subscriptions
// would compete for the same messages. The stream does not complete, because
// the menu bar is torn down with the process.
func (m *MenuBar) Messages() rx.Observable[mvu.Message] {
	return rx.Recv(m.msgs)
}

// A call that changes nothing crosses to no native code, so the caller can
// call Set for each model. An empty title panics. The bar shows the new state
// the next time the platform validates the item: when a person opens the
// item's menu, or presses its key equivalent. Set itself never waits for the
// platform's UI thread.
func (m *MenuBar) Set(i int, title string, disabled bool) {
	if title == "" {
		panic("desktop: MenuBar.Set needs a title (an item with no title is a bug, not a separator)")
	}
	menuMu.Lock()
	defer menuMu.Unlock()
	it := &m.items[i]
	if it.Title == title && it.Disabled == disabled {
		return
	}
	it.Title, it.Disabled = title, disabled
	m.show(m.tags[i], title, disabled)
}

func (m *MenuBar) Item(i int) MenuItem {
	menuMu.Lock()
	defer menuMu.Unlock()
	it := m.items[i]
	it.Items = append([]MenuItem(nil), it.Items...)
	return it
}

// A call that changes nothing crosses to no native code, so the caller can
// call SetItems for each model. A malformed item panics, and so does an i
// that is no submenu item. The bar shows the new items the next time the
// platform validates the submenu, and it never shows a part of them.
func (m *MenuBar) SetItems(i int, items ...MenuItem) {
	for _, it := range items {
		checkItem(it, true)
	}
	menuMu.Lock()
	defer menuMu.Unlock()
	it := &m.items[i]
	if !it.Submenu {
		panic("desktop: MenuBar.SetItems needs a submenu item, and " + it.Title + " is none")
	}
	if reflect.DeepEqual(it.Items, items) || len(it.Items) == 0 && len(items) == 0 {
		return
	}
	old := it.Items
	it.Items = append([]MenuItem(nil), items...)
	if sameShape(old, items) {
		for j, sub := range items {
			tag := m.subTags[i][j]
			menuActions[tag] = menuAction{bar: m, msg: sub.Msg}
			if sub.Title != old[j].Title || sub.Disabled != old[j].Disabled {
				m.show(tag, sub.Title, sub.Disabled)
			}
		}
		return
	}
	for _, tag := range m.subTags[i] {
		delete(menuActions, tag)
	}
	m.subTags[i] = m.newTags(it.Items)
	m.showItems(m.tags[i], it.Items, m.subTags[i])
}

func sameShape(a, b []MenuItem) bool {
	if len(a) != len(b) {
		return false
	}
	for j := range a {
		if a[j].Key != b[j].Key || a[j].Control != b[j].Control || a[j].Option != b[j].Option {
			return false
		}
	}
	return true
}

// It never blocks: the native callback runs on the platform's UI thread,
// where blocking freezes the menu mid-click. On a full buffer the choice is
// dropped and logged, because no menu choice supersedes another. A full
// buffer means nothing drains the stream, which is a wiring bug.
func (m *MenuBar) post(msg mvu.Message) {
	select {
	case m.msgs <- msg:
	default:
		debugf("desktop: menu message %T dropped — nothing is draining MenuBar.Messages()", msg)
	}
}

// An unknown tag resolves nowhere, silently. The lock is held across a
// message's delivery; post never blocks, so the UI thread is never held up.
//
// The callback only posts the item's message, and never asks a window to draw
// again. On this platform the callback runs on the main thread. There, Gio's
// Window.Invalidate holds the window's lock while it runs the main thread's
// event flush, and the flush takes the same lock, so the main thread hangs.
func chooseMenuTag(tag int) {
	menuMu.Lock()
	defer menuMu.Unlock()
	if a, ok := menuActions[tag]; ok && a.msg != nil {
		a.bar.post(a.msg)
	}
}
