//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include <stdlib.h>
#include "menu_darwin.h"
*/
import "C"

import (
	"strings"
	"unsafe"
)

// The declaration is reset first, so a second [MenuBar] replaces the first
// rather than adding to it.
//
// The amendment is asked for twice, and both asks are the same idempotent
// rebuild. Once now, because the run loop may already be up. And once from
// the window's configuration notification, because at declaration time there
// is often no NSApplication yet: the application goroutine runs ahead of
// app.Main.
//
// Nothing here calls AppKit: vgio_menu_apply dispatches to the main thread
// itself and returns immediately. The notification fires during Gio's
// first-frame handoff with the main thread parked inside it, so a synchronous
// hop from here would deadlock.
func (m *MenuBar) install() {
	C.vgio_menu_reset()
	for i, it := range m.items {
		m.declare(it, m.tags[i], 0)
		for j, sub := range it.Items {
			m.declare(sub, m.subTags[i][j], m.tags[i])
		}
	}
	C.vgio_menu_apply()
	m.w.OnConfigure(func() {
		C.vgio_menu_apply()
	})
	debugf("desktop: %d menu item(s) declared on the application's bar", len(m.items))
}

// The strings are copied on the far side, so the C strings are freed as soon
// as the call returns and no Go memory is reachable from the native
// declaration.
func (m *MenuBar) declare(it MenuItem, tag, parent int) {
	menu := C.CString(it.Menu)
	title := C.CString(it.Title)
	key := C.CString(it.Key)
	defer C.free(unsafe.Pointer(menu))
	defer C.free(unsafe.Pointer(title))
	defer C.free(unsafe.Pointer(key))
	C.vgio_menu_declare(menu, title, key, C.int(tag), C.int(parent), itemFlags(it))
}

func (m *MenuBar) showItems(parent int, items []MenuItem, tags []int) {
	for j, it := range items {
		title := C.CString(it.Title)
		key := C.CString(it.Key)
		C.vgio_menu_stage(title, key, C.int(tags[j]), itemFlags(it))
		C.free(unsafe.Pointer(title))
		C.free(unsafe.Pointer(key))
	}
	C.vgio_menu_replace(C.int(parent))
}

func itemFlags(it MenuItem) C.int {
	var f C.int
	if it.Disabled {
		f |= C.VGIO_MENU_DISABLED
	}
	if it.Control {
		f |= C.VGIO_MENU_CONTROL
	}
	if it.Option {
		f |= C.VGIO_MENU_OPTION
	}
	if it.Submenu {
		f |= C.VGIO_MENU_SUBMENU
	}
	return f
}

// The native side copies the title.
func (m *MenuBar) show(tag int, title string, disabled bool) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.vgio_menu_set(C.int(tag), t, cbool(disabled))
}

func nativeItem(tag int) (title string, disabled, ok bool) {
	var d C.int
	t := C.vgio_menu_lookup(C.int(tag), &d)
	if t == nil {
		return "", false, false
	}
	defer C.free(unsafe.Pointer(t))
	return C.GoString(t), d != 0, true
}

func nativeTakesKey(menu, chars string, shift bool) bool {
	nativeBuild(menu)
	return nativePress(chars, shift, false)
}

func nativeTakesOptionKey(menu, chars string, shift bool) bool {
	nativeBuild(menu)
	return nativePressWith(chars, shift, false, true)
}

// The bar stays until the next nativeBuild, so a test presses keys on it
// after the declaration changes.
func nativeBuild(menu string) {
	m := C.CString(menu)
	defer C.free(unsafe.Pointer(m))
	C.vgio_menu_test_build(m)
}

func nativePress(chars string, shift, control bool) bool {
	return nativePressWith(chars, shift, control, false)
}

func nativePressWith(chars string, shift, control, option bool) bool {
	c := C.CString(chars)
	defer C.free(unsafe.Pointer(c))
	return C.vgio_menu_test_press(c, cbool(shift), cbool(control), cbool(option)) != 0
}

func nativeShownKey(title string) string {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	out := C.vgio_menu_test_key(t)
	if out == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(out))
	return C.GoString(out)
}

func nativeShown(submenu string) []string {
	s := C.CString(submenu)
	defer C.free(unsafe.Pointer(s))
	out := C.vgio_menu_test_shown(s)
	if out == nil {
		return nil
	}
	defer C.free(unsafe.Pointer(out))
	shown := C.GoString(out)
	if shown == "" {
		return []string{}
	}
	return strings.Split(shown, "\n")
}

const (
	choiceQueued  = 1
	choiceRunning = 2
	choiceDone    = 3
	choiceNoItem  = 4
)

// It returns at once. It needs a running application. Test only.
func nativeChoose(tag int) {
	C.vgio_menu_test_choose(C.int(tag))
}

func nativeChoice() int {
	return int(C.vgio_menu_test_choice())
}

func cbool(b bool) C.int {
	if b {
		return 1
	}
	return 0
}

// The menu target's action method calls it on the AppKit main thread when a
// person chooses one of the declared items.
//
//export vgioMenuChosen
func vgioMenuChosen(tag C.int) {
	chooseMenuTag(int(tag))
}
