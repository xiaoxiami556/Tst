package settings

import (
	"errors"
	"fmt"
	"math"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"

	"tomoru/internal/core"
	"tomoru/internal/core/coretest"
	"tomoru/internal/history"
	"tomoru/internal/learn"
	"tomoru/internal/models"
	"tomoru/internal/prefs"
	"tomoru/internal/scene"
	"tomoru/internal/translate"
	"tomoru/internal/ui/kit"
	"tomoru/internal/ui/shared"
	"tomoru/internal/ui/subtitle"
	"tomoru/locales"
)

func TestPages(t *testing.T) {
	for tab, want := range map[shared.Page]string{
		"general":   locales.AutoStart(),
		"subtitles": locales.ColorScheme(),
		"engines":   locales.DraftLabel(),
		"about":     locales.AboutLicense(),
	} {
		s := New(coretest.New(), &coretest.Nav{})
		s.Tab = tab
		tt := ui.NewTester(s.View, Width, 1200)
		if !tt.HasText(want) {
			t.Errorf("%s: no %q in %q", tab, want, tt.Texts())
		}
	}
}

func TestResetStyle(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	k.Prefs.TgtSize = 40
	tt := ui.NewTester(s.View, Width, 1400)
	if err := tt.Click(locales.ResetStyle()); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.TgtSize != 28 {
		t.Errorf("translation size %v", k.Prefs.TgtSize)
	}
}

func TestCustomColor(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	tt := ui.NewTester(s.View, Width, 1600)
	if tt.HasText(locales.SrcColor()) {
		t.Error("custom colors with a scheme chosen")
	}
	if err := tt.Click(locales.SchemeCustom()); err != nil {
		t.Fatal(err)
	}
	if tt.Frame(); !tt.HasText(locales.SrcColor()) || !tt.HasText(locales.CustomColor()) {
		t.Fatalf("no custom colors in %q", tt.Texts())
	}
	if err := tt.Click(locales.CustomColor()); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click("Red"); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.SrcColor != "#ef4444" || k.Prefs.TgtColor != subtitle.Schemes[0].Tgt {
		t.Errorf("colors %s %s", k.Prefs.SrcColor, k.Prefs.TgtColor)
	}
	if err := tt.Click(locales.SchemeSakura()); err != nil {
		t.Fatal(err)
	}
	if tt.Frame(); tt.HasText(locales.SrcColor()) {
		t.Error("custom colors after a scheme is chosen")
	}
}

func TestScheme(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	k.Prefs.Edge = prefs.EdgeOutline
	tt := ui.NewTester(s.View, Width, 1400)
	if err := tt.Click(locales.SchemeSakura()); err != nil {
		t.Fatal(err)
	}
	if p := k.Prefs; p.SrcColor != "#ffffff" || p.TgtColor != "#ffb3cf" || p.EdgeColor != "#4a1030" {
		t.Errorf("colors %s %s %s", p.SrcColor, p.TgtColor, p.EdgeColor)
	}
}

func TestStyleTellsOverlay(t *testing.T) {
	k := coretest.New()
	changes := 0
	k.OnChange(func() { changes++ })
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	tt := ui.NewTester(s.View, Width, 1400)
	for range 10 {
		tt.Advance(time.Second)
	}
	if changes != 0 {
		t.Errorf("%d changes while the preview rolled", changes)
	}
	if err := tt.Click(locales.SchemeSakura()); err != nil {
		t.Fatal(err)
	}
	if changes == 0 || k.Preferences().TgtColor != "#ffb3cf" {
		t.Errorf("%d changes, translation color %s", changes, k.Preferences().TgtColor)
	}
}

func TestShortcut(t *testing.T) {
	k := coretest.New()
	nav := &coretest.Nav{}
	s := New(k, nav)
	s.Tab = "general"
	tt := ui.NewTester(s.View, Width, 900)
	record := func() {
		t.Helper()
		r, ok := tt.Find(kit.ShortcutKeys(k.Prefs.Shortcut)[0])
		if !ok {
			t.Fatalf("no keycaps: %q", tt.Texts())
		}
		tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
		tt.Frame()
		if !tt.HasText(locales.ShortcutRecording()) {
			t.Fatalf("not recording: %q", tt.Texts())
		}
	}
	record()
	tt.Key(0, ui.KeyK)
	if !tt.HasText(locales.ShortcutNeedsModifier()) && !tt.HasText(locales.ShortcutNeedsModifierWin()) || k.Prefs.Shortcut != prefs.DefaultShortcut {
		t.Errorf("K alone: %s, %q", k.Prefs.Shortcut, tt.Texts())
	}
	tt.Key(ui.Super|ui.Shift, ui.KeyK)
	if k.Prefs.Shortcut != "Shift+Cmd+K" || nav.Shortcut != "Shift+Cmd+K" || !tt.HasText(kit.ShortcutKeys("Cmd+K")[0]) || tt.HasText(locales.ShortcutRecording()) {
		t.Errorf("⇧⌘K: %s %s, %q", k.Prefs.Shortcut, nav.Shortcut, tt.Texts())
	}
	record()
	tt.Key(ui.Super, ui.KeySpace)
	if k.Prefs.Shortcut != "Shift+Cmd+K" || !tt.HasText(locales.ShortcutTaken(kit.ShortcutText("Cmd+Space"))) {
		t.Errorf("taken: %s, %q", k.Prefs.Shortcut, tt.Texts())
	}
	record()
	tt.Key(0, ui.KeyEscape)
	if tt.HasText(locales.ShortcutRecording()) || k.Prefs.Shortcut != "Shift+Cmd+K" {
		t.Errorf("escape: %s, %q", k.Prefs.Shortcut, tt.Texts())
	}

	r, ok := tt.Find("S")
	if !ok || !tt.HasText(locales.ImageShortcut()) {
		t.Fatalf("no picture's field: %q", tt.Texts())
	}
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	tt.Key(ui.Super|ui.Shift, ui.KeyK)
	if k.Prefs.ImageShortcut != prefs.DefaultImageShortcut || !tt.HasText(locales.ShortcutDuplicate(kit.ShortcutText("Shift+Cmd+K"))) {
		t.Errorf("the other's keys: %s, %q", k.Prefs.ImageShortcut, tt.Texts())
	}
	r, _ = tt.Find("S")
	tt.ClickAt(r.X+r.W/2, r.Y+r.H/2)
	tt.Frame()
	if !tt.HasText(locales.ShortcutRecording()) {
		t.Fatalf("not recording again: %v %q", r, tt.Texts())
	}
	tt.Key(ui.Ctrl|ui.Alt, ui.KeyP)
	if k.Prefs.ImageShortcut != "Ctrl+Alt+P" || nav.Image != "Ctrl+Alt+P" || k.Prefs.Shortcut != "Shift+Cmd+K" {
		t.Errorf("⌃⌥P: picture's %s (%s), start's %s", k.Prefs.ImageShortcut, nav.Image, k.Prefs.Shortcut)
	}
}

func enginesPage(t *testing.T, m *coretest.Models) (*core.Core, *Settings, *ui.Tester) {
	t.Helper()
	k := coretest.NewWith(func(d *core.Deps) {
		if m != nil {
			d.Models = m
		}
	})
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	return k, s, ui.NewTester(s.View, Width, 1800)
}

func inUseName(k *core.Core, kind core.Kind) string {
	for _, f := range k.Families(kind) {
		if slices.ContainsFunc(f, func(e core.Engine) bool { return e.ID == k.InUse(kind) }) {
			return shared.FamilyName(f)
		}
	}
	return ""
}

func pictureEngine(k *core.Core) string {
	id, _ := k.ImageEngineID()
	e, ok := k.Engine(core.MT, id)
	if !ok {
		e.ID = id
	}
	return shared.EngineName(e)
}

func choose(t *testing.T, tt *ui.Tester, k *core.Core, kind core.Kind, name string) {
	t.Helper()
	tt.Frame()
	if err := tt.Click(inUseName(k, kind)); err != nil {
		t.Fatal(err)
	}
	if err := tt.ChooseMenuItem(name); err != nil {
		t.Fatalf("%v: menu %q", err, tt.Menu())
	}
	tt.Frame()
}

func TestAddEndpoint(t *testing.T) {
	k, _, tt := enginesPage(t, nil)
	for _, want := range []string{locales.EngineIndexCloud(), locales.EngineCloudThanks(), "2B", "9B", "35B"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	for _, gone := range []string{locales.CloudSendsText(), "Index-Translate 2B", "Hy-MT", locales.TagLocal()} {
		if tt.HasText(gone) {
			t.Errorf("%q shows: %q", gone, tt.Texts())
		}
	}
	if err := tt.Click("GitHub"); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 1 || got[0] != core.CloudRepo {
		t.Errorf("opened %q", got)
	}
	if err := tt.Click(locales.EngineIndexCloud()); err != nil {
		t.Fatal(err)
	}
	want := []string{locales.TagLocal(), "Index-Translate", "Hy-MT", "-", locales.TagCloud(), locales.EngineIndexCloud(), locales.EngineHyMtCloud(), "-", locales.AddApi() + "…"}
	if got := tt.Menu(); !slices.Equal(got, want) {
		t.Errorf("menu %q, want %q", got, want)
	}
	if err := tt.ChooseMenuItem(locales.AddApi() + "…"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.EndpointIntro()) {
		t.Fatalf("no form: %q", tt.Texts())
	}
	if err := tt.Click(locales.EndpointName()); err != nil {
		t.Fatal(err)
	}
	for i, text := range []string{"Mine", "http://localhost:11434/v1", "qwen3"} {
		if i > 0 {
			tt.Key(0, ui.KeyTab)
		}
		tt.Type(text)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(k.Prefs.Endpoints) != 1 || k.Prefs.Endpoints[0].URL != "http://localhost:11434" || k.Prefs.Endpoints[0].Model != "qwen3" {
		t.Fatalf("endpoints %+v", k.Prefs.Endpoints)
	}
	if k.Prefs.MT != "cloud" || tt.HasText(locales.EndpointIntro()) {
		t.Errorf("saved: in use %q, texts %q", k.Prefs.MT, tt.Texts())
	}
	choose(t, tt, k, core.MT, "Mine")
	if k.Prefs.MT != "custom:"+k.Prefs.Endpoints[0].ID || !tt.HasText("qwen3") || !tt.HasText("localhost:11434") {
		t.Errorf("engine %q, texts %q", k.Prefs.MT, tt.Texts())
	}

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(k.Prefs.Endpoints) != 0 || !tt.HasText(locales.EndpointDeletedInUse("Mine")) {
		t.Fatalf("endpoints %+v, texts %q", k.Prefs.Endpoints, tt.Texts())
	}
	if err := tt.Click(locales.Undo()); err != nil {
		t.Fatal(err)
	}
	if len(k.Prefs.Endpoints) != 1 || k.Prefs.MT != "custom:"+k.Prefs.Endpoints[0].ID {
		t.Errorf("after undo: endpoints %+v, engine %q", k.Prefs.Endpoints, k.Prefs.MT)
	}
}

func TestDownloadThenUse(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{}}
	k, s, tt := enginesPage(t, m)
	if got := metaOf(s, core.MT, "Index-Translate"); got != locales.SizesNotDownloaded(2) {
		t.Errorf("state %q", got)
	}
	choose(t, tt, k, core.MT, "Index-Translate")
	for _, want := range []string{locales.ModelSizes(), "2B", "9B", shared.SizeNote(models.All[0]), shared.ModelNote(models.All[0], models.Status{}, k.Runs(models.All[0]))[1]} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if k.Prefs.MT != "cloud" {
		t.Fatalf("not downloaded, used: %q", k.Prefs.MT)
	}
	if err := tt.Click("2B"); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.MT != "cloud" || k.Chosen(core.MT) != "cloud" {
		t.Fatalf("not downloaded, chose: in use %q, chosen %q", k.Prefs.MT, k.Chosen(core.MT))
	}
	if err := tt.Click(locales.DownloadModel()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Downloads, []string{"local-2b"}) || k.Prefs.MT != "cloud" || k.Chosen(core.MT) != "cloud" {
		t.Fatalf("downloads %q, in use %q, chosen %q", m.Downloads, k.Prefs.MT, k.Chosen(core.MT))
	}
	m.St["local-2b"] = models.Status{State: models.Downloading, Done: 400 << 20, Total: models.All[0].Size}
	k.Changed()
	tt.Frame()
	if !tt.HasText(locales.Downloading(shared.Size(400<<20), shared.Size(models.All[0].Size))) {
		t.Fatalf("no progress: %q", tt.Texts())
	}
	if err := tt.Click(locales.Done()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(shared.SizeNote(models.All[0])) || !tt.HasText("Index-Translate 2B") || !tt.HasText(locales.Downloading(shared.Size(400<<20), shared.Size(models.All[0].Size))) {
		t.Fatalf("the download off the dialog: %q", tt.Texts())
	}
	if err := tt.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(m.Cancels, []string{"local-2b"}) {
		t.Errorf("cancels %q", m.Cancels)
	}
	m.St["local-2b"] = models.Status{State: models.Ready}
	k.Changed()
	tt.Frame()
	if k.Prefs.MT != "cloud" || !tt.HasText(locales.ModelDownloaded("Index-Translate 2B")) {
		t.Fatalf("downloaded: in use %q, texts %q", k.Prefs.MT, tt.Texts())
	}
	if err := tt.Click(locales.Use()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.MT != "local-2b" || !tt.HasText(locales.Downloaded()) {
		t.Errorf("used: in use %q, texts %q", k.Prefs.MT, tt.Texts())
	}
	choose(t, tt, k, core.MT, locales.EngineIndexCloud())
	if !strings.HasPrefix(k.Prefs.MT, "cloud") {
		t.Fatalf("the cloud chosen, in use %q", k.Prefs.MT)
	}
	choose(t, tt, k, core.MT, "Index-Translate")
	if k.Prefs.MT != "local-2b" {
		t.Errorf("the family chosen again: in use %q", k.Prefs.MT)
	}
}

func TestTooLarge(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) {
		d.Models = &coretest.Models{St: map[string]models.Status{}}
		d.Memory = func() (uint64, bool) { return 8 << 30, true }
	})
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 1800)
	choose(t, tt, k, core.MT, "Index-Translate")
	if !tt.HasText(locales.TooLarge(16, 8)) {
		t.Errorf("not said: %q", tt.Texts())
	}
	n := 0
	for _, text := range tt.Texts() {
		if text == locales.DownloadModel() {
			n++
		}
	}
	if n != 1 {
		t.Errorf("%d downloads offered, want the 2B's: %q", n, tt.Texts())
	}
}

func TestDeleteModel(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"local-2b": {State: models.Ready}}}
	k, _, tt := enginesPage(t, m)
	if _, ok := tt.Find("Index-Translate 2B"); !ok {
		t.Fatalf("not under Storage: %q", tt.Texts())
	}
	e, _ := k.Engine(core.MT, "local-2b")
	question, size := locales.AskDeleteModel(shared.EngineName(e)), shared.Size(e.Model.Size)

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(question) || !tt.HasText(locales.AskDeleteModelDetail(size)) {
		t.Fatalf("not asked: texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText(question) || len(m.St) != 1 {
		t.Fatalf("after Escape: models %v, texts %q", m.St, tt.Texts())
	}
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(m.St) != 0 || !tt.HasText(locales.ModelDeleted(shared.EngineName(e))) {
		t.Fatalf("models %v, texts %q", m.St, tt.Texts())
	}

	m.St["local-2b"] = models.Status{State: models.Ready}
	k.SetEngine("local-2b")
	tt.Frame()
	if k.Prefs.MT != "local-2b" {
		t.Fatalf("in use %q", k.Prefs.MT)
	}
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(question) || !tt.HasText(locales.AskDeleteModelInUse(shared.CloudName, size)) {
		t.Fatalf("not said: texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if len(m.St) != 0 || k.Prefs.MT != "cloud" {
		t.Errorf("models %v, in use %q", m.St, k.Prefs.MT)
	}
}

func TestDiscardChanges(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	tt := ui.NewTester(s.View, Width, 1400)
	open := func() {
		t.Helper()
		s.editAPI(&s.learnAPI, prefs.Endpoint{})
		tt.Frame()
	}
	open()
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if tt.HasText(locales.EndpointIntro()) {
		t.Fatalf("open without changes: texts %q", tt.Texts())
	}
	open()
	if err := tt.Click(locales.EndpointName()); err != nil {
		t.Fatal(err)
	}
	tt.Type("Mine")
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(locales.EndpointIntro()) || !tt.HasText(locales.AskDiscard()) {
		t.Fatalf("not asked: texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !tt.HasText(locales.EndpointIntro()) || tt.HasText(locales.AskDiscard()) || !tt.HasText(locales.Save()) {
		t.Fatalf("not back to editing: texts %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if err := tt.Click(locales.Discard()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(locales.EndpointIntro()) || len(k.Prefs.Endpoints) != 0 {
		t.Errorf("endpoints %+v, texts %q", k.Prefs.Endpoints, tt.Texts())
	}
}

func TestRecognitionCloud(t *testing.T) {
	k, s, tt := enginesPage(t, nil)
	if got := metaOf(s, core.ASR, locales.EngineQwenAsr()); got != locales.NeedsKey() {
		t.Errorf("state %q", got)
	}
	if got := metaOf(s, core.ASR, locales.EngineOpenAi()); got != locales.NeedsKeyOrServer() {
		t.Errorf("state %q", got)
	}
	choose(t, tt, k, core.ASR, locales.EngineQwenAsr())
	if !tt.HasText(locales.EngineQwenAsrDescription()) || !tt.HasText(locales.AsrCloudIntro()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if k.Prefs.ASR != prefs.SystemASR() {
		t.Fatalf("not set up, used: %q", k.Prefs.ASR)
	}
	if err := tt.Click(locales.EndpointKey()); err != nil {
		t.Fatal(err)
	}
	tt.Type("sk-1")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a := k.API(core.QwenCloud); k.Prefs.ASR != prefs.SystemASR() || !a.Key || a.Model != "qwen-audio-3.1-asr-flash-streaming" {
		t.Errorf("after saving: in use %q, %+v", k.Prefs.ASR, a)
	}
	if !tt.HasText("qwen-audio-3.1-asr-flash-streaming") || !tt.HasText("dashscope.aliyuncs.com") || !tt.HasText(locales.KeySaved()) || tt.HasText(locales.AsrCloudIntro()) {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.Use()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.ASR != core.QwenCloud || tt.HasText(locales.EngineQwenAsrDescription()) && tt.HasText(locales.Done()) {
		t.Errorf("set up, not used: %q, texts %q", k.Prefs.ASR, tt.Texts())
	}
	if err := tt.Click(locales.Edit()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.AsrCloudIntro()) {
		t.Fatalf("no form: %q", tt.Texts())
	}
	if err := tt.Click(locales.Cancel()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(locales.AsrCloudIntro()) {
		t.Errorf("the form stays: %q", tt.Texts())
	}

	choose(t, tt, k, core.ASR, locales.EngineOpenAi())
	if tt.HasText(locales.AsrCloudHost()) {
		t.Errorf("the address shows: %q", tt.Texts())
	}
	if err := tt.Click(locales.ModelAndAddress()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for field, text := range map[string]string{locales.EndpointKey(): "sk-2", locales.AsrCloudHost(): "https://api.groq.com/openai/v1"} {
		if err := tt.Click(field); err != nil {
			t.Fatal(err)
		}
		tt.Type(text)
	}
	for _, d := range s.svc {
		if d.open {
			k.Tests[d.test] = core.TestResult{Took: 420 * time.Millisecond, Redecodes: true}
		}
	}
	tt.Frame()
	if !tt.HasText(locales.TestSucceeded("420")) || !tt.HasText(locales.AsrOpenAiRedecodes()) {
		t.Errorf("a test without live transcription: %q", tt.Texts())
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.ASR != core.QwenCloud || !k.API(core.OpenAI).Key || !tt.HasText("gpt-live-transcribe") || !tt.HasText("api.groq.com") {
		t.Errorf("in use %q, %+v, texts %q", k.Prefs.ASR, k.Prefs.ASRAPIs, tt.Texts())
	}
}

func TestOwnServerWithoutKey(t *testing.T) {
	k, _, tt := enginesPage(t, nil)
	choose(t, tt, k, core.ASR, locales.EngineOpenAi())
	for _, step := range []string{locales.ModelAndAddress(), locales.AsrCloudHost()} {
		if err := tt.Click(step); err != nil {
			t.Fatal(err)
		}
		tt.Frame()
	}
	tt.Type("http://192.168.1.8:8080")
	tt.Frame()
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a := k.API(core.OpenAI); a.URL != "http://192.168.1.8:8080" || a.Key || !k.Usable(core.Engine{ID: core.OpenAI, Kind: core.ASR, Cloud: true}) || !tt.HasText("gpt-live-transcribe") || !tt.HasText("192.168.1.8:8080") {
		t.Errorf("saved %+v, texts %q", a, tt.Texts())
	}
}

func TestSetupFormKeptBesideServiceMissingItsKey(t *testing.T) {
	k, s, tt := enginesPage(t, nil)
	k.UpdatePrefs(func(p *prefs.Prefs) { p.ASR = core.QwenCloud })
	choose(t, tt, k, core.ASR, locales.EngineOpenAi())
	tested := 0
	for _, d := range s.svc {
		if d.open && d.service.ID == core.OpenAI {
			k.Tests[d.test] = core.TestResult{Took: 420 * time.Millisecond, Redecodes: true}
			tested++
		}
	}
	tt.Frame()
	tt.Frame()
	if tested != 1 || !tt.HasText(locales.TestSucceeded("420")) {
		t.Errorf("%d forms tested, texts %q", tested, tt.Texts())
	}
}

func TestCloudSizes(t *testing.T) {
	k, _, tt := enginesPage(t, nil)
	for _, want := range []string{"2B", "9B", "35B"} {
		if !tt.HasText(want) {
			t.Fatalf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("9B"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.MT != "cloud-9b" {
		t.Errorf("in use %q", k.Prefs.MT)
	}
}

func TestTranslationCloud(t *testing.T) {
	k, _, tt := enginesPage(t, nil)
	choose(t, tt, k, core.MT, locales.EngineHyMtCloud())
	if !tt.HasText(locales.EngineHyMtCloudDescription()) || !tt.HasText(locales.MtHyMtIntro()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if k.Prefs.MT == core.HyMTCloud {
		t.Fatal("not set up, used")
	}
	if err := tt.Click(locales.ModelAndAddress()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if err := tt.Click("Pro"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(locales.EndpointKey()); err != nil {
		t.Fatal(err)
	}
	tt.Type("sk-th")
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if a := k.API(core.HyMTCloud); k.Prefs.MT == core.HyMTCloud || !a.Key || a.Model != "hy-mt3-pro" || len(k.Prefs.ASRAPIs) != 0 {
		t.Errorf("after saving: in use %q, %+v", k.Prefs.MT, k.Prefs.MTAPIs)
	}
	if !tt.HasText("hy-mt3-pro") || !tt.HasText("tokenhub.tencentmaas.com") {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.Use()); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.MT != core.HyMTCloud {
		t.Errorf("set up, not used: %q", k.Prefs.MT)
	}
}

func TestDeafRecognizer(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"sensevoice-small": {State: models.Ready}}}
	k, s, tt := enginesPage(t, m)
	k.Prefs.Src, k.Prefs.Tgt = "fr", "zh"
	if prefs.SystemASR() == "" {
		k.Prefs.ASR = core.OpenAI
	}
	fr, en := shared.LangName("fr"), shared.LangName("en")
	if got := metaOf(s, core.ASR, "SenseVoice"); got != locales.DoesntHear(fr) {
		t.Errorf("state %q", got)
	}
	choose(t, tt, k, core.ASR, "SenseVoice")
	if k.Prefs.ASR == "sensevoice-small" || !tt.HasText(locales.DoesntHearSwitch(fr, en)) || !tt.HasText(locales.SupportedLanguages()) {
		t.Fatalf("used without asking: %q, texts %q", k.Prefs.ASR, tt.Texts())
	}
	if err := tt.Click(locales.Use()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.ASR != "sensevoice-small" || k.Prefs.Src != "en" || tt.HasText(locales.DoesntHearSwitch(fr, en)) {
		t.Errorf("in use %q, hears %q, texts %q", k.Prefs.ASR, k.Prefs.Src, tt.Texts())
	}
}

func TestEndpointTest(t *testing.T) {
	_, s, tt := enginesPage(t, nil)
	k := s.core
	s.editAPI(&s.learnAPI, prefs.Endpoint{Name: "DeepSeek", URL: "https://api.deepseek.com", Model: "m"})
	tt.Frame()
	if !tt.HasText(locales.EndpointIntro()) {
		t.Errorf("says not which APIs work: %q", tt.Texts())
	}
	for _, c := range []struct {
		r    core.TestResult
		want []string
	}{
		{core.TestResult{Text: "大家晚上好。", Took: 812 * time.Millisecond}, []string{locales.TestSucceeded("812"), "大家晚上好。"}},
		{core.TestResult{Took: 1300 * time.Millisecond}, []string{locales.TestFailed("1300"), locales.TestNoTranslation()}},
		{core.TestResult{Err: translate.ErrOnlyThinking, Took: 1300 * time.Millisecond}, []string{locales.TestFailed("1300"), locales.TestOnlyThinking()}},
		{core.TestResult{Text: "大家晚上好。", Vision: prefs.VisionYes}, []string{"大家晚上好。", locales.ReadsPictures()}},
		{core.TestResult{Text: "大家晚上好。", Vision: prefs.VisionNo}, []string{"大家晚上好。", locales.ReadsNoPictures()}},
	} {
		k.Tests[s.learnAPI.test] = c.r
		tt.Frame()
		for _, want := range c.want {
			if !tt.HasText(want) {
				t.Errorf("%+v: no %q in %q", c.r, want, tt.Texts())
			}
		}
	}
}

func TestEndpointFormat(t *testing.T) {
	_, s, tt := enginesPage(t, nil)
	s.editAPI(&s.learnAPI, prefs.Endpoint{Name: "Mine", URL: "http://127.0.0.1:8080", Model: "m"})
	tt.Frame()
	if err := tt.Click(locales.EndpointFormatChat()); err != nil {
		t.Fatal(err)
	}
	if got, want := tt.Menu(), []string{locales.EndpointFormatChat(), "Index-Translate", "Hy-MT"}; !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Hy-MT"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if s.learnAPI.e.Format != "hy-mt" {
		t.Errorf("format %q", s.learnAPI.e.Format)
	}
}

func TestImageEngine(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) {
		d.Models = &coretest.Models{St: map[string]models.Status{"local-2b": {State: models.Ready}}}
	})
	k.SaveEndpoint(prefs.Endpoint{Name: "Text only", URL: "https://api.deepseek.com", Model: "m"}, "")
	k.Prefs.Endpoints[0].Vision = prefs.VisionNo
	k.SaveEndpoint(prefs.Endpoint{Name: "Qwen-VL", URL: "https://dashscope.aliyuncs.com", Model: "qwen-vl"}, "")
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 1800)
	for _, want := range []string{locales.ImageTitle(), locales.Engine(), locales.ImageShortcutRow()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click(pictureEngine(k)); err != nil {
		t.Fatalf("no picture's engine: %v, %q", err, tt.Texts())
	}
	if got, want := tt.Menu(), []string{locales.TagLocal(), "Index-Translate 2B", "-", locales.TagCloud(), "Index-Translate 2B", "Index-Translate 9B", "Index-Translate 35B", "Qwen-VL"}; !slices.Equal(got, want) {
		t.Fatalf("menu %q, want %q", got, want)
	}
	tt.Frame()
	if err := tt.ChooseMenuItem("Index-Translate 9B"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.ImageMT != "cloud-9b" {
		t.Errorf("pictures with %q, texts %q", k.Prefs.ImageMT, tt.Texts())
	}
}

func TestScenes(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	tt := ui.NewTester(s.View, Width, 1200)
	for _, want := range []string{locales.TabScenes(), locales.SceneGeneral(), locales.EmailSceneName(), locales.SceneInUse(), locales.NoTermsYet()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click(locales.NewScene()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(k.Scenes) != 3 || !tt.HasText(locales.UseScene()) || !tt.HasText(locales.SceneAbout()) || tt.HasText(locales.NoScenes()) {
		t.Fatalf("%d scenes, texts %q", len(k.Scenes), tt.Texts())
	}
	id := k.Scenes[2].ID

	if err := tt.Click(locales.NewTerm()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for i, text := range []string{"クラウド", "克劳德", "クラウト、グラウド"} {
		if i > 0 {
			tt.Key(0, ui.KeyTab)
		}
		tt.Type(text)
	}
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	if terms := k.Scenes[2].Terms; len(terms) != 1 || terms[0].Tgt != "克劳德" || !slices.Equal(terms[0].Heard, []string{"クラウト", "グラウド"}) {
		t.Fatalf("terms %+v", terms)
	}
	r, ok := tt.Find(locales.TermHeard())
	if !ok {
		t.Fatal("no column of the ways misheard")
	}
	tt.ClickAt(r.X+20, r.Y+r.H+30)
	tt.Frame()
	if !tt.Focused(locales.TermHeard()) {
		t.Fatal("the cell has no keyboard")
	}
	tt.Key(0, ui.KeyEnd)
	tt.Type(locales.TermHeardSep())
	tt.Frame()
	tt.Type("黒ウド")
	tt.Frame()
	if heard := k.Scenes[2].Terms[0].Heard; !slices.Equal(heard, []string{"クラウト", "グラウド", "黒ウド"}) {
		t.Errorf("heard %q", heard)
	}

	if err := tt.Click(locales.UseScene()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.Scene != id || tt.HasText(locales.UseScene()) {
		t.Errorf("in use %q, texts %q", k.Prefs.Scene, tt.Texts())
	}

	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(k.Scenes[2].Terms) != 0 || !tt.HasText(locales.DeletedItem("クラウド")) {
		t.Fatalf("terms %+v, texts %q", k.Scenes[2].Terms, tt.Texts())
	}
	name := shared.SceneName(k.Scenes[2])
	if err := tt.Click(locales.DeleteScene()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if len(k.Scenes) != 2 || k.Prefs.Scene != "" || !tt.HasText(locales.SceneGeneral()) || !tt.HasText(locales.DeletedItem(name)) {
		t.Errorf("%d scenes, in use %q, texts %q", len(k.Scenes), k.Prefs.Scene, tt.Texts())
	}
}

func TestHistory(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) { d.HistoryDir = t.TempDir() })
	s := New(k, &coretest.Nav{})
	id := k.AddScene("FF7")
	k.AddTerm(id, scene.Term{Src: "クラウド", Tgt: "克劳德", Heard: []string{"黒ウド"}})
	start := time.Date(2026, 10, 19, 15, 30, 0, 0, time.Local)
	k.History = core.HistoryView{Loaded: true, Records: []history.Record{
		{Path: "/h/gone.jsonl", Head: history.Head{Scene: "gone", Name: "Old", Src: "en", Tgt: "zh", Start: start.Add(time.Hour)}, Lines: 5},
		{Path: "/h/ff7.jsonl", Head: history.Head{Scene: id, Src: "ja", Tgt: "zh", Start: start, App: "Safari"}, Lines: 2},
	}}
	s.Tab = "history"
	tt := ui.NewTester(s.View, Width, 1000)
	for _, want := range []string{locales.KeepHistory(), "FF7", shared.LangName("ja") + " → " + shared.LangName("zh"), locales.HistoryLines(2), "Old (" + locales.DeletedScene() + ")", shared.LangName("en") + " → " + shared.LangName("zh"), locales.HistoryLines(5)} {
		if !hasTextContaining(tt, want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if k.History.Shown != "/h/gone.jsonl" {
		t.Errorf("shown %q, not the latest", k.History.Shown)
	}
	if err := tt.Click("FF7"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if hasTextContaining(tt, "Old") || k.History.Shown != "/h/ff7.jsonl" {
		t.Errorf("shown %q, texts %q", k.History.Shown, tt.Texts())
	}
	if !tt.HasText(locales.RecordSource("Safari")) {
		t.Errorf("no source app in %q", tt.Texts())
	}
	k.History.Lines = []history.Entry{{KeptAt: start, Src: "まずはクラウドの武器", BeforeGlossary: "まずは黒ウドの武器", Tgt: "先看克劳德的武器"},
		{KeptAt: start, Src: "スキップ", Err: "behind"}, {KeptAt: start, Src: "失敗", Err: "translate: 500 Internal Server Error: down"}}
	tt.Frame()
	for _, want := range []string{"先看克劳德的武器", locales.TermFixed("黒ウド"), shared.MacOr(locales.ShowInFinder(), locales.ShowInExplorer()),
		locales.TranslationSkipped(), "translate: 500 Internal Server Error: down"} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if slices.Contains(tt.Texts(), "behind") {
		t.Errorf("a skipped line shows its stored reason: %q", tt.Texts())
	}
	if err := tt.Click(locales.DeleteRecord()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !hasTextContaining(tt, locales.DeletedItem("")) || !tt.HasText(locales.Undo()) {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestHistorySearch(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) { d.HistoryDir = t.TempDir() })
	s := New(k, &coretest.Nav{})
	ff7, op := k.AddScene("FF7"), k.AddScene("One Piece")
	start := time.Date(2026, 10, 19, 15, 30, 0, 0, time.Local)
	k.History = core.HistoryView{Loaded: true, Records: []history.Record{
		{Path: "/h/op.jsonl", Head: history.Head{Scene: op, Src: "ja", Tgt: "en", Start: start.Add(time.Hour)}, Lines: 1},
		{Path: "/h/ff7.jsonl", Head: history.Head{Scene: ff7, Src: "ja", Tgt: "en", Start: start}, Lines: 2},
	}}
	s.Tab = "history"
	tt := ui.NewTester(s.View, Width, 1000)
	if err := tt.Click(locales.HistorySearch()); err != nil {
		t.Fatal(err)
	}
	tt.Type("cloud")
	tt.Frame()
	if k.History.Query != "cloud" || hasTextContaining(tt, locales.HistoryLines(2)) || tt.HasText(locales.HistoryNoMatch()) {
		t.Fatalf("query %q, texts %q", k.History.Query, tt.Texts())
	}
	k.History.Found = map[string]int{"/h/ff7.jsonl": 1}
	tt.Frame()
	if !hasTextContaining(tt, locales.HistoryMatches(1)) || hasTextContaining(tt, locales.HistoryLines(1)) || hasTextContaining(tt, locales.HistoryLines(2)) || k.History.Shown != "/h/ff7.jsonl" {
		t.Fatalf("shown %q, texts %q", k.History.Shown, tt.Texts())
	}
	k.History.Lines = []history.Entry{{KeptAt: start, Src: "クラウド", Tgt: "Cloud"}, {KeptAt: start, Src: "ティファ", Tgt: "Tifa"}}
	tt.Frame()
	if !tt.HasText("Cloud") || tt.HasText("Tifa") {
		t.Fatalf("texts %q", tt.Texts())
	}
	r, _ := tt.Find("Cloud")
	tt.Press(r.X+1, r.Y+r.H/2)
	tt.Move(r.X+r.W-1, r.Y+r.H/2)
	tt.Release(r.X+r.W-1, r.Y+r.H/2)
	tt.Key(ui.Cmd, ui.KeyA)
	tt.Key(ui.Cmd, ui.KeyC)
	if got := tt.Clipboard(); got != "クラウド\nCloud" {
		t.Errorf("selected %q", got)
	}
	tt.SetClipboard("")
	if err := tt.Click(locales.CopyLine()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); got != "クラウド\nCloud" {
		t.Errorf("copied %q", got)
	}
	k.History.Found = map[string]int{}
	tt.Frame()
	if !tt.HasText(locales.HistoryNoMatch()) || tt.HasText("Cloud") {
		t.Fatalf("texts %q", tt.Texts())
	}
	s.historyEdit.query = ""
	tt.Frame()
	if k.History.Query != "" || k.History.Found != nil || !hasTextContaining(tt, locales.HistoryLines(1)) || !hasTextContaining(tt, locales.HistoryLines(2)) {
		t.Fatalf("query %q, texts %q", k.History.Query, tt.Texts())
	}
}

func TestHistoryEmpty(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) { d.HistoryDir = t.TempDir() })
	s := New(k, &coretest.Nav{})
	s.Tab = "history"
	tt := ui.NewTester(s.View, Width, 1000)
	k.History = core.HistoryView{Loaded: true}
	tt.Frame()
	if !tt.HasText(locales.HistoryOff()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	r, _ := tt.Find(locales.KeepHistory())
	tt.ClickAt(r.X+r.W+kit.Space(3)+22, r.Y+r.H/2)
	tt.Frame()
	if !k.Prefs.History || !tt.HasText(locales.NoHistory()) {
		t.Fatalf("kept %v, texts %q", k.Prefs.History, tt.Texts())
	}
	id := k.AddScene("FF7")
	k.History = core.HistoryView{Loaded: true, Records: []history.Record{
		{Path: "/h/general.jsonl", Head: history.Head{Src: "ja", Tgt: "zh", Start: time.Date(2026, 10, 19, 15, 30, 0, 0, time.Local)}, Lines: 2},
	}}
	tt.Frame()
	if err := tt.Click("FF7"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.HistorySceneEmpty()) || tt.HasText(locales.NoHistory()) {
		t.Errorf("texts %q", tt.Texts())
	}

	k.History.Records[0].Head.Scene = id
	s.Tab, s.sceneEdit.scene = "scenes", id
	tt.Frame()
	if !tt.HasText(locales.NoTermsLearn()) || !tt.HasText(locales.LearnFromRecords()) {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestHistorySaveFailed(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) { d.HistoryDir = t.TempDir() })
	s := New(k, &coretest.Nav{})
	tt := ui.NewTester(s.View, Width, 1000)
	want := locales.HistorySaveFailed("open 20261224-151906.jsonl: Access is denied.")
	k.History = core.HistoryView{Loaded: true, SaveErr: errors.New("open 20261224-151906.jsonl: Access is denied.")}
	for _, tab := range []shared.Page{shared.PageHome, shared.PageHistory} {
		s.Tab = tab
		tt.Frame()
		if !tt.HasText(want) {
			t.Errorf("%s: no save error in %q", tab, tt.Texts())
		}
	}
	k.History.SaveErr = nil
	tt.Frame()
	if tt.HasText(want) {
		t.Error("save error stays after saving works")
	}
}

func TestCorrections(t *testing.T) {
	terms := []scene.Term{{Src: "クラウド", Tgt: "克劳德", Heard: []string{"黒ウド"}}, {Src: "マテリア", Heard: []string{"マテリヤ"}}}
	for _, c := range []struct {
		src, heard string
		marks      []mark
		was        []string
	}{
		{"まずはクラウドのマテリア", "まずは黒ウドのマテリヤ", []mark{{"まずは", false}, {"クラウド", true}, {"の", false}, {"マテリア", true}}, []string{"黒ウド", "マテリヤ"}},
		{"SU7 来了", "舒七 来了", []mark{{"SU7", true}, {" 来了", false}}, []string{"舒七"}},
	} {
		marks, was := corrections(c.src, c.heard, terms)
		if !slices.Equal(marks, c.marks) || !slices.Equal(was, c.was) {
			t.Errorf("corrections(%q, %q) = %v %q", c.src, c.heard, marks, was)
		}
	}
}

func hasTextContaining(tt *ui.Tester, s string) bool {
	return slices.ContainsFunc(tt.Texts(), func(t string) bool { return strings.Contains(t, s) })
}

func TestLearn(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) { d.HistoryDir = t.TempDir() })
	id := k.AddScene("雷军演讲")
	k.History = core.HistoryView{Loaded: true, Records: []history.Record{
		{Path: "/h/a.jsonl", Head: history.Head{Scene: id, Src: "zh", Tgt: "en", Start: time.Now()}, Lines: 40},
	}}
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	s.sceneEdit = sceneEdit{scene: id}
	tt := ui.NewTester(s.View, Width, 1000)
	if err := tt.Click(locales.LearnFromRecords()); err != nil {
		t.Fatalf("%v: %q", err, tt.Texts())
	}
	tt.Frame()

	if !tt.HasText(locales.LearnNoEndpoint()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.AddEndpoint()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	for i, text := range []string{"Mine", "https://api.example.com", "chat"} {
		if i > 0 {
			tt.Key(0, ui.KeyTab)
		}
		tt.Type(text)
	}
	if err := tt.Click(locales.Save()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.LearnSends("Mine")) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.LearnStart()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !k.Learning.Running || k.Prefs.Learn != k.Prefs.Endpoints[0].ID || !hasTextContaining(tt, locales.LearnProgress(0, 0)) {
		t.Fatalf("learning %+v, texts %q", k.Learning, tt.Texts())
	}

	k.Learning = core.Learning{Finished: true, Scene: id, Paths: []string{"/h/a.jsonl"}, Suggestions: []learn.Suggestion{
		{Src: "纽北", Tgt: "Nürburgring", Heard: []string{"刘北", "刘备"}, Count: 4, Example: "在刘北赛道上驰骋"},
		{Src: "卢伟冰", Tgt: "Lu Weibing", Heard: []string{"撸时辰"}, Count: 1, Example: "撸时辰说"},
	}}
	tt.Frame()
	for _, want := range []string{"「在刘北赛道上驰骋」", locales.TermHeard() + ": 刘北, 刘备", locales.HistoryLines(4)} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if err := tt.Click("卢伟冰 → Lu Weibing"); err != nil {
		t.Fatal(err)
	}
	if err := tt.Click(locales.AddTerm()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	sc, _ := k.SceneByID(id)
	if len(sc.Terms) != 1 || sc.Terms[0].Src != "纽北" || !slices.Equal(sc.Rejected, []string{"撸时辰"}) {
		t.Fatalf("scene %+v", sc)
	}
	if !hasTextContaining(tt, locales.LearnTook(1, "雷军演讲")) || !tt.HasText(locales.Retranslate()) {
		t.Errorf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.Done()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if tt.HasText(locales.Retranslate()) || k.Learning.Finished {
		t.Errorf("still open: %q", tt.Texts())
	}
}

func TestLearnGeneral(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	tt := ui.NewTester(s.View, Width, 1000)
	s.learnFrom([]string{"/h/a.jsonl"}, "")
	k.Learning = core.Learning{Finished: true, Paths: []string{"/h/a.jsonl"}, Suggestions: []learn.Suggestion{
		{Src: "Faker", Tgt: "Faker", Heard: []string{"Baker"}, Count: 3, Example: "Baker is back"},
	}}
	tt.Frame()
	if !tt.HasText(locales.NewScene()) {
		t.Fatalf("texts %q", tt.Texts())
	}
	if err := tt.Click(locales.AddTerm()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	scenes := k.SceneList()
	if len(scenes) != 2 || len(scenes[0].Terms) != 0 || len(scenes[1].Terms) != 1 {
		t.Fatalf("scenes %+v", scenes)
	}
}

func TestGeneralGlossary(t *testing.T) {
	k := coretest.New()
	k.AddTerm("", scene.Term{Src: "Faker", Tgt: "Faker"})
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	s.sceneEdit = sceneEdit{scene: ""}
	tt := ui.NewTester(s.View, Width, 1000)
	if !tt.HasText(locales.TermSrc()) || tt.HasText(locales.TermHeard()) {
		t.Errorf("texts %q", tt.Texts())
	}
	id := k.AddScene("LoL")
	k.AddTerm(id, scene.Term{Src: "Faker", Tgt: "Faker"})
	s.sceneEdit = sceneEdit{scene: id}
	tt.Frame()
	if !tt.HasText(locales.TermHeard()) {
		t.Errorf("texts %q", tt.Texts())
	}
}

func TestOrder(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	tt := ui.NewTester(s.View, Width, 1400)
	if err := tt.Click(locales.OrderTgtFirst()); err != nil {
		t.Fatal(err)
	}
	if !k.Prefs.TgtFirst {
		t.Error("the source stays on top")
	}
	if err := tt.Click(locales.DisplayTgt()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.OrderLabel()) || !tt.HasText(locales.SrcSize()) {
		t.Error("the order or the original's size gone with the translation only")
	}
	if err := tt.Click(locales.OrderSrcFirst()); err != nil {
		t.Fatal(err)
	}
	if !k.Prefs.TgtFirst {
		t.Error("the order changed with the translation only")
	}
}

func TestOriginalOnly(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	tt := ui.NewTester(s.View, Width, 1400)
	if err := tt.Click(locales.DisplaySrc()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if k.Prefs.Display != prefs.DisplaySrc || k.Prefs.Translates() {
		t.Errorf("display %d, texts %q", k.Prefs.Display, tt.Texts())
	}
	if err := tt.Click(locales.OrderTgtFirst()); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.TgtFirst {
		t.Error("the order changed with the original only")
	}
	s.Tab = "home"
	tt.Frame()
	if !tt.HasText(locales.HomeSubtitlesOff()) || tt.HasText(locales.HomeIdle()) {
		t.Errorf("home's title: %q", tt.Texts())
	}
	if err := tt.Click(locales.StartSubtitles()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !k.Running || !tt.HasText(locales.HomeSubtitling()) || !tt.HasText(locales.PauseSubtitles()) {
		t.Errorf("running %v: %q", k.Running, tt.Texts())
	}
	k.Stop()
	k.UpdatePrefs(func(p *prefs.Prefs) { p.Display = prefs.DisplayBoth })
	tt.Frame()
	if !tt.HasText(locales.HomeIdle()) || !tt.HasText(locales.StartTranslating()) {
		t.Errorf("translating again: %q", tt.Texts())
	}
}

func TestSizeOff(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	tt := ui.NewTester(s.View, Width, 1400)
	click := func() {
		r, ok := tt.Find(strconv.Itoa(int(k.Prefs.SrcSize)))
		if !ok {
			t.Fatalf("no original size in %q", tt.Texts())
		}
		tt.ClickAt(r.X-kit.Space(30), r.Y+r.H/2)
		tt.Frame()
	}
	before := k.Prefs.SrcSize
	click()
	if k.Prefs.SrcSize == before {
		t.Fatal("a click on the slider changes nothing")
	}
	k.Prefs.SrcSize, k.Prefs.Display = before, 1
	tt.Frame()
	click()
	if k.Prefs.SrcSize != before {
		t.Errorf("the original's size changed to %v with the translation only", k.Prefs.SrcSize)
	}
}

func TestPreviewShowsEveryNewestSampleWhole(t *testing.T) {
	t.Run("ja to en", func(t *testing.T) { previewShowsEveryNewestSampleWhole(t, "ja", "en", prefs.StyleImmersive, false) })
	t.Run("en to ja, box, translation first", func(t *testing.T) { previewShowsEveryNewestSampleWhole(t, "en", "ja", prefs.StyleBox, true) })
}

func previewShowsEveryNewestSampleWhole(t *testing.T, src, tgt string, style prefs.Style, tgtFirst bool) {
	k := coretest.New()
	k.Prefs.Src, k.Prefs.Tgt, k.Prefs.SrcSize, k.Prefs.TgtSize = src, tgt, 60, 60
	k.Prefs.SetStyle(style)
	k.Prefs.TgtFirst = tgtFirst
	s := New(k, &coretest.Nav{})
	s.Tab = "subtitles"
	var column float32
	still := ui.TesterOptions{Preferences: ui.Preferences{ReduceMotion: true}}
	tt := ui.NewTesterWith(func(c *ui.Context) {
		s.View(c)
		column = kit.PageWidth(c) - kit.Space(20)
	}, MinWidth, Height, still)
	tt.Advance(time.Second)
	var newest subtitle.Entry
	whole := ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).Width(column).Children(func() {
			subtitle.Draw(c, []subtitle.Entry{newest}, k.Prefs, .8, max(320, float32(MinWidth)-s.navWidth-kit.Space(44)), subtitle.NoBlock)
		})
	}, MinWidth, 1400, still)
	for range 10 {
		samples, _ := subtitle.Rolling(k.Prefs, tt.Now())
		newest = samples[len(samples)-1]
		whole.Frame()
		for _, text := range []string{newest.Src, newest.Tgt} {
			want, _ := whole.Find(text)
			got, ok := tt.Find(text)
			if !ok || math.Abs(float64(got.H-want.H)) > .5 {
				t.Errorf("the preview shows %.0f of %.0f px of %q", got.H, want.H, text)
			}
		}
		tt.Advance(subtitle.RollEvery)
	}
}

func TestPageOpensAtItsTop(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = "scenes"
	tt := ui.NewTester(s.View, Width, Height)
	top, _ := tt.Find(locales.NewScene())
	if err := tt.Click(locales.TabEngines()); err != nil {
		t.Fatal(err)
	}
	tt.Wheel(Width/2, Height/2, 0, 2000)
	tt.Advance(time.Second)
	if err := tt.Click(locales.TabScenes()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(time.Second)
	if r, ok := tt.Find(locales.NewScene()); !ok || r.Y != top.Y {
		t.Errorf("New scene at y %v after scrolling another page, %v when Scenes opened first", r.Y, top.Y)
	}
}

func TestRerunGuide(t *testing.T) {
	k := coretest.New()
	k.Prefs.Onboarded, k.Prefs.GuidePage = true, "translation"
	nav := &coretest.Nav{}
	s := New(k, nav)
	s.Tab = "about"
	tt := ui.NewTester(s.View, Width, Height)
	if err := tt.Click(locales.AboutRerun()); err != nil {
		t.Fatal(err)
	}
	if k.Prefs.Onboarded || k.Prefs.GuidePage != "" || !slices.Contains(nav.Went, "guide") {
		t.Errorf("onboarded %v, page %q, went %q", k.Prefs.Onboarded, k.Prefs.GuidePage, nav.Went)
	}
}

func TestProxy(t *testing.T) {
	var got []string
	k := coretest.NewWith(func(d *core.Deps) {
		d.Proxy = func(off bool, addr string) { got = append(got, fmt.Sprint(off, " ", addr)) }
	})
	k.SystemProxy = "127.0.0.1:7897"
	s := New(k, &coretest.Nav{})
	s.Tab = "general"
	tt := ui.NewTester(s.View, Width, 1400)
	tt.Frame()
	if !tt.HasText(locales.ProxySystem("127.0.0.1:7897")) || k.Prefs.NoProxy || len(got) == 0 || got[0] != "false " {
		t.Fatalf("at first: %v, %q", got, tt.Texts())
	}
	k.UpdatePrefs(func(p *prefs.Prefs) { p.ProxyURL = "127.0" })
	tt.Frame()
	if !tt.HasText(locales.ProxyInvalid()) {
		t.Errorf("no address: %q", tt.Texts())
	}
	k.UpdatePrefs(func(p *prefs.Prefs) { p.ProxyURL = " 127.0.0.1:7890 " })
	tt.Frame()
	if k.Prefs.ProxyURL != "127.0.0.1:7890" || got[len(got)-1] != "false 127.0.0.1:7890" || tt.HasText(locales.ProxyInvalid()) {
		t.Errorf("an address: %q, %v", k.Prefs.ProxyURL, got)
	}
	k.UpdatePrefs(func(p *prefs.Prefs) { p.NoProxy = true })
	tt.Frame()
	if got[len(got)-1] != "true 127.0.0.1:7890" || tt.HasText(locales.ProxyAddress()) {
		t.Errorf("off: %v, %q", got, tt.Texts())
	}
}

func TestModelsFolder(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"local-2b": {State: models.Ready}}}
	k := coretest.NewWith(func(d *core.Deps) { d.Models = m })
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 1800)
	tt.Frame()
	if !tt.HasText(locales.ModelsFolder()) || !tt.HasText("/models") {
		t.Fatalf("no folder: texts %q", tt.Texts())
	}

	m.MoveStatus = models.Move{Active: true, Done: 1 << 30, Total: 4 << 30}
	k.Changed()
	tt.Frame()
	if !tt.HasText(locales.ModelsMoving(shared.Size(1<<30), shared.Size(4<<30))) || tt.HasText(locales.ModelsFolderChange()) {
		t.Fatalf("moving: texts %q", tt.Texts())
	}
	if err := tt.Click(locales.Delete()); err == nil {
		t.Error("a model can be deleted while moving")
	}

	m.MoveStatus = models.Move{Done: 4 << 30, Total: 4 << 30}
	k.Changed()
	tt.Frame()
	if !tt.HasText(locales.ModelsMoved()) || !tt.HasText(locales.ModelsFolderChange()) {
		t.Fatalf("moved: texts %q", tt.Texts())
	}

	m.MoveStatus = models.Move{Err: models.ErrNoSpace{Need: 2 << 30}}
	tt.Frame()
	if !tt.HasText(locales.NoSpace(shared.Size(2 << 30))) {
		t.Errorf("failed: texts %q", tt.Texts())
	}
}

func TestAboutLinks(t *testing.T) {
	s := New(coretest.New(), &coretest.Nav{})
	s.Tab = "about"
	tt := ui.NewTester(s.View, Width, Height)
	for _, l := range []string{"Tst", locales.AboutWebsite(), "GitHub"} {
		if err := tt.Click(l); err != nil {
			t.Fatal(err)
		}
	}
	if got := tt.OpenedURLs(); len(got) != 3 || got[0] != core.Repo || got[1] != core.Repo || got[2] != core.Repo {
		t.Errorf("opened %q", got)
	}
}

func TestFeedback(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) {
		d.Version, d.OS, d.Memory = "0.1.4", "macOS 26.6.2", func() (uint64, bool) { return 24 << 30, true }
	})
	s := New(k, &coretest.Nav{})
	s.Tab = "about"
	tt := ui.NewTester(s.View, Width, Height)
	if err := tt.Click(locales.FeedbackOpen()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.FeedbackIntroProblem()) {
		t.Fatalf("no dialog: %q", tt.Texts())
	}
	for _, want := range []string{"Tst 0.1.4", "macOS 26.6.2", locales.FeedbackPrivate()} {
		if !tt.HasText(want) {
			t.Errorf("no %q in %q", want, tt.Texts())
		}
	}
	if texts := strings.Join(tt.Texts(), "\n"); strings.Contains(texts, "GB memory") {
		t.Errorf("the summary shows the memory: %q", texts)
	}
	tt.Type("Subtitles stopped")
	if err := tt.Click(locales.FeedbackCopy()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "Subtitles stopped") || !strings.Contains(got, "24 GB memory") || !strings.Contains(got, "## Steps") || !tt.HasText(locales.Copied()) {
		t.Errorf("copied %q, %q", got, tt.Texts())
	}
	if err := tt.Click(locales.FeedbackOnGitHub()); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 1 || !strings.HasPrefix(got[0], core.Repo+"/issues/new?") || !strings.Contains(got[0], "what=Subtitles+stopped") || !strings.Contains(got[0], "bug_report.yml") {
		t.Errorf("opened %q", got)
	}
	if err := tt.Click(locales.FeedbackIdea()); err != nil {
		t.Fatal(err)
	}
	tt.Advance(2 * time.Second)
	tt.Frame()
	if !tt.HasText(locales.FeedbackIntroIdea()) || tt.HasText(locales.FeedbackIntroProblem()) {
		t.Errorf("idea's intro: %q", tt.Texts())
	}
	if err := tt.Click(locales.FeedbackCopy()); err != nil {
		t.Fatal(err)
	}
	if got := tt.Clipboard(); !strings.Contains(got, "## What I'd like\n\nSubtitles stopped") || strings.Contains(got, "Logs: in") {
		t.Errorf("idea copied %q", got)
	}
	if err := tt.Click(locales.FeedbackOnGitHub()); err != nil {
		t.Fatal(err)
	}
	if got := tt.OpenedURLs(); len(got) != 2 || !strings.Contains(got[1], "template=feature_request.yml") || !strings.Contains(got[1], "problem=Subtitles+stopped") {
		t.Errorf("opened %q", got)
	}
}

func oddNames(tt *ui.Tester) []string {
	var odd []string
	for _, s := range tt.Texts() {
		if strings.Contains(s, "Hy-MT Hy-MT") {
			odd = append(odd, s)
		}
	}
	return odd
}

func metaOf(s *Settings, kind core.Kind, family string) string {
	for _, f := range s.core.Families(kind) {
		if shared.FamilyName(f) == family {
			_, meta := s.state(f)
			return strings.Join(meta, " ")
		}
	}
	return ""
}

func TestHyMTFamily(t *testing.T) {
	k, s, tt := enginesPage(t, &coretest.Models{St: map[string]models.Status{}})
	if tt.HasText("Hy-MT3 1.8B") || tt.HasText("Hy-MT3 7B") || tt.HasText("Hy-MT2 1.8B") || tt.HasText("Hy-MT2 7B") {
		t.Errorf("a size or generation listed: %q", tt.Texts())
	}
	if got := metaOf(s, core.MT, "Hy-MT"); got != locales.SizesNotDownloaded(2) {
		t.Errorf("none downloaded: %q", got)
	}
	choose(t, tt, k, core.MT, "Hy-MT")
	for _, want := range []string{"Hy-MT3 1.8B", "Hy-MT3 7B"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Hy-MT2 1.8B") || tt.HasText("Hy-MT2 7B") {
		t.Errorf("none downloaded: %q", tt.Texts())
	}
	if odd := oddNames(tt); odd != nil {
		t.Errorf("%q", odd)
	}
}

func TestDownloadedHyMT2(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"hy-mt2-7b": {State: models.Ready}}}
	k, s, tt := enginesPage(t, m)
	if got := metaOf(s, core.MT, "Hy-MT"); got != locales.SizesDownloaded(3, "Hy-MT2 7B") {
		t.Errorf("Hy-MT2 7B downloaded: %q", got)
	}
	choose(t, tt, k, core.MT, "Hy-MT")
	if k.Prefs.MT != "hy-mt2-7b" || metaOf(s, core.MT, "Hy-MT") != "Hy-MT2 7B" {
		t.Fatalf("in use %q: %q", k.Prefs.MT, tt.Texts())
	}
	for _, want := range []string{"Hy-MT3 1.8B", "Hy-MT3 7B", "Hy-MT2 7B"} {
		if !tt.HasText(want) {
			t.Errorf("no %q: %q", want, tt.Texts())
		}
	}
	if tt.HasText("Hy-MT2 1.8B") {
		t.Errorf("Hy-MT2 1.8B listed: %q", tt.Texts())
	}
	if odd := oddNames(tt); odd != nil {
		t.Errorf("%q", odd)
	}
}

func TestBothHyMTGenerations(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"hy-mt3-7b": {State: models.Ready}, "hy-mt2-7b": {State: models.Ready}}}
	k, s, tt := enginesPage(t, m)
	if got := metaOf(s, core.MT, "Hy-MT"); got != locales.SizesDownloaded(3, "Hy-MT3 7B"+locales.ListSeparator()+"Hy-MT2 7B") {
		t.Errorf("both downloaded: %q", got)
	}
	choose(t, tt, k, core.MT, "Hy-MT")
	if k.Prefs.MT != "hy-mt3-7b" {
		t.Errorf("in use %q", k.Prefs.MT)
	}
}

func TestHyMT2TooLarge(t *testing.T) {
	k := coretest.NewWith(func(d *core.Deps) {
		d.Models = &coretest.Models{St: map[string]models.Status{"hy-mt2-7b": {State: models.Ready}}}
		d.Memory = func() (uint64, bool) { return 8 << 30, true }
	})
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 1800)
	if got := metaOf(s, core.MT, "Hy-MT"); got != locales.SizesDownloaded(3, "Hy-MT2 7B") {
		t.Errorf("Hy-MT2 7B downloaded, too large: %q", got)
	}
	choose(t, tt, k, core.MT, "Hy-MT")
	if k.Prefs.MT != "cloud" || !tt.HasText(locales.TooLarge(16, 8)) {
		t.Errorf("in use %q, texts %q", k.Prefs.MT, tt.Texts())
	}
}

func TestDeleteHyMT2InUse(t *testing.T) {
	m := &coretest.Models{St: map[string]models.Status{"hy-mt2-1.8b": {State: models.Ready}, "hy-mt2-7b": {State: models.Ready}}}
	k, _, tt := enginesPage(t, m)
	k.Use(core.MT, "hy-mt2-7b")
	tt.Frame()
	tt.Frame()
	small, _ := tt.Find("Hy-MT2 1.8B")
	large, ok := tt.Find("Hy-MT2 7B")
	del, found := tt.Find(locales.Delete())
	if !ok || !found {
		t.Fatalf("no size or delete: %q", tt.Texts())
	}
	tt.ClickAt(del.X+(large.X-small.X)+del.W/2, large.Y+large.H+kit.Space(2)+del.H/2)
	tt.Frame()
	if !tt.HasText(locales.AskDeleteModel("Hy-MT2 7B")) || !tt.HasText(locales.AskDeleteLegacyModelInUse(shared.CloudName)) {
		t.Fatalf("not asked: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyTab)
	tt.Key(0, ui.KeyEnter)
	tt.Frame()
	tt.Frame()
	if _, ok := m.St["hy-mt2-7b"]; ok || k.Prefs.MT != "cloud" || len(m.Downloads) != 0 {
		t.Fatalf("models %v, in use %q, downloads %q", m.St, k.Prefs.MT, m.Downloads)
	}
	_, listed := tt.Find("Hy-MT2 7B")
	if _, ok := k.Engine(core.MT, "hy-mt2-7b"); ok || listed || !tt.HasText(locales.ModelDeleted("Hy-MT2 7B")) {
		t.Errorf("Hy-MT2 7B still listed: %q", tt.Texts())
	}
	if !tt.HasText(locales.EngineCloudThanks()) || !tt.HasText("Hy-MT2 1.8B") {
		t.Errorf("the cloud in use, Hy-MT2 1.8B under Storage: %q", tt.Texts())
	}
	if odd := oddNames(tt); odd != nil {
		t.Errorf("%q", odd)
	}
	if err := tt.Click(locales.Delete()); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	if !tt.HasText(locales.AskDeleteModel("Hy-MT2 1.8B")) || !tt.HasText(locales.AskDeleteLegacyModel()) {
		t.Fatalf("not asked: %q", tt.Texts())
	}
	tt.Key(0, ui.KeyEscape)
	tt.Frame()
	if !k.Use(core.MT, "hy-mt2-1.8b") {
		t.Errorf("Hy-MT2 1.8B not used: %q", k.Prefs.MT)
	}
}
func TestHyMTNotForPictures(t *testing.T) {
	st := map[string]models.Status{"local-2b": {State: models.Ready}}
	for _, m := range models.All {
		if strings.HasPrefix(m.ID, "hy-mt") {
			st[m.ID] = models.Status{State: models.Ready}
		}
	}
	k := coretest.NewWith(func(d *core.Deps) { d.Models = &coretest.Models{St: st} })
	k.Prefs.ImageMT = "hy-mt2-7b"
	s := New(k, &coretest.Nav{})
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 1800)
	if got := pictureEngine(k); got != "Index-Translate 2B" {
		t.Errorf("picture's engine %q, want the ready local model", got)
	}
	if err := tt.Click(pictureEngine(k)); err != nil {
		t.Fatal(err)
	}
	menu := tt.Menu()
	if !slices.Contains(menu, "Index-Translate 2B") || slices.ContainsFunc(menu, func(s string) bool { return strings.Contains(s, "Hy-MT") }) {
		t.Errorf("menu %q", menu)
	}
}

func TestSelectionTranslate(t *testing.T) {
	k := coretest.New()
	nav := &coretest.Nav{}
	s := New(k, nav)
	s.Tab = "engines"
	tt := ui.NewTester(s.View, Width, 2000)
	if !tt.HasText(locales.SelectionTitle()) || !tt.HasText(locales.SelectionDesc()) || tt.HasText(locales.SelectionAccess()) {
		t.Fatalf("off: %q", tt.Texts())
	}
	row, ok := tt.Find(locales.SelectionDesc())
	if !ok {
		t.Fatalf("no switch: %q", tt.Texts())
	}
	tt.ClickAt(Width-kit.Space(8)-22, row.Y+row.H/2)
	tt.Frame()
	if !k.Prefs.SelectionTranslate {
		t.Fatal("still off")
	}
	if want := core.AsksAccess(); slices.Contains(nav.Went, "accessibility") != want {
		t.Errorf("went %q", nav.Went)
	}
	k.SelectionAccess = core.PermissionDenied
	tt.Frame()
	if !tt.HasText(locales.SelectionAccess()) || tt.HasText(locales.SelectionAccessOff()) != core.AsksAccess() || tt.HasText(locales.SelectionDesktopNo()) == core.AsksAccess() {
		t.Errorf("not allowed: %q", tt.Texts())
	}
	k.SelectionAccess = core.PermissionUnknown
	tt.Frame()
	if tt.HasText(locales.SelectionExtension()) == core.AsksAccess() || tt.HasText(locales.ExtensionInstall()) == core.AsksAccess() {
		t.Errorf("not set up: %q", tt.Texts())
	}
	k.SelectionAccess = core.PermissionRelogin
	tt.Frame()
	if !tt.HasText(locales.ExtensionRelogin()) || tt.HasText(locales.ExtensionInstall()) {
		t.Errorf("to log in again: %q", tt.Texts())
	}
}

func TestPointerExtension(t *testing.T) {
	k := coretest.New()
	s := New(k, &coretest.Nav{})
	s.Tab = shared.PageSubtitles
	tt := ui.NewTester(s.View, Width, 2000)
	if tt.HasText(locales.ExtensionName()) {
		t.Fatalf("offered the extension with nothing to set up: %q", tt.Texts())
	}
	k.PointerAccess = core.PermissionUnknown
	tt.Frame()
	if !tt.HasText(locales.ExtensionWhat()) || !tt.HasText(locales.ExtensionInstall()) {
		t.Errorf("not set up: %q", tt.Texts())
	}
	k.PointerAccess = core.PermissionRelogin
	tt.Frame()
	if !tt.HasText(locales.ExtensionRelogin()) || tt.HasText(locales.ExtensionInstall()) {
		t.Errorf("to log in again: %q", tt.Texts())
	}
	k.PointerAccess = core.PermissionGranted
	tt.Frame()
	if tt.HasText(locales.ExtensionName()) {
		t.Errorf("still offered once it works: %q", tt.Texts())
	}
}
