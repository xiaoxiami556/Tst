package email

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// seqAsker answers with outs[0], outs[1], ... (errs likewise), so a
// test can script a dirty first draft and a clean retry.
type seqAsker struct {
	outs    []string
	errs    []error
	calls   int
	systems []string
	users   []string
}

func (s *seqAsker) next(system, user string) (string, error) {
	s.systems = append(s.systems, system)
	s.users = append(s.users, user)
	i := s.calls
	s.calls++
	if i < len(s.errs) && s.errs[i] != nil {
		return "", s.errs[i]
	}
	if i >= len(s.outs) {
		return s.outs[len(s.outs)-1], nil
	}
	return s.outs[i], nil
}

func (s *seqAsker) Chat(_ context.Context, system, user string, _ int) (string, error) {
	return s.next(system, user)
}

type seqStreamAsker struct{ seqAsker }

func (s *seqStreamAsker) ChatStream(_ context.Context, system, user string, _ int, onDelta func(string)) (string, error) {
	out, err := s.next(system, user)
	if err != nil {
		return "", err
	}
	half := len(out) / 2
	onDelta(out[:half])
	onDelta(out[half:])
	return out, nil
}

const reinstallPoints = "我已准备好 请帮我执行重新安装操作，我需要知道这个操作需要多久能够完成"
const dirtyDraft = "Hello,\n\nI'm ready. Please go ahead with the reinstallation. It will take approximately 30 minutes."
const cleanDraft = "Hello,\n\nI'm ready. Please go ahead with the reinstallation. Could you let me know how long it will take?"

// The 2026-12-27 real-use failure: points ask how long, the model
// answers with an invented 30 minutes. The guard must catch it, retry
// once naming the number, and return the clean retry.
func TestGuardRetriesInventedDuration(t *testing.T) {
	f := &seqAsker{outs: []string{dirtyDraft, cleanDraft}}
	got, err := Compose(context.Background(), f, Request{Points: reinstallPoints, Tone: Formal})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 {
		t.Fatalf("calls = %d, want 2 (draft + one retry)", f.calls)
	}
	if got.Body != cleanDraft || len(got.UnverifiedNumbers) != 0 {
		t.Errorf("result %+v", got)
	}
	for _, want := range []string{"30", "not in the user's points", "ask the recipient"} {
		if !strings.Contains(f.systems[1], want) {
			t.Errorf("retry system prompt missing %q:\n%s", want, f.systems[1])
		}
	}
	for _, want := range []string{"【更正】", "30", "不得出现这些数字", "保留为向收件人提问"} {
		if !strings.Contains(f.users[1], want) {
			t.Errorf("retry user prompt missing %q:\n%s", want, f.users[1])
		}
	}
}

// Same fabrication spelled as an English number word.
func TestGuardRetriesInventedNumberWord(t *testing.T) {
	f := &seqAsker{outs: []string{
		"Hello,\n\nI'm ready. The reinstallation will take thirty minutes.",
		cleanDraft,
	}}
	got, err := Compose(context.Background(), f, Request{Points: reinstallPoints})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 || got.Body != cleanDraft {
		t.Errorf("calls %d, result %+v", f.calls, got)
	}
	if !strings.Contains(f.users[1], "thirty") {
		t.Errorf("retry prompt should name the surface form:\n%s", f.users[1])
	}
}

// Chinese numerals in the points legitimately become Arabic or English
// numbers in the output: no retry, no false alarm.
func TestGuardChinesePointsNumbersPass(t *testing.T) {
	cases := []struct{ points, out string }{
		{"三天后交货", "Hello,\n\nWe will deliver in 3 days."},
		{"三天后交货", "Hello,\n\nWe will deliver in three days."},
		{"三十天后交货", "Hello,\n\nWe will deliver in 30 days."},
		{"二十五天后交货", "Hello,\n\nWe will deliver in twenty-five days."},
		{"两周后交货", "Hello,\n\nWe will deliver in 2 weeks."},
		{"价格三点五美元", "Hello,\n\nThe price is 3.5 dollars."},
		{"一千元", "Hello,\n\nIt costs 1,000 yuan."},
		{"三万元", "Hello,\n\nIt costs 30 thousand yuan."},
		{"二零二六年交货", "Hello,\n\nDelivery in 2026."},
		{"半天内回复", "Hello,\n\nI will reply within half a day."},
		{"三天半交货", "Hello,\n\nDelivery in 3.5 days."},
		{"三天半交货", "Hello,\n\nDelivery in three and a half days."},
	}
	for _, c := range cases {
		f := &seqAsker{outs: []string{c.out}}
		got, err := Compose(context.Background(), f, Request{Points: c.points})
		if err != nil {
			t.Fatal(err)
		}
		if f.calls != 1 || len(got.UnverifiedNumbers) != 0 {
			t.Errorf("points %q out %q: calls %d unverified %v",
				c.points, c.out, f.calls, got.UnverifiedNumbers)
		}
	}
}

// Numbers the points state outright are kept as-is, in either script.
func TestGuardPointsNumbersKeptVerbatim(t *testing.T) {
	for _, out := range []string{
		"Hello,\n\nWe need 30 minutes for the reinstallation.",
		"Hello,\n\nWe need thirty minutes for the reinstallation.",
	} {
		f := &seqAsker{outs: []string{out}}
		got, err := Compose(context.Background(), f,
			Request{Points: "重新安装需要30分钟"})
		if err != nil {
			t.Fatal(err)
		}
		if f.calls != 1 || len(got.UnverifiedNumbers) != 0 {
			t.Errorf("out %q: calls %d unverified %v", out, f.calls, got.UnverifiedNumbers)
		}
	}
}

// A number that exists only in the original email is not an allowed
// source: copying it to answer the points' question is fabrication.
func TestGuardOriginalNumbersNotAllowed(t *testing.T) {
	f := &seqAsker{outs: []string{dirtyDraft, cleanDraft}}
	got, err := Compose(context.Background(), f, Request{
		Points:   reinstallPoints,
		Original: "Hi, the reinstallation usually takes about 30 minutes once you confirm. Thanks, John",
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 || got.Body != cleanDraft {
		t.Errorf("calls %d, result %+v", f.calls, got)
	}
}

// Signature, context and glossary targets may contribute numbers; the
// glossary source side may not (it never appears in English output).
func TestGuardAllowedSources(t *testing.T) {
	f := &seqAsker{outs: []string{
		"Hello,\n\nOur 3D printer line ships Friday.\n\nBest regards,\nSakai\nTel: 138 0000 1111",
	}}
	got, err := Compose(context.Background(), f, Request{
		Points:    "周五发货",
		Signature: "Best regards,\nSakai\nTel: 138 0000 1111",
		Terms:     []Term{{Src: "打印机产线", Tgt: "3D printer line"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || len(got.UnverifiedNumbers) != 0 {
		t.Errorf("calls %d unverified %v", f.calls, got.UnverifiedNumbers)
	}

	f = &seqAsker{outs: []string{
		"Hello,\n\nPlease take Line 3 to our office.",
		"Hello,\n\nPlease take the metro to our office.",
	}}
	got, err = Compose(context.Background(), f, Request{
		Points: "请坐地铁来我们办公室",
		Terms:  []Term{{Src: "3号线", Tgt: "metro"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 || strings.Contains(got.Body, "3") {
		t.Errorf("glossary source number leaked: calls %d result %+v", f.calls, got)
	}
}

// Retry still dirty, tie (one invented number each): the retry wins —
// it was written under the correction — and the survivor is reported,
// not swallowed. Exactly one retry happens.
func TestGuardRetryStillDirtyTie(t *testing.T) {
	f := &seqAsker{outs: []string{
		dirtyDraft,
		"Hello,\n\nI'm ready. Please go ahead; it should take 45 minutes.",
		cleanDraft, // must never be reached
	}}
	got, err := Compose(context.Background(), f, Request{Points: reinstallPoints})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 {
		t.Fatalf("calls = %d, want exactly 2", f.calls)
	}
	if !strings.Contains(got.Body, "45") {
		t.Errorf("tie should return the retry: %+v", got)
	}
	if len(got.UnverifiedNumbers) != 1 || got.UnverifiedNumbers[0] != "45" {
		t.Errorf("unverified = %v, want [45]", got.UnverifiedNumbers)
	}
}

// Retry dirtier than the first draft: the first draft wins, flagged.
func TestGuardRetryWorseKeepsFirst(t *testing.T) {
	f := &seqAsker{outs: []string{
		dirtyDraft,
		"Hello,\n\nIt takes 45 minutes and costs 200 dollars within 2 days.",
	}}
	got, err := Compose(context.Background(), f, Request{Points: reinstallPoints})
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != dirtyDraft {
		t.Errorf("worse retry should keep first draft: %+v", got)
	}
	if len(got.UnverifiedNumbers) != 1 || got.UnverifiedNumbers[0] != "30" {
		t.Errorf("unverified = %v, want [30]", got.UnverifiedNumbers)
	}
}

// Retry engine error: keep the first draft, flagged, no error — the
// user's email is not lost, and the invented number is not hidden.
func TestGuardRetryErrorKeepsFirstFlagged(t *testing.T) {
	f := &seqAsker{
		outs: []string{dirtyDraft, ""},
		errs: []error{nil, errors.New("engine busy")},
	}
	got, err := Compose(context.Background(), f, Request{Points: reinstallPoints})
	if err != nil {
		t.Fatal(err)
	}
	if got.Body != dirtyDraft || len(got.UnverifiedNumbers) != 1 {
		t.Errorf("result %+v", got)
	}
}

// Streaming path: the guard judges the finished stream and the retry
// stream's result is final; partials restart for the retry.
func TestGuardComposeStreamRetry(t *testing.T) {
	f := &seqStreamAsker{seqAsker{outs: []string{dirtyDraft, cleanDraft}}}
	var partials []Result
	got, err := ComposeStream(context.Background(), f,
		Request{Points: reinstallPoints},
		func(r Result) { partials = append(partials, r) })
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 || got.Body != cleanDraft || len(got.UnverifiedNumbers) != 0 {
		t.Errorf("calls %d result %+v", f.calls, got)
	}
	if len(partials) != 4 { // 2 deltas per attempt
		t.Errorf("partials = %d, want 4 (both attempts streamed)", len(partials))
	}
	if last := partials[len(partials)-1]; last.Body != cleanDraft {
		t.Errorf("last partial %+v", last)
	}
}

// Streaming clean draft: no retry.
func TestGuardComposeStreamClean(t *testing.T) {
	f := &seqStreamAsker{seqAsker{outs: []string{cleanDraft}}}
	got, err := ComposeStream(context.Background(), f,
		Request{Points: reinstallPoints}, func(Result) {})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 1 || got.Body != cleanDraft {
		t.Errorf("calls %d result %+v", f.calls, got)
	}
}

// The subject line is checked too, not just the body.
func TestGuardSubjectNumbersChecked(t *testing.T) {
	f := &seqAsker{outs: []string{
		"Subject: Reinstallation in 30 minutes\n\nHello,\n\nI'm ready. Please go ahead.",
		"Subject: Reinstallation\n\nHello,\n\nI'm ready. Please go ahead. Could you let me know how long it will take?",
	}}
	got, err := Compose(context.Background(), f,
		Request{Points: reinstallPoints, Subject: true})
	if err != nil {
		t.Fatal(err)
	}
	if f.calls != 2 || got.Subject != "Reinstallation" {
		t.Errorf("calls %d result %+v", f.calls, got)
	}
}

// Direct extractor checks for the trickier normalizations.
