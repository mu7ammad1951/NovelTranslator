package sweeper

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// mockSweeper is a stub that allows us to verify execution independent of the real database logic
type mockSweeper struct {
	called       atomic.Bool
	ctxCancelled atomic.Bool
	delay        time.Duration
}

func (m *mockSweeper) RunAudit(ctx context.Context, novelID string, depth int) error {
	m.called.Store(true)

	// Simulate work that takes some time so the caller can cancel their context
	time.Sleep(m.delay)

	// Check if our context was cancelled. In the async model, it should NOT be,
	// even if the HTTP handler's context was.
	if ctx.Err() != nil {
		m.ctxCancelled.Store(true)
	}
	return nil
}

func TestSweeperService_RunNovelSweepAsync_DetachedContext(t *testing.T) {
	ms := &mockSweeper{
		delay: 100 * time.Millisecond,
	}

	service := NewSweeperService(ms)

	// Create a context that represents an HTTP request
	reqCtx, reqCancel := context.WithCancel(context.Background())

	// Start the sweep (this should return immediately and not block for 100ms)
	start := time.Now()
	err := service.RunNovelSweepAsync(reqCtx, "novel-123", 5)
	if err != nil {
		t.Fatalf("unexpected error starting sweep: %v", err)
	}

	if time.Since(start) >= 50*time.Millisecond {
		t.Fatalf("RunNovelSweepAsync is blocking, it took %v", time.Since(start))
	}

	// Immediately cancel the "HTTP request" context
	reqCancel()

	// Wait long enough for the mock sweeper's delay to finish and release locks
	time.Sleep(150 * time.Millisecond)

	// Verify the background sweep was actually called
	if !ms.called.Load() {
		t.Fatal("expected RunAudit to be called in the background, but it wasn't")
	}

	// Verify the background sweep's context was NOT cancelled
	if ms.ctxCancelled.Load() {
		t.Fatal("expected the background sweep context to remain active outliving the request context, but it was cancelled")
	}

	// Verify the lock was released after the background job finished
	err = service.RunNovelSweepAsync(context.Background(), "novel-123", 5)
	if err != nil {
		t.Fatalf("expected lock to be released, but got error on second run: %v", err)
	}
}

func TestSweeperService_DuplicateSweepIsRejected(t *testing.T) {
	ms := &mockSweeper{
		delay: 100 * time.Millisecond,
	}
	service := NewSweeperService(ms)

	// Start first sweep
	err := service.RunNovelSweepAsync(context.Background(), "novel-456", 5)
	if err != nil {
		t.Fatalf("unexpected error starting first sweep: %v", err)
	}

	// Try to start second sweep immediately (while first is in its 100ms delay)
	err = service.RunNovelSweepAsync(context.Background(), "novel-456", 5)
	if err == nil {
		t.Fatal("expected an error when starting a duplicate sweep, got nil")
	}
	if !errors.Is(err, ErrSweepAlreadyRunning) {
		t.Fatalf("expected already running error, got: %v", err)
	}
}
