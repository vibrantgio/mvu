//go:build !darwin

package desktop

import "time"

// Away from macOS this package knows of no cloud a file could be waiting in,
// so the download answers at once rather than leaving the caller watching a
// file nothing is going to write.
func download(path string, _, _ time.Duration) Downloaded {
	return Downloaded{Path: path, Err: "nothing is in the cloud on this platform"}
}
