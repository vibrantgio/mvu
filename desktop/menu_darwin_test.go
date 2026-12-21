//go:build darwin

package desktop

import (
	"strings"
	"testing"

	"gioui.org/app"
)

// A test binary has no NSApplication, so nothing here amends a real menu bar:
// the native entry points find no application and return. That the bar
// actually grows the items is verified by running the application, which is
// the only place a menu bar exists.
func TestTheDarwinMenuPathIsSafeWithoutAnApplication(t *testing.T) {
	w := testWindow(t)
	m := NewMenuBar(w,
		MenuItem{Menu: "File", Title: "New Chat", Key: "n", Msg: menuNew{}},
		MenuItem{Title: "Settings…", Key: ",", Msg: menuSettings{}},
		MenuItem{Menu: "View", Title: "Hide/Show Conversations", Key: "\\", Msg: menuToggle{}},
	)

	// An Option call raises the configuration notification outside a running
	// application.
	w.Option(app.Title("menu darwin test retitled"))

	m.install()

	if got := len(m.tags); got != 3 {
		t.Fatalf("the bar carries %d tags, want one per declared item (3)", got)
	}
	select {
	case msg := <-m.msgs:
		t.Fatalf("the native path posted %T with no application and nobody clicking", msg)
	default:
	}
}

func TestTheNativeDeclarationFollowsSet(t *testing.T) {
	m := NewMenuBar(testWindow(t),
		MenuItem{Menu: "Edit", Title: "Undo", Key: "z", Disabled: true, Msg: menuNew{}},
		MenuItem{Menu: "Edit", Title: "Redo", Key: "Z", Msg: menuSettings{}},
	)
	check := func(i int, title string, disabled bool) {
		t.Helper()
		got, d, ok := nativeItem(m.tags[i])
		if !ok {
			t.Fatalf("the native declaration holds no item %d", i)
		}
		if got != title || d != disabled {
			t.Fatalf("native item %d is %q disabled=%v, want %q disabled=%v", i, got, d, title, disabled)
		}
	}
	check(0, "Undo", true)
	check(1, "Redo", false)
	m.Set(0, "Undo Delete Card", false)
	m.Set(1, "Redo", true)
	check(0, "Undo Delete Card", false)
	check(1, "Redo", true)

	next := NewMenuBar(testWindow(t), MenuItem{Menu: "Edit", Title: "Undo", Msg: menuNew{}})
	m.Set(0, "Undo Add Card", false)
	if _, _, ok := nativeItem(m.tags[0]); ok {
		t.Fatal("the superseded bar's item is still in the native declaration")
	}
	if got, _, _ := nativeItem(next.tags[0]); got != "Undo" {
		t.Fatalf("the superseded bar's Set changed the next bar's item to %q", got)
	}
}

type menuKey struct {
	menu, chars string
	shift       bool
	takes       bool
}

func TestADisabledItemGivesItsKeyToTheWindow(t *testing.T) {
	m := NewMenuBar(testWindow(t),
		MenuItem{Menu: "Edit", Title: "Undo", Key: "z", Disabled: true, Msg: menuNew{}},
		MenuItem{Menu: "Edit", Title: "Redo", Key: "Z", Disabled: true, Msg: menuSettings{}},
		MenuItem{Menu: "View", Title: "Toggle", Key: "\\", Msg: menuToggle{}},
	)
	check := func(keys []menuKey) {
		t.Helper()
		for _, k := range keys {
			if got := nativeTakesKey(k.menu, k.chars, k.shift); got != k.takes {
				t.Errorf("%s %q shift=%v: the bar takes the key %v, want %v", k.menu, k.chars, k.shift, got, k.takes)
			}
		}
	}
	check([]menuKey{
		{"Edit", "z", false, false},
		{"Edit", "Z", true, false},
		{"View", "\\", false, true},
	})
	m.Set(0, "Undo Delete Card", false)
	check([]menuKey{
		{"Edit", "z", false, true},
		{"Edit", "Z", true, false},
	})
	m.Set(0, "Undo", true)
	m.Set(1, "Redo Add Card", false)
	check([]menuKey{
		{"Edit", "z", false, false},
		{"Edit", "Z", true, true},
	})
}

type optionKey struct {
	chars        string
	shift, takes bool
}

// Safari's View menu file holds "Make Text Bigger" with Option-Cmd-+, "Make
// Text Smaller" with Option-Cmd-- and "Actual Size" with Cmd-0. The item
// with "+" takes Option-Cmd-= and Option-Shift-Cmd-=, as a US keyboard types
// "+" with Shift and without it.
func TestAnItemWithOptionTakesItsKeyOnlyWithOption(t *testing.T) {
	m := NewMenuBar(testWindow(t),
		MenuItem{Menu: "View", Title: "Make Text Bigger", Key: "+", Option: true, Msg: menuNew{}},
		MenuItem{Menu: "View", Title: "Make Text Smaller", Key: "-", Option: true, Msg: menuSettings{}},
		MenuItem{Menu: "View", Title: "Actual Size", Key: "0", Msg: menuToggle{}},
	)
	withOption := func(keys []optionKey) {
		t.Helper()
		for _, k := range keys {
			if got := nativeTakesOptionKey("View", k.chars, k.shift); got != k.takes {
				t.Errorf("Option-Cmd %q shift=%v: the bar takes the key %v, want %v", k.chars, k.shift, got, k.takes)
			}
		}
	}
	withoutOption := func(keys []optionKey) {
		t.Helper()
		for _, k := range keys {
			if got := nativeTakesKey("View", k.chars, k.shift); got != k.takes {
				t.Errorf("Cmd %q shift=%v: the bar takes the key %v, want %v", k.chars, k.shift, got, k.takes)
			}
		}
	}
	withOption([]optionKey{
		{"=", false, true},
		{"+", true, true},
		{"-", false, true},
		{"_", true, false},
		{"0", false, false},
	})
	withoutOption([]optionKey{
		{"=", false, false},
		{"+", true, false},
		{"-", false, false},
		{"0", false, true},
	})
	m.Set(0, "Make Text Bigger", true)
	withOption([]optionKey{
		{"=", false, false},
		{"+", true, false},
		{"-", false, true},
	})
	m.Set(0, "Make Text Bigger", false)
	withOption([]optionKey{
		{"=", false, true},
		{"+", true, true},
	})
	withoutOption([]optionKey{
		{"=", false, false},
		{"+", true, false},
	})
	if got, want := strings.Join(nativeShown("View"), "|"), "Make Text Bigger|Make Text Smaller|Actual Size"; got != want {
		t.Errorf("the View menu shows %q, want %q", got, want)
	}
}

func TestAnItemWithPlusTakesTheKeyWithShiftAndWithout(t *testing.T) {
	NewMenuBar(testWindow(t),
		MenuItem{Menu: "Page", Title: "Zoom In", Key: "+", Msg: menuNew{}},
	)
	for _, k := range []struct {
		chars                string
		shift, option, takes bool
	}{
		{"=", false, false, true},
		{"+", true, false, true},
		{"=", false, true, false},
		{"+", true, true, false},
	} {
		nativeBuild("Page")
		if got := nativePressWith(k.chars, k.shift, false, k.option); got != k.takes {
			t.Errorf("%q shift=%v option=%v: the bar takes the key %v, want %v", k.chars, k.shift, k.option, got, k.takes)
		}
	}
	nativeBuild("Page")
	if !nativePress("=", false, false) {
		t.Fatal("the bar does not take Cmd-=")
	}
	if got := nativeShownKey("Zoom In"); got != "+" {
		t.Errorf("after Cmd-= the menu shows the key %q, want %q", got, "+")
	}
}

// As the Notes and Reminders menu files measure it: "Move Item" with Up on
// Ctrl-Cmd-Up and Down on Ctrl-Cmd-Down.
func cardMenu(t *testing.T) *MenuBar {
	return NewMenuBar(testWindow(t),
		MenuItem{Menu: "Card", Title: "Move Item", Submenu: true, Items: moveItems(false, true)},
		MenuItem{Menu: "Card", Title: "Move to Column", Submenu: true},
	)
}

func moveItems(upOff, downOff bool) []MenuItem {
	return []MenuItem{
		{Title: "Up", Key: UpArrow, Control: true, Disabled: upOff, Msg: menuNew{}},
		{Title: "Down", Key: DownArrow, Control: true, Disabled: downOff, Msg: menuSettings{}},
	}
}

// The bar stays across SetItems, so the test shows the live submenu following
// the declaration.
func TestASubmenuItemTakesItsKeyWhileEnabled(t *testing.T) {
	m := cardMenu(t)
	nativeBuild("Card")
	press := func(key string, control, takes bool) {
		t.Helper()
		if got := nativePress(key, false, control); got != takes {
			t.Errorf("%U control=%v: the bar takes the key %v, want %v", []rune(key)[0], control, got, takes)
		}
	}
	press(UpArrow, true, true)
	press(UpArrow, false, false)
	press(DownArrow, true, false)

	m.SetItems(0, moveItems(true, false)...)
	press(UpArrow, true, false)
	press(DownArrow, true, true)
	press(DownArrow, false, false)

	m.SetItems(0, moveItems(true, true)...)
	press(UpArrow, true, false)
	press(DownArrow, true, false)
}

func TestASubmenuShowsTheItemsOfSetItems(t *testing.T) {
	m := cardMenu(t)
	nativeBuild("Card")
	check := func(want ...string) {
		t.Helper()
		got := nativeShown("Move to Column")
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("Move to Column shows %q, want %q", got, want)
		}
	}
	check()
	m.SetItems(1, columnItems(0, "To Do", "In Progress", "Done")...)
	check("To Do off", "In Progress", "Done")
	m.SetItems(1, columnItems(2, "To Do", "In Progress", "Done")...)
	check("To Do", "In Progress", "Done off")
	m.SetItems(1, columnItems(3, "To Do", "In Progress", "Done", "Later")...)
	check("To Do", "In Progress", "Done", "Later off")
	if got := nativeShown("Move Item"); strings.Join(got, "|") != "Up|Down off" {
		t.Fatalf("Move Item shows %q, want Up and a disabled Down", got)
	}
}

func TestASubmenuItemIsDisabledAsTheApplicationSetsIt(t *testing.T) {
	m := NewMenuBar(testWindow(t),
		MenuItem{Menu: "Card", Title: "Move Item", Submenu: true, Disabled: true, Items: moveItems(false, false)},
		MenuItem{Menu: "Card", Title: "Move to Column", Submenu: true, Disabled: true},
	)
	nativeBuild("Card")
	check := func(want ...string) {
		t.Helper()
		got := nativeShown("Card")
		if strings.Join(got, "|") != strings.Join(want, "|") {
			t.Fatalf("Card shows %q, want %q", got, want)
		}
	}
	check("Move Item off", "Move to Column off")
	if nativePress(UpArrow, false, true) || nativePress(DownArrow, false, true) {
		t.Error("an enabled item of a disabled submenu item takes its key")
	}

	m.Set(0, "Move Item", false)
	check("Move Item", "Move to Column off")
	if !nativePress(UpArrow, false, true) || !nativePress(DownArrow, false, true) {
		t.Error("an enabled item of an enabled submenu item does not take its key")
	}

	m.Set(1, "Move to Column", false)
	m.Set(0, "Move Item", true)
	check("Move Item off", "Move to Column")
	if nativePress(UpArrow, false, true) {
		t.Error("after Set disables the submenu item, its Up takes the key")
	}
}

// The key press has no application to send the item's action to, so the
// choice is made through the item's tag, as the menu target makes it.
func TestTheSettingsItemTakesCmdComma(t *testing.T) {
	m := NewMenuBar(testWindow(t), SettingsItem(menuSettings{}))
	if !nativeTakesKey(ApplicationMenu, ",", false) {
		t.Fatal("the application menu does not take Cmd-comma")
	}
	if got := nativeShownKey(SettingsTitle); got != "," {
		t.Fatalf("the Settings item shows the key %q, want \",\"", got)
	}
	chooseMenuTag(m.tags[0])
	select {
	case got := <-m.msgs:
		if _, ok := got.(menuSettings); !ok {
			t.Fatalf("choosing the Settings item posted %T, want desktop.menuSettings", got)
		}
	default:
		t.Fatal("choosing the Settings item posted nothing")
	}
}
