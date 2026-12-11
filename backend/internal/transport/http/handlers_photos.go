package http

import (
	"errors"
	"io"
	"net/http"
	"time"

	"github.com/AlyEl-Halawany/attest/backend/internal/domain"
	"github.com/google/uuid"
)

// PhotoStore keeps photo bytes. The transport layer talks to it by interface so
// the tests can use a temporary directory.
type PhotoStore interface {
	Save(r io.Reader) (string, int64, error)
	Open(sum string) (io.ReadSeekCloser, error)
}

// handleUploadPhoto takes one photo and records it against an inspection.
//
// The upload is separate from the operation batch on purpose: a sync batch
// carries ids, not megabytes. The device uploads the photo, then pushes an
// operation that references the photo id, which keeps the batch small enough
// to send over a weak connection.
func (s *Server) handleUploadPhoto(w http.ResponseWriter, r *http.Request) {
	user, err := s.currentUser(r)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if s.photos == nil {
		writeDomainError(w, r, errors.New("no photo store configured"))
		return
	}

	inspectionID := r.PathValue("id")
	inspection, err := s.store.GetInspection(r.Context(), inspectionID)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	if user.Role != domain.RoleSupervisor && inspection.TechnicianID != user.ID.String() {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}

	r.Body = http.MaxBytesReader(w, r.Body, s.maxPhotoBytes)
	if err := r.ParseMultipartForm(4 << 20); err != nil {
		writeDomainError(w, r, domain.Invalid("photo", "expected a multipart form with a photo field"))
		return
	}
	file, header, err := r.FormFile("photo")
	if err != nil {
		writeDomainError(w, r, domain.Invalid("photo", "the form needs a photo field"))
		return
	}
	defer file.Close()

	if header.Size > s.maxPhotoBytes {
		writeDomainError(w, r, domain.Invalid("photo", "the photo is larger than the limit"))
		return
	}

	sum, size, err := s.photos.Save(file)
	if err != nil {
		writeDomainError(w, r, err)
		return
	}

	photo := &domain.Photo{
		ID:           uuid.NewString(),
		InspectionID: inspectionID,
		FieldKey:     r.FormValue("field_key"),
		SHA256:       sum,
		ContentType:  header.Header.Get("Content-Type"),
		Size:         size,
		CapturedAt:   time.Now().UTC(),
		UploadedAt:   time.Now().UTC(),
		UploadedBy:   user.ID.String(),
	}
	if err := s.store.CreatePhoto(r.Context(), photo); err != nil {
		if errors.Is(err, domain.ErrConflict) {
			// The same bytes are already recorded: answer with the existing
			// metadata rather than failing an idempotent retry.
			writeJSON(w, http.StatusOK, photo)
			return
		}
		writeDomainError(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, photo)
}

// handleGetPhoto streams a photo back to an authenticated client.
func (s *Server) handleGetPhoto(w http.ResponseWriter, r *http.Request) {
	if _, err := s.currentUser(r); err != nil {
		writeDomainError(w, r, err)
		return
	}
	if s.photos == nil {
		writeDomainError(w, r, errors.New("no photo store configured"))
		return
	}
	photo, err := s.store.GetPhoto(r.Context(), r.PathValue("id"))
	if err != nil {
		writeDomainError(w, r, err)
		return
	}
	file, err := s.photos.Open(photo.SHA256)
	if err != nil {
		writeDomainError(w, r, domain.ErrNotFound)
		return
	}
	defer file.Close()

	w.Header().Set("Content-Type", photo.ContentType)
	w.Header().Set("Cache-Control", "private, max-age=86400")
	http.ServeContent(w, r, "", photo.UploadedAt, file)
}
