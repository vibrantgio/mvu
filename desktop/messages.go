package desktop

import "image"

// Named by its MIME type, the way Gio's transfer package types its payloads.
const FileURLs = "text/uri-list"

// There is deliberately no rejection message: a drag that carries no
// acceptable payload is refused at the window edge, where the OS itself
// animates the refusal and no drop ever happens. A drop outside every zone
// yields no message.

// Highlight on it. A drag crossing directly from one zone into another
// delivers the old zone's [FilesExited] first.
type FilesEntered struct {
	Zone int
}

// Clear the highlight on it. A drop ends the hover, so highlight state is
// correct from the Entered/Exited pair alone; that holds for a drop whose
// promised files are still being written too.
type FilesExited struct {
	Zone int
}

// The drop point is in Gio pixels, in window coordinates with an upper-left
// origin. A folder arrives as its own path, not its contents.
//
// A drop of promised files arrives once the last promised file has been
// written. The promised files are written under the system's temporary
// directory, in a folder named for this package, with a fresh subfolder per
// drop. The package deletes nothing it writes there, so the application
// copies what it means to keep. A promise the source fails to fulfil costs
// its own file only: the message still arrives, carrying the files that did.
type FilesDropped struct {
	Zone  int
	Paths []string
	Pos   image.Point
}

// Path is the path the download was asked for.
// An empty Err is the file standing at that path with its contents behind it,
// ready to be read. Exactly one of these answers every Download, whatever
// happened, so a caller that showed a waiting state always has the message
// that takes it down.
type Downloaded struct {
	Path string
	Err  string
}
