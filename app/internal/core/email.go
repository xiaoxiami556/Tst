package core

import (
	"context"
	"errors"

	"tomoru/internal/email"
	"tomoru/internal/models"
	"tomoru/internal/scene"
)

// EmailEngineID is the engine the email scene uses: its own MT choice when
// set, else the subtitles' engine.
func (c *Core) EmailEngineID() string { return c.SceneActive(scene.EmailID, MT) }

func (c *Core) ComposeEmail(ctx context.Context, r email.Request) (email.Result, error) {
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
	if tr := c.deps.Translator; tr != nil {
		if asker, ok := tr.(email.Asker); ok {
			return email.Compose(ctx, asker, r)
		}
	}
	if _, local := models.ByID(engine); local {
		// Claim the on-device model so a picture translation with another
		// model waits instead of switching the server mid-email.
		c.emailMu.Lock()
		if c.ImageService.usesServer() && c.Image.Via != engine {
			c.emailMu.Unlock()
			return email.Result{}, ErrModelBusy
		}
		c.emailModel = engine
		c.emailMu.Unlock()
		defer func() {
			c.emailMu.Lock()
			c.emailModel = ""
			c.emailMu.Unlock()
		}()
	}
	ready, _, err := c.EngineService.translator(engine, c.Prefs.Endpoints, c.Prefs.MTAPIs, true)
	if err != nil {
		return email.Result{}, err
	}
	tr, err := ready(ctx)
	if err != nil {
		return email.Result{}, err
	}
	asker, ok := tr.(email.Asker)
	if !ok {
		return email.Result{}, errors.New("email: the chosen engine cannot write email")
	}
	return email.Compose(ctx, asker, r)
}
