package mvu

import (
	"sync"

	"gioui.org/op"
)

type Message = any

// Add it to the frame's gtx.Ops. An Add to any other op.Ops, such as a cached
// recording's, drops the message silently. A platform callback outside a frame
// sends its message on a channel of its own, wrapped in rx.Recv and merged
// into [Loop]'s messages.
type MessageOp struct{ Message }

var (
	collectorMu sync.Mutex
	collectors  = make(map[*op.Ops]*[]MessageOp)
)

func registerCollector(o *op.Ops, msgs *[]MessageOp) {
	collectorMu.Lock()
	collectors[o] = msgs
	collectorMu.Unlock()
}

func unregisterCollector(o *op.Ops) {
	collectorMu.Lock()
	delete(collectors, o)
	collectorMu.Unlock()
}

func (msgOp MessageOp) Add(o *op.Ops) {
	collectorMu.Lock()
	msgs, ok := collectors[o]
	collectorMu.Unlock()
	if ok {
		*msgs = append(*msgs, msgOp)
	}
}
