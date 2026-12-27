package settings

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/egoist/mygo/ui"

	"tomoru/internal/core/coretest"
	"tomoru/internal/email"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func emailPage(t *testing.T, compose func(context.Context, email.Request, func(email.Result)) (email.Result, error)) (*Settings, *ui.Tester) {
	t.Helper()
	s := New(coretest.New(), &coretest.Nav{})
	s.Tab = shared.PageEmail
	s.email.compose = compose
	s.email.launch = func(fn func()) { fn() }
	s.email.post = func(fn func()) { fn() }
	return s, ui.NewTester(s.View, Width, 1400)
}

func TestEmailPage(t *testing.T) {
	var got email.Request
	calls := 0
	s, tt := emailPage(t, func(_ context.Context, r email.Request, onPartial func(email.Result)) (email.Result, error) {
		calls++
		got = r
		return email.Result{Subject: "Delivery on Friday", Body: "Dear team,\n\nThank you."}, nil
	})
	for _, want := range []string{locales.TabEmail(), locales.EmailPoints(), locales.EmailOriginal(),
		locales.EmailToneFormal(), locales.EmailIncludeSubject(), locales.EmailSignature(), locales.EmailGenerate()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if dest, local, ok := emailDestination(s.core); !ok || local || !strings.Contains(dest, locales.TagCloud()) && !strings.Contains(dest, "cloud") && !strings.Contains(dest, "云") {
		t.Errorf("destination %q local %v ok %v", dest, local, ok)
	}
	// Empty points: validation, engine untouched.
	if err := tt.Click(locales.EmailGenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 0 || !tt.HasText(locales.EmailNeedPoints()) {
		t.Errorf("empty points: calls %d, %q", calls, tt.Texts())
	}
	s.email.points = "感谢对方，确认周五交货"
	s.email.original = "Can you deliver on Friday?"
	s.email.signature = "Best regards,\nSakai"
	s.email.subject = true
	tt.Frame()
	if err := tt.Click(locales.EmailToneFriendly()); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(locales.EmailGenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 1 || got.Tone != email.Friendly || !got.Subject || got.Signature != s.email.signature ||
		got.Points != s.email.points || got.Original != s.email.original {
		t.Errorf("request %+v, calls %d", got, calls)
	}
	if !tt.HasText("Delivery on Friday") || !tt.HasText(locales.EmailRegenerate()) {
		t.Errorf("no result in %q", tt.Texts())
	}
	if err := tt.Click(locales.EmailCopy()); err != nil {
		t.Fatal(err)
	}
	if want := "Subject: Delivery on Friday\n\nDear team,\n\nThank you."; tt.Clipboard() != want {
		t.Errorf("copied %q, want %q", tt.Clipboard(), want)
	}
	tt.Frame()
	if err := tt.Click(locales.EmailCopyBody()); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "Dear team,\n\nThank you." {
		t.Errorf("copied body %q", tt.Clipboard())
	}
}

func TestEmailPageError(t *testing.T) {
	s, tt := emailPage(t, func(context.Context, email.Request, func(email.Result)) (email.Result, error) {
		return email.Result{}, errors.New("engine busy")
	})
	s.email.points = "要点"
	tt.Frame()
	if err := tt.Click(locales.EmailGenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.EmailFailed("engine busy")) || s.email.hasResult || s.email.running {
		t.Errorf("error state: %q", tt.Texts())
	}
}

func TestEmailTones(t *testing.T) {
	for i, want := range []email.Tone{email.Formal, email.Friendly, email.Concise} {
		if got := emailTone(i); got != want {
			t.Errorf("tone %d = %q, want %q", i, got, want)
		}
	}
}

func TestEmailBackTranslate(t *testing.T) {
	s, tt := emailPage(t, func(context.Context, email.Request, func(email.Result)) (email.Result, error) {
		return email.Result{Body: "Friday works for us."}, nil
	})
	var backOf email.Result
	s.email.backFn = func(_ context.Context, r email.Result, _ string, onPartial func(string)) (string, error) {
		backOf = r
		onPartial("周五")
		return "周五对我们没问题。", nil
	}
	s.email.points = "周五可以"
	tt.Frame()
	if err := tt.Click(locales.EmailGenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(locales.EmailBack()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if backOf.Body != "Friday works for us." || !tt.HasText(locales.EmailBackLabel()) ||
		!tt.HasText("周五对我们没问题。") {
		t.Errorf("back-translation of %+v, texts %q", backOf, tt.Texts())
	}
	if err := tt.Click(locales.EmailBackCopy()); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "周五对我们没问题。" {
		t.Errorf("copied %q", tt.Clipboard())
	}
	// Regenerating clears the old back-translation.
	if err := tt.Click(locales.EmailRegenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.email.back != "" || tt.HasText("周五对我们没问题。") {
		t.Errorf("stale back-translation kept: %q", s.email.back)
	}
}

func TestEmailUnverifiedNumbersWarning(t *testing.T) {
	s, tt := emailPage(t, func(_ context.Context, _ email.Request, _ func(email.Result)) (email.Result, error) {
		return email.Result{Body: "It will take about 30 minutes.", UnverifiedNumbers: []string{"30"}}, nil
	})
	s.email.points = "我已准备好，请执行重新安装，问需要多久"
	tt.Frame()
	if err := tt.Click(locales.EmailGenerate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.EmailUnverifiedNumbers("30")) {
		t.Errorf("no unverified-number warning in %q", tt.Texts())
	}
	// Editing the points makes the warning stale; it hides.
	s.email.points = "改了要点"
	tt.Frame()
	if tt.HasText(locales.EmailUnverifiedNumbers("30")) {
		t.Errorf("stale warning kept after editing points: %q", tt.Texts())
	}
}
