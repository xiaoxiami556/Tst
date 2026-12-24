//go:build windows

package shell

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"github.com/egoist/mygo"

	"tomoru/internal/ui/kit"
)

// Mouse-button shortcuts (Alt+MouseRight and the like) are watched with
// a low-level mouse hook in this process. A click whose modifiers match
// a registered shortcut is swallowed (press and release) and its action
// is posted to the main thread; every other click passes through
// untouched, and nothing fires while a region selection is in progress
// or a shortcut field is recording.
//
// The hook callback must never block: Windows calls it on the input
// path, and a slow callback freezes the mouse and gets the hook
// removed. So it only reads a lock-free snapshot and hands the action
// to a goroutine; RunOnMain itself waits, so it is never called here.

var mouseSelecting func() bool

func noteMouseSelecting(f func() bool) { mouseSelecting = f }

var (
	mouseInstallMu  sync.Mutex
	mouseInstalling chan error // non-nil while the hook thread starts
	mouseHook       atomic.Uintptr
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procSetHook      = user32.NewProc("SetWindowsHookExW")
	procUnhook       = user32.NewProc("UnhookWindowsHookEx")
	procCallNextHook = user32.NewProc("CallNextHookEx")
	procGetMessage   = user32.NewProc("GetMessageW")
	procAsyncKey     = user32.NewProc("GetAsyncKeyState")
)

const (
	whMouseLL     = 14
	wmMButtonDown = 0x0207
	wmMButtonUp   = 0x0208
	wmRButtonDown = 0x0204
	wmRButtonUp   = 0x0205
	vkShift       = 0x10
	vkControl     = 0x11
	vkMenu        = 0x12
	vkLWin        = 0x5B
	vkRWin        = 0x5C
)

func registerMouse(acc string, fn func()) error {
	if mouseReg.has(acc) {
		return errors.New("mouse shortcut already registered")
	}
	if err := ensureMouseHook(); err != nil {
		return err
	}
	mouseReg.set(acc, fn)
	return nil
}

func unregisterMouse(acc string) {
	mouseReg.unset(acc)
}

// ensureMouseHook starts the hook thread once. It never waits while
// holding a lock the hook thread needs (that deadlocked the UI on
// first registration), and it gives up rather than freeze the app if
// the hook cannot be installed.
func ensureMouseHook() error {
	if mouseHook.Load() != 0 {
		return nil
	}
	mouseInstallMu.Lock()
	if mouseHook.Load() != 0 {
		mouseInstallMu.Unlock()
		return nil
	}
	ready := mouseInstalling
	if ready == nil {
		ready = make(chan error, 1)
		mouseInstalling = ready
		go mouseLoop(ready)
	}
	mouseInstallMu.Unlock()
	select {
	case err := <-ready:
		if err != nil {
			mouseInstallMu.Lock()
			if mouseInstalling == ready {
				mouseInstalling = nil
			}
			mouseInstallMu.Unlock()
		}
		return err
	case <-time.After(5 * time.Second):
		return errors.New("mouse hook did not start")
	}
}

func mouseLoop(ready chan<- error) {
	runtime.LockOSThread()
	defer runtime.UnlockOSThread()
	cb := syscall.NewCallback(mouseProc)
	hook, _, err := procSetHook.Call(whMouseLL, cb, 0, 0)
	if hook == 0 {
		ready <- err
		return
	}
	mouseHook.Store(hook)
	ready <- nil
	var msg [48]byte
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			break
		}
	}
	// The hook is gone with its thread; let the next registration
	// install a fresh one instead of trusting a dead handle.
	procUnhook.Call(hook)
	mouseHook.CompareAndSwap(hook, 0)
	mouseInstallMu.Lock()
	mouseInstalling = nil
	mouseInstallMu.Unlock()
}

func mouseProc(code int32, wParam, lParam uintptr) uintptr {
	if code >= 0 {
		switch wParam {
		case wmRButtonDown, wmMButtonDown:
			button := kit.MouseRight
			if wParam == wmMButtonDown {
				button = kit.MouseMiddle
			}
			if !kit.MouseShortcutsPaused() && (mouseSelecting == nil || !mouseSelecting()) {
				if fn := mouseReg.down(mouseCombo(button), button); fn != nil {
					go mygo.RunOnMain(fn)
					return 1 // swallow the press; its release follows
				}
			}
		case wmRButtonUp, wmMButtonUp:
			button := kit.MouseRight
			if wParam == wmMButtonUp {
				button = kit.MouseMiddle
			}
			if mouseReg.up(button) {
				return 1 // pair with the swallowed press
			}
		}
	}
	r, _, _ := procCallNextHook.Call(0, uintptr(code), wParam, lParam)
	return r
}

// mouseCombo is the stored shortcut form for this click's modifiers.
func mouseCombo(button string) string {
	down := func(vk uintptr) bool {
		r, _, _ := procAsyncKey.Call(vk)
		return int16(r) < 0
	}
	var parts []string
	if down(vkControl) {
		parts = append(parts, "Ctrl")
	}
	if down(vkMenu) {
		parts = append(parts, "Alt")
	}
	if down(vkShift) {
		parts = append(parts, "Shift")
	}
	if down(vkLWin) || down(vkRWin) {
		parts = append(parts, "Cmd")
	}
	return strings.Join(append(parts, button), "+")
}
