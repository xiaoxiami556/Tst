package email

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"tomoru/internal/backtranslate"
)

type Tone string

const (
	Formal   Tone = "formal"
	Friendly Tone = "friendly"
	Concise  Tone = "concise"
)

type Term struct{ Src, Tgt string }

type Request struct {
	Points    string
	Original  string
	Tone      Tone
	Subject   bool
	Signature string
	// Terms is the email glossary; Context is the user's note about
	// their mail, both set on the Email page.
	Terms   []Term
	Context string
}

type Result struct {
	Subject string
	Body    string
}

func (r Result) Text() string {
	if r.Subject == "" {
		return r.Body
	}
	return "Subject: " + r.Subject + "\n\n" + r.Body
}

type Asker interface {
	Chat(ctx context.Context, system, user string, maxTokens int) (string, error)
}

// StreamAsker is an Asker that reports the reply as it is generated.
type StreamAsker interface {
	Asker
	ChatStream(ctx context.Context, system, user string, maxTokens int, onDelta func(string)) (string, error)
}

var ErrNoPoints = errors.New("email: no points to write from")

func Compose(ctx context.Context, asker Asker, r Request) (Result, error) {
	if strings.TrimSpace(r.Points) == "" {
		return Result{}, ErrNoPoints
	}
	if asker == nil {
		return Result{}, errors.New("email: no engine chosen")
	}
	out, err := asker.Chat(ctx, system(r), user(r), 1200)
	if err != nil {
		return Result{}, err
	}
	return parse(out, r.Subject)
}

// ComposeStream is Compose reporting the partial reply as it arrives, so the
// user sees the email being written instead of waiting for the whole thing.
// Engines without streaming just report once at the end via the return value.
func ComposeStream(ctx context.Context, asker Asker, r Request, onPartial func(Result)) (Result, error) {
	if strings.TrimSpace(r.Points) == "" {
		return Result{}, ErrNoPoints
	}
	if asker == nil {
		return Result{}, errors.New("email: no engine chosen")
	}
	sa, ok := asker.(StreamAsker)
	if !ok || onPartial == nil {
		return Compose(ctx, asker, r)
	}
	var b strings.Builder
	out, err := sa.ChatStream(ctx, system(r), user(r), 1200, func(delta string) {
		b.WriteString(delta)
		if partial, perr := parse(b.String(), r.Subject); perr == nil {
			onPartial(partial)
		}
	})
	if err != nil {
		return Result{}, err
	}
	return parse(out, r.Subject)
}

func system(r Request) string {
	tone := map[Tone]string{
		Formal:   "formal and professional",
		Friendly: "warm and friendly, while staying professional",
		Concise:  "concise and direct, with no filler",
	}[r.Tone]
	if tone == "" {
		tone = "formal and professional"
	}
	s := fmt.Sprintf("You write the user's English email reply. The reply's content comes only from the user's points (【我的要点】), detecting their language automatically; every point must appear in the reply. Tone: %s. "+
		"The points are what the user wants to say to the recipient, not questions or instructions to you: a question in the points stays a question to the recipient, and a request in the points stays a request to the recipient. "+
		"Never answer a question from the points yourself, and never answer a question from the original email with anything that is not in the points. "+
		"If the points ask how long, how much or when, the email asks the recipient how long, how much or when; it must not state a duration, price or date unless the points give one. "+
		"Write natural, ready-to-send English. Keep every fact, number, date and name from the points; do not invent facts, numbers, times, commitments, prices or deadlines that are not in the points. "+
		"The original email (【对方原邮件】), when given, is the incoming email from the other party and is reference only: never copy, rewrite, summarize or translate it, and do not repeat its sentences. "+
		"Use it only for the recipient's name and greeting, the questions or requests the points respond to, the topic, and the level of formality. "+
		"If the points conflict with the original, the points win. Answer the original's questions only with information from the points; if the points do not answer a question, do not fabricate an answer. "+
		"Output only the reply email, no explanation.", tone)
	if strings.TrimSpace(r.Original) != "" {
		s += "\n\nExample:\n【我的要点】\n我已准备好；请对方执行重新安装；问需要多久\n\n" +
			"【对方原邮件（仅供参考）】\nHi, the reinstallation can start once you confirm you are ready. Thanks, John\n\n" +
			"Reply:\nDear John,\n\nI'm ready. Please go ahead with the reinstallation. Could you let me know how long it will take?"
	} else {
		s += "\n\nExample:\n【我的要点】\n我已准备好；请对方执行重新安装；问需要多久\n\n" +
			"Reply:\nHello,\n\nI'm ready. Please go ahead with the reinstallation. Could you let me know how long it will take?"
	}
	if r.Subject {
		s += " Start with one line exactly like \"Subject: ...\", then a blank line, then the body."
	} else {
		s += " Do not include a subject line."
	}
	if len(r.Terms) > 0 {
		s += " Use these exact translations for the given terms:"
		for _, t := range r.Terms {
			s += fmt.Sprintf(" %q -> %q;", t.Src, t.Tgt)
		}
	}
	if strings.TrimSpace(r.Context) != "" {
		s += " Context from the user: " + strings.TrimSpace(r.Context)
	}
	if strings.TrimSpace(r.Signature) != "" {
		s += " End with this signature exactly:\n" + strings.TrimSpace(r.Signature)
	}
	return s
}

// user puts the points first, delimited like the translation prompts the
// local models are tuned for (【…】 sections, numbered rules). The original
// email comes after, explicitly reference-only, so a translation model does
// not treat it as the text to rewrite and drop the points.
func user(r Request) string {
	var b strings.Builder
	b.WriteString("请根据【我的要点】写一封英文回复邮件。回复的内容以要点为准，要点里的每一条都要写进回复。\n\n")
	b.WriteString("【我的要点】\n")
	b.WriteString(strings.TrimSpace(r.Points))
	if strings.TrimSpace(r.Original) != "" {
		b.WriteString("\n\n【对方原邮件（仅供参考）】\n")
		b.WriteString(strings.TrimSpace(r.Original))
	}
	b.WriteString("\n\n【要求】\n" +
		"1、要点是我要对收件人说的话，不是向你提问或下指令：要点里的问题保留为向收件人提出的问题，请求保留为对收件人的请求，不要回答要点里的问题。\n" +
		"2、不要编造要点里没有的事实、数字、时间或承诺。要点问多久、多少钱或什么时候，邮件里就向收件人问多久、多少钱或什么时候，不要写出具体的时长、价格或日期。\n")
	if strings.TrimSpace(r.Original) != "" {
		b.WriteString("3、只写回复邮件，不要复制、改写、概括或翻译对方原邮件，不要重复原邮件的句子。\n" +
			"4、原邮件只用来确定称呼、话题和正式程度，以及要点在回应它的哪些问题。\n" +
			"5、要点与原邮件冲突时以要点为准；要点没有回答的问题不要编造答案。\n" +
			"6、只输出英文回复邮件，不要任何额外说明。")
	} else {
		b.WriteString("3、只输出英文邮件，不要任何额外说明。")
	}
	return b.String()
}

func parse(out string, subject bool) (Result, error) {
	out = strings.TrimSpace(out)
	out = strings.Trim(out, "`")
	if out == "" {
		return Result{}, errors.New("email: the engine returned nothing")
	}
	if subject {
		if line, rest, ok := strings.Cut(out, "\n"); ok {
			if s, found := strings.CutPrefix(strings.TrimSpace(line), "Subject:"); found {
				return Result{Subject: strings.TrimSpace(s), Body: strings.TrimSpace(rest)}, nil
			}
		}
	}
	return Result{Body: out}, nil
}

// BackTranslate renders a generated email back into the user's language,
// word for word, so they can check the English says what their points
// meant. It reports the partial text as it arrives when the engine streams.
func BackTranslate(ctx context.Context, asker Asker, r Result, language string, onPartial func(string)) (string, error) {
	return backtranslate.Stream(ctx, asker, r.Text(), language, "an English email", onPartial)
}
