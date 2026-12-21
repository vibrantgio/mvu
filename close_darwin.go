//go:build darwin

package mvu

/*
#include <stdlib.h>
#include "close_darwin.h"
*/
import "C"

import (
	"unsafe"

	"gioui.org/app"
)

func platformEndOnClose(e app.ViewEvent) {
	ae, ok := e.(app.AppKitViewEvent)
	if !ok || ae.View == 0 {
		return
	}
	C.vgio_window_end_on_close(C.uintptr_t(ae.View))
}

// Test only.
func frontWindow() string {
	t := C.vgio_window_test_front()
	if t == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(t))
	return C.GoString(t)
}

// Test only.
func closeWindowTitled(title string) {
	t := C.CString(title)
	defer C.free(unsafe.Pointer(t))
	C.vgio_window_test_close(t)
}
