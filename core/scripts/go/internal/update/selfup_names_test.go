package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

func TestSelfupGateRecordName(t *testing.T) {
	for name, want := range map[string]bool{
		"self-update-gate-20261226T133000Z.md":     true,
		"self-update-gate-later.md":                true, // the old reader judges it too
		"self-update-gate-20261226T133000Z.md.new": false,
		"self-update-gate-20261226T133000Z":        false,
		"self-update-gate.md":                      false,
		"self-update-push-20261226T133000Z.md":     false,
		"x/self-update-gate-20261226T133000Z.md":   false,
		"self-update-gate-x/20261226T133000Z.md":   false,
		"":                                         false,
	} {
		if got := SelfupIsGateRecord(name); got != want {
			t.Errorf("%q: %v, want %v", name, got, want)
		}
	}
}

// A shortened id would never equal the list's own header, so adding under one would throw the list away.
func TestSelfupArtifactsWantAWholeCommit(t *testing.T) {
	dir := t.TempDir()
	w := base.World{Cwd: dir, FS: base.OSFS(dir)}
	whole := strings.Repeat("a1", 20)
	for id, want := range map[string]bool{whole: false, whole[:12]: true, "": true, strings.ToUpper(whole): true, whole[:39] + "g": true} {
		_, err := SelfupArtifacts(w, "g", id)
		if got := err == errSelfupShortCommit; got != want {
			t.Errorf("read %q: refused %v, want %v", id, got, want)
		}
		if got := SelfupArtifactAdd(w, "g", id, "p") == errSelfupShortCommit; got != want {
			t.Errorf("add %q: refused %v, want %v", id, got, want)
		}
	}
}
