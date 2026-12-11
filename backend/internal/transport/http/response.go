package http

import (
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
)

const maxBodyBytes = 4 << 20

type errorBody struct {
	Error struct {
		Code    string `json:"code"`
		Message string `json:"message"`
		Field   string `json:"field,omitempty"`
	} `json:"error"`
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	if payload == nil {
		return
	}
	if err := json.NewEncoder(w).Encode(payload); err != nil {
		slog.Default().Error("write response", "error", err.Error())
	}
}

func writeError(w http.ResponseWriter, status int, code, message, field string) {
	var body errorBody
	body.Error.Code = code
	body.Error.Message = message
	body.Error.Field = field
	writeJSON(w, status, body)
}

// writeDomainError maps an application error onto the HTTP contract. Anything
// unrecognised becomes a 500 with no internal detail in the body.
func writeDomainError(w http.ResponseWriter, r *http.Request, err error) {
	var validation *domain.ValidationError
	switch {
	case errors.As(err, &validation):
		writeError(w, http.StatusUnprocessableEntity, "invalid_request", validation.Message, validation.Field)
	case errors.Is(err, domain.ErrNotFound):
		writeError(w, http.StatusNotFound, "not_found", "The requested item does not exist.", "")
	case errors.Is(err, domain.ErrForbidden):
		writeError(w, http.StatusForbidden, "forbidden", "You do not have access to this item.", "")
	case errors.Is(err, domain.ErrClosed):
		writeError(w, http.StatusConflict, "inspection_closed",
			"This inspection has already been submitted, so it can no longer be edited.", "")
	case errors.Is(err, domain.ErrIncomplete):
		writeError(w, http.StatusUnprocessableEntity, "incomplete",
			"Every required field has to be answered before submitting.", "")
	case errors.Is(err, domain.ErrConflict):
		writeError(w, http.StatusConflict, "conflict",
			"Another device changed this record first. Pull, then push again.", "")
	default:
		slog.Default().Error("unhandled error", "error", err.Error(),
			"method", r.Method, "path", r.URL.Path)
		writeError(w, http.StatusInternalServerError, "internal", "Something went wrong.", "")
	}
}

func decodeJSON(w http.ResponseWriter, r *http.Request, target any) error {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		if errors.Is(err, io.EOF) {
			return domain.Invalid("body", "a JSON body is required")
		}
		return domain.Invalid("body", "the body is not valid JSON for this endpoint")
	}
	return nil
}
