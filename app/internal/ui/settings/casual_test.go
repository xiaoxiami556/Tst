package settings

import (
	"context"
	"testing"

	"github.com/egoist/mygo/ui"

	"tomoru/internal/core/coretest"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func TestCasualPage(t *testing.T) {
	s := New(coretest.New(), &coretest.Nav{})
	s.Tab = shared.PageCasual
	calls := 0
	s.casual.translate = func(_ context.Context, text string, onPartial func(string)) (string, error) {
		calls++
		if text != "笑死，这也太离谱了吧😂" {
			t.Errorf("input %q", text)
		}
		onPartial("lol, that's")
		return "lol, that's actually insane 😂", nil
	}
	s.casual.launch = func(fn func()) { fn() }
	s.casual.post = func(fn func()) { fn() }
	tt := ui.NewTester(s.View, Width, 1400)
	for _, want := range []string{locales.TabCasual(), locales.CasualInput(), locales.CasualTranslate(), locales.CasualClear()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if _, _, ok := casualDestination(s.core); !ok {
		t.Error("no destination")
	}
	// Empty input: validation, engine untouched.
	if err := tt.Click(locales.CasualTranslate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 0 || !tt.HasText(locales.CasualNeedText()) {
		t.Errorf("empty input: calls %d, %q", calls, tt.Texts())
	}
	s.casual.input = "笑死，这也太离谱了吧😂"
	tt.Frame()
	if err := tt.Click(locales.CasualTranslate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if calls != 1 || !tt.HasText("lol, that's actually insane 😂") {
		t.Errorf("calls %d, %q", calls, tt.Texts())
	}
	if err := tt.Click(locales.CasualCopy()); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "lol, that's actually insane 😂" {
		t.Errorf("copied %q", tt.Clipboard())
	}
	tt.Frame()
	if err := tt.Click(locales.CasualClear()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.casual.input != "" || s.casual.output != "" {
		t.Errorf("after clear: %q / %q", s.casual.input, s.casual.output)
	}
}
