package backtranslate

import (
	"context"
	"strings"
	"testing"
)

type fakeAsker struct{ system, user string }

func (f *fakeAsker) Chat(_ context.Context, system, user string, _ int) (string, error) {
	f.system, f.user = system, user
	return " 笑死，这也太离谱了吧😂 ", nil
}

func (f *fakeAsker) ChatStream(_ context.Context, system, user string, _ int, onDelta func(string)) (string, error) {
	f.system, f.user = system, user
	onDelta("笑死，")
	onDelta("这也太离谱了吧😂")
	return "笑死，这也太离谱了吧😂", nil
}

func TestStreamIsLiteral(t *testing.T) {
	f := &fakeAsker{}
	var partials []string
	out, err := Stream(context.Background(), f, "lol, that's actually insane 😂",
		"Simplified Chinese", "a casual English chat message or comment",
		func(p string) { partials = append(partials, p) })
	if err != nil || out != "笑死，这也太离谱了吧😂" {
		t.Fatalf("out %q, err %v", out, err)
	}
	if len(partials) != 2 || partials[1] != out {
		t.Errorf("partials %q", partials)
	}
	for _, want := range []string{"literally", "do not polish", "add or drop", "awkwardness", "tone", "emoji", "Simplified Chinese"} {
		if !strings.Contains(f.system, want) {
			t.Errorf("system prompt missing %q: %q", want, f.system)
		}
	}
	if !strings.Contains(f.user, "lol, that's actually insane 😂") || !strings.Contains(f.user, "逐字直译") {
		t.Errorf("user prompt %q", f.user)
	}
}

func TestStreamRejectsEmpty(t *testing.T) {
	if _, err := Stream(context.Background(), &fakeAsker{}, "  ", "", "an English email", nil); err == nil {
		t.Error("empty text accepted")
	}
	if _, err := Stream(context.Background(), nil, "hi", "", "an English email", nil); err == nil {
		t.Error("nil asker accepted")
	}
}
