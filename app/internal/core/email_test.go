package core

import (
	"context"
	"strings"
	"testing"

	"tomoru/internal/email"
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
	got, err := c.ComposeEmail(context.Background(), email.Request{Points: "周五可以", Tone: email.Formal})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(got.Body, "Friday works") || !strings.Contains(f.user, "周五可以") {
		t.Errorf("got %+v, prompt %q", got, f.user)
	}
}
