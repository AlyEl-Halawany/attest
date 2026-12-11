package http

import (
	"net/http"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

func (s *Server) handleListInspections(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	filter := app.InspectionFilter{
		SiteID: r.URL.Query().Get("site_id"),
		Status: domain.InspectionStatus(r.URL.Query().Get("status")),
	}
	// A technician sees their own work; a supervisor sees everything.
	if user.Role != domain.RoleSupervisor {
		filter.TechnicianID = user.ID.String()
	}
	inspections, err := s.store.ListInspections(r.Context(), filter)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"inspections": inspections})
}

func (s *Server) handleGetInspection(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	inspection, err := s.store.GetInspection(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if user.Role != domain.RoleSupervisor && inspection.TechnicianID != user.ID.String() {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	writeJSON(w, http.StatusOK, inspection)
}
