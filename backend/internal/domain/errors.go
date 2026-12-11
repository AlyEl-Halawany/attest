package domain

import (
	"errors"
	"fmt"
)

var (
	// ErrNotFound is returned when a document does not exist or is not visible
	// to the caller.
	ErrNotFound = errors.New("not found")
	// ErrForbidden is returned when the caller may not act on a document.
	ErrForbidden = errors.New("forbidden")
	// ErrIncomplete is returned when a submission is missing required fields.
	ErrIncomplete = errors.New("incomplete")
	// ErrClosed is returned when a change targets an inspection that has
	// already been submitted.
	ErrClosed = errors.New("inspection closed")
	// ErrConflict is returned when an operation is refused because it would
	// overwrite a newer change without being marked as a conflict.
	ErrConflict = errors.New("conflict")
)

// ValidationError names the field that failed and why, so the API can answer
// with a field-level message rather than a bare 400.
type ValidationError struct {
	Field   string
	Message string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", e.Field, e.Message)
}

// Invalid builds a ValidationError.
func Invalid(field, message string) error {
	return &ValidationError{Field: field, Message: message}
}
