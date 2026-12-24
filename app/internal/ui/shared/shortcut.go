package shared

import (
	"github.com/egoist/mygo/ui"
	"tomoru/internal/core"
	"tomoru/internal/prefs"
	"tomoru/internal/ui/kit"
)

func held(k *core.Core, nav Nav, which core.Shortcut) (acc string, others []string, register func(string) error) {
	p := k.Preferences()
	switch which {
	case core.PictureShortcut:
		return p.ImageShortcut, []string{p.Shortcut, p.EmailShortcut, p.OCRShortcut}, nav.SetImageShortcut
	case core.EmailShortcut:
		return p.EmailShortcut, []string{p.Shortcut, p.ImageShortcut, p.OCRShortcut}, nav.SetEmailShortcut
	case core.OCRShortcut:
		return p.OCRShortcut, []string{p.Shortcut, p.ImageShortcut, p.EmailShortcut}, nav.SetOCRShortcut
	}
	return p.Shortcut, []string{p.ImageShortcut, p.EmailShortcut, p.OCRShortcut}, nav.SetShortcut
}

type ShortcutRecorder = kit.ShortcutRecorder

func ShortcutField(c *ui.Context, k *core.Core, nav Nav, which core.Shortcut, label string, r *ShortcutRecorder) {
	acc, others, register := held(k, nav, which)
	kit.ShortcutField(c, acc, others, label, register, func(keys string) {
		k.UpdatePrefs(func(p *prefs.Prefs) {
			switch which {
			case core.PictureShortcut:
				p.ImageShortcut = keys
			case core.EmailShortcut:
				p.EmailShortcut = keys
			case core.OCRShortcut:
				p.OCRShortcut = keys
			default:
				p.Shortcut = keys
			}
		})
	}, r)
}
