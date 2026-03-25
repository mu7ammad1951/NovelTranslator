package sweeper

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

// SweeperService defines the administrative interface for managing consistency audits.
type SweeperService interface {
	// RunNovelSweepAsync triggers a background consistency audit for a novel.
	// depth specifies how many recent completed chapters to audit.
	RunNovelSweepAsync(ctx context.Context, novelID string, depth int) error
}
// ErrSweepAlreadyRunning indicates a sweep is already running for a novel.
var ErrSweepAlreadyRunning = errors.New("sweep already running")

// SweeperEngine defines the core capabilities required to run an audit.
// *Sweeper implements this interface.
type SweeperEngine interface {
	RunAudit(ctx context.Context, novelID string, depth int) error
}

// sweeperService is the concrete implementation of SweeperService.
type sweeperService struct {
	sweeper SweeperEngine
	mu      sync.Mutex
	running map[string]bool // map[novelID]bool to prevent concurrent sweeps for the same novel
}

// NewSweeperService constructs a new service wrapper around a SweeperEngine.
func NewSweeperService(sw SweeperEngine) SweeperService {
	return &sweeperService{
		sweeper: sw,
		running: make(map[string]bool),
	}
}

// RunNovelSweepAsync coordinates the execution of an async sweep, ensuring only one runs per novel at a time.
func (s *sweeperService) RunNovelSweepAsync(ctx context.Context, novelID string, depth int) error {
	if depth <= 0 {
		return fmt.Errorf("invalid sweep depth: %d (must be > 0)", depth)
	}

	// Try to acquire lock for this novel synchronously
	s.mu.Lock()
	if s.running[novelID] {
		s.mu.Unlock()
		return fmt.Errorf("%w: novel %s", ErrSweepAlreadyRunning, novelID)
	}
	s.running[novelID] = true
	s.mu.Unlock()

	// Create a detached context that will survive the HTTP request
	// Give it a reasonable maximum runtime
	bgCtx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)

	// Launch actual audit in background
	go func() {
		defer cancel() // Release context resources when done
		defer func() {
			// Ensure lock is released regardless of success/panic
			s.mu.Lock()
			delete(s.running, novelID)
			s.mu.Unlock()
		}()

		// We check for *Sweeper type assertions to safely access the logger, 
		// otherwise we skip logging in mock tests that don't embed the full sweeper.
		if sw, ok := s.sweeper.(*Sweeper); ok {
			sw.logger.Info("Sweep started", "novel_id", novelID, "depth", depth)
		}
		
		err := s.sweeper.RunAudit(bgCtx, novelID, depth)
		if err != nil {
			if sw, ok := s.sweeper.(*Sweeper); ok {
				sw.logger.Error("Sweep failed", "novel_id", novelID, "error", err)
			}
			return
		}

		if sw, ok := s.sweeper.(*Sweeper); ok {
			sw.logger.Info("Sweep completed successfully", "novel_id", novelID)
		}
	}()

	return nil
}
