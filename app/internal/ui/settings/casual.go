package settings

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

// casualEdit is the casual-translation page: Chinese in, chat-style
// English out. Deliberately simpler than the email assistant.
type casualEdit struct {
	input string
	// outputInput is the input output was translated from; editing the
	// input past it makes the back-translation stale.
	outputInput string
	output      string
	// unverified lists numbers in output that appear nowhere in the
	// input and survived the guard's retry; shown as a warning.
	unverified []string
	running    bool
	err        string
	copied     string
	copyAt     time.Time
	run        int
	cancel     context.CancelFunc

	// Back-translation of the English, for checking it against the
	// input. Cleared on retranslate, clear, and input edits.
	back        string
	backRunning bool
	backErr     string
	backRun     int
	backCancel  context.CancelFunc

	// translate and launch/post are seams for tests; nil means the real
	// Core.CasualTranslateStream on a goroutine, completing on the main
	// thread.
	translate func(context.Context, string, func(string)) (string, []string, error)
	backFn    func(context.Context, string, string, func(string)) (string, error)
	launch    func(func())
	post      func(func())
}

// casualDestination says where the text goes: the email assistant's
// engine choice, never a silent fallback.
func casualDestination(k *core.Core) (text string, local, ok bool) {
	e, found := k.Engine(core.MT, k.EmailEngineID())
	if !found {
		return locales.EmailNoEngine(), false, false
	}
	name := shared.EngineName(e)
	switch e.Source() {
	case core.SourceLocal:
		return locales.CasualLocal(name), true, true
	case core.SourceUserAPI:
		return locales.CasualEndpoint(name), false, true
	}
	return locales.CasualCloud(name), false, true
}

func (s *Settings) startCasual() {
	d := &s.casual
	if strings.TrimSpace(d.input) == "" {
		d.err = locales.CasualNeedText()
		return
	}
	if _, _, ok := casualDestination(s.core); !ok {
		d.err = locales.EmailNoEngine()
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel, d.running, d.err, d.copied, d.unverified = cancel, true, "", "", nil
	s.clearCasualBack()
	d.run++
	run, input := d.run, d.input
	d.outputInput = input
	translate := d.translate
	if translate == nil {
		translate = s.core.CasualTranslateStream
	}
	launch, post := d.launch, d.post
	if launch == nil {
		launch = func(fn func()) { go fn() }
	}
	if post == nil {
		post = mygo.RunOnMain
	}
	launch(func() {
		out, unverified, err := translate(ctx, input, func(partial string) {
			post(func() {
				if d.run == run && d.running {
					d.output = partial
				}
			})
		})
		post(func() {
			if d.run != run {
				return
			}
			d.running, d.cancel = false, nil
			if err != nil {
				if ctx.Err() == nil {
					d.err = locales.CasualFailed(err.Error())
				}
				return
			}
			d.output, d.unverified = out, unverified
		})
	})
}

func (s *Settings) cancelCasual() {
	d := &s.casual
	d.run++
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.running = false
}

func (s *Settings) clearCasual() {
	s.cancelCasual()
	s.clearCasualBack()
	d := &s.casual
	d.input, d.outputInput, d.output, d.err, d.copied, d.unverified = "", "", "", "", "", nil
}

func (s *Settings) clearCasualBack() {
	d := &s.casual
	d.backRun++
	if d.backCancel != nil {
		d.backCancel()
		d.backCancel = nil
	}
	d.back, d.backErr, d.backRunning = "", "", false
	if d.copied == "back" {
		d.copied = ""
	}
}

// startCasualBack back-translates the English with the same engine,
// literally, so drift from the input stays visible.
func (s *Settings) startCasualBack() {
	d := &s.casual
	if d.output == "" || d.running || d.input != d.outputInput {
		return
	}
	s.clearCasualBack()
	ctx, cancel := context.WithCancel(context.Background())
	d.backCancel, d.backRunning = cancel, true
	d.backRun++
	run, english := d.backRun, d.output
	back := d.backFn
	if back == nil {
		back = s.core.BackTranslateCasualStream
	}
	launch, post := d.launch, d.post
	if launch == nil {
		launch = func(fn func()) { go fn() }
	}
	if post == nil {
		post = mygo.RunOnMain
	}
	launch(func() {
		out, err := back(ctx, english, backLanguage(), func(partial string) {
			post(func() {
				if d.backRun == run && d.backRunning {
					d.back = partial
				}
			})
		})
		post(func() {
			if d.backRun != run {
				return
			}
			d.backRunning, d.backCancel = false, nil
			if err != nil {
				if ctx.Err() == nil {
					d.backErr = locales.CasualBackFailed(err.Error())
				}
				return
			}
			d.back = out
		})
	})
}

func (s *Settings) casualPage(c *ui.Context) {
	k, d := s.core, &s.casual
	p := kit.Colors(c)
	if d.output != "" && d.input != d.outputInput && (d.back != "" || d.backRunning || d.backErr != "") {
		s.clearCasualBack()
	}
	if c.Shortcut(ui.Ctrl, ui.KeyEnter) && !d.running {
		s.startCasual()
	}
	dest, local, engineOK := casualDestination(k)
	label := func(text string) {
		ui.Text(c, text).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink)
	}
	ui.Column(c).Gap(kit.Space(4)).Children(func() {
		ui.Row(c).Gap(kit.Space(4)).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(kit.Space(1)).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, locales.TabCasual()).FontSize(kit.TextDisplay).FontWeight(kit.WeightHeavy).TextColor(p.Ink)
				kit.Caption(c, locales.CasualIntro())
			})
			ui.Column(c).Gap(kit.Space(1)).Width(kit.Space(52)).Shrink(0).Children(func() {
				kit.Caption(c, locales.CasualShortcut())
				shared.ShortcutField(c, k, s.nav, core.CasualShortcut, locales.CasualShortcut(), &s.casualKeys)
			})
		})
		kit.Card(c).Children(func() {
			icon, ok := assets.Cloud, false
			if local {
				icon, ok = assets.Lock, true
			}
			kit.ResultMark(c, icon, dest, ok)
			label(locales.CasualInput())
			kit.TextBox(c, &d.input).Placeholder(locales.CasualInputHint()).Label(locales.CasualInput()).Height(96).MinHeight(kit.Space(16))
			ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
				if kit.Off(c, kit.Button(c, kit.Primary, kit.Small, assets.Sparkles, locales.CasualTranslate()), d.running || !engineOK).Clicked() {
					s.startCasual()
				}
				if kit.Button(c, kit.Plain, kit.Small, assets.Close, locales.CasualClear()).Clicked() {
					s.clearCasual()
				}
				if d.running {
					kit.Waiting(c, locales.CasualTranslating())
					if kit.Button(c, kit.Plain, kit.Small, assets.Close, locales.Cancel()).Clicked() {
						s.cancelCasual()
					}
				}
			})
			if d.err != "" {
				kit.Warning(c, d.err)
			}
		})
		if d.output != "" {
			kit.Card(c).Children(func() {
				label(locales.CasualOutput())
				ui.Text(c, d.output).FontSize(kit.TextBody).TextColor(p.Ink).Selectable()
				if !d.running && len(d.unverified) > 0 && d.input == d.outputInput {
					kit.Warning(c, locales.CasualUnverifiedNumbers(strings.Join(d.unverified, ", ")))
				}
				ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Wrap().Children(func() {
					s.casualCopyButton(c, "output", locales.CasualCopy(), d.output)
					stale := d.input != d.outputInput
					if kit.Off(c, kit.Button(c, kit.Plain, kit.Small, assets.Sparkles, locales.CasualBack()), d.running || d.backRunning || stale).Clicked() {
						s.startCasualBack()
					}
					if d.backRunning {
						kit.Waiting(c, locales.CasualBackRunning())
						if kit.Button(c, kit.Plain, kit.Small, assets.Close, locales.Cancel()).Clicked() {
							s.clearCasualBack()
						}
					}
				})
				if d.backErr != "" {
					kit.Warning(c, d.backErr)
				}
				if d.back != "" {
					label(locales.CasualBackLabel())
					kit.Caption(c, locales.CasualBackHint())
					ui.Text(c, d.back).FontSize(kit.TextBody).TextColor(p.Ink).Selectable()
					s.casualCopyButton(c, "back", locales.CasualBackCopy(), d.back)
				}
			})
		}
	})
}

func (s *Settings) casualCopyButton(c *ui.Context, what, text, value string) {
	d := &s.casual
	label, icon := text, assets.Copy
	if d.copied == what {
		if left := d.copyAt.Add(1500 * time.Millisecond).Sub(c.Now()); left > 0 {
			label, icon = locales.Copied(), assets.Check
			c.After(left)
		}
	}
	if kit.Button(c, kit.Plain, kit.Small, icon, label).Clicked() {
		c.Services().WriteClipboard(value)
		d.copied, d.copyAt = what, c.Now()
	}
}
