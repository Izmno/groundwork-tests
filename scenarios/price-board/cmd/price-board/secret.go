package main

import (
	"bytes"
	"os"
	"sync"
	"time"
)

// rotatingSecret re-reads a secret file when its modification time or size
// changes. conf reads NAME_FILE once at Load, so rotation needs this.
type rotatingSecret struct {
	path string

	mu    sync.Mutex
	value string
	mod   time.Time
	size  int64
}

// newRotatingSecret starts from the value conf loaded. path is the value of
// the _FILE variable; empty means the secret came from the variable itself
// and never rotates.
func newRotatingSecret(initial, path string) *rotatingSecret {
	s := &rotatingSecret{path: path, value: initial}
	if fi, err := os.Stat(path); err == nil {
		s.mod, s.size = fi.ModTime(), fi.Size()
	}
	return s
}

// Get returns the current value and whether it changed since the last call.
// A read error keeps the previous value.
func (s *rotatingSecret) Get() (string, bool, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.path == "" {
		return s.value, false, nil
	}
	fi, err := os.Stat(s.path)
	if err != nil {
		return s.value, false, err
	}
	if fi.ModTime().Equal(s.mod) && fi.Size() == s.size {
		return s.value, false, nil
	}
	b, err := os.ReadFile(s.path)
	if err != nil {
		return s.value, false, err
	}
	v := string(bytes.TrimRight(b, "\r\n"))
	changed := v != s.value
	s.value, s.mod, s.size = v, fi.ModTime(), fi.Size()
	return v, changed, nil
}
