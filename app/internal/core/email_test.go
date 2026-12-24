package core

import (
	"context"
	"strings"
	"testing"

	"tomoru/internal/email"
	"tomoru/internal/prefs"
	"tomoru/internal/translate"
)

type fakeEmailEngine struct{ system, user string }

func (f *fakeEmailEngine) Translate(context.Context, translate.Request, func(string)) (string, error) {
	return "", nil
}
func (f *fakeEmailEngine) Chat(_ context.Context, system, user string, _ int) (string, error) {
	f.system, f.user = system, user
	return "Dear Mr. Smith,\n\nThank you. Friday works for us.", nil
}

func TestComposeEmailUsesChosenEngine(t *testing.T) {
	c, _ := newCore(t)
	f := &fakeEmailEngine{}
	c.deps.Translator = f
	got, err := c.ComposeEmailStream(context.Background(), email.Request{Points: "周五可以", Tone: email.Formal}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Body, "Friday works") || !strings.Contains(f.user, "周五可以") {
		t.Errorf("got %+v, prompt %q", got, f.user)
	}
}

func TestEmailAndPicturePreferQwenVL(t *testing.T) {
	c, _, m, _, _ := engineCore(t)
	m.ready["local-9b"], m.ready["qwen3-vl-4b"] = true, true
	c.SetEngine("local-9b")
	if got := c.EmailEngineID(); got != "qwen3-vl-4b" {
		t.Errorf("email engine %q, want qwen3-vl-4b", got)
	}
	if got, err := c.ImageEngineID(); err != nil || got != "qwen3-vl-4b" {
		t.Errorf("picture engine %q, %v; want qwen3-vl-4b", got, err)
	}
	m.ready["qwen3-vl-8b"] = true
	if got := c.EmailEngineID(); got != "qwen3-vl-8b" {
		t.Errorf("email engine %q, want qwen3-vl-8b", got)
	}
	// An explicit picture choice still wins.
	c.SetImageEngine("local-9b")
	if got, _ := c.ImageEngineID(); got != "local-9b" {
		t.Errorf("chosen picture engine %q, want local-9b", got)
	}
}

func TestBackTranslateEmailAndPrefsGlossary(t *testing.T) {
	c, _ := newCore(t)
	f := &fakeEmailEngine{}
	c.deps.Translator = f
	c.Prefs.EmailAbout = "sensors"
	c.AddEmailTerm(prefs.EmailTerm{Src: "传感器", Tgt: "sensor"})
	if _, err := c.ComposeEmailStream(context.Background(), email.Request{Points: "周五可以"}, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(f.system, "sensors") || !strings.Contains(f.system, "sensor") {
		t.Errorf("system prompt missing email settings: %q", f.system)
	}
	out, err := c.BackTranslateEmailStream(context.Background(),
		email.Result{Subject: "Delivery", Body: "Friday works for us."}, "Simplified Chinese", nil)
	if err != nil || out == "" {
		t.Fatalf("back-translate %q, %v", out, err)
	}
	if !strings.Contains(f.system, "literally") || !strings.Contains(f.user, "Friday works for us.") ||
		!strings.Contains(f.user, "Subject: Delivery") {
		t.Errorf("back-translate prompt system %q user %q", f.system, f.user)
	}
}
