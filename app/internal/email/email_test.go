package email

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type fakeAsker struct {
	system, user string
	out          string
	err          error
}

func (f *fakeAsker) Chat(_ context.Context, system, user string, _ int) (string, error) {
	f.system, f.user = system, user
	return f.out, f.err
}

func TestCompose(t *testing.T) {
	f := &fakeAsker{out: "Subject: Re: Delivery date\n\nDear Ms. Lee,\n\nThank you for your email. We can deliver on Friday.\n\nBest regards,\nSakai"}
	got, err := Compose(context.Background(), f, Request{
		Points: "周五可以交货", Original: "Can you deliver this week?", Tone: Friendly, Subject: true, Signature: "Best regards,\nSakai",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.Subject != "Re: Delivery date" || !strings.Contains(got.Body, "deliver on Friday") {
		t.Errorf("result %+v", got)
	}
	for _, want := range []string{"warm and friendly", "Subject:", "Best regards"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt missing %q: %s", want, f.system)
		}
	}
	for _, want := range []string{"Can you deliver", "周五可以交货"} {
		if !strings.Contains(f.user, want) {
			t.Errorf("user prompt missing %q: %s", want, f.user)
		}
	}
	if !strings.HasPrefix(got.Text(), "Subject: Re: Delivery date\n\nDear") {
		t.Errorf("copy text %q", got.Text())
	}
}

func TestComposeValidation(t *testing.T) {
	if _, err := Compose(context.Background(), &fakeAsker{}, Request{}); !errors.Is(err, ErrNoPoints) {
		t.Errorf("empty points: %v", err)
	}
	f := &fakeAsker{err: errors.New("offline")}
	if _, err := Compose(context.Background(), f, Request{Points: "你好", Tone: Concise}); err == nil || !strings.Contains(f.system, "concise") {
		t.Errorf("engine error: %v, system %q", err, f.system)
	}
}

func TestComposeGlossary(t *testing.T) {
	f := &fakeAsker{out: "Dear team,\n\nThe Tst translator ships Friday."}
	_, err := Compose(context.Background(), f, Request{
		Points: "翻译软件周五发布", Tone: Formal,
		Terms:   []Term{{Src: "翻译软件", Tgt: "Tst translator"}},
		Context: "We sell translation software.",
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{`"翻译软件" -> "Tst translator"`, "We sell translation software."} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt missing %q: %s", want, f.system)
		}
	}
}
