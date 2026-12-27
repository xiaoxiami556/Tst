package casual

import (
	"context"
	"strings"
	"testing"
)

type fakeAsker struct {
	system, user string
	reply        string
	deltas       []string
}

func (f *fakeAsker) Chat(_ context.Context, system, user string, _ int) (string, error) {
	f.system, f.user = system, user
	return f.reply, nil
}

func (f *fakeAsker) ChatStream(_ context.Context, system, user string, _ int, onDelta func(string)) (string, error) {
	f.system, f.user = system, user
	var b strings.Builder
	for _, d := range f.deltas {
		b.WriteString(d)
		onDelta(d)
	}
	return b.String(), nil
}

func TestPromptIsCasual(t *testing.T) {
	f := &fakeAsker{reply: "lol same, I'm dead 😂"}
	out, _, err := TranslateStream(context.Background(), f, "笑死，我也是😂", nil)
	if err != nil || out != f.reply {
		t.Fatalf("out %q err %v", out, err)
	}
	for _, want := range []string{"casual", "contractions", "No email style", "emoji", "already English", "no alternative",
		"only translate, never answer", "a question in the text stays a question", "How long will this take?"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt missing %q", want)
		}
	}
	if !strings.Contains(f.user, "笑死，我也是😂") || !strings.Contains(f.user, "不要邮件式") ||
		!strings.Contains(f.user, "不要回答原文里的问题") || !strings.Contains(f.user, "问题翻成问题") {
		t.Errorf("user prompt %q", f.user)
	}
}

func TestStreamAndClean(t *testing.T) {
	f := &fakeAsker{deltas: []string{`"nah, `, `I'm good"`}}
	var partials []string
	out, _, err := TranslateStream(context.Background(), f, "不用了，我挺好的", func(p string) { partials = append(partials, p) })
	if err != nil || out != "nah, I'm good" {
		t.Fatalf("out %q err %v", out, err)
	}
	if len(partials) != 2 || partials[1] != out {
		t.Errorf("partials %q", partials)
	}
}

func TestNoText(t *testing.T) {
	if _, _, err := TranslateStream(context.Background(), &fakeAsker{}, "  ", nil); err != ErrNoText {
		t.Errorf("err %v", err)
	}
}

// seqAsker answers with outs[0], outs[1], ... so a test can script a
// dirty first draft and a clean retry.
type seqAsker struct {
	outs  []string
	calls int
	users []string
}

func (s *seqAsker) Chat(_ context.Context, _, user string, _ int) (string, error) {
	s.users = append(s.users, user)
	out := s.outs[min(s.calls, len(s.outs)-1)]
	s.calls++
	return out, nil
}

func TestGuardRetriesInventedNumber(t *testing.T) {
	f := &seqAsker{outs: []string{
		"I'm ready, it'll take about 30 minutes",
		"I'm ready, how long will it take?",
	}}
	out, unverified, err := TranslateStream(context.Background(), f, "我准备好了，要多久？", nil)
	if err != nil || out != f.outs[1] || len(unverified) != 0 {
		t.Fatalf("out %q unverified %v err %v", out, unverified, err)
	}
	if f.calls != 2 || !strings.Contains(f.users[1], "30") {
		t.Errorf("calls %d retry user %q", f.calls, f.users[1])
	}
}

func TestGuardFlagsSurvivingNumber(t *testing.T) {
	f := &seqAsker{outs: []string{"see you in 3 days", "see you in 3 days"}}
	out, unverified, err := TranslateStream(context.Background(), f, "回头见", nil)
	if err != nil || out != f.outs[0] || len(unverified) != 1 || unverified[0] != "3" {
		t.Fatalf("out %q unverified %v err %v", out, unverified, err)
	}
}

func TestGuardInputNumbersPass(t *testing.T) {
	f := &seqAsker{outs: []string{"wait 3 days lol"}}
	out, unverified, err := TranslateStream(context.Background(), f, "等三天哈哈", nil)
	if err != nil || out != f.outs[0] || len(unverified) != 0 || f.calls != 1 {
		t.Fatalf("out %q unverified %v err %v calls %d", out, unverified, err, f.calls)
	}
}
