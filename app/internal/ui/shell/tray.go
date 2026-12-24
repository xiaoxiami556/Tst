package shell

import (
	"runtime"
	"slices"

	"github.com/egoist/mygo"

	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

var menuOnly = runtime.GOOS == "linux"

func (s *Shell) trayMenu() *mygo.Menu {
	k := s.core
	toggle := &mygo.MenuItem{Label: shared.StartText(k.Preferences()), Accelerator: trayAcc(k.Preferences().Shortcut),
		Click: func(*mygo.MenuItem, *mygo.Window) { k.Toggle() }}
	if k.Running {
		toggle.Label = shared.PauseText(k.Preferences())
	}
	var items []*mygo.MenuItem
	if menuOnly {
		items = append(items, &mygo.MenuItem{Label: locales.OpenPanel(), Click: func(*mygo.MenuItem, *mygo.Window) { s.OpenPanel() }})
	}
	if s.pinsThrough() {
		items = append(items, &mygo.MenuItem{Label: locales.ImageRestorePins(), Click: func(*mygo.MenuItem, *mygo.Window) { s.restorePins() }})
	}
	return mygo.NewMenu(append(items,
		toggle,
		&mygo.MenuItem{Label: locales.TranslateScreen(), Accelerator: trayAcc(k.Preferences().ImageShortcut),
			Click: func(*mygo.MenuItem, *mygo.Window) { s.TranslateImage() }},
		&mygo.MenuItem{Label: locales.ScreenshotCopyOCR(), Accelerator: trayAcc(k.Preferences().OCRShortcut),
			Click: func(*mygo.MenuItem, *mygo.Window) { s.RecognizeImage() }},
		&mygo.MenuItem{Label: locales.TabEmail(), Accelerator: trayAcc(k.Preferences().EmailShortcut),
			Click: func(*mygo.MenuItem, *mygo.Window) { s.ShowSettingsPage(shared.PageEmail) }},
		mygo.Separator(),
		&mygo.MenuItem{Label: locales.OpenTomoru(), Click: func(*mygo.MenuItem, *mygo.Window) { s.ShowSettings() }},
		&mygo.MenuItem{Label: locales.AboutTomoru(), Click: func(*mygo.MenuItem, *mygo.Window) { s.ShowSettingsPage(shared.PageAbout) }},
		mygo.Separator(),
		&mygo.MenuItem{Label: locales.QuitTomoru(), Accelerator: "CmdOrCtrl+Q", Click: func(*mygo.MenuItem, *mygo.Window) { mygo.App.Quit() }},
	))
}

func (s *Shell) openTrayMenu() {
	s.ClosePanel()
	s.tray.SetMenu(s.trayMenu())
	s.tray.PopUpMenu()
	s.tray.SetMenu(nil)
}

func (s *Shell) setTrayMenu() {
	m := s.trayMenu()
	var items []trayEntry
	for _, it := range m.Items() {
		items = append(items, trayEntry{it.Label, it.Accelerator})
	}
	if !slices.Equal(items, s.trayItems) {
		s.trayItems = items
		s.tray.SetMenu(m)
	}
}

type trayEntry struct{ label, accelerator string }

// trayAcc shows a mouse-button shortcut as text; the menu accelerator
// parser only knows keys.
func trayAcc(acc string) string {
	if kit.IsMouseShortcut(acc) {
		return kit.ShortcutText(acc)
	}
	return acc
}
