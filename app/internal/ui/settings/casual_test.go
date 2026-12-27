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
	s.casual.translate = func(_ context.Context, text string, onPartial func(string)) (string, []string, error) {
		calls++
		if text != "笑死，这也太离谱了吧😂" {
			t.Errorf("input %q", text)
		}
		onPartial("lol, that's")
		return "lol, that's actually insane 😂", nil, nil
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

func TestCasualBackTranslate(t *testing.T) {
	s := New(coretest.New(), &coretest.Nav{})
	s.Tab = shared.PageCasual
	s.casual.translate = func(_ context.Context, _ string, onPartial func(string)) (string, []string, error) {
		onPartial("lol, that's")
		return "lol, that's actually insane 😂", nil, nil
	}
	var backOf string
	s.casual.backFn = func(_ context.Context, english, _ string, onPartial func(string)) (string, error) {
		backOf = english
		onPartial("笑死，")
		return "笑死，这也太离谱了吧😂", nil
	}
	s.casual.launch = func(fn func()) { fn() }
	s.casual.post = func(fn func()) { fn() }
	tt := ui.NewTester(s.View, Width, 1400)
	if tt.HasText(locales.CasualBack()) {
		t.Error("back-translate offered before any English")
	}
	s.casual.input = "笑死，这也太离谱了吧😂"
	tt.Frame()
	if err := tt.Click(locales.CasualTranslate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(locales.CasualBack()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if backOf != "lol, that's actually insane 😂" || !tt.HasText(locales.CasualBackLabel()) ||
		!tt.HasText(locales.CasualBackHint()) || !tt.HasText("笑死，这也太离谱了吧😂") {
		t.Errorf("back-translation of %q, texts %q", backOf, tt.Texts())
	}
	if err := tt.Click(locales.CasualBackCopy()); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "笑死，这也太离谱了吧😂" {
		t.Errorf("copied %q", tt.Clipboard())
	}
	// Editing the input clears the now-stale back-translation.
	s.casual.input = "改了"
	tt.Frame()
	if s.casual.back != "" {
		t.Errorf("stale back-translation kept after input edit: %q", s.casual.back)
	}
	// Retranslating clears it too.
	s.casual.input = "笑死，这也太离谱了吧😂"
	tt.Frame()
	if err := tt.Click(locales.CasualBack()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.casual.back == "" {
		t.Fatal("back-translation did not rerun")
	}
	if err := tt.Click(locales.CasualTranslate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.casual.back != "" {
		t.Errorf("stale back-translation kept after retranslate: %q", s.casual.back)
	}
	// A back-translation superseded mid-run must not land.
	s.casual.backFn = func(_ context.Context, _, _ string, _ func(string)) (string, error) {
		s.clearCasualBack()
		return "过期的回译", nil
	}
	s.startCasualBack()
	if s.casual.back != "" || s.casual.backRunning {
		t.Errorf("superseded back-translation landed: %q running %v", s.casual.back, s.casual.backRunning)
	}
}

func TestCasualUnverifiedNumbersWarning(t *testing.T) {
	s := New(coretest.New(), &coretest.Nav{})
	s.Tab = shared.PageCasual
	s.casual.translate = func(_ context.Context, _ string, _ func(string)) (string, []string, error) {
		return "ready, about 30 minutes", []string{"30"}, nil
	}
	s.casual.launch = func(fn func()) { fn() }
	s.casual.post = func(fn func()) { fn() }
	tt := ui.NewTester(s.View, Width, 1400)
	s.casual.input = "准备好了，要多久"
	tt.Frame()
	if err := tt.Click(locales.CasualTranslate()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.CasualUnverifiedNumbers("30")) {
		t.Errorf("no unverified-number warning in %q", tt.Texts())
	}
	s.casual.input = "改了输入"
	tt.Frame()
	if tt.HasText(locales.CasualUnverifiedNumbers("30")) {
		t.Errorf("stale warning kept after editing input: %q", tt.Texts())
	}
}
