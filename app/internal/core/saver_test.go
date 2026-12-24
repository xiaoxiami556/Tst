package core

import (
	"errors"
	"slices"
	"testing"
)

func TestSaverWritesOnlyTheNewest(t *testing.T) {
	var s saver
	var wrote []int
	for i := range 3 {
		s.put("settings.json", func() error { wrote = append(wrote, i); return nil })
	}
	if err := s.flush(nil); err != nil || !slices.Equal(wrote, []int{2}) {
		t.Fatalf("wrote %v: %v", wrote, err)
	}
	if err := s.flush(nil); err != nil || len(wrote) != 1 || s.dirty() {
		t.Fatalf("wrote again: %v %v", wrote, err)
	}
}

func TestSaverRetriesAndReportsOnlyChanges(t *testing.T) {
	var s saver
	var reports []error
	report := func(err error) { reports = append(reports, err) }
	full := errors.New("disk full")
	s.put("settings.json", func() error { return full })
	if err := s.flush(report); !errors.Is(err, full) || !s.dirty() {
		t.Fatalf("failed write: %v, kept %v", err, s.dirty())
	}
	s.put("settings.json", func() error { return nil })
	s.put("scenes.json", func() error { return nil })
	if err := s.flush(report); err != nil {
		t.Fatalf("newer write: %v", err)
	}
	s.put("scenes.json", func() error { return nil })
	s.flush(report)
	if len(reports) != 2 || !errors.Is(reports[0], full) || reports[1] != nil {
		t.Errorf("reported %v", reports)
	}
}
