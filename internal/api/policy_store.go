// Package api implements the Management Harness management REST API.
package api

import (
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/laiw/management-harness/internal/core/models"
)

// policyStore is an in-memory store of named policies.
type policyStore struct {
	mu       sync.RWMutex
	policies map[string]*models.Policy
}

func newPolicyStore() *policyStore {
	return &policyStore{policies: map[string]*models.Policy{}}
}

func (s *policyStore) list() []*models.Policy {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]*models.Policy, 0, len(s.policies))
	for _, p := range s.policies {
		out = append(out, p)
	}
	return out
}

func (s *policyStore) get(id string) (*models.Policy, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.policies[id]
	return p, ok
}

func (s *policyStore) put(p *models.Policy) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if p.ID == "" {
		p.ID = uuid.NewString()
	}
	if p.Version == "" {
		p.Version = "1.0.0"
	}
	if p.CreatedAt.IsZero() {
		p.CreatedAt = time.Now().UTC()
	}
	p.UpdatedAt = time.Now().UTC()
	s.policies[p.ID] = p
}

func (s *policyStore) delete(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.policies, id)
}
