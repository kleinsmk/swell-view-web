// Package spots holds the built-in spots plus user-added spots persisted as JSON.
package spots

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sync"
)

type Spot struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Region  string `json:"region"`
	Default bool   `json:"default"`
}

var Defaults = []Spot{
	{"5842041f4e65fad6a7708835", "Oceanside Pier North", "San Diego, CA", true},
	{"6a91a7b5fa7606043429d89d", "Oceanside Pier South", "San Diego, CA", true},
	{"5842041f4e65fad6a7708837", "Tamarack", "San Diego, CA", true},
}

var (
	ErrDefault  = errors.New("default spots can't be removed")
	ErrNotFound = errors.New("spot not found")
)

func DefaultPath() string {
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" {
		home, _ := os.UserHomeDir()
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "swell-view", "spots.json")
}

type Store struct {
	path   string
	mu     sync.Mutex
	custom []Spot
}

// Open loads custom spots from path; a missing or unreadable file yields none.
func Open(path string) *Store {
	s := &Store{path: path}
	data, err := os.ReadFile(path)
	if err != nil {
		return s
	}
	var items []Spot
	if json.Unmarshal(data, &items) != nil {
		return s
	}
	for _, it := range items {
		if it.ID == "" || isDefault(it.ID) {
			continue
		}
		if it.Name == "" {
			it.Name = it.ID
		}
		it.Default = false
		s.custom = append(s.custom, it)
	}
	return s
}

func isDefault(id string) bool {
	for _, d := range Defaults {
		if d.ID == id {
			return true
		}
	}
	return false
}

func (s *Store) All() []Spot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append(append([]Spot{}, Defaults...), s.custom...)
}

// Add appends a spot; it returns false if a spot with the same id already exists.
func (s *Store) Add(sp Spot) (bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if isDefault(sp.ID) {
		return false, nil
	}
	for _, c := range s.custom {
		if c.ID == sp.ID {
			return false, nil
		}
	}
	sp.Default = false
	s.custom = append(s.custom, sp)
	if err := s.save(); err != nil {
		s.custom = s.custom[:len(s.custom)-1]
		return false, err
	}
	return true, nil
}

func (s *Store) Remove(id string) error {
	if isDefault(id) {
		return ErrDefault
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, c := range s.custom {
		if c.ID == id {
			prev := s.custom
			s.custom = append(append([]Spot{}, prev[:i]...), prev[i+1:]...)
			if err := s.save(); err != nil {
				s.custom = prev
				return err
			}
			return nil
		}
	}
	return ErrNotFound
}

func (s *Store) save() error {
	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return err
	}
	type entry struct {
		ID     string `json:"id"`
		Name   string `json:"name"`
		Region string `json:"region"`
	}
	out := make([]entry, len(s.custom))
	for i, c := range s.custom {
		out[i] = entry{c.ID, c.Name, c.Region}
	}
	data, _ := json.MarshalIndent(out, "", "  ")
	tmp := s.path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, s.path)
}
