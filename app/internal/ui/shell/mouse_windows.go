//go:build windows

package shell

import (
	"errors"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"unsafe"

	"github.com/egoist/mygo"

	"tomoru/internal/ui/kit"
)

// Mouse-button shortcuts (Alt+MouseRight and the like) are watched with
// a low-level mouse hook in this process. A click whose modifiers match
// a registered shortcut is swallowed and runs its action on the main
// thread; every other click passes through untouched, and nothing
// fires while a region selection is in progress.

var mouseSelecting func() bool

var (
	mouseMu      sync.Mutex
	mouseActions = map[string]func(){}
	mouseHook    uintptr
	mouseReady   = make(chan error, 1)
)

var (
	user32           = syscall.NewLazyDLL("user32.dll")
	procSetHook      = user32.NewProc("SetWindowsHookExW")
	procCallNextHook = user32.NewProc("CallNextHookEx")
	procGetMessage   = user32.NewProc("GetMessageW")
	procAsyncKey     = user32.NewProc("GetAsyncKeyState")
)

const (
	whMouseLL     = 14
	wmMButtonDown = 0x0207
	wmRButtonDown = 0x0204
	vkShift       = 0x10
	vkControl     = 0x11
	vkMenu        = 0x12
	vkLWin        = 0x5B
	vkRWin        = 0x5C
)

func registerMouse(acc string, fn func()) error {
	mouseMu.Lock()
	defer mouseMu.Unlock()
	if _, taken := mouseActions[acc]; taken {
		return errors.New("mouse shortcut already registered")
	}
	if mouseHook == 0 {
		go mouseLoop()
		if err := <-mouseReady; err != nil {
			return err
		}
	}
	mouseActions[acc] = fn
	return nil
}

func unregisterMouse(acc string) {
	mouseMu.Lock()
	delete(mouseActions, acc)
	mouseMu.Unlock()
}

func mouseLoop() {
	runtime.LockOSThread()
	cb := syscall.NewCallback(mouseProc)
	hook, _, err := procSetHook.Call(whMouseLL, cb, 0, 0)
	if hook == 0 {
		mouseReady <- err
		return
	}
	mouseMu.Lock()
	mouseHook = hook
	mouseMu.Unlock()
	mouseReady <- nil
	var msg [48]byte
	for {
		r, _, _ := procGetMessage.Call(uintptr(unsafe.Pointer(&msg[0])), 0, 0, 0)
		if int32(r) <= 0 {
			return
		}
	}
}

func mouseProc(code int32, wParam, lParam uintptr) uintptr {
	if code >= 0 && (wParam == wmMButtonDown || wParam == wmRButtonDown) {
		if mouseSelecting == nil || !mouseSelecting() {
			button := kit.MouseMiddle
			if wParam == wmRButtonDown {
				button = kit.MouseRight
			}
			mouseMu.Lock()
			fn := mouseActions[mouseCombo(button)]
			mouseMu.Unlock()
			if fn != nil {
				mygo.RunOnMain(fn)
				return 1 // swallow the click
			}
		}
	}
	r, _, _ := procCallNextHook.Call(mouseHook, uintptr(code), wParam, lParam)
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
