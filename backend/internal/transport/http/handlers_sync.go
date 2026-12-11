package http

import (
	"net/http"
	"strconv"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

// handleSyncPush takes a device's batch of offline operations.
func (s *Server) handleSyncPush(w http.ResponseWriter, r *http.Request) {
	var req struct {
		ClientID string             `json:"client_id"`
		Ops      []domain.Operation `json:"ops"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	// The device's own id names the writer; the account decides what it may
	// touch. Technicians write their own inspections.
	if req.ClientID == "" {
		writeDomainError(w, r, domain.Invalid("client_id", "client_id is required"))
		return
	}
	for i := range req.Ops {
		op := &req.Ops[i]
		if op.Kind != domain.OpReview {
			continue
		}
		if user.Role != domain.RoleSupervisor {
			writeDomainError(w, r, domain.ErrForbidden)
			return
		}
		// The reviewer is the account that authenticated, never the device id
		// the batch carries.
		op.ReviewerID = user.ID.String()
	}

	result, err := s.sync.Push(r.Context(), app.PushRequest{ClientID: req.ClientID, Ops: req.Ops})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}

// handleSyncPull returns everything that changed after the device's cursor.
func (s *Server) handleSyncPull(w http.ResponseWriter, r *http.Request) {
	since, err := strconv.ParseInt(r.URL.Query().Get("since"), 10, 64)
	if err != nil {
		since = 0
	}
	limit, err := strconv.Atoi(r.URL.Query().Get("limit"))
	if err != nil {
		limit = 0
	}
	result, err := s.sync.Pull(r.Context(), app.PullRequest{Since: since, Limit: limit})
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, result)
}
