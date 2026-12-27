// Package casual turns Chinese into the English of everyday chat and
// comments: short, natural, nothing like a formal email.
package casual

import (
	"context"
	"errors"
	"strings"

	"tomoru/internal/backtranslate"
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
func TranslateStream(ctx context.Context, asker Asker, text string, onPartial func(string)) (string, error) {
	if strings.TrimSpace(text) == "" {
		return "", ErrNoText
	}
	if asker == nil {
		return "", errors.New("casual: no engine chosen")
	}
	sa, ok := asker.(StreamAsker)
	if !ok || onPartial == nil {
		out, err := asker.Chat(ctx, systemPrompt, userPrompt(text), 600)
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
	out, err := sa.ChatStream(ctx, systemPrompt, userPrompt(text), 600, func(delta string) {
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
