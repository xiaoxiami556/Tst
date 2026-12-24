package core

import (
	"context"
	"errors"
	"log"
	"time"

	"tomoru/internal/email"
	"tomoru/internal/models"
	"tomoru/internal/scene"
)

// EmailEngineID is the engine the email scene uses: its own MT choice when
// set, else a downloaded Qwen3-VL (it follows the points far better than a
// dedicated translation model), else the subtitles' engine.
func (c *Core) EmailEngineID() string {
	if chosen := c.SceneEngine(scene.EmailID, MT); chosen != "" {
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
	if sc, ok := c.sceneByID(scene.EmailID); ok {
		if len(r.Terms) == 0 {
			for _, t := range sc.Terms {
				r.Terms = append(r.Terms, email.Term{Src: t.Src, Tgt: t.Tgt})
			}
		}
		if r.Context == "" {
			r.Context = sc.About
		}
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
