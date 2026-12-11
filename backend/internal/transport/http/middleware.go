package http

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
)

type contextKey string

const (
	contextUserID    contextKey = "user_id"
	contextRequestID contextKey = "request_id"
)

// UserID returns the authenticated user from the request context.
func UserID(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(contextUserID).(uuid.UUID)
	return id, ok
}

func withRequestContext(logger *slog.Logger, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		requestID := r.Header.Get("X-Request-Id")
		if requestID == "" {
			requestID = uuid.NewString()
		}
		start := time.Now()
		recorder := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		recorder.Header().Set("X-Request-Id", requestID)

		ctx := context.WithValue(r.Context(), contextRequestID, requestID)
		next.ServeHTTP(recorder, r.WithContext(ctx))

		logger.Info("request",
			"method", r.Method,
			"path", r.URL.Path,
			"status", recorder.status,
			"duration_ms", time.Since(start).Milliseconds(),
			"request_id", requestID,
		)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (s *statusRecorder) WriteHeader(status int) {
	s.status = status
	s.ResponseWriter.WriteHeader(status)
}

func withRecovery(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if recovered := recover(); recovered != nil {
				slog.Default().Error("panic", "value", recovered, "path", r.URL.Path)
				writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.", "")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// Authenticator verifies an access token and returns the user behind it.
type Authenticator interface {
	VerifyAccessToken(raw string) (uuid.UUID, error)
}

func withAuth(authenticator Authenticator, next http.HandlerFunc) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		header := r.Header.Get("Authorization")
		const prefix = "Bearer "
		if len(header) <= len(prefix) || header[:len(prefix)] != prefix {
			writeError(w, http.StatusUnauthorized, "unauthorized", "A bearer token is required.", "")
			return
		}
		userID, err := authenticator.VerifyAccessToken(header[len(prefix):])
		if err != nil {
			writeError(w, http.StatusUnauthorized, "unauthorized", "The access token is not valid.", "")
			return
		}
		next(w, r.WithContext(context.WithValue(r.Context(), contextUserID, userID)))
	})
}
