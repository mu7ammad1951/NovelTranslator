package orchestrator

import (
	"context"
	"sync"
)

// CancellationRegistry tracks active chapter processing contexts to allow safe interruption.
type CancellationRegistry struct {
	mu      sync.RWMutex
	cancels map[string]context.CancelFunc
}

// NewCancellationRegistry creates a thread-safe context orchestrator registry.
func NewCancellationRegistry() *CancellationRegistry {
	return &CancellationRegistry{
		cancels: make(map[string]context.CancelFunc),
	}
}

// Register stores a chapter's processing context, returning a child context and its cancel function.
func (r *CancellationRegistry) Register(ctx context.Context, chapterID string) (context.Context, context.CancelFunc) {
	childCtx, cancel := context.WithCancel(ctx)

	r.mu.Lock()
	r.cancels[chapterID] = cancel
	r.mu.Unlock()

	return childCtx, cancel
}

// Deregister safely removes a chapter from the cancellation registry without canceling it.
func (r *CancellationRegistry) Deregister(chapterID string) {
	r.mu.Lock()
	delete(r.cancels, chapterID)
	r.mu.Unlock()
}

// Cancel securely halts an actively processing chapter if it exists.
func (r *CancellationRegistry) Cancel(chapterID string) {
	r.mu.RLock()
	cancel, exists := r.cancels[chapterID]
	r.mu.RUnlock()

	if exists {
		cancel()
	}
}
