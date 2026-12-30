package imagecard

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/png"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/core/coretest"
	"tomoru/internal/translate"
	"tomoru/internal/ui/shared"
	"tomoru/locales"
)

func TestCard(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) {
		d.ImageEndpoint = &translate.Endpoint{URL: "http://127.0.0.1:1", Model: "m", Format: translate.Index}
		d.Select = func(context.Context) ([]byte, image.Rectangle, error) {
			return nil, image.Rectangle{}, context.Canceled
		}
	})
	closed, picked := false, 0
	d := New(k, func() { closed = true }, func() { picked++ })
	tt := ui.NewTester(d.View, Width, Height)

	k.Screen = "unknown"
	tt.Frame()
	if !tt.HasText(locales.ScreenSelectWhy()) && !tt.HasText(locales.ScreenSelectWhyLinux()) || tt.HasText(locales.TranslateInto()) {
		t.Errorf("no picture: %q", tt.Texts())
	}
	if err := tt.Click(locales.ScreenSelectTurnOn()); err != nil || !k.ScreenAsking {
		t.Errorf("turn on: %v, asking %v", err, k.ScreenAsking)
	}
	k.ScreenAsking, k.Screen = false, "denied"
	tt.Frame()
	if !tt.HasText(locales.GuideSelectSettings()) || !tt.HasText(locales.OpenSystemSettings()) {
		t.Errorf("to System Settings: %q", tt.Texts())
	}
	k.Screen = "granted"
	tt.Frame()
	if err := tt.Click(locales.TranslateScreen()); err != nil || picked != 1 {
		t.Errorf("select: %v, picked %d", err, picked)
	}

	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 600, 120)))
	k.Image = core.ImageView{PNG: b.Bytes(), Running: true}
	tt.Frame()
	if !tt.HasText(locales.ImageTranslating()) || !tt.HasText(locales.ImageNoteLocal()) {
		t.Errorf("translating: %q", tt.Texts())
	}
	k.Image.Text = "艾露娜：克劳德。"
	tt.Frame()
	tt.Advance(16 * time.Millisecond)
	tt.Frame()
	if texts := strings.Join(tt.Texts(), ""); tt.HasText("艾露娜：克劳德。") || !strings.Contains(texts, "艾") {
		t.Errorf("streaming: %q", tt.Texts())
	}
	k.Image.Running = false
	tt.Advance(time.Second)
	tt.Frame()
	if !tt.HasText("艾露娜：克劳德。") {
		t.Errorf("translated: %q", tt.Texts())
	}
	if err := tt.Click(locales.ImageCopyAll()); err != nil {
		t.Fatal(err)
	}
	if tt.Clipboard() != "艾露娜：克劳德。" || !tt.HasText(locales.Copied()) {
		t.Errorf("copied %q, %q", tt.Clipboard(), tt.Texts())
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !tt.HasText(locales.ImageCopyAll()) {
		t.Errorf("still copied: %q", tt.Texts())
	}

	if !tt.HasText(shared.LangName("zh")) {
		t.Errorf("into %q: %q", k.ImageTgt(), tt.Texts())
	}
	if err := tt.Click(locales.TranslateInto()); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(shared.LangName("en")); err != nil {
		t.Fatalf("%v: %q", err, tt.Menu())
	}
	tt.Frame()
	if k.ImageTgt() != "en" || k.Prefs.Tgt != "zh" || !k.Image.Running || !tt.HasText(shared.LangName("en")) {
		t.Errorf("into English: %q, subtitles %q, %+v", k.ImageTgt(), k.Prefs.Tgt, k.Image)
	}

	var long []string
	for i := range 40 {
		long = append(long, fmt.Sprintf("第%d句", i+1))
	}
	k.Image.Text, k.Image.Running = strings.Join(long, "\n\n"), true
	for range 60 {
		tt.Advance(50 * time.Millisecond)
		tt.Frame()
	}
	last, ok := tt.Find("第40句")
	if !ok || last.Y+last.H > Height {
		t.Errorf("the end %v, in a card %d tall", last, Height)
	}
	k.Image.Running = false
	tt.Frame()
	copyButton, ok := tt.Find(locales.ImageCopyAll())
	if !ok || copyButton.Y+copyButton.H > Height {
		t.Errorf("Copy all %v, in a card %d tall: %q", copyButton, Height, tt.Texts())
	}

	k.Image = core.ImageView{PNG: b.Bytes(), Err: errors.New("503 Service Unavailable")}
	tt.Frame()
	if !tt.HasText(locales.ImageFailed()) || !tt.HasText("503 Service Unavailable") || !tt.HasText(locales.Retry()) {
		t.Errorf("failed: %q", tt.Texts())
	}
	late := &url.Error{Op: "Post", URL: translate.CloudURL, Err: context.DeadlineExceeded}
	k.Image = core.ImageView{PNG: b.Bytes(), Via: "cloud", Err: late}
	tt.Frame()
	if !tt.HasText(locales.TranslationFailedCloud()) || tt.HasText(late.Error()) {
		t.Errorf("no answer: %q", tt.Texts())
	}
	k.Image = core.ImageView{PNG: b.Bytes(), Via: "cloud", Err: translate.ErrStalled}
	tt.Frame()
	if !tt.HasText(locales.TranslationFailedCloud()) {
		t.Errorf("no words: %q", tt.Texts())
	}

	if err := tt.Click(locales.Close()); err != nil || !closed {
		t.Errorf("close: %v, closed %v", err, closed)
	}
}

func TestFit(t *testing.T) {
	strip := FitHeight(Width, 1200, 120)
	if strip >= Height || strip < MinHeight {
		t.Errorf("a strip: %d tall", strip)
	}
	if tall := FitHeight(Width, 800, 1200); tall <= strip || tall > Height {
		t.Errorf("a page: %d tall, a strip %d", tall, strip)
	}

	k := coretest.NewWith(func(d *core.Deps) {
		d.ImageEndpoint = &translate.Endpoint{URL: "http://127.0.0.1:1", Model: "m", Format: translate.Index}
	})
	d := New(k, func() {}, func() {})
	peeked := 0
	d.Peek = func() { peeked++ }
	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 1200, 120)))
	k.Image = core.ImageView{PNG: b.Bytes(), Running: true}
	tt := ui.NewTester(d.View, Width, strip)
	tt.Frame()
	waiting, _ := tt.Find(locales.ImageTranslating())
	foot, ok := tt.Find(locales.ImageNoteLocal())
	if !ok || foot.Y+foot.H > float32(strip) || foot.Y-(waiting.Y+waiting.H) < fitLines*lineHeight {
		t.Errorf("waiting at %v, foot %v, in a card %d tall: %q", waiting, foot, strip, tt.Texts())
	}

	if err := tt.Click(locales.ImageZoomIn()); err != nil || peeked != 1 {
		t.Errorf("whole: %v, peeked %d", err, peeked)
	}
}

func TestCardActions(t *testing.T) {
	k := coretest.New()
	copied, saved, pinned := 0, 0, 0
	d := New(k, func() {}, func() {})
	d.CopyPicture = func() error { copied++; return nil }
	d.SavePicture = func(done func(bool, error)) { saved++; done(true, nil) }
	d.Peek = func() { pinned++ }
	tt := ui.NewTester(d.View, Width, Height)

	var b bytes.Buffer
	png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 600, 120)))
	k.Image = core.ImageView{PNG: b.Bytes(), Text: "克劳德：走吧。"}
	tt.Frame()
	for _, label := range []string{locales.ImageTranslateAction(), locales.ImageSave(), locales.ImagePinScreen(), locales.ImageRecognizeText(), locales.ImageCopyPicture()} {
		if !tt.HasText(label) {
			t.Errorf("action %q missing: %q", label, tt.Texts())
		}
	}
	if err := tt.Click(locales.ImageCopyPicture()); err != nil || copied != 1 || !tt.HasText(locales.ImageCopiedPicture()) {
		t.Errorf("copy picture: %v, %d, %q", err, copied, tt.Texts())
	}
	if err := tt.Click(locales.ImageSave()); err != nil || saved != 1 || !tt.HasText(locales.ImageSaved()) {
		t.Errorf("save: %v, %d, %q", err, saved, tt.Texts())
	}
	if err := tt.Click(locales.ImagePinScreen()); err != nil || pinned != 1 {
		t.Errorf("pin: %v, %d", err, pinned)
	}

	// Recognized text shows verbatim for selecting, is not copied on
	// its own, and offers translation.
	k.Image = core.ImageView{PNG: b.Bytes(), Mode: core.ImageOCR, OCR: "HP 120\nクラウド：行くぞ。"}
	tt.Frame()
	if !tt.HasText("HP 120\nクラウド：行くぞ。") && !strings.Contains(strings.Join(tt.Texts(), ""), "HP 120") {
		t.Errorf("recognized: %q", tt.Texts())
	}
	if tt.Clipboard() == k.Image.OCR {
		t.Errorf("recognized text copied without asking: %q", tt.Clipboard())
	}
	if !tt.HasText(locales.ImageSelectHint()) || !tt.HasText(locales.ImageCopySelected()) || !tt.HasText(locales.ImageCopyAll()) {
		t.Errorf("copy choices missing: %q", tt.Texts())
	}
	if info, ok := tt.Access(locales.ImageCopySelected()); !ok || !info.Disabled {
		t.Errorf("copy selected with nothing selected: %+v, %v", info, ok)
	}
	if !tt.HasText(locales.ImageTranslateRecognized()) {
		t.Errorf("translate recognized missing: %q", tt.Texts())
	}

	// Dragging over part of it, then Copy selected, copies just that part.
	r, ok := tt.Find(k.Image.OCR)
	if !ok {
		t.Fatalf("recognized text not found: %q", tt.Texts())
	}
	y := r.Y + 10
	tt.Press(r.X+2, y)
	tt.Frame()
	tt.Move(r.X+60, y)
	tt.Frame()
	tt.Release(r.X+60, y)
	tt.Frame()
	if info, ok := tt.Access(locales.ImageCopySelected()); !ok || info.Disabled {
		t.Errorf("copy selected after selecting: %+v, %v", info, ok)
	}
	if err := tt.Click(locales.ImageCopySelected()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if got := tt.Clipboard(); got == "" || got == k.Image.OCR || !strings.HasPrefix(k.Image.OCR, got) || !tt.HasText(locales.Copied()) {
		t.Errorf("copy selected: clipboard %q, %q", got, tt.Texts())
	}
	// Copy all still copies the whole recognized text at once.
	if err := tt.Click(locales.ImageCopyAll()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.Clipboard() != k.Image.OCR {
		t.Errorf("copy all: clipboard %q", tt.Clipboard())
	}

	// Recognize before recognition: it recognizes first, then shows
	// the text for selecting instead of copying it.
	k.Image = core.ImageView{PNG: b.Bytes(), Text: "克劳德：走吧。"}
	tt.Frame()
	if err := tt.Click(locales.ImageRecognizeText()); err != nil {
		t.Fatal(err)
	}
	if k.Image.Mode != core.ImageOCR || !k.Image.Running {
		t.Errorf("recognize starts recognition: %+v", k.Image)
	}
	k.Image.OCR, k.Image.Running = "クラウド：行くぞ。", false
	tt.Frame()
	if tt.Clipboard() == k.Image.OCR || !tt.HasText(locales.ImageSelectHint()) {
		t.Errorf("after recognition: clipboard %q, %q", tt.Clipboard(), tt.Texts())
	}
	if k.Image.Text != "克劳德：走吧。" {
		t.Errorf("translation kept: %+v", k.Image)
	}
	// Asking again with the text already there only shows it.
	if err := tt.Click(locales.ImageTranslateAction()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click(locales.ImageRecognizeText()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Image.Mode != core.ImageOCR || k.Image.Running {
		t.Errorf("recognized text shown again: %+v", k.Image)
	}

	// An OCR failure does not show under the translation.
	k.Image = core.ImageView{PNG: b.Bytes(), Text: "克劳德：走吧。", Err: errors.New("boom"), ErrMode: core.ImageOCR}
	tt.Frame()
	if tt.HasText(locales.ImageFailed()) || tt.HasText(locales.ImageOCRFailed()) || tt.HasText("boom") {
		t.Errorf("the other mode's error shown: %q", tt.Texts())
	}
	k.Image.Mode = core.ImageOCR
	tt.Frame()
	if !tt.HasText(locales.ImageOCRFailed()) || !tt.HasText("boom") {
		t.Errorf("its own mode's error missing: %q", tt.Texts())
	}
}

// Saving, copying and pinning the original picture must work while a
// translation or recognition is still running, without cancelling it:
// the picture bytes exist already and none of them needs the result.
func TestCardActionsWhileRunning(t *testing.T) {
	for _, mode := range []core.ImageMode{core.ImageTranslate, core.ImageOCR} {
		k := coretest.New()
		copied, pinned := 0, 0
		var finishSave func(bool, error)
		d := New(k, func() {}, func() {})
		d.CopyPicture = func() error { copied++; return nil }
		d.SavePicture = func(done func(bool, error)) { finishSave = done }
		d.Peek = func() { pinned++ }
		tt := ui.NewTester(d.View, Width, Height)

		var b bytes.Buffer
		png.Encode(&b, image.NewRGBA(image.Rect(0, 0, 600, 120)))
		k.Image = core.ImageView{PNG: b.Bytes(), Mode: mode, Running: true, Text: "克劳", OCR: "クラ"}
		tt.Frame()

		// Save opens its dialog right away; a second click while it is
		// open does not open another.
		if err := tt.Click(locales.ImageSave()); err != nil || finishSave == nil {
			t.Fatalf("mode %d save while running: %v, dialog %v", mode, err, finishSave != nil)
		}
		first := finishSave
		finishSave = nil
		tt.Click(locales.ImageSave())
		if finishSave != nil {
			t.Errorf("mode %d: second save dialog opened", mode)
		}
		// The run keeps streaming while the dialog is open.
		k.Image.Text, k.Image.OCR = "克劳德：走", "クラウド：行"
		tt.Frame()
		if !k.Image.Running {
			t.Errorf("mode %d: save cancelled the run: %+v", mode, k.Image)
		}
		// Canceling the dialog leaves the run and its text alone.
		first(false, nil)
		tt.Frame()
		if !k.Image.Running || k.Image.Text != "克劳德：走" || k.Image.OCR != "クラウド：行" {
			t.Errorf("mode %d: cancel disturbed the run: %+v", mode, k.Image)
		}
		// Saving again after cancel works, and reporting success shows
		// the note without stopping the run.
		if err := tt.Click(locales.ImageSave()); err != nil || finishSave == nil {
			t.Fatalf("mode %d save again: %v", mode, err)
		}
		finishSave(true, nil)
		tt.Frame()
		if !tt.HasText(locales.ImageSaved()) || !k.Image.Running {
			t.Errorf("mode %d: saved note %q, running %v", mode, tt.Texts(), k.Image.Running)
		}

		if err := tt.Click(locales.ImageCopyPicture()); err != nil || copied != 1 || !k.Image.Running {
			t.Errorf("mode %d copy while running: %v, %d, running %v", mode, err, copied, k.Image.Running)
		}
		if err := tt.Click(locales.ImagePinScreen()); err != nil || pinned != 1 || !k.Image.Running {
			t.Errorf("mode %d pin while running: %v, %d, running %v", mode, err, pinned, k.Image.Running)
		}
	}
}
