package update

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestSelfupAnchors(t *testing.T) {
	got, err := selfupAnchors([]byte("x\n<!-- CHECK_LOADED: 2 -->\n<!-- CHECK_LOADED: 1c --> tail\r\n<!-- CHECK_LOADED: 2 -->\n" +
		" <!-- CHECK_LOADED: 3 -->\n`<!-- CHECK_LOADED: 4 -->`\n<!-- CHECK_LOADED: 5-->\n<!-- CHECK_LOADED: 6  -->\n<!-- CHECK_LOADED:  -->\n<!-- check_loaded: 7 -->\n<!-- CHECK_LOADED: 8\u00a0 -->\n"))
	if want := []string{"1c", "2", "8\u00a0"}; err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("%q, %v, want %q", got, err, want)
	}
	for _, bad := range []string{"", "no anchor\n", "<!-- CHECK_LOADED: 1 -->\n\x00", "<!-- CHECK_LOADED: 1 -->\n\xff"} {
		if got, err := selfupAnchors([]byte(bad)); err == nil {
			t.Errorf("%q: %q and no error", bad, got)
		}
	}
	if got := selfupAnchorsLacking([]string{"1", "2", "3"}, []string{"2", "9"}); !reflect.DeepEqual(got, []string{"1", "3"}) {
		t.Errorf("lacking %q", got)
	}
}

func TestSelfupArtifacts(t *testing.T) {
	basetest.Beside(t)
	dir := t.TempDir()
	w := base.World{Cwd: dir, FS: base.OSFS(dir)}
	one, two := selfupID("a"), selfupID("b")
	file := filepath.Join(dir, "ai-dlc-pull", "pull-artifacts")
	read := func(id string, want ...string) {
		t.Helper()
		got, err := SelfupArtifacts(w, dir, id)
		if err != nil || len(got) != len(want) || len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Errorf("%.4s: %q, %v, want %q", id, got, err, want)
		}
	}
	add := func(id, p string) {
		t.Helper()
		if err := SelfupArtifactAdd(w, dir, id, p); err != nil {
			t.Fatal(err)
		}
	}
	read(one)
	add(one, "_x/a b.md")
	add(one, "c")
	add(one, "_x/a b.md")
	read(one, "_x/a b.md", "c")
	if b, _ := os.ReadFile(file); string(b) != "ai-dlc-pull-artifacts 1 "+one+"\n_x/a b.md\nc\n" {
		t.Errorf("on disk %q", b)
	}
	read(two)
	add(two, "d")
	read(two, "d")
	read(one)
	for _, p := range []string{"", "/abs", "a\nb", "a\x00b"} {
		if SelfupArtifactAdd(w, dir, two, p) == nil {
			t.Errorf("%q was added", p)
		}
	}
	for _, bad := range []string{"", "\n", "ai-dlc-pull-artifacts 2 " + two + "\n", "ai-dlc-pull-artifacts 1 " + two, "ai-dlc-pull-artifacts 1 " + two + "\r\nd\n",
		"\ufeffai-dlc-pull-artifacts 1 " + two + "\n", "ai-dlc-pull-artifacts 1 " + two + "\nd\n\ne\n", "ai-dlc-pull-artifacts 1 " + two + "\nd\npa\x00rt\n", "ai-dlc-pull-artifacts 1 " + two + "\nd\npart"} {
		if err := os.WriteFile(file, []byte(bad), 0o644); err != nil {
			t.Fatal(err)
		}
		if got, err := SelfupArtifacts(w, dir, two); err == nil {
			t.Errorf("%q: read as %q", bad, got)
		}
		if err := SelfupArtifactAdd(w, dir, two, "e"); err == nil {
			t.Errorf("%q: added to", bad)
		}
		if b, _ := os.ReadFile(file); string(b) != bad {
			t.Errorf("%q: became %q", bad, b)
		}
	}
	// The shell wrote the ref as it was given when it could not resolve it: no list of this release, and replaced.
	if err := os.WriteFile(file, []byte("ai-dlc-pull-artifacts 1 origin/main\nold\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	read(two)
	add(two, "d")
	read(two, "d")
	os.Remove(file)
	if err := os.Symlink("nowhere", file); err != nil {
		t.Fatal(err)
	}
	if _, err := SelfupArtifacts(w, dir, two); err == nil {
		t.Error("a link to nothing read as no list")
	}
	os.Remove(file)
	if err := os.Mkdir(file, 0o755); err != nil {
		t.Fatal(err)
	}
	if _, err := SelfupArtifacts(w, dir, two); err == nil {
		t.Error("a directory read as no list")
	}
}
