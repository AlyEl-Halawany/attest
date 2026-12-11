// Package http is the API surface: routing, request decoding, error mapping.
// It knows about the application services and the domain, never about MongoDB.
package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
)

// Deps is what the HTTP layer needs from the rest of the program.
type Deps struct {
	Auth      *app.AuthService
	Sync      *app.SyncService
	Store     app.Store
	Logger    *slog.Logger
	Readiness func(context.Context) error
	// MaxPhotoBytes caps an uploaded photo.
	MaxPhotoBytes int64
	// Photos stores photo bytes.
	Photos  PhotoStore
	Reports *app.ReportService
	// AllowedOrigins enables CORS for browser clients. Empty disables it.
	AllowedOrigins []string
}

// Server holds the router.
type Server struct {
	auth          *app.AuthService
	sync          *app.SyncService
	store         app.Store
	logger        *slog.Logger
	maxPhotoBytes int64
	photos        PhotoStore
	reports       *app.ReportService
	handler       http.Handler
}

// NewServer builds the router.
func NewServer(d Deps) *Server {
	logger := d.Logger
	if logger == nil {
		logger = slog.Default()
	}
	s := &Server{
		auth:          d.Auth,
		sync:          d.Sync,
		store:         d.Store,
		logger:        logger,
		maxPhotoBytes: d.MaxPhotoBytes,
		photos:        d.Photos,
		reports:       d.Reports,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		if d.Readiness != nil {
			if err := d.Readiness(r.Context()); err != nil {
				writeJSON(w, http.StatusServiceUnavailable, map[string]string{"status": "unavailable"})
				return
			}
		}
		writeJSON(w, http.StatusOK, map[string]string{"status": "ready"})
	})

	mux.HandleFunc("POST /v1/auth/register", s.handleRegister)
	mux.HandleFunc("POST /v1/auth/login", s.handleLogin)
	mux.HandleFunc("POST /v1/auth/refresh", s.handleRefresh)
	mux.HandleFunc("POST /v1/auth/logout", s.handleLogout)

	protected := func(pattern string, handler http.HandlerFunc) {
		mux.Handle(pattern, withAuth(s.auth, handler))
	}
	protected("GET /v1/me", s.handleMe)
	protected("POST /v1/sync/push", s.handleSyncPush)
	protected("GET /v1/sync/pull", s.handleSyncPull)
	protected("GET /v1/inspections", s.handleListInspections)
	protected("GET /v1/inspections/{id}", s.handleGetInspection)
	protected("POST /v1/inspections/{id}/photos", s.handleUploadPhoto)
	protected("GET /v1/photos/{id}", s.handleGetPhoto)
	protected("GET /v1/sites", s.handleListSites)
	protected("POST /v1/sites", s.handleCreateSite)
	protected("GET /v1/templates/{key}", s.handleGetTemplate)
	protected("POST /v1/templates", s.handlePublishTemplate)
	protected("GET /v1/reports/site-compliance", s.handleSiteCompliance)

	s.handler = withRequestContext(logger, withRecovery(withCORS(d.AllowedOrigins, mux)))
	return s
}

// Handler returns the router for tests and for the server.
func (s *Server) Handler() http.Handler { return s.handler }

// Run serves until the context is cancelled, then drains for the grace period.
func (s *Server) Run(ctx context.Context, addr string, grace time.Duration) error {
	server := &http.Server{
		Addr:              addr,
		Handler:           s.handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			errs <- err
		}
	}()

	select {
	case err := <-errs:
		return err
	case <-ctx.Done():
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), grace)
	defer cancel()
	return server.Shutdown(shutdownCtx)
}
