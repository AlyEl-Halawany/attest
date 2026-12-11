package http

import (
	"net/http"
	"strconv"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
	"github.com/google/uuid"
)

func (s *Server) handleListSites(w http.ResponseWriter, r *http.Request) {
	if _, err := s.currentUser(r); err != nil {
		writeDomainError(w, r, err)
		return
	}
	sites, err := s.store.ListSites(r.Context())
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": sites})
}

func (s *Server) handleCreateSite(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireSupervisor(r); err != nil {
		writeDomainError(w, r, err)
		return
	}
	var req struct {
		Name        string           `json:"name"`
		Customer    string           `json:"customer"`
		Address     string           `json:"address"`
		TimeZone    string           `json:"time_zone"`
		TemplateKey string           `json:"template_key"`
		Location    *domain.GeoPoint `json:"location"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	site := &domain.Site{
		ID:          uuid.NewString(),
		Name:        req.Name,
		Customer:    req.Customer,
		Address:     req.Address,
		TimeZone:    req.TimeZone,
		TemplateKey: req.TemplateKey,
		Location:    req.Location,
		Active:      true,
		CreatedAt:   time.Now().UTC(),
	}
	if err := s.store.CreateSite(r.Context(), site); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, site)
}

func (s *Server) handleGetTemplate(w http.ResponseWriter, r *http.Request) {
	if _, err := s.currentUser(r); err != nil {
		writeDomainError(w, r, err)
		return
	}
	key := r.PathValue("key")
	if version := r.URL.Query().Get("version"); version != "" {
		v, err := strconv.Atoi(version)
		if err != nil {
			writeDomainError(w, r, domain.Invalid("version", "version must be a number"))
			return
		}
		t, err := s.store.GetTemplate(r.Context(), key, v)
		if err != nil {
			writeDomainError(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, t)
		return
	}
	t, err := s.store.LatestTemplate(r.Context(), key)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, t)
}

func (s *Server) handlePublishTemplate(w http.ResponseWriter, r *http.Request) {
	if _, err := s.requireSupervisor(r); err != nil {
		writeDomainError(w, r, err)
		return
	}
	var t domain.Template
	if err := decodeJSON(w, r, &t); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if err := s.store.PublishTemplate(r.Context(), &t); err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, t)
}
