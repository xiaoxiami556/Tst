//go:build !windows

package shell

import "errors"

// Mouse-button shortcuts are Windows-only for now; registering one
// elsewhere fails so the recorder can say it can't be used.
// Only the Windows hook reads this; elsewhere there is nothing to note.
func noteMouseSelecting(func() bool) {}

func registerMouse(string, func()) error {
	return errors.New("mouse shortcuts need Windows")
}

func unregisterMouse(acc string) { mouseReg.unset(acc) }
