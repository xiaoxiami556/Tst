package settings

import (
	"context"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/i18n"
	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/email"
	"tomoru/internal/lang"
	"tomoru/internal/prefs"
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
	// resultFor is the points/original/signature the result was
	// generated from; editing any of them makes its unverified-number
	// warning stale, so the warning hides until regenerated.
	resultFor string
	err       string
	copied    string
	copiedAt  time.Time
	run       int
	cancel    context.CancelFunc

	// Back-translation of the generated email, for checking it against
	// the points. Cleared whenever a new email is generated.
	back        string
	backRunning bool
	backErr     string
	backRun     int
	backCancel  context.CancelFunc

	// Draft glossary term being added on the Email page.
	termSrc, termTgt string
	addingTerm       bool

	// compose and launch/post are seams for tests; nil means the real
	// Core.ComposeEmailStream on a goroutine, completing on the main thread.
	compose func(context.Context, email.Request, func(email.Result)) (email.Result, error)
	backFn  func(context.Context, email.Result, string, func(string)) (string, error)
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
	s.clearBack()
	d.run++
	run, req := d.run, d.request()
	d.resultFor = emailResultKey(req)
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

// emailResultKey identifies the inputs a result was generated from.
func emailResultKey(r email.Request) string {
	return r.Points + "\x00" + r.Original + "\x00" + r.Signature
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

func (s *Settings) clearBack() {
	d := &s.email
	d.backRun++
	if d.backCancel != nil {
		d.backCancel()
		d.backCancel = nil
	}
	d.back, d.backErr, d.backRunning = "", "", false
}

// backLanguage is the language the generated email is translated back
// into: the interface language, named in English for the prompt.
func backLanguage() string {
	switch lang.Of(i18n.Locale()) {
	case "zh":
		return "Simplified Chinese"
	case "zh-Hant":
		return "Traditional Chinese"
	case "ja":
		return "Japanese"
	case "ko":
		return "Korean"
	}
	return "Simplified Chinese"
}

func (s *Settings) startBack() {
	d := &s.email
	if !d.hasResult || d.running {
		return
	}
	s.clearBack()
	ctx, cancel := context.WithCancel(context.Background())
	d.backCancel, d.backRunning = cancel, true
	d.backRun++
	run, res := d.backRun, d.result
	back := d.backFn
	if back == nil {
		back = s.core.BackTranslateEmailStream
	}
	launch, post := d.launch, d.post
	if launch == nil {
		launch = func(fn func()) { go fn() }
	}
	if post == nil {
		post = mygo.RunOnMain
	}
	launch(func() {
		out, err := back(ctx, res, backLanguage(), func(partial string) {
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
					d.backErr = locales.EmailBackFailed(err.Error())
				}
				return
			}
			d.back = out
		})
	})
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
		s.emailSettings(c)
	})
}

// emailForm is the compose form on the Email page.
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
				if !d.running && len(d.result.UnverifiedNumbers) > 0 && d.resultFor == emailResultKey(d.request()) {
					kit.Warning(c, locales.EmailUnverifiedNumbers(strings.Join(d.result.UnverifiedNumbers, ", ")))
				}
				ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Wrap().Children(func() {
					s.copyButton(c, "email", locales.EmailCopy(), d.result.Text())
					s.copyButton(c, "body", locales.EmailCopyBody(), d.result.Body)
					if kit.Off(c, kit.Button(c, kit.Plain, kit.Small, assets.Sparkles, locales.EmailBack()), d.running || d.backRunning).Clicked() {
						s.startBack()
					}
					if d.backRunning {
						kit.Waiting(c, locales.EmailBackRunning())
						if kit.Button(c, kit.Plain, kit.Small, assets.Close, locales.Cancel()).Clicked() {
							s.clearBack()
						}
					}
				})
				if d.backErr != "" {
					kit.Warning(c, d.backErr)
				}
				if d.back != "" {
					label(locales.EmailBackLabel())
					kit.Caption(c, locales.EmailBackHint())
					ui.Text(c, d.back).FontSize(kit.TextBody).TextColor(p.Ink).Selectable()
					s.copyButton(c, "back", locales.EmailBackCopy(), d.back)
				}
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

// emailSettings is the email assistant's own engine, context note and
// glossary — what the old English-email scene held, now on the Email page.
func (s *Settings) emailSettings(c *ui.Context) {
	k, d := s.core, &s.email
	p := kit.Colors(c)
	label := func(text string) {
		ui.Text(c, text).FontSize(kit.TextBody).FontWeight(kit.WeightBold).TextColor(p.Ink)
	}
	kit.Card(c).Children(func() {
		label(locales.EmailEngine())
		chosen := k.Preferences().EmailMT
		name := func(engine string) string {
			e, ok := k.Engine(core.MT, engine)
			if !ok {
				e.ID = engine
			}
			return shared.EngineName(e)
		}
		auto := locales.SceneEngineDefault(name(k.EmailEngineID()))
		value := auto
		if chosen != "" && chosen == k.EmailEngineID() {
			value = name(chosen)
		}
		kit.Picker(c, value, func(m *ui.Menu) {
			if m.Item(auto).Checked(chosen == "").Chosen() && chosen != "" {
				k.SetEmailEngine("")
			}
			m.Separator()
			for _, e := range k.UsableEngines(core.MT) {
				if m.Item(shared.EngineName(e)).Checked(e.ID == chosen).Chosen() && e.ID != chosen {
					k.SetEmailEngine(e.ID)
				}
			}
		}).Label(locales.EmailEngine())
		if chosen != "" && chosen != k.EmailEngineID() {
			kit.Caption(c, locales.SceneEngineUnavailable(name(chosen)))
		}
		label(locales.EmailAbout())
		about := k.Preferences().EmailAbout
		kit.TextBox(c.Key("email-about"), &about).Placeholder(locales.EmailAboutHint()).Label(locales.EmailAbout()).Height(56).MinHeight(kit.Space(12))
		if about != k.Preferences().EmailAbout {
			k.SetEmailAbout(about)
		}
		ui.Row(c).Gap(kit.Space(3)).AlignItems(ui.Center).Children(func() {
			label(locales.Glossary())
			if kit.IconButton(c, kit.Plain, kit.Small, assets.Plus, locales.NewTerm()).Clicked() {
				d.addingTerm = true
			}
		})
		kit.Caption(c, locales.EmailGlossaryHint())
		terms := k.Preferences().EmailTerms
		for i := range terms {
			term := terms[i]
			ui.Row(c.Key(term.Src)).Gap(kit.Space(2)).AlignItems(ui.Center).Children(func() {
				src, tgt := term.Src, term.Tgt
				kit.CellInput(c.Key("email-term-src-"+term.Src), &src).Label(locales.TermSrc()).FontWeight(kit.WeightBold).Grow(1)
				kit.CellInput(c.Key("email-term-tgt-"+term.Src), &tgt).Label(locales.TermTgt()).Grow(1)
				if src != term.Src || tgt != term.Tgt {
					k.UpdateEmailTerm(i, prefs.EmailTerm{Src: src, Tgt: tgt})
				}
				if kit.DeleteButton(c.Key("email-term-del-"+term.Src), kit.Small, locales.Delete()).Clicked() {
					s.afterFrame(func() {
						c.ToastAction(locales.DeletedItem(term.Src), locales.Undo(), k.DeleteEmailTerm(i))
					})
				}
			})
		}
		if d.addingTerm {
			ui.Row(c).Gap(kit.Space(2)).AlignItems(ui.Center).Children(func() {
				kit.CellInput(c.Key("email-new-src"), &d.termSrc).Placeholder(locales.TermSrc()).Label(locales.TermSrc()).FontWeight(kit.WeightBold).Grow(1).AutoFocus()
				kit.CellInput(c.Key("email-new-tgt"), &d.termTgt).Placeholder(locales.TermTgt()).Label(locales.TermTgt()).Grow(1)
				ok := strings.TrimSpace(d.termSrc) != "" && strings.TrimSpace(d.termTgt) != ""
				if kit.Off(c, kit.IconButton(c, kit.Plain, kit.Small, assets.Check, locales.AddTerm()), !ok).Clicked() && ok {
					k.AddEmailTerm(prefs.EmailTerm{Src: strings.TrimSpace(d.termSrc), Tgt: strings.TrimSpace(d.termTgt)})
					d.termSrc, d.termTgt, d.addingTerm = "", "", false
				}
			})
		}
	})
}
