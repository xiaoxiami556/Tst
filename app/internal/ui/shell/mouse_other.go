//go:build !windows

package shell

import "errors"

// Mouse-button shortcuts are Windows-only for now; registering one
// elsewhere fails so the recorder can say it can't be used.
var mouseSelecting func() bool

func registerMouse(string, func()) error {
	return errors.New("mouse shortcuts need Windows")
}

func unregisterMouse(acc string) { mouseReg.unset(acc) }
