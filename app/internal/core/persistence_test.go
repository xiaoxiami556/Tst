package core

import (
	"os"
	"path/filepath"
	"testing"

	"tomoru/internal/prefs"
)

func TestPreferenceActionPersistsWithoutWindow(t *testing.T) {
	c, _ := newCore(t)
	c.deps.PrefsPath = saveIn(t, c, "settings.json")
	c.SetTgt("ja")
	c.FlushSettings()
	p, err := prefs.Load(c.deps.PrefsPath, "zh-Hans")
	if err != nil || p.Tgt != "ja" {
		t.Fatalf("saved target %q: %v", p.Tgt, err)
	}
	g := c.glossary.Load()
	c.SavePrefs()
	if err := c.FlushSettings(); err != nil || c.glossary.Load() != g {
		t.Fatalf("save refreshed business state: %v", err)
	}
}

func TestShutdownSavesTheLastChange(t *testing.T) {
	c, _ := newCore(t)
	c.deps.PrefsPath = saveIn(t, c, "settings.json")
	for x := range 20 {
		c.UpdatePrefs(func(p *prefs.Prefs) { p.Bottom = 100 + x })
	}
	c.Shutdown()
	p, err := prefs.Load(c.deps.PrefsPath, "zh-Hans")
	if err != nil || p.Bottom != 119 {
		t.Fatalf("saved %d: %v", p.Bottom, err)
	}
}

func TestPreferenceFailedSaveRemainsDirty(t *testing.T) {
	c, _ := newCore(t)
	dir := filepath.Join(saveIn(t, c, ""), "not-created")
	c.deps.PrefsPath = filepath.Join(dir, "settings.json")
	c.UpdatePrefs(func(p *prefs.Prefs) { p.Shown = 7 })
	if c.FlushSettings() == nil || c.SaveErr == nil {
		t.Fatal("failed write acknowledged")
	}
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	c.SavePrefs()
	if err := c.FlushSettings(); err != nil {
		t.Fatal(err)
	}
	p, err := prefs.Load(c.deps.PrefsPath, "zh-Hans")
	if err != nil || p.Shown != 7 || c.SaveErr != nil {
		t.Fatalf("retry: %+v %v", p, err)
	}
}

func TestPreferenceDraftIsDetachedAndMergesOnlyEdits(t *testing.T) {
	c, _ := newCore(t)
	c.SaveEndpoint(prefs.Endpoint{ID: "a", Name: "original"}, "")
	before := c.Preferences()
	after := before.Clone()
	after.Shown = 4
	c.SetTgt("ja")
	c.ApplyPreferences(before, after)
	if c.Preferences().Tgt != "ja" || c.Preferences().Shown != 4 {
		t.Fatal("draft overwrote a newer action")
	}
	after.Endpoints[0].Name = "mutated"
	if c.Preferences().Endpoints[0].Name != "original" {
		t.Fatal("draft aliases live preferences")
	}
}
