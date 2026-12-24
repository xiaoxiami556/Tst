package kit

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestShortcutText(t *testing.T) {
	defer func(m bool) { macKeys = m }(macKeys)
	for _, c := range []struct{ acc, mac, windows string }{
		{"Alt+Shift+T", "⌥⇧T", "Alt+Shift+T"},
		{"Shift+Cmd+K", "⇧⌘K", "Shift+Win+K"},
		{"Ctrl+Alt+Space", "⌃⌥Space", "Ctrl+Alt+Space"},
		{"Super+Left", "⌘←", "Win+←"},
		{"Ctrl+Enter", "⌃↩", "Ctrl+Enter"},
		{"F5", "F5", "F5"},
	} {
		macKeys = true
		if got := ShortcutText(c.acc); got != c.mac {
			t.Errorf("%s on macOS: %s, want %s", c.acc, got, c.mac)
		}
		macKeys = false
		if got := ShortcutText(c.acc); got != c.windows {
			t.Errorf("%s on Windows: %s, want %s", c.acc, got, c.windows)
		}
	}
}

func TestAccelerator(t *testing.T) {
	for _, c := range []struct {
		mods ui.Modifiers
		key  ui.Key
		want string
	}{
		{ui.Alt | ui.Shift, ui.KeyT, "Alt+Shift+T"},
		{ui.Super | ui.Ctrl, ui.Key1, "Ctrl+Cmd+1"},
		{0, ui.KeyF5, "F5"},
		{ui.Shift, ui.KeyT, ""},
		{0, ui.KeyT, ""},
		{ui.Super, ui.KeyUnknown, ""},
	} {
		got, ok := Accelerator(c.mods, c.key)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%v %v: %q %v, want %q", c.mods, c.key, got, ok, c.want)
		}
		if ok && ShortcutText(got) == "" {
			t.Errorf("%s shows as nothing", got)
		}
	}
}

func TestShortcutCaps(t *testing.T) {
	got := ShortcutCaps("Alt+Shift+T")
	if len(got) != 3 || got[0].Mod != ui.Alt || got[1].Mod != ui.Shift || got[2] != (ShortcutCap{Label: "T"}) {
		t.Errorf("Alt+Shift+T: %v", got)
	}
	if got := ShortcutCaps("F5"); len(got) != 1 || got[0] != (ShortcutCap{Label: "F5"}) {
		t.Errorf("F5: %v", got)
	}
}

// Re-recording the keys already shown registers them again, so a
// shortcut whose registration failed before can recover once free.
func TestShortcutFieldReregistersSameKeys(t *testing.T) {
	var registered, changed []string
	r := &ShortcutRecorder{}
	view := func(c *ui.Context) {
		Paper(c)
		ui.Column(c).Fill().Background(Colors(c).Paper).Padding(Space(4)).Children(func() {
			ShortcutField(c, "Alt+Shift+T", nil, "Start", func(keys string) error {
				registered = append(registered, keys)
				return nil
			}, func(keys string) { changed = append(changed, keys) }, r)
		})
	}
	tt := ui.NewTester(view, 340, 120)
	tt.Frame()
	if err := tt.Click("T"); err != nil {
		t.Fatal(err)
	}
	tt.Frame()
	tt.Key(ui.Alt|ui.Shift, ui.KeyT)
	if len(registered) != 1 || registered[0] != "Alt+Shift+T" || len(changed) != 1 || changed[0] != "Alt+Shift+T" {
		t.Errorf("same keys again: registered %q, changed %q", registered, changed)
	}
}

func TestMouseAccelerator(t *testing.T) {
	for _, c := range []struct {
		mods   ui.Modifiers
		button int
		want   string
	}{
		{ui.Alt, 1, "Alt+MouseRight"},
		{ui.Ctrl | ui.Shift, 2, "Ctrl+Shift+MouseMiddle"},
		{ui.Shift, 2, "Shift+MouseMiddle"},
		{ui.Super, 1, "Cmd+MouseRight"},
		{0, 0, ""}, // a plain click is never a shortcut
		{0, 1, ""},
		{ui.Alt, 0, ""}, // primary button never offered
	} {
		got, ok := MouseAccelerator(c.mods, c.button)
		if got != c.want || ok != (c.want != "") {
			t.Errorf("%v button %d: %q %v, want %q", c.mods, c.button, got, ok, c.want)
		}
		if ok && !IsMouseShortcut(got) {
			t.Errorf("%s not recognized as a mouse shortcut", got)
		}
	}
	if IsMouseShortcut("Alt+Shift+T") || IsMouseShortcut("MouseRight") {
		t.Error("keyboard or bare-button form taken as mouse shortcut")
	}
	defer func(m bool) { macKeys = m }(macKeys)
	macKeys = false
	if got := ShortcutText("Alt+MouseRight"); got != "Alt+Mouse right" {
		t.Errorf("mouse shortcut text: %q", got)
	}
}

// Recording a shortcut pauses global mouse shortcuts, and the pause
// outlasts recording so the recording click cannot fire the shortcut
// it just registered.
func TestMouseShortcutsPausedWhileRecording(t *testing.T) {
	shortcutRecording.Store(0)
	mouseSuppressUntil.Store(0)
	if MouseShortcutsPaused() {
		t.Fatal("paused before recording")
	}
	r := &ShortcutRecorder{}
	r.setRecording(true)
	r.setRecording(true) // idempotent
	if !MouseShortcutsPaused() {
		t.Fatal("not paused while recording")
	}
	r.setRecording(false)
	r.setRecording(false)
	if !MouseShortcutsPaused() {
		t.Fatal("pause did not outlast recording")
	}
	mouseSuppressUntil.Store(0)
	if MouseShortcutsPaused() {
		t.Fatal("still paused after the grace period")
	}
}
