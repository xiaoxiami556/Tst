package shell

import (
	"slices"
	"testing"

	"github.com/egoist/mygo"

	"tomoru/internal/core/coretest"
	"tomoru/internal/prefs"
	"tomoru/locales"
)

func TestTrayMenu(t *testing.T) {
	k := coretest.New()
	s := &Shell{core: k}
	labels := func(m *mygo.Menu) (l []string) {
		for _, it := range m.Items() {
			l = append(l, it.Label)
		}
		return l
	}
	m := s.trayMenu()
	want := []string{locales.StartTranslating(), locales.TranslateScreen(), locales.ScreenshotRecognizeText(), locales.TabEmail(), locales.TabCasual(), "", locales.OpenTomoru(), locales.AboutTomoru(), "", locales.QuitTomoru()}
	off := 0
	if menuOnly {
		want, off = append([]string{locales.OpenPanel()}, want...), 1
	}
	if got := labels(m); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
	if acc := m.Items()[off].Accelerator; acc != k.Preferences().Shortcut {
		t.Errorf("shows %q, the shortcut %q", acc, k.Preferences().Shortcut)
	}
	if acc := m.Items()[off+2].Accelerator; acc != prefs.DefaultOCRShortcut {
		t.Errorf("ocr shows %q, want %q", acc, prefs.DefaultOCRShortcut)
	}
	if acc := m.Items()[off+3].Accelerator; acc != prefs.DefaultEmailShortcut {
		t.Errorf("email shows %q, want %q", acc, prefs.DefaultEmailShortcut)
	}
	if acc := m.Items()[off+4].Accelerator; acc != prefs.DefaultCasualShortcut {
		t.Errorf("casual shows %q, want %q", acc, prefs.DefaultCasualShortcut)
	}
	m.Items()[off].Click(m.Items()[off], nil)
	if !k.Started {
		t.Error("not started")
	}
	k.Running = true
	if got := s.trayMenu().Items()[off].Label; got != locales.Pause() {
		t.Errorf("translating: %q", got)
	}
	k.Prefs.Display = prefs.DisplaySrc
	if got := s.trayMenu().Items()[off].Label; got != locales.PauseSubtitles() {
		t.Errorf("subtitles: %q", got)
	}
	k.Running = false
	if got := s.trayMenu().Items()[off].Label; got != locales.StartSubtitles() {
		t.Errorf("subtitles paused: %q", got)
	}
}

func TestTrayMenuOnly(t *testing.T) {
	defer func(was bool) { menuOnly = was }(menuOnly)
	menuOnly = true
	s := &Shell{core: coretest.New()}
	m := s.trayMenu()
	if got := m.Items()[0].Label; got != locales.OpenPanel() {
		t.Fatalf("first %q, want %q", got, locales.OpenPanel())
	}
	if got := m.Items()[1].Label; got != locales.StartTranslating() {
		t.Errorf("then %q, want %q", got, locales.StartTranslating())
	}
}
