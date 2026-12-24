package settings

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/email"
	"tomoru/internal/ui/assets"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

type emailEdit struct {
	points, original, signature string
	tone                        int
	subject                     bool
	running                     bool
	result                      email.Result
	hasResult                   bool
	err                         string
	copied                      string
	copiedAt                    time.Time
	run                         int
	cancel                      context.CancelFunc

	// compose and launch/post are seams for tests; nil means the real
	// Core.ComposeEmailStream on a goroutine, completing on the main thread.
	compose func(context.Context, email.Request, func(email.Result)) (email.Result, error)
	launch  func(func())
	post    func(func())
}

func emailTone(i int) email.Tone {
	return []email.Tone{email.Formal, email.Friendly, email.Concise}[min(max(i, 0), 2)]
}

func (d *emailEdit) request() email.Request {
	return email.Request{Points: d.points, Original: d.original, Tone: emailTone(d.tone),
		Subject: d.subject, Signature: d.signature}
}

// emailDestination says where the points and original go: the engine chosen
// for translation (Prefs.MT), never a silent fallback.
func emailDestination(k *core.Core) (text string, local, ok bool) {
	e, found := k.Engine(core.MT, k.EmailEngineID())
	if !found {
		return locales.EmailNoEngine(), false, false
	}
	name := shared.EngineName(e)
	switch e.Source() {
	case core.SourceLocal:
		return locales.EmailLocal(name), true, true
	case core.SourceUserAPI:
		return locales.EmailEndpoint(name), false, true
	}
	return locales.EmailCloud(name), false, true
}

func (s *Settings) startEmail() {
	d := &s.email
	if strings.TrimSpace(d.points) == "" {
		d.err = locales.EmailNeedPoints()
		return
	}
	if _, _, ok := emailDestination(s.core); !ok {
		d.err = locales.EmailNoEngine()
		return
	}
	if d.cancel != nil {
		d.cancel()
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.cancel, d.running, d.err, d.copied = cancel, true, "", ""
	d.run++
	run, req := d.run, d.request()
	compose := d.compose
	if compose == nil {
		compose = s.core.ComposeEmailStream
	}
	launch, post := d.launch, d.post
	if launch == nil {
		launch = func(fn func()) { go fn() }
	}
	if post == nil {
		post = mygo.RunOnMain
	}
	launch(func() {
		res, err := compose(ctx, req, func(partial email.Result) {
			post(func() {
				if d.run == run && d.running {
					d.result, d.hasResult = partial, true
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
					d.err = locales.EmailFailed(err.Error())
				}
				return
			}
			d.result, d.hasResult = res, true
		})
	})
}

func (s *Settings) cancelEmail() {
	d := &s.email
	d.run++
	if d.cancel != nil {
		d.cancel()
		d.cancel = nil
	}
	d.running = false
}

func (s *Settings) emailPage(c *ui.Context) {
	k := s.core
	p := kit.Colors(c)
	ui.Column(c).Gap(kit.Space(4)).Children(func() {
		ui.Row(c).Gap(kit.Space(4)).AlignItems(ui.Start).Children(func() {
			ui.Column(c).Gap(kit.Space(1)).Grow(1).MinWidth(0).Children(func() {
				ui.Text(c, locales.TabEmail()).FontSize(kit.TextDisplay).FontWeight(kit.WeightHeavy).TextColor(p.Ink)
				kit.Caption(c, locales.EmailIntro())
			})
			ui.Column(c).Gap(kit.Space(1)).Width(kit.Space(52)).Shrink(0).Children(func() {
				kit.Caption(c, locales.EmailShortcut())
				shared.ShortcutField(c, k, s.nav, core.EmailShortcut, locales.EmailShortcut(), &s.emailKeys)
			})
		})
		s.emailForm(c)
	})
}

// emailForm is the compose form, shown on the Email page and inside the
// English-email scene.
func (s *Settings) emailForm(c *ui.Context) {
	k, d := s.core, &s.email
	p := kit.Colors(c)
	dest, local, engineOK := emailDestination(k)
	label := func(s string) {
		ui.Text(c, s).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink)
	}
	ui.Column(c).Gap(kit.Space(4)).Children(func() {
		kit.Card(c).Children(func() {
			icon, ok := assets.Cloud, false
			if local {
				icon, ok = assets.Lock, true
			}
			kit.ResultMark(c, icon, dest, ok)
			label(locales.EmailPoints())
			kit.TextBox(c, &d.points).Placeholder(locales.EmailPointsHint()).Label(locales.EmailPoints()).Height(96).MinHeight(kit.Space(16))
			label(locales.EmailOriginal())
			kit.TextBox(c, &d.original).Placeholder(locales.EmailOriginalHint()).Label(locales.EmailOriginal()).Height(80).MinHeight(kit.Space(14))
			ui.Row(c).Gap(kit.Space(5)).AlignItems(ui.Center).Wrap().Children(func() {
				ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
					label(locales.EmailTone())
					kit.Segmented(c, &d.tone, locales.EmailToneFormal(), locales.EmailToneFriendly(), locales.EmailToneConcise()).Label(locales.EmailTone())
				})
				ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
					label(locales.EmailIncludeSubject())
					kit.Switch(c, &d.subject, locales.EmailIncludeSubject())
				})
			})
			label(locales.EmailSignature())
			kit.TextBox(c, &d.signature).Placeholder(locales.EmailSignatureHint()).Label(locales.EmailSignature()).Height(56).MinHeight(kit.Space(12))
			ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
				text := locales.EmailGenerate()
				if d.hasResult {
					text = locales.EmailRegenerate()
				}
				if kit.Off(c, kit.Button(c, kit.Primary, kit.Small, assets.Sparkles, text), d.running || !engineOK).Clicked() {
					s.startEmail()
				}
				if d.running {
					kit.Waiting(c, locales.EmailGenerating())
					if kit.Button(c, kit.Plain, kit.Small, assets.Close, locales.Cancel()).Clicked() {
						s.cancelEmail()
					}
				}
			})
			if d.err != "" {
				kit.Warning(c, d.err)
			}
		})
		if d.hasResult {
			kit.Card(c).Children(func() {
				if d.result.Subject != "" {
					label(locales.EmailSubject())
					ui.Text(c, d.result.Subject).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink).Selectable()
				}
				label(locales.EmailBody())
				ui.Text(c, d.result.Body).FontSize(kit.TextBody).TextColor(p.Ink).Selectable()
				ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
					s.copyButton(c, "email", locales.EmailCopy(), d.result.Text())
					s.copyButton(c, "body", locales.EmailCopyBody(), d.result.Body)
				})
			})
		}
	})
}

func (s *Settings) copyButton(c *ui.Context, what, text, value string) {
	d := &s.email
	label, icon := text, assets.Copy
	if d.copied == what {
		if left := d.copiedAt.Add(1500 * time.Millisecond).Sub(c.Now()); left > 0 {
			label, icon = locales.Copied(), assets.Check
			c.After(left)
		}
	}
	if kit.Button(c, kit.Plain, kit.Small, icon, label).Clicked() {
		c.Services().WriteClipboard(value)
		d.copied, d.copiedAt = what, c.Now()
	}
}
