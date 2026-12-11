package http

import (
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/app"
	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

type userDTO struct {
	ID          string `json:"id"`
	Email       string `json:"email"`
	DisplayName string `json:"display_name"`
	Role        string `json:"role"`
	CreatedAt   string `json:"created_at"`
}

type sessionDTO struct {
	User             userDTO `json:"user"`
	AccessToken      string  `json:"access_token"`
	AccessExpiresAt  string  `json:"access_expires_at"`
	RefreshToken     string  `json:"refresh_token"`
	RefreshExpiresAt string  `json:"refresh_expires_at"`
}

func newSessionDTO(s *app.Session) sessionDTO {
	return sessionDTO{
		User: userDTO{
			ID:          s.User.ID.String(),
			Email:       s.User.Email,
			DisplayName: s.User.DisplayName,
			Role:        string(s.User.Role),
			CreatedAt:   s.User.CreatedAt.Format(time.RFC3339),
		},
		AccessToken:      s.AccessToken,
		AccessExpiresAt:  s.AccessExpiresAt.Format(time.RFC3339),
		RefreshToken:     s.RefreshToken,
		RefreshExpiresAt: s.RefreshExpiresAt.Format(time.RFC3339),
	}
}

func (s *Server) handleRegister(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email       string `json:"email"`
		DisplayName string `json:"display_name"`
		Password    string `json:"password"`
		Role        string `json:"role"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	role := domain.Role(req.Role)
	if role != "" && !role.Valid() {
		writeDomainError(w, r, domain.Invalid("role", "unknown role "+req.Role))
		return
	}
	session, err := s.auth.Register(r.Context(), req.Email, req.DisplayName, req.Password, role)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, newSessionDTO(session))
}

func (s *Server) handleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	session, err := s.auth.Login(r.Context(), req.Email, req.Password)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSessionDTO(session))
}

func (s *Server) handleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	session, err := s.auth.Refresh(r.Context(), req.RefreshToken)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, newSessionDTO(session))
}

func (s *Server) handleLogout(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if err := s.auth.Logout(r.Context(), req.RefreshToken); err != nil {
		writeDomainError(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleMe(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, userDTO{
		ID:          user.ID.String(),
		Email:       user.Email,
		DisplayName: user.DisplayName,
		Role:        string(user.Role),
		CreatedAt:   user.CreatedAt.Format(time.RFC3339),
	})
}

// currentUser loads the authenticated user, which every handler that needs a
// role check does.
func (s *Server) currentUser(r *http.Request) (*domain.User, error) {
	userID, ok := UserID(r.Context())
	if !ok {
		return nil, domain.ErrForbidden
	}
	return s.auth.User(r.Context(), userID)
}

// requireSupervisor refuses anyone who is not a supervisor.
func (s *Server) requireSupervisor(r *http.Request) (*domain.User, error) {
	user, err := s.currentUser(r)
	if err != nil {
		return nil, err
	}
	if user.Role != domain.RoleSupervisor {
		return nil, domain.ErrForbidden
	}
	return user, nil
}
