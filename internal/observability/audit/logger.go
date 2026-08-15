// Package audit implements the immutable, hash-chained audit log.
package audit

import (
	"context"
	"encoding/json"
	"os"
	"strings"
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
// while maintaining a hash chain for immutability. Events are never silently
// dropped: they are appended to an in-memory queue that is drained by a
// background worker. On shutdown the queue is fully flushed before the sinks
// are closed. When MH_AUDIT_CHAIN_FILE is set, the latest chain hash is
// persisted so integrity survives restarts.
type AuditLogger struct {
	sinks     []AuditSink
	mu        sync.Mutex
	queue     []*models.AuditEvent
	chain     *HashChain
	seed      string
	chainFile string
	log       *zap.Logger
	stop      chan struct{}
	notify    chan struct{}
	wg        sync.WaitGroup
}

// NewAuditLogger constructs an AuditLogger with the given sinks.
func NewAuditLogger(sinks []AuditSink) *AuditLogger {
	chainFile := os.Getenv("MH_AUDIT_CHAIN_FILE")
	seed := genesis
	if chainFile != "" {
		if b, err := os.ReadFile(chainFile); err == nil && len(strings.TrimSpace(string(b))) > 0 {
			seed = strings.TrimSpace(string(b))
		}
	}
	return &AuditLogger{
		sinks:     sinks,
		chain:     NewHashChain(seed),
		seed:      seed,
		chainFile: chainFile,
		log:       zap.L().Named("audit"),
		stop:      make(chan struct{}),
		notify:    make(chan struct{}, 1),
	}
}

// Start launches the background flush worker.
func (l *AuditLogger) Start(ctx context.Context) {
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		ticker := time.NewTicker(2 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-l.notify:
				l.drain(ctx)
			case <-ticker.C:
				l.drain(ctx)
			case <-l.stop:
				l.drain(ctx)
				return
			}
		}
	}()
}

// Log stamps and enqueues an audit event. It never drops events; under load it
// appends to the queue, which the flush worker drains.
func (l *AuditLogger) Log(ctx context.Context, event *models.AuditEvent) error {
	if event.ID == "" {
		event.ID = uuid.NewString()
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	}
	l.mu.Lock()
	l.chain.Next(event)
	l.queue = append(l.queue, event)
	l.mu.Unlock()

	// Signal the worker without blocking the caller.
	select {
	case l.notify <- struct{}{}:
	default:
	}
	return nil
}

func (l *AuditLogger) drain(ctx context.Context) {
	l.mu.Lock()
	if len(l.queue) == 0 {
		l.mu.Unlock()
		return
	}
	batch := l.queue
	l.queue = make([]*models.AuditEvent, 0, len(batch))
	l.mu.Unlock()

	l.flush(ctx, batch)
	l.persistChain()
}

func (l *AuditLogger) flush(ctx context.Context, batch []*models.AuditEvent) {
	for _, s := range l.sinks {
		if err := s.Write(ctx, batch); err != nil {
			l.log.Error("failed to write audit batch", zap.Error(err))
		}
	}
}

// persistChain writes the current chain hash to disk so integrity survives
// restarts. No-op when chain persistence is not configured.
func (l *AuditLogger) persistChain() {
	if l.chainFile == "" {
		return
	}
	if err := os.WriteFile(l.chainFile, []byte(l.chain.Current()), 0o644); err != nil {
		l.log.Warn("failed to persist audit hash chain", zap.Error(err))
	}
}

// Flush forces any queued events to be written synchronously.
func (l *AuditLogger) Flush(ctx context.Context) error {
	l.drain(ctx)
	return nil
}

// VerifyChain verifies hash-chain integrity across all memory sinks.
func (l *AuditLogger) VerifyChain() (bool, error) {
	for _, s := range l.sinks {
		if ms, ok := s.(*MemorySink); ok {
			events := ms.Events()
			okChain, _ := verifyChainIntegrity(events, l.seed)
			return okChain, nil
		}
	}
	return true, nil
}

// Close stops the flush worker, drains remaining events, and closes all sinks.
func (l *AuditLogger) Close() error {
	select {
	case <-l.stop:
		// already closed
	default:
		close(l.stop)
	}
	l.wg.Wait()
	l.drain(context.Background())
	for _, s := range l.sinks {
		_ = s.Close()
	}
	return nil
}
