// Package storage keeps the pictures and songs people upload in a folder: one folder per project, one file per upload.
package storage

import (
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// ErrTooLarge means that a file has more bytes than it may have.
var ErrTooLarge = errors.New("file is too large")

type Storage struct {
	root *os.Root
}

func New(dir string) (*Storage, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, fmt.Errorf("failed to create the data folder: %w", err)
	}
	// A root can't be left, whatever a name contains.
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, fmt.Errorf("failed to open the data folder: %w", err)
	}
	return &Storage{root: root}, nil
}

func (s *Storage) Close() error {
	return s.root.Close()
}

// Save writes a file of at most limit bytes and returns its size. It only appears under its name once it is complete.
func (s *Storage) Save(project string, name string, content io.Reader, limit int64) (int64, error) {
	if err := s.root.Mkdir(project, 0o755); err != nil && !errors.Is(err, fs.ErrExist) {
		return 0, fmt.Errorf("failed to create the project folder: %w", err)
	}
	path := filepath.Join(project, name)
	// With a name of its own, so a leftover of a crash or the same upload twice doesn't get in the way.
	part := path + "." + rand.Text() + ".part"
	file, err := s.root.OpenFile(part, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o644)
	if err != nil {
		return 0, fmt.Errorf("failed to create the file: %w", err)
	}
	size, err := io.Copy(file, io.LimitReader(content, limit+1))
	if closeErr := file.Close(); err == nil {
		err = closeErr
	}
	if err == nil && size > limit {
		err = ErrTooLarge
	}
	if err == nil {
		err = s.root.Rename(part, path)
	}
	if err != nil {
		_ = s.root.Remove(part)
		return 0, fmt.Errorf("failed to write the file: %w", err)
	}
	return size, nil
}

func (s *Storage) Open(project string, name string) (*os.File, error) {
	return s.root.Open(filepath.Join(project, name))
}

func (s *Storage) Delete(project string, name string) error {
	if err := s.root.Remove(filepath.Join(project, name)); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("failed to delete the file: %w", err)
	}
	return nil
}

// DeleteProject deletes all files of a project.
func (s *Storage) DeleteProject(project string) error {
	if project == "" || project != filepath.Base(project) || project == "." || project == ".." {
		return fmt.Errorf("invalid project: %q", project)
	}
	if err := s.root.RemoveAll(project); err != nil {
		return fmt.Errorf("failed to delete the files of the project: %w", err)
	}
	return nil
}
