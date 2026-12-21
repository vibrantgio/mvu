//go:build !darwin

package desktop

import (
	"testing"
	"time"
)

func TestADownloadOffMacOSSaysNothingIsInTheCloud(t *testing.T) {
	answered := make(chan Downloaded, 1)
	go func() { answered <- download("/some/file.md", time.Second, time.Minute) }()

	select {
	case got := <-answered:
		if got.Err == "" {
			t.Error("the stub answered a download with no error; no file here is in a cloud")
		}
		if got.Path != "/some/file.md" {
			t.Errorf("the answer carries %s, want the path it was asked for", got.Path)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("the stub blocked; it must answer without waiting on anything")
	}
}
