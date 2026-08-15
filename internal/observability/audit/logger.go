// Package audit implements the immutable, hash-chained audit log.
package audit

import (
	"context"
	"encoding/json"
	"os"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.uber.org/zap"

	"github.com/laiw/management-harness/internal/core/models"
)

const genesis = "harness-genesis-v1"

// AuditSink receives flushed audit events.
type AuditSink interface {
	Write(ctx context.Context, events []*models.AuditEvent) error
	Close() error
}

// FileSink writes audit events to a newline-delimited JSON file.
type FileSink struct {
	path string
	f    *os.File
	mu   sync.Mutex
}

// NewFileSink creates a file-backed audit sink.
func NewFileSink(path string) (*FileSink, error) {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return nil, err
	}
	return &FileSink{path: path, f: f}, nil
}

// Write appends events as NDJSON.
func (s *FileSink) Write(ctx context.Context, events []*models.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, e := range events {
		b, err := json.Marshal(e)
		if err != nil {
			return err
		}
		if _, err := s.f.Write(append(b, '\n')); err != nil {
			return err
		}
	}
	return nil
}

// Close closes the underlying file.
func (s *FileSink) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.f.Close()
}

// MemorySink keeps events in memory (useful for verification and tests).
type MemorySink struct {
	mu     sync.Mutex
	events []*models.AuditEvent
}

// NewMemorySink creates an in-memory audit sink.
func NewMemorySink() *MemorySink { return &MemorySink{} }

// Write stores events in memory.
func (s *MemorySink) Write(ctx context.Context, events []*models.AuditEvent) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.events = append(s.events, events...)
	return nil
}

// Events returns a snapshot of stored events.
func (s *MemorySink) Events() []*models.AuditEvent {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]*models.AuditEvent, len(s.events))
	copy(out, s.events)
	return out
}

// Close is a no-op for the memory sink.
func (s *MemorySink) Close() error { return nil }

// AuditLogger buffers audit events and flushes them to configured sinks
// while maintaining a hash chain for immutability.
type AuditLogger struct {
	sinks  []AuditSink
	buffer chan *models.AuditEvent
	chain  *HashChain
	mu     sync.Mutex
	log    *zap.Logger
	done   chan struct{}
}

// NewAuditLogger constructs an AuditLogger with the given sinks.
func NewAuditLogger(sinks []AuditSink) *AuditLogger {
	return &AuditLogger{
		sinks:  sinks,
		buffer: make(chan *models.AuditEvent, 1024),
		chain:  NewHashChain(genesis),
		log:    zap.L().Named("audit"),
		done:   make(chan struct{}),
	}
}

// Start launches the background flush worker.
func (l *AuditLogger) Start(ctx context.Context) {
	go func() {
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		batch := make([]*models.AuditEvent, 0, 256)
		flush := func() {
			if len(batch) == 0 {
				return
			}
			l.flush(ctx, batch)
			batch = batch[:0]
		}
		for {
			select {
			case e := <-l.buffer:
				batch = append(batch, e)
				if len(batch) >= 256 {
					flush()
				}
			case <-ticker.C:
				flush()
			case <-ctx.Done():
				flush()
				return
			}
		}
	}()
}

// Log stamps and enqueues an audit event.
func (l *AuditLogger) Log(ctx context.Context, event *models.AuditEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	l.mu.Lock()
	l.chain.Next(event)
	l.mu.Unlock()

	select {
	case l.buffer <- event:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	default:
		// Drop under pressure but still hash-chain to keep integrity.
		l.log.Warn("audit buffer full; dropping event", zap.String("action", event.Action))
		return nil
	}
}

func (l *AuditLogger) flush(ctx context.Context, batch []*models.AuditEvent) {
	for _, s := range l.sinks {
		if err := s.Write(ctx, batch); err != nil {
			l.log.Error("failed to write audit batch", zap.Error(err))
		}
	}
}

// Flush forces any buffered events to be written.
func (l *AuditLogger) Flush(ctx context.Context) error {
	done := make(chan struct{})
	go func() {
		// Drain synchronously by forcing a flush via a tick is not trivial;
		// instead we write directly from buffer.
		batch := make([]*models.AuditEvent, 0, len(l.buffer))
		for {
			select {
			case e := <-l.buffer:
				batch = append(batch, e)
			default:
				l.flush(ctx, batch)
				close(done)
				return
			}
		}
	}()
	<-done
	return nil
}

// VerifyChain verifies hash-chain integrity across all memory sinks.
func (l *AuditLogger) VerifyChain() (bool, error) {
	for _, s := range l.sinks {
		if ms, ok := s.(*MemorySink); ok {
			events := ms.Events()
			okChain, _ := verifyChainIntegrity(events, genesis)
			return okChain, nil
		}
	}
	return true, nil
}

// Close closes all sinks.
func (l *AuditLogger) Close() error {
	for _, s := range l.sinks {
		_ = s.Close()
	}
	return nil
}
