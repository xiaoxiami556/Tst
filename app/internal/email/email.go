package email

import (
	"context"
	"errors"
	"fmt"
	"strings"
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
	// Terms is the email scene's glossary; Context is its About note.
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

func system(r Request) string {
	tone := map[Tone]string{
		Formal:   "formal and professional",
		Friendly: "warm and friendly, while staying professional",
		Concise:  "concise and direct, with no filler",
	}[r.Tone]
	if tone == "" {
		tone = "formal and professional"
	}
	s := fmt.Sprintf("You write English email replies from the user's points, detecting their language automatically. Tone: %s. "+
		"Write natural, ready-to-send English. Keep every fact, number, date and name from the points; do not invent commitments, prices or deadlines. "+
		"If an original email is given, answer what it asks and match its level of formality. Output only the email, no explanation.", tone)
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

func user(r Request) string {
	var b strings.Builder
	if strings.TrimSpace(r.Original) != "" {
		b.WriteString("Original email:\n")
		b.WriteString(strings.TrimSpace(r.Original))
		b.WriteString("\n\n")
	}
	b.WriteString("My points:\n")
	b.WriteString(strings.TrimSpace(r.Points))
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
