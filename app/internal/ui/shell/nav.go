package shell

import (
	"log"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/prefs"
	"tomoru/internal/ui/guide"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/overlay"
	"tomoru/internal/ui/panel"
	"tomoru/internal/ui/settings"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func (s *Shell) togglePanel() {
	if s.panel != nil {
		s.panel.Close()
		return
	}
	// The press that dismissed the panel (it closes on outside
	// presses) is the same click whose release reaches the tray:
	// don't let it reopen what it just closed.
	if time.Since(s.panelClosedAt) < 350*time.Millisecond {
		return
	}
	s.OpenPanel()
}

func (s *Shell) OpenPanel() {
	if s.panel != nil {
		s.panel.Close()
	}
	opts := mygo.FlyoutOptions{Width: panel.Width, FitContent: true, MinWidth: panel.Width, MaxWidth: panel.Width,
		Focusable: true, Shadow: true, Gap: 6, Height: s.panelHeight, Content: ui.View(panel.New(s.core, s).View),
		Tray: s.tray, Placement: mygo.PlacementBottom}
	p := mygo.NewFlyout(opts)
	s.panel = p
	p.OnClosed(func() {
		if s.panel == p {
			s.panel = nil
			s.panelClosedAt = time.Now()
		}
	})
	p.OnBlur(func() {
		if s.panel == p {
			p.Close()
		}
	})
	p.OnResize(func() { _, s.panelHeight = p.ContentSize() })
}

func (s *Shell) TranslateImage() { s.openPicture(core.ImageTranslate) }

// RecognizeImage picks a region (or takes the clipboard picture) and
// recognizes its text.
func (s *Shell) RecognizeImage() { s.openPicture(core.ImageOCR) }

func (s *Shell) openPicture(mode core.ImageMode) {
	k := s.core
	if k.CanSelect() {
		if s.image != nil {
			s.image.Close()
		}
		s.ClosePanel()
		k.SelectImageMode(s.showImage, mode)
		return
	}
	if mode == core.ImageOCR {
		k.RecognizeImage(mygo.Clipboard.ReadImage())
	} else {
		k.TranslateImage(mygo.Clipboard.ReadImage())
	}
	s.showImage()
}

func (s *Shell) ClosePanel() {
	if s.panel != nil {
		s.panel.Close()
	}
}

func (s *Shell) ShowSettings() { s.openSettings(nil) }

func (s *Shell) ShowSettingsPage(page shared.Page) { s.openSettings(&page) }

func (s *Shell) openSettings(page *shared.Page) {
	s.ClosePanel()
	if s.guide != nil {
		s.guide.Show()
		return
	}
	if s.settings == nil {
		s.pages = settings.New(s.core, s)
		w := mygo.NewWindow(mygo.WindowOptions{
			Title: locales.SettingsTitle(), Width: settings.Width, Height: settings.Height, MinWidth: settings.MinWidth, MinHeight: settings.MinHeight,
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       kit.TitleBarHeight,
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			StateKey:             "settings",
			Content:              ui.View(s.pages.View),
		})
		if len(mygo.Theme.WindowButtons().Start) > 0 {
			if err := mygo.Theme.SetGTKCSS(`headerbar.mygo-window-controls { margin: 8px 0 0 8px; }`); err != nil {
				log.Println("settings:", err)
			}
		}
		s.settings = w
		w.OnClose(func(*mygo.CloseEvent) { overlay.GiveBackForeground(w) })
		w.OnClosed(func() {
			if s.settings == w {
				s.settings = nil
			}
			s.syncDock()
		})
	}
	if page != nil {
		pages, page := s.pages, *page
		s.settings.Update(func() { pages.Open(page) })
	}
	s.syncDock()
	s.settings.Show()
}

func (s *Shell) ShowGuide() {
	if s.settings != nil {
		s.settings.Close()
	}
	if s.guide == nil {
		w := mygo.NewWindow(mygo.WindowOptions{
			Title:                locales.GuideTitle(),
			Width:                guide.ContentWidth,
			Height:               guide.ContentHeight,
			DisableResize:        true,
			DisableMaximize:      true,
			TitleBarStyle:        mygo.TitleBarHidden,
			TitleBarHeight:       kit.TitleBarHeight,
			TrafficLightPosition: &mygo.Point{X: 20, Y: 20},
			Content:              ui.View(guide.New(s.core, s).View),
		})
		s.guide = w
		w.OnClosed(func() {
			if s.guide == w {
				s.guide = nil
			}
			s.core.ReleaseShortcuts()
			if k := s.core; !k.Preferences().Onboarded {
				k.StopSpeaking()
				k.Stop()
			}
			s.syncDock()
		})
	}
	s.syncDock()
	s.guide.Show()
}

func (s *Shell) FinishGuide() {
	if s.guide != nil {
		s.guide.Close()
	}
	if !s.core.Running {
		s.core.Start()
	}
	s.overlay.ShowSample(8 * time.Second)
}

func (s *Shell) StartAdjust() {
	s.ClosePanel()
	s.overlay.StartAdjust()
}

func (s *Shell) SetLocked(locked bool) {
	if !locked {
		s.ClosePanel()
	}
	s.overlay.SetLocked(locked)
	s.redraw()
}

func (s *Shell) SetHideFromCapture(hide bool) { s.overlay.SetHideFromCapture(hide) }

func (s *Shell) Focus() { mygo.App.Focus() }

func (s *Shell) SetAppearance(a prefs.Appearance) { mygo.Theme.SetSource(themeSource(a)) }

func themeSource(a prefs.Appearance) mygo.ThemeSource {
	switch a {
	case prefs.AppearanceLight:
		return mygo.ThemeLight
	case prefs.AppearanceDark:
		return mygo.ThemeDark
	}
	return mygo.ThemeSystem
}

func (s *Shell) SetShortcut(acc string) error {
	return s.bind(&s.shortcut, acc, locales.Shortcut(), func() {
		if !s.core.Press(core.StartStop) {
			s.core.Toggle()
		}
	})
}

func (s *Shell) SetImageShortcut(acc string) error {
	return s.bind(&s.imageShortcut, acc, locales.ImageShortcut(), func() {
		if !s.core.Press(core.PictureShortcut) {
			s.TranslateImage()
		}
	})
}

func (s *Shell) SetOCRShortcut(acc string) error {
	return s.bind(&s.ocrShortcut, acc, locales.OcrShortcut(), func() {
		if !s.core.Press(core.OCRShortcut) {
			s.RecognizeImage()
		}
	})
}

func (s *Shell) SetCasualShortcut(acc string) error {
	return s.bind(&s.casualShortcut, acc, locales.CasualShortcut(), func() {
		if !s.core.Press(core.CasualShortcut) {
			s.ShowSettingsPage(shared.PageCasual)
		}
	})
}

func (s *Shell) SetEmailShortcut(acc string) error {
	return s.bind(&s.emailShortcut, acc, locales.EmailShortcut(), func() {
		if !s.core.Press(core.EmailShortcut) {
			s.ShowSettingsPage(shared.PageEmail)
		}
	})
}

func (s *Shell) bind(held *string, acc, what string, fn func()) error {
	noteMouseSelecting(s.core.Selecting)
	opts := mygo.GlobalShortcutOptions{Description: what}
	before := *held
	unregister := func(a string) {
		if kit.IsMouseShortcut(a) {
			unregisterMouse(a)
		} else {
			mygo.GlobalShortcut.Unregister(a)
		}
	}
	register := func(a string) error {
		if kit.IsMouseShortcut(a) {
			return registerMouse(a, fn)
		}
		return mygo.GlobalShortcut.RegisterWith(a, opts, fn)
	}
	if before != "" {
		unregister(before)
	}
	if err := register(acc); err != nil {
		if before != "" && register(before) != nil {
			*held = ""
		}
		return err
	}
	*held = acc
	return nil
}
