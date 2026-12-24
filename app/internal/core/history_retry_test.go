package core

import (
	"bytes"
	"log"
	"os"
	"path/filepath"
	"testing"

	"tomoru/internal/history"
	"tomoru/internal/live"
)

func TestHistorySaveErrorShownAndLoggedOnce(t *testing.T) {
	var logged bytes.Buffer
	log.SetOutput(&logged)
	t.Cleanup(func() { log.SetOutput(os.Stderr) })
	blocked := filepath.Join(t.TempDir(), "history")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	redraws := 0
	s := &HistoryService{changed: func() { redraws++ }}
	s.configure(blocked, true, history.Head{})
	r := s.begin()
	r.accept(live.LineEvent{Line: live.Line{ID: 1, Src: "kept later", Outcome: live.Translated}}, s.policy.Load())
	for range 5 {
		s.drain()
	}
	if s.History.SaveErr == nil || redraws != 1 {
		t.Fatalf("save error %v after %d redraws", s.History.SaveErr, redraws)
	}
	if n := bytes.Count(logged.Bytes(), []byte("\n")); n != 1 {
		t.Fatalf("logged %d times:\n%s", n, logged.String())
	}
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	s.drain()
	if s.History.SaveErr != nil || len(r.lines) != 0 {
		t.Fatalf("save error stayed after the write worked: %v", s.History.SaveErr)
	}
}

func TestHistoryRetriesFailedWritesAcrossSessionRestart(t *testing.T) {
	base := t.TempDir()
	blocked := filepath.Join(base, "history")
	if err := os.WriteFile(blocked, []byte("blocks directory creation"), 0600); err != nil {
		t.Fatal(err)
	}
	s := &HistoryService{changed: func() {}}
	s.configure(blocked, true, history.Head{Src: "en", Tgt: "zh"})
	first := s.begin()
	policy := s.policy.Load()
	for id, text := range []string{"first", "second"} {
		first.accept(live.LineEvent{Kind: live.LineCompleted, Line: live.Line{ID: id + 1, Src: text, Tgt: "translated", Outcome: live.Translated}}, policy)
	}
	s.drain()
	if s.History.SaveErr == nil || first.next != 1 || len(first.lines) != 2 {
		t.Fatal("failed write was acknowledged")
	}
	s.drain()
	if first.next != 1 || len(first.lines) != 2 {
		t.Fatal("repeated failure lost pending lines")
	}

	second := s.begin()
	second.accept(live.LineEvent{Kind: live.LineCompleted, Line: live.Line{ID: 1, Src: "new session", Outcome: live.Translated}}, policy)
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(blocked, 0700); err != nil {
		t.Fatal(err)
	}
	s.drain()
	s.closeHistory()
	if s.History.SaveErr != nil || len(s.retryRuns) != 0 || len(first.lines) != 0 || len(second.lines) != 0 {
		t.Fatalf("retry incomplete: %v", s.History.SaveErr)
	}
	records, err := history.List(blocked)
	if err != nil || len(records) != 2 {
		t.Fatalf("session boundary lost: %+v %v", records, err)
	}
	counts := map[string]int{}
	for _, record := range records {
		entries, err := history.Read(record.Path)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			counts[entry.Src]++
		}
		if len(entries) == 2 && (entries[0].Src != "first" || entries[1].Src != "second") {
			t.Fatalf("retry reordered lines: %+v", entries)
		}
	}
	for _, text := range []string{"first", "second", "new session"} {
		if counts[text] != 1 {
			t.Fatalf("%q written %d times", text, counts[text])
		}
	}
	s.drain()
	if len(first.lines) != 0 || len(second.lines) != 0 {
		t.Fatal("acknowledged lines returned")
	}
}

func TestHistoryRetryStillHonorsRevokedConsent(t *testing.T) {
	blocked := filepath.Join(t.TempDir(), "history")
	if err := os.WriteFile(blocked, nil, 0600); err != nil {
		t.Fatal(err)
	}
	s := &HistoryService{changed: func() {}}
	s.configure(blocked, true, history.Head{})
	r := s.begin()
	r.accept(live.LineEvent{Line: live.Line{ID: 1, Src: "revoked", Outcome: live.Translated}}, s.policy.Load())
	s.drain()
	s.configure(blocked, false, history.Head{})
	s.configure(blocked, true, history.Head{})
	if err := os.Remove(blocked); err != nil {
		t.Fatal(err)
	}
	s.drain()
	if len(r.lines) != 0 {
		t.Fatal("revoked sentence remained pending")
	}
	if records, _ := history.List(blocked); len(records) != 0 {
		t.Fatal("retry wrote revoked speech")
	}
}
