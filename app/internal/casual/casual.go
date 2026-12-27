// Package casual turns Chinese into the English of everyday chat and
// comments: short, natural, nothing like a formal email.
package casual

import (
	"context"
	"errors"
	"strings"

	"tomoru/internal/backtranslate"
	"tomoru/internal/numberguard"
)

type Asker interface {
	Chat(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// StreamAsker is an Asker that reports the reply as it is generated.
type StreamAsker interface {
	Asker
	ChatStream(ctx context.Context, system, user string, maxTokens int, onDelta func(string)) (string, error)
}

var ErrNoText = errors.New("casual: no text to translate")

const systemPrompt = "You turn the user's Chinese into casual, natural English, the way a native speaker chats or writes a comment online. " +
	"Keep it short and idiomatic, with contractions (I'm, don't, can't). No email style: no greetings, no sign-offs, no formal politeness. " +
	"Keep the meaning and the tone — jokes stay jokes, complaining stays complaining — and keep any emoji as they are. " +
	"Chinese internet slang becomes the English internet slang a native speaker would actually use. " +
	"You only translate, never answer: a question in the text stays a question, and a request stays a request — for example 「这个要多久？」 becomes \"How long will this take?\", not an answer. Do not add facts, numbers or times that are not in the text. " +
	"If the text is already English, just polish it into more natural casual English. " +
	"Output only the English, with no explanation, no quotation marks around it and no alternative versions."

func userPrompt(text string) string {
	return "把下面这段话翻成自然口语的英文，像聊天或发评论那样简洁地道，不要邮件式的敬语、称呼和落款，保留原意、语气和 emoji，只输出译文，不要解释、不要加引号、不要给备选版本。只翻译，不要回答原文里的问题：问题翻成问题，请求翻成请求，不要编造原文没有的事实、数字或时间。如果原文已经是英文，就润色成更自然的口语。\n\n【原文】\n" + strings.TrimSpace(text)
}

// clean drops wrapping quotes or code fences a model may add anyway.
func clean(out string) string {
	out = strings.TrimSpace(out)
	out = strings.Trim(out, "`")
	out = strings.TrimSpace(out)
	if len(out) >= 2 {
		for _, pair := range [][2]string{{`"`, `"`}, {"“", "”"}, {"'", "'"}} {
			if strings.HasPrefix(out, pair[0]) && strings.HasSuffix(out, pair[1]) &&
				!strings.Contains(out[len(pair[0]):len(out)-len(pair[1])], "\n") {
				out = strings.TrimSpace(out[len(pair[0]) : len(out)-len(pair[1])])
				break
			}
		}
	}
	return out
}

// TranslateStream translates text, reporting the partial English as it
// arrives. Engines without streaming just report once at the end via the
// return value.
//
// The finished text passes the number guard (internal/numberguard):
// every number in it must appear in the input. Invented numbers get
// one retry under a correction prompt; any that survive are returned
// as unverified so the UI can warn instead of silently passing them.
func TranslateStream(ctx context.Context, asker Asker, text string, onPartial func(string)) (string, []string, error) {
	if strings.TrimSpace(text) == "" {
		return "", nil, ErrNoText
	}
	if asker == nil {
		return "", nil, errors.New("casual: no engine chosen")
	}
	first, err := translateOnce(ctx, asker, text, nil, onPartial)
	if err != nil {
		return "", nil, err
	}
	bad := numberguard.Invented(first, text)
	if len(bad) == 0 {
		return first, nil, nil
	}
	second, err := translateOnce(ctx, asker, text, bad, onPartial)
	if err != nil {
		return first, numberguard.Surfaces(bad), nil
	}
	bad2 := numberguard.Invented(second, text)
	if len(bad2) == 0 {
		return second, nil, nil
	}
	if len(bad2) <= len(bad) {
		return second, numberguard.Surfaces(bad2), nil
	}
	return first, numberguard.Surfaces(bad), nil
}

// translateOnce is one generation. A non-nil bad adds the correction
// prompt naming the invented numbers from the previous draft; the
// retry streams too, so onPartial restarts from the corrected draft.
func translateOnce(ctx context.Context, asker Asker, text string, bad []numberguard.Found, onPartial func(string)) (string, error) {
	sys, usr := systemPrompt, userPrompt(text)
	if len(bad) > 0 {
		sys += "\n\nCorrection: your previous translation contained numbers that are not in the text: " +
			strings.Join(numberguard.Surfaces(bad), ", ") +
			". Translate again without those numbers, and without any other number that is not in the text. " +
			"A question in the text stays a question; do not answer it."
		usr += "\n\n【更正】上一稿出现了原文里没有的数字：" +
			strings.Join(numberguard.Surfaces(bad), "、") +
			"。请重新翻译：不得出现这些数字，也不得出现任何原文里没有的数字；原文里的问题翻成问题，不要回答。"
	}
	sa, ok := asker.(StreamAsker)
	if !ok || onPartial == nil {
		out, err := asker.Chat(ctx, sys, usr, 600)
		if err != nil {
			return "", err
		}
		out = clean(out)
		if out == "" {
			return "", errors.New("casual: the engine returned nothing")
		}
		return out, nil
	}
	var b strings.Builder
	out, err := sa.ChatStream(ctx, sys, usr, 600, func(delta string) {
		b.WriteString(delta)
		onPartial(clean(b.String()))
	})
	if err != nil {
		return "", err
	}
	out = clean(out)
	if out == "" {
		return "", errors.New("casual: the engine returned nothing")
	}
	return out, nil
}

// BackTranslate renders the casual English back into the user's language,
// word for word, so they can check it has not drifted from what they
// wrote. It reports the partial text as it arrives when the engine streams.
func BackTranslate(ctx context.Context, asker Asker, english, language string, onPartial func(string)) (string, error) {
	return backtranslate.Stream(ctx, asker, english, language,
		"a casual English chat message or comment", onPartial)
}
