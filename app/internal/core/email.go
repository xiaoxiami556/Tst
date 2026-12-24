package core

import (
	"context"
	"errors"
	"log"
	"time"

	"tomoru/internal/email"
	"tomoru/internal/models"
	"tomoru/internal/prefs"
)

// EmailEngineID is the engine the email assistant uses: its own MT choice
// when set on the Email page, else a downloaded Qwen3-VL (it follows the
// points far better than a dedicated translation model), else the
// subtitles' engine.
func (c *Core) EmailEngineID() string {
	if chosen := c.Prefs.EmailMT; chosen != "" {
		if e, ok := c.Engine(MT, chosen); ok && c.Usable(e) {
			return e.ID
		}
	}
	for _, id := range []string{"qwen3-vl-8b", "qwen3-vl-4b"} {
		if c.ModelStatus(id).State == models.Ready {
			return id
		}
	}
	return c.InUse(MT)
}

func (c *Core) ComposeEmail(ctx context.Context, r email.Request) (email.Result, error) {
	return c.ComposeEmailStream(ctx, r, nil)
}

// ComposeEmailStream is ComposeEmail reporting the partial reply as it is
// generated, and logging first-token and total time so slow generations can
// be diagnosed from tst.log.
func (c *Core) ComposeEmailStream(ctx context.Context, r email.Request, onPartial func(email.Result)) (email.Result, error) {
	if len(r.Terms) == 0 {
		for _, t := range c.Prefs.EmailTerms {
			r.Terms = append(r.Terms, email.Term{Src: t.Src, Tgt: t.Tgt})
		}
	}
	if r.Context == "" {
		r.Context = c.Prefs.EmailAbout
	}
	engine := c.EmailEngineID()
	asker, release, err := c.emailAsker(ctx, engine)
	if err != nil {
		return email.Result{}, err
	}
	defer release()
	start := time.Now()
	var first time.Duration
	res, err := email.ComposeStream(ctx, asker, r, func(partial email.Result) {
		if first == 0 {
			first = time.Since(start)
		}
		if onPartial != nil {
			onPartial(partial)
		}
	})
	log.Printf("email: engine %s first %s total %s err %v", engine, first.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), err)
	return res, err
}

func (c *Core) emailAsker(ctx context.Context, engine string) (email.Asker, func(), error) {
	release := func() {}
	if tr := c.deps.Translator; tr != nil {
		if asker, ok := tr.(email.Asker); ok {
			return asker, release, nil
		}
	}
	if _, local := models.ByID(engine); local {
		// Claim the on-device model so a picture translation with another
		// model waits instead of switching the server mid-email.
		c.emailMu.Lock()
		if c.ImageService.usesServer() && c.Image.Via != engine {
			c.emailMu.Unlock()
			return nil, release, ErrModelBusy
		}
		c.emailModel = engine
		c.emailMu.Unlock()
		release = func() {
			c.emailMu.Lock()
			c.emailModel = ""
			c.emailMu.Unlock()
		}
	}
	ready, _, err := c.EngineService.translator(engine, c.Prefs.Endpoints, c.Prefs.MTAPIs, true)
	if err != nil {
		release()
		return nil, func() {}, err
	}
	tr, err := ready(ctx)
	if err != nil {
		release()
		return nil, func() {}, err
	}
	asker, ok := tr.(email.Asker)
	if !ok {
		release()
		return nil, func() {}, errors.New("email: the chosen engine cannot write email")
	}
	return asker, release, nil
}

// SetEmailEngine sets the email assistant's own engine; "" follows the
// automatic choice (downloaded Qwen3-VL, else the subtitles' engine).
func (c *Core) SetEmailEngine(engine string) {
	if _, ok := c.Engine(MT, engine); engine != "" && !ok {
		return
	}
	if c.Prefs.EmailMT == engine {
		return
	}
	c.Prefs.EmailMT = engine
	c.settingsChanged()
}

func (c *Core) SetEmailAbout(about string) {
	if c.Prefs.EmailAbout == about {
		return
	}
	c.Prefs.EmailAbout = about
	c.settingsChanged()
}

func (c *Core) AddEmailTerm(t prefs.EmailTerm) {
	if t.Src == "" || t.Tgt == "" {
		return
	}
	for i, other := range c.Prefs.EmailTerms {
		if other.Src == t.Src {
			c.Prefs.EmailTerms[i] = t
			c.settingsChanged()
			return
		}
	}
	c.Prefs.EmailTerms = append(c.Prefs.EmailTerms, t)
	c.settingsChanged()
}

func (c *Core) UpdateEmailTerm(i int, t prefs.EmailTerm) {
	if i < 0 || i >= len(c.Prefs.EmailTerms) || c.Prefs.EmailTerms[i] == t {
		return
	}
	c.Prefs.EmailTerms[i] = t
	c.settingsChanged()
}

func (c *Core) DeleteEmailTerm(i int) func() {
	if i < 0 || i >= len(c.Prefs.EmailTerms) {
		return func() {}
	}
	t := c.Prefs.EmailTerms[i]
	c.Prefs.EmailTerms = append(c.Prefs.EmailTerms[:i], c.Prefs.EmailTerms[i+1:]...)
	c.settingsChanged()
	return func() {
		if i > len(c.Prefs.EmailTerms) {
			i = len(c.Prefs.EmailTerms)
		}
		c.Prefs.EmailTerms = append(c.Prefs.EmailTerms, prefs.EmailTerm{})
		copy(c.Prefs.EmailTerms[i+1:], c.Prefs.EmailTerms[i:])
		c.Prefs.EmailTerms[i] = t
		c.settingsChanged()
	}
}

// BackTranslateEmailStream translates a generated email back into language
// (an English name like "Simplified Chinese") with the same engine that
// wrote it, streaming the partial text, so the user can check the English
// against their points.
func (c *Core) BackTranslateEmailStream(ctx context.Context, r email.Result, language string, onPartial func(string)) (string, error) {
	engine := c.EmailEngineID()
	asker, release, err := c.emailAsker(ctx, engine)
	if err != nil {
		return "", err
	}
	defer release()
	start := time.Now()
	out, err := email.BackTranslate(ctx, asker, r, language, onPartial)
	log.Printf("email back-translate: engine %s total %s err %v", engine, time.Since(start).Round(time.Millisecond), err)
	return out, err
}
