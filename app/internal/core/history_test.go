package core

import (
	"testing"
	"time"

	"tomoru/internal/history"
	"tomoru/internal/live"
	"tomoru/internal/prefs"
)

func TestKeep(t *testing.T) {
	c, f := scenesCore(t)
	c.deps.HistoryDir = t.TempDir()
	c.Prefs.Onboarded = true
	id := c.AddScene("FF7")
	c.SetScene(id)
	c.Start()
	f.flush(t, 1)
	s := f.sessions[0]
	report := func(lines ...live.Line) {
		s.report(live.State{Phase: live.PhaseListening, Lines: lines})
		f.flush(t, 1)
	}
	one := live.Line{ID: 1, Src: "メテオ", BeforeGlossary: "メデオ", Tgt: "陨石", Outcome: live.Translated}
	report(one)
	c.UpdatePrefs(func(p *prefs.Prefs) { p.History = true })
	two := live.Line{ID: 2, Src: "クラウド", Draft: "克劳"}
	three := live.Line{ID: 3, Src: "さらに", Tgt: "还有", Outcome: live.Translated}
	report(one, two, three)
	rs, _ := history.List(c.deps.HistoryDir)
	if len(rs) != 1 || rs[0].Lines != 1 || rs[0].Head.Scene != id || rs[0].Head.Name != "FF7" || rs[0].Head.Src != "en" {
		t.Fatalf("records %+v", rs)
	}
	f.pause(t, c)
	es, err := history.Read(rs[0].Path)
	if err != nil || len(es) != 3 || es[0].BeforeGlossary != "メデオ" || es[1].Tgt != "克劳" || es[2].Tgt != "还有" {
		t.Errorf("lines %+v %v", es, err)
	}

	c.LoadHistory()
	f.until(t, func() bool { return !c.History.Loading })
	if !c.History.Loaded || len(c.History.Records) != 1 || c.HistoryStale() {
		t.Fatalf("history %+v", c.History)
	}
	c.ShowHistory(rs[0].Path)
	f.flush(t, 1)
	if len(c.History.Lines) != 3 {
		t.Errorf("shown %+v", c.History.Lines)
	}
	undo := c.DeleteHistory([]string{rs[0].Path})
	f.flush(t, 1)
	if len(c.History.Records) != 0 {
		t.Errorf("deleted: %+v", c.History.Records)
	}
	undo()
	f.flush(t, 1)
	if len(c.History.Records) != 1 {
		t.Errorf("undone: %+v", c.History.Records)
	}
}

func TestKeepNothingUnasked(t *testing.T) {
	c, f := newCore(t)
	c.deps.HistoryDir = t.TempDir()
	c.Prefs.History = false
	c.Start()
	f.flush(t, 1)
	f.sessions[0].report(live.State{Phase: live.PhaseListening, Lines: []live.Line{{ID: 1, Src: "Hi", Tgt: "嗨", Outcome: live.Translated}}})
	f.flush(t, 1)
	f.pause(t, c)
	if rs, _ := history.List(c.deps.HistoryDir); len(rs) != 0 {
		t.Errorf("kept %+v", rs)
	}
}

func TestSearchHistory(t *testing.T) {
	c, f := newCore(t)
	c.deps.HistoryDir = t.TempDir()
	c.syncHistoryPolicy()
	start := time.Date(2026, 10, 19, 15, 30, 0, 0, time.Local)
	ff7 := keepSession(t, c.deps.HistoryDir, "ff7", start, "メテオ", "クラウド")
	op := keepSession(t, c.deps.HistoryDir, "op", start.Add(time.Hour), "ルフィ")
	c.LoadHistory()
	f.until(t, func() bool { return c.History.Loaded })

	c.SearchHistory("メテオ")
	var old []func()
	for deadline := time.Now().Add(time.Second); len(old) == 0; time.Sleep(time.Millisecond) {
		f.mu.Lock()
		old, f.posted = f.posted, nil
		f.mu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("no search result")
		}
	}
	c.SearchHistory("ルフィ")
	f.flush(t, 1)
	for _, fn := range old {
		fn()
	}
	if c.History.Query != "ルフィ" || len(c.History.Found) != 1 || c.History.Found[op] != 1 {
		t.Fatalf("an older search won: %q %v", c.History.Query, c.History.Found)
	}

	c.SearchHistory("クラウド")
	if !c.History.Searching {
		t.Fatal("old matches not marked as waiting for the new search")
	}
	f.flush(t, 1)
	if c.History.Searching || c.History.Found[ff7] != 1 || len(c.History.Found) != 1 {
		t.Fatalf("found %v", c.History.Found)
	}
	keepSession(t, c.deps.HistoryDir, "ff7", start.Add(2*time.Hour), "クラウドだ")
	c.LoadHistory()
	f.until(t, func() bool { return len(c.History.Found) == 2 })

	c.SearchHistory("")
	if c.History.Found != nil {
		t.Errorf("cleared, found %v", c.History.Found)
	}
}
