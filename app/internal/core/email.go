package core

import (
	"context"
	"errors"

	"tomoru/internal/email"
)

func (c *Core) ComposeEmail(ctx context.Context, r email.Request) (email.Result, error) {
	if tr := c.deps.Translator; tr != nil {
		if asker, ok := tr.(email.Asker); ok {
			return email.Compose(ctx, asker, r)
		}
	}
	ready, _, err := c.EngineService.translator(c.Prefs.MT, c.Prefs.Endpoints, c.Prefs.MTAPIs, true)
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
