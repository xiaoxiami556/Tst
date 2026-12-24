package shell

import (
	"sync"
	"sync/atomic"
)

// mouseGate is the mouse-shortcut registry the low-level hook reads.
// Actions are swapped copy-on-write so the hook callback never takes a
// lock the UI thread can hold: it only loads a snapshot and checks
// which buttons it swallowed, so a matched press and its release are
// swallowed as a pair.
type mouseGate struct {
	mu        sync.Mutex // writers only; the hook reads lock-free
	swallowMu sync.Mutex
	actions   atomic.Value // map[string]func()
	swallowed map[string]bool
}

var mouseReg = newMouseGate()

func newMouseGate() *mouseGate {
	g := &mouseGate{swallowed: map[string]bool{}}
	g.actions.Store(map[string]func(){})
	return g
}

func (g *mouseGate) snapshot() map[string]func() {
	return g.actions.Load().(map[string]func())
}

func (g *mouseGate) has(acc string) bool {
	_, ok := g.snapshot()[acc]
	return ok
}

func (g *mouseGate) set(acc string, fn func()) {
	g.mu.Lock()
	defer g.mu.Unlock()
	cur := g.snapshot()
	next := make(map[string]func(), len(cur)+1)
	for k, v := range cur {
		next[k] = v
	}
	next[acc] = fn
	g.actions.Store(next)
}

func (g *mouseGate) unset(acc string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	cur := g.snapshot()
	next := make(map[string]func(), len(cur))
	for k, v := range cur {
		if k != acc {
			next[k] = v
		}
	}
	g.actions.Store(next)
}

// down reports the action for a press, or nil to let it through. A
// matched press is remembered so its release is swallowed too, even
// if the modifiers are let go first.
func (g *mouseGate) down(combo, button string) func() {
	fn := g.snapshot()[combo]
	if fn != nil {
		g.swallowMu.Lock()
		g.swallowed[button] = true
		g.swallowMu.Unlock()
	}
	return fn
}

// up reports whether this release pairs with a swallowed press.
func (g *mouseGate) up(button string) bool {
	g.swallowMu.Lock()
	defer g.swallowMu.Unlock()
	if g.swallowed[button] {
		delete(g.swallowed, button)
		return true
	}
	return false
}
