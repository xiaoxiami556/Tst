// Package backtranslate renders generated English back into the user's
// language, word for word, so they can check it still says what they
// meant. Shared by the email assistant and casual translation.
package backtranslate

import (
	"context"
	"errors"
	"fmt"
	"strings"
)

type Asker interface {
	Chat(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// StreamAsker is an Asker that reports the reply as it is generated.
type StreamAsker interface {
	Asker
	ChatStream(ctx context.Context, system, user string, maxTokens int, onDelta func(string)) (string, error)
}

// Stream translates text (kind names what it is, e.g. "an English email"
// or "a casual English chat message or comment") back into language, an
// English name like "Simplified Chinese". The translation is literal on
// purpose: polishing would hide exactly the drift the user is checking
// for. Partial text is reported as it arrives when the engine streams.
func Stream(ctx context.Context, asker Asker, text, language, kind string, onPartial func(string)) (string, error) {
	if asker == nil {
		return "", errors.New("backtranslate: no engine chosen")
	}
	text = strings.TrimSpace(text)
	if text == "" {
		return "", errors.New("backtranslate: nothing to translate back")
	}
	if language == "" {
		language = "Simplified Chinese"
	}
	system := fmt.Sprintf("You translate %s into %s for checking. Translate literally, sentence by sentence: do not polish, summarize, add or drop anything, and keep the paragraphs, greeting, sign-off, tone, slang, emoji, numbers, dates and names as they are. "+
		"If a sentence is awkward or ambiguous in English, keep that awkwardness visible in the translation instead of fixing it. Output only the translation, no explanation.", kind, language)
	user := "【英文原文】\n" + text + "\n\n请逐字直译成" + language + "，不要润色、增删或解释，保留语气和别扭之处，只输出译文。"
	if sa, ok := asker.(StreamAsker); ok && onPartial != nil {
		var b strings.Builder
		out, err := sa.ChatStream(ctx, system, user, 1200, func(delta string) {
			b.WriteString(delta)
			onPartial(b.String())
		})
		return strings.TrimSpace(out), err
	}
	out, err := asker.Chat(ctx, system, user, 1200)
	return strings.TrimSpace(out), err
}
