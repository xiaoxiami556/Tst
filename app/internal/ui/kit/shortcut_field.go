package kit

import (
	"slices"

	"github.com/egoist/mygo/ui"
	"tomoru/locales"
)

type ShortcutRecorder struct {
	recording bool
	wantFocus bool
	err       string
}

// setRecording keeps the global mouse-shortcut pause in step with
// this field, however recording ends.
func (r *ShortcutRecorder) setRecording(on bool) {
	if r.recording == on {
		return
	}
	r.recording = on
	if on {
		recordingStarted()
	} else {
		recordingStopped()
	}
}

func ShortcutField(c *ui.Context, acc string, others []string, label string, register func(string) error, changed func(string), r *ShortcutRecorder) {
	t := c.Theme()
	ui.Column(c).Grow(1).Gap(Space(1)).Children(func() {
		border := t.Border
		if r.recording {
			border = t.Accent
		}
		b := ui.ButtonBase(c).Label(label).Tooltip(locales.ShortcutChange()).Row().AlignItems(ui.Center).Justify(ui.Center).MinHeight(36).Padding(0, Space(3)).
			Radius(RadiusField).Border(1, border).Background(t.Surface).AlignSelf(ui.Stretch).Children(func() {
			if r.recording {
				ui.Text(c, locales.ShortcutRecording()).FontSize(TextCaption).TextColor(Colors(c).InkMuted).Padding(0, 4)
			} else {
				KeyCaps(c, acc)
			}
		}).HandleInput(func(ev ui.InputEvent) bool {
			if !r.recording {
				return false
			}
			if ev.Kind == ui.InputPointerDown || ev.Kind == ui.InputPointerUp {
				// A modifier+mouse-button shortcut, recorded on the press;
				// the release is swallowed so it cannot toggle recording.
				if ev.Kind == ui.InputPointerDown && ev.Button == 0 {
					r.err = locales.ShortcutMouseButtonUnsupported()
				}
				if ev.Kind == ui.InputPointerDown && (ev.Button == 1 || ev.Button == 2) {
					keys, ok := MouseAccelerator(ev.Mods, ev.Button)
					if !ok {
						r.err = locales.ShortcutMouseNeedsModifier()
						return true
					}
					r.setRecording(false)
					r.err = ""
					switch {
					case slices.Contains(others, keys):
						r.err = locales.ShortcutDuplicate(ShortcutText(keys))
					case register(keys) != nil:
						r.err = locales.ShortcutTaken(ShortcutText(keys))
					default:
						changed(keys)
					}
				}
				return true
			}
			if ev.Kind != ui.InputKeyDown {
				return false
			}
			key := ev.PhysicalKey
			if key == ui.KeyUnknown {
				key = ev.Key
			}
			switch {
			case key == ui.KeyEscape && ev.Mods == 0:
				r.setRecording(false)
				r.err = ""
			case key == ui.KeyTab && ev.Mods&^ui.Shift == 0:
				return false
			case !ShortcutKey(key):
			default:
				keys, ok := Accelerator(ev.Mods, key)
				if !ok {
					r.err = locales.ShortcutNeedsModifier()
					if !macKeys {
						r.err = locales.ShortcutNeedsModifierWin()
					}
					return true
				}
				r.setRecording(false)
				r.err = ""
				// The same keys again still register: if registering them
				// failed before (taken then, free now), re-recording them
				// is how the user recovers, and registering is idempotent.
				switch {
				case slices.Contains(others, keys):
					r.err = locales.ShortcutDuplicate(ShortcutText(keys))
				case register(keys) != nil:
					r.err = locales.ShortcutTaken(ShortcutText(keys))
				default:
					changed(keys)
				}
			}
			return true
		})
		switch {
		case b.Clicked():
			r.setRecording(!r.recording)
			r.wantFocus, r.err = r.recording, ""
		case r.recording && r.wantFocus:
			r.wantFocus = false
		case r.recording && !b.Focused():
			r.setRecording(false)
		}
		if r.recording && r.wantFocus {
			b.Focus()
		}
		if r.err != "" {
			Warning(c, r.err)
		}
	})
}
