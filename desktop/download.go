package desktop

import (
	"time"

	"github.com/vibrantgio/mvu"
)

// The platform publishes no notification this package can wait on. A small
// file evicted from iCloud Drive and asked for again was current 450 ms
// later (macOS 26, this package's own darwin test), so a tenth of a second
// resolves the wait closely enough.
const downloadPoll = 100 * time.Millisecond

// A download the platform never finishes, on a machine off the network or
// for an item the service has given up on, would otherwise leave a window
// saying it is fetching a file for the rest of the run.
const downloadDeadline = 5 * time.Minute

// path is absolute. Exactly one [Downloaded] answers every ask, so a window
// that put up a waiting state always has the message that takes it down.
// Whether the item is in the cloud is the platform's to decide: a path the
// platform keeps no cloud item for is refused, and the message carries the
// refusal. The command waits on the goroutine the loop subscribes it on, so
// nothing of it reaches the window's own thread.
func Download(path string) mvu.Command {
	return mvu.Do(func() (mvu.Message, error) {
		return download(path, downloadPoll, downloadDeadline), nil
	})
}
