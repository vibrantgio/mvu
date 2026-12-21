//go:build darwin

package desktop

/*
#cgo CFLAGS: -x objective-c -fobjc-arc
#cgo LDFLAGS: -framework Foundation

#include <stdlib.h>

#include "download_darwin.h"
*/
import "C"

import (
	"os"
	"path/filepath"
	"time"
	"unsafe"
)

// The platform keeps `note.md` as `.note.md.icloud` until the download
// writes it, and the item has no other name on disk.
const icloudPlaceholderSuffix = ".icloud"

// Nothing notifies a plain Foundation caller of a change to the resource
// values. An NSMetadataQuery would notify, but it needs a run loop of its own
// and reports over a whole scope rather than about one item. The platform may
// leave the file at its own path with no contents behind it, or leave the
// hidden placeholder alone, so the watch ends on the status having moved off
// not-downloaded AND the file existing, the one condition both shapes reach.
func download(path string, poll, deadline time.Duration) Downloaded {
	if refusal := startDownload(path); refusal != "" {
		return Downloaded{Path: path, Err: refusal}
	}
	until := time.Now().Add(deadline)
	for {
		state, failure := downloadState(path)
		if failure != "" {
			return Downloaded{Path: path, Err: failure}
		}
		if state != C.VGIO_DOWNLOAD_NOT_DOWNLOADED && fileExists(path) {
			debugf("desktop: %s is downloaded", path)
			return Downloaded{Path: path}
		}
		if !time.Now().Add(poll).Before(until) {
			return Downloaded{Path: path, Err: "the download did not finish in time"}
		}
		time.Sleep(poll)
	}
}

// The placeholder is the only name the item has on disk until the download
// writes the file, so a refusal at path is asked again at the placeholder's
// path. The first refusal is the one reported, since it names the path the
// caller asked about.
func startDownload(path string) string {
	refusal := startDownloadAt(path)
	if refusal == "" {
		return ""
	}
	if hidden := placeholderPath(path); hidden != "" {
		if again := startDownloadAt(hidden); again == "" {
			return ""
		}
	}
	return refusal
}

func startDownloadAt(path string) string {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	refusal := C.vgio_download_start(cpath)
	if refusal == nil {
		return ""
	}
	defer C.free(unsafe.Pointer(refusal))
	return C.GoString(refusal)
}

func downloadState(path string) (state int, failure string) {
	cpath := C.CString(path)
	defer C.free(unsafe.Pointer(cpath))
	var cfailure *C.char
	state = int(C.vgio_download_state(cpath, &cfailure))
	if cfailure != nil {
		failure = C.GoString(cfailure)
		C.free(unsafe.Pointer(cfailure))
	}
	return state, failure
}

// A path that names the placeholder itself must not grow a second suffix.
func placeholderPath(path string) string {
	dir, name := filepath.Split(path)
	if name == "" || name[0] == '.' {
		return ""
	}
	hidden := filepath.Join(dir, "."+name+icloudPlaceholderSuffix)
	if !fileExists(hidden) {
		return ""
	}
	return hidden
}

// A stat that fails for any other reason than absence answers false too: the
// watch wants the file readable.
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
