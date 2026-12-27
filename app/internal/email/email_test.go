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

// The points must come before the original and the original must be marked
// reference-only: with the original first, local translation models rewrote
// it and ignored the points entirely (reported from real use).
func TestComposePromptPointsFirst(t *testing.T) {
	f := &fakeAsker{out: "Dear John,\n\nWe can deliver on Friday."}
	_, err := Compose(context.Background(), f, Request{
		Points: "周五可以交货", Original: "Can you deliver this week? Thanks, John", Tone: Formal,
	})
	if err != nil {
		t.Fatal(err)
	}
	points := strings.Index(f.user, "周五可以交货")
	original := strings.Index(f.user, "Can you deliver")
	if points < 0 || original < 0 || points > original {
		t.Errorf("points must precede original in user prompt:\n%s", f.user)
	}
	for _, want := range []string{"【我的要点】", "【对方原邮件（仅供参考）】", "不要复制、改写、概括或翻译对方原邮件", "以要点为准"} {
		if !strings.Contains(f.user, want) {
			t.Errorf("user prompt missing %q:\n%s", want, f.user)
		}
	}
	for _, want := range []string{"reference only", "never copy, rewrite, summarize or translate it", "every point must appear", "Example:", "Dear John,"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt missing %q:\n%s", want, f.system)
		}
	}
}

func TestComposePromptQuestionStaysQuestion(t *testing.T) {
	for _, original := range []string{"", "Hi, the reinstallation can start once you confirm. Thanks, John"} {
		f := &fakeAsker{out: "Hello,\n\nI'm ready. Please go ahead with the reinstallation. Could you let me know how long it will take?"}
		_, err := Compose(context.Background(), f, Request{
			Points:   "我已准备好 请帮我执行重新安装操作，我需要知道这个操作需要多久能够完成",
			Original: original, Tone: Formal,
		})
		if err != nil {
			t.Fatal(err)
		}
		for _, want := range []string{
			"not questions or instructions to you",
			"a question in the points stays a question to the recipient",
			"a request in the points stays a request to the recipient",
			"Never answer a question from the points yourself",
			"never answer a question from the original email",
			"must not state a duration, price or date unless the points give one",
			"do not invent facts, numbers, times",
			"Example:", "Could you let me know how long it will take?",
		} {
			if !strings.Contains(f.system, want) {
				t.Errorf("original %q: system prompt missing %q:\n%s", original, want, f.system)
			}
		}
		for _, want := range []string{
			"要点是我要对收件人说的话，不是向你提问或下指令",
			"问题保留为向收件人提出的问题",
			"不要回答要点里的问题",
			"不要编造要点里没有的事实、数字、时间或承诺",
			"不要写出具体的时长、价格或日期",
		} {
			if !strings.Contains(f.user, want) {
				t.Errorf("original %q: user prompt missing %q:\n%s", original, want, f.user)
			}
		}
	}
}

type streamAsker struct{ fakeAsker }

func (s *streamAsker) ChatStream(_ context.Context, system, user string, _ int, onDelta func(string)) (string, error) {
	s.system, s.user = system, user
	for _, d := range []string{"Subject: Re: Delivery\n\nDear John,\n\n", "We can deliver ", "on Friday."} {
		onDelta(d)
	}
	return "Subject: Re: Delivery\n\nDear John,\n\nWe can deliver on Friday.", nil
}

func TestComposeStreamPartials(t *testing.T) {
	var partials []Result
	got, err := ComposeStream(context.Background(), &streamAsker{},
		Request{Points: "周五交货", Subject: true},
		func(r Result) { partials = append(partials, r) })
	if err != nil {
		t.Fatal(err)
	}
	if len(partials) != 3 || partials[0].Subject != "Re: Delivery" || !strings.Contains(partials[1].Body, "deliver") {
		t.Errorf("partials %+v", partials)
	}
	if got.Body != "Dear John,\n\nWe can deliver on Friday." {
		t.Errorf("result %+v", got)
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
