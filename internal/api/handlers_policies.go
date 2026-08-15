// Package api implements the Management Harness management REST API.
package api

import (
	"net/http"

	"github.com/laiw/management-harness/internal/core/models"
)

func (s *Server) handleListPolicies(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]interface{}{"policies": s.policies.list()})
}

func (s *Server) handleCreatePolicy(w http.ResponseWriter, r *http.Request) {
	var p models.Policy
	if err := decodeJSONBody(r, &p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	s.policies.put(&p)
	if s.deps.PolicyEngine != nil {
		s.deps.PolicyEngine.Reload(&p)
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleUpdatePolicy(w http.ResponseWriter, r *http.Request) {
	id := chiID(r, "id")
	existing, ok := s.policies.get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "policy not found"})
		return
	}
	var p models.Policy
	if err := decodeJSONBody(r, &p); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid body"})
		return
	}
	p.ID = id
	p.CreatedAt = existing.CreatedAt
	s.policies.put(&p)
	if s.deps.PolicyEngine != nil {
		s.deps.PolicyEngine.Reload(&p)
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleActivatePolicy(w http.ResponseWriter, r *http.Request) {
	id := chiID(r, "id")
	p, ok := s.policies.get(id)
	if !ok {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "policy not found"})
		return
	}
	// Deactivate others, activate this one.
	for _, other := range s.policies.list() {
		other.Active = other.ID == id
	}
	p.Active = true
	if s.deps.PolicyEngine != nil {
		s.deps.PolicyEngine.Reload(p)
	}
	writeJSON(w, http.StatusOK, p)
}
