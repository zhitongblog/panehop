package input

import (
	"sync"

	"github.com/panehop/panehop/internal/protocol"
)

// NoopInjector ignores OS injection while optionally recording received events for tests.
type NoopInjector struct {
	mu     sync.Mutex
	events []protocol.ControlMessage
	record bool
}

func NewNoopInjector(record bool) *NoopInjector {
	return &NoopInjector{record: record}
}

func (n *NoopInjector) Handle(msg protocol.ControlMessage) error {
	if !n.record {
		return nil
	}
	n.mu.Lock()
	n.events = append(n.events, msg)
	n.mu.Unlock()
	return nil
}

// Events returns a snapshot of recorded control messages.
func (n *NoopInjector) Events() []protocol.ControlMessage {
	n.mu.Lock()
	defer n.mu.Unlock()
	out := make([]protocol.ControlMessage, len(n.events))
	copy(out, n.events)
	return out
}
