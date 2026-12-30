package atomicfile

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPreserveDamagedKeepsExactBytes(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "settings.json")
	data := []byte("{\"EmailTerms\":[{\"Src\":\"x\"") // truncated mid-write
	backup, err := PreserveDamaged(path, data)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(backup, path+".damaged-") {
		t.Fatalf("backup name %q does not sit beside the original", backup)
	}
	got, err := os.ReadFile(backup)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(data) {
		t.Fatalf("backup bytes differ: %q vs %q", got, data)
	}
	if info, err := os.Stat(backup); err != nil {
		t.Fatal(err)
	} else if info.Mode().Perm() != 0o600 {
		t.Fatalf("backup mode %v, want 0600", info.Mode().Perm())
	}
}

func TestPreserveDamagedNeverOverwritesEarlierBackup(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "scenes.json")
	first, err := PreserveDamaged(path, []byte("first"))
	if err != nil {
		t.Fatal(err)
	}
	second, err := PreserveDamaged(path, []byte("second"))
	if err != nil {
		t.Fatal(err)
	}
	if first == second {
		t.Fatalf("second backup reused %q", first)
	}
	for name, want := range map[string]string{first: "first", second: "second"} {
		got, err := os.ReadFile(name)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("%s holds %q, want %q", name, got, want)
		}
	}
}

func TestPreserveDamagedEmptyAndMissingDir(t *testing.T) {
	dir := t.TempDir()
	backup, err := PreserveDamaged(filepath.Join(dir, "stats.json"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if info, err := os.Stat(backup); err != nil || info.Size() != 0 {
		t.Fatalf("empty backup: info=%v err=%v", info, err)
	}
	if _, err := PreserveDamaged(filepath.Join(dir, "nope", "stats.json"), []byte("x")); err == nil {
		t.Fatal("missing directory should report an error, not pretend to back up")
	}
}
