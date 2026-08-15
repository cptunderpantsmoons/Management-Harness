// Package api implements the Management Harness management REST API.
package api

import (
	"net/http"

	"github.com/laiw/management-harness/internal/core/models"
	"github.com/laiw/management-harness/internal/observability/audit"
)

func (s *Server) handleListAuditEvents(w http.ResponseWriter, r *http.Request) {
	limit := 100
	events := s.auditSink.Events()
	if len(events) > limit {
		events = events[len(events)-limit:]
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{"events": events})
}

func (s *Server) handleExportAudit(w http.ResponseWriter, r *http.Request) {
	events := s.auditSink.Events()
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	_ = encodeJSON(w, map[string]interface{}{"events": events})
}

func (s *Server) handleVerifyAudit(w http.ResponseWriter, r *http.Request) {
	events := s.auditSink.Events()
	ok := verifyEventsChain(events)
	writeJSON(w, http.StatusOK, map[string]interface{}{"verified": ok})
}

const auditGenesis = "harness-genesis-v1"

func verifyEventsChain(events []*models.AuditEvent) bool {
	prev := auditGenesis
	for _, e := range events {
		if e.PreviousHash != prev {
			return false
		}
		if !audit.VerifyHash(e) {
			return false
		}
		prev = e.Hash
	}
	return true
}
