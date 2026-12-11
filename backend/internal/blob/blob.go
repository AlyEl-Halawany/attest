// Package blob stores photo bytes on disk, addressed by their SHA-256.
//
// Content addressing is what makes the upload idempotent: a device that
// retries an upload, or a second device that sends the same photo, writes the
// same file and the same metadata row. An object store is the right home for
// this at scale; the interface is small enough that swapping it is a package
// change, not a rewrite.
package blob

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
)

// Store writes and reads blobs under one directory.
type Store struct {
	dir string
}

// New returns a store rooted at dir, creating it if needed.
func New(dir string) (*Store, error) {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return nil, fmt.Errorf("create blob directory: %w", err)
	}
	return &Store{dir: dir}, nil
}

// Save writes the reader to disk and returns its hash and size. Writing to a
// temporary file first means a half-finished upload never becomes a blob.
func (s *Store) Save(r io.Reader) (string, int64, error) {
	tmp, err := os.CreateTemp(s.dir, "upload-*")
	if err != nil {
		return "", 0, fmt.Errorf("temp file: %w", err)
	}
	defer func() {
		tmp.Close()
		os.Remove(tmp.Name())
	}()

	hasher := sha256.New()
	size, err := io.Copy(io.MultiWriter(tmp, hasher), r)
	if err != nil {
		return "", 0, fmt.Errorf("write blob: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return "", 0, fmt.Errorf("sync blob: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return "", 0, fmt.Errorf("close blob: %w", err)
	}

	sum := hex.EncodeToString(hasher.Sum(nil))
	final := s.path(sum)
	if _, err := os.Stat(final); err == nil {
		// Already stored: content addressing means there is nothing to do.
		return sum, size, nil
	}
	if err := os.MkdirAll(filepath.Dir(final), 0o750); err != nil {
		return "", 0, fmt.Errorf("create blob shard: %w", err)
	}
	if err := os.Rename(tmp.Name(), final); err != nil {
		return "", 0, fmt.Errorf("store blob: %w", err)
	}
	return sum, size, nil
}

// Open returns a reader for a stored blob.
func (s *Store) Open(sum string) (io.ReadSeekCloser, error) {
	return os.Open(s.path(sum))
}

// Exists reports whether a blob is stored.
func (s *Store) Exists(sum string) bool {
	_, err := os.Stat(s.path(sum))
	return err == nil
}

func (s *Store) path(sum string) string {
	// Two levels of fan-out keep any one directory small.
	return filepath.Join(s.dir, sum[0:2], sum[2:4], sum)
}
