package http

import (
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

func (s *Server) handleSiteCompliance(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if user.Role != domain.RoleSupervisor {
		writeDomainError(w, r, domain.ErrForbidden)
		return
	}
	if s.reports == nil {
		writeDomainError(w, r, domain.Invalid("report", "reporting is not configured"))
		return
	}

	var since time.Time
	if raw := r.URL.Query().Get("since"); raw != "" {
		parsed, err := time.Parse(time.RFC3339, raw)
		if err != nil {
			writeDomainError(w, r, domain.Invalid("since", "since must be RFC 3339"))
			return
		}
		since = parsed
	}

	rows, err := s.reports.SiteCompliance(r.Context(), since)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": rows})
}
