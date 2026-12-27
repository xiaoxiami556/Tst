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
// The second return value lists numbers in the English that appear
// nowhere in the input and survived the guard's one retry; the UI
// warns about them instead of silently passing them.
func (c *Core) CasualTranslateStream(ctx context.Context, text string, onPartial func(string)) (string, []string, error) {
	engine := c.EmailEngineID()
	asker, release, err := c.emailAsker(ctx, engine)
	if err != nil {
		return "", nil, err
	}
	defer release()
	start := time.Now()
	var first time.Duration
	out, unverified, err := casual.TranslateStream(ctx, asker, text, func(partial string) {
		if first == 0 {
			first = time.Since(start)
		}
		if onPartial != nil {
			onPartial(partial)
		}
	})
	log.Printf("casual: engine %s first %s total %s err %v", engine, first.Round(time.Millisecond), time.Since(start).Round(time.Millisecond), err)
	return out, unverified, err
}

// BackTranslateCasualStream translates the casual English back into
// language (an English name like "Simplified Chinese") with the same
// engine that produced it, streaming the partial text, so the user can
// check it against what they wrote.
func (c *Core) BackTranslateCasualStream(ctx context.Context, english, language string, onPartial func(string)) (string, error) {
	engine := c.EmailEngineID()
	asker, release, err := c.emailAsker(ctx, engine)
	if err != nil {
		return "", err
	}
	defer release()
	start := time.Now()
	out, err := casual.BackTranslate(ctx, asker, english, language, onPartial)
	log.Printf("casual back-translate: engine %s total %s err %v", engine, time.Since(start).Round(time.Millisecond), err)
	return out, err
}
