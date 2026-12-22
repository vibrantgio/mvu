//go:build darwin

package quitsource

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework AppKit

#include "quit_darwin.h"
*/
import "C"

func quit(pid int) bool { return C.vgio_quitsource_quit(C.int(pid)) != 0 }
