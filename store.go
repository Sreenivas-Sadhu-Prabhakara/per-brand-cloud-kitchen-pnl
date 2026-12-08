package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"

	"github.com/sreenivas-sadhu-prabhakara/per-brand-cloud-kitchen-pnl/internal/pnl"
)

// Store keeps the kitchen's figures in memory and on disk in one plain JSON
// file.
//
// There is no database and no server. The file sits wherever the owner points
// -data at. Writes go to a temporary file in the same directory and are then
// renamed over the old one, so a crash, a full disk or a closed laptop leaves
// the previous good file intact rather than half of a new one.
type Store struct {
	mu      sync.RWMutex
	path    string
	kitchen *pnl.Kitchen
}

// OpenStore loads the data file, or starts an empty kitchen if there is not
// one yet. It does not create the file until something is saved.
func OpenStore(path string) (*Store, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("data file %s: %w", path, err)
	}
	s := &Store{path: absolute, kitchen: pnl.New()}

	raw, err := os.ReadFile(absolute)
	if errors.Is(err, fs.ErrNotExist) {
		return s, nil
	}
	if err != nil {
		return nil, fmt.Errorf("could not read the data file %s: %w", absolute, err)
	}
	if len(raw) == 0 {
		return s, nil
	}
	loaded := pnl.New()
	if err := json.Unmarshal(raw, loaded); err != nil {
		return nil, fmt.Errorf("the data file %s is not valid JSON: %w", absolute, err)
	}
	loaded.Normalise()
	s.kitchen = loaded
	return s, nil
}

// Path is where the data file lives, printed at startup and shown in the
// interface so the owner always knows which file they are editing.
func (s *Store) Path() string { return s.path }

// Read runs fn against the kitchen under a read lock. fn must not keep the
// pointer or change anything behind it.
func (s *Store) Read(fn func(k *pnl.Kitchen)) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	fn(s.kitchen)
}

// Write runs fn against the kitchen under a write lock and saves the file if
// fn succeeds. The domain validates every edit before it changes anything, so
// a refused edit leaves memory untouched as well as the file.
func (s *Store) Write(fn func(k *pnl.Kitchen) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := fn(s.kitchen); err != nil {
		return err
	}
	return s.save()
}

// LoadExample puts the invented example kitchen in place, but only into an
// empty store: it never overwrites anybody's own figures.
func (s *Store) LoadExample() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.kitchen.Brands) > 0 || len(s.kitchen.Months) > 0 {
		return errors.New("the example only loads into an empty kitchen; start a new data file with -data to try it")
	}
	s.kitchen = pnl.Example()
	return s.save()
}

// save writes the data file atomically: a temporary file in the same
// directory, flushed to disk, then renamed over the target.
func (s *Store) save() error {
	raw, err := json.MarshalIndent(s.kitchen, "", "  ")
	if err != nil {
		return fmt.Errorf("could not encode the figures: %w", err)
	}
	raw = append(raw, '\n')

	dir := filepath.Dir(s.path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("could not create %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, filepath.Base(s.path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("could not write beside %s: %w", s.path, err)
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName) // harmless once the rename has happened

	// Sales, costs and margins are commercially sensitive: owner-only.
	if err := tmp.Chmod(0o600); err != nil {
		tmp.Close()
		return fmt.Errorf("could not set permissions on %s: %w", tmpName, err)
	}
	if _, err := tmp.Write(raw); err != nil {
		tmp.Close()
		return fmt.Errorf("could not write %s: %w", tmpName, err)
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return fmt.Errorf("could not flush %s: %w", tmpName, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("could not close %s: %w", tmpName, err)
	}
	if err := os.Rename(tmpName, s.path); err != nil {
		return fmt.Errorf("could not replace %s: %w", s.path, err)
	}
	return nil
}
