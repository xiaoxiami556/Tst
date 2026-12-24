package shell

import "testing"

// A matched press and its release are swallowed as a pair; unmatched
// clicks pass through, and unregistered shortcuts stop matching.
func TestMouseGatePairsPressAndRelease(t *testing.T) {
	g := newMouseGate()
	fired := 0
	g.set("Ctrl+MouseRight", func() { fired++ })
	if !g.has("Ctrl+MouseRight") || g.has("Alt+MouseRight") {
		t.Fatal("has() disagrees with set()")
	}
	if fn := g.down("Alt+MouseRight", "MouseRight"); fn != nil {
		t.Fatal("unmatched press matched")
	}
	if g.up("MouseRight") {
		t.Fatal("unmatched release swallowed")
	}
	fn := g.down("Ctrl+MouseRight", "MouseRight")
	if fn == nil {
		t.Fatal("matched press did not match")
	}
	fn()
	if fired != 1 {
		t.Fatalf("fired %d times", fired)
	}
	if !g.up("MouseRight") {
		t.Fatal("release of a swallowed press was not swallowed")
	}
	if g.up("MouseRight") {
		t.Fatal("second release swallowed")
	}
	g.unset("Ctrl+MouseRight")
	if fn := g.down("Ctrl+MouseRight", "MouseRight"); fn != nil {
		t.Fatal("unregistered shortcut still matches")
	}
}
