package core

import (
	"errors"
	"log"
	"maps"
	"slices"
	"sync"
)

type saver struct {
	writing sync.Mutex
	errs    map[string]error
	failed  bool

	mu      sync.Mutex
	pending map[string]func() error
}

func (s *saver) put(path string, write func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.set(path, write)
}

func (s *saver) set(path string, write func() error) {
	if s.pending == nil {
		s.pending = map[string]func() error{}
	}
	s.pending[path] = write
}

func (s *saver) dirty() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.pending) > 0
}

func (s *saver) take() map[string]func() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	files := s.pending
	s.pending = nil
	return files
}

func (s *saver) retry(path string, write func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, newer := s.pending[path]; !newer {
		s.set(path, write)
	}
}

func (s *saver) flush(report func(error)) error {
	s.writing.Lock()
	defer s.writing.Unlock()
	files := s.take()
	if s.errs == nil {
		s.errs = map[string]error{}
	}
	for path, write := range files {
		if s.errs[path] = write(); s.errs[path] != nil {
			log.Println("settings:", s.errs[path])
			s.retry(path, write)
		}
	}
	var errs []error
	for _, path := range slices.Sorted(maps.Keys(s.errs)) {
		errs = append(errs, s.errs[path])
	}
	err := errors.Join(errs...)
	if len(files) > 0 && (err != nil || s.failed) && report != nil {
		report(err)
	}
	s.failed = err != nil
	return err
}
