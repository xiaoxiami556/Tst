package core

import (
	"context"
	"log"
	"time"

	"tomoru/internal/casual"
)

// CasualTranslateStream turns Chinese into casual English for chat and
// comments, streaming the partial text. It uses the email assistant's
// engine choice (automatic: a downloaded Qwen3-VL first) and claims the
// on-device model the same way, so it never switches the server out from
// under subtitles or a picture translation.
func (c *Core) CasualTranslateStream(ctx context.Context, text string, onPartial func(string)) (string, error) {
	engine := c.EmailEngineID()
	asker, release, err := c.emailAsker(ctx, engine)
	if err != nil {
		return "", err
	}
	defer release()
	start := time.Now()
	var first time.Duration
	out, err := casual.TranslateStream(ctx, asker, text, func(partial string) {
		if first == 0 {
			first = time.Since(start)
		}
		if onPartial != nil {
			onPartial(partial)
		}
	})
	log.Printf("casual: engine %s first %s total %s err %v", engine, first.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), err)
	return out, err
}
