package record_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

func TestTranscriptSlug(t *testing.T) {
	for in, want := range map[string]string{
		"/Users/n/git/my_proj.v2": "-Users-n-git-my-proj-v2",
		"/a b/ç":                  "-a-b--", // one hyphen for a letter with an accent
		"/p/\U0001F600x":          "-p---x", // two for a character outside the basic plane
		"/p/\xffx":                "-p--x",  // one for a byte that is no text
		"":                        "",
	} {
		if got := record.TranscriptSlug(in); got != want {
			t.Errorf("TranscriptSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func transcriptPut(t *testing.T, home, slug, id string) string {
	t.Helper()
	d := filepath.Join(home, ".claude", "projects", slug)
	if err := os.MkdirAll(d, 0o755); err != nil {
		t.Fatal(err)
	}
	p := filepath.Join(d, id+".jsonl")
	if err := os.WriteFile(p, []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestTranscriptLocate(t *testing.T) {
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000001"
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	mine := record.TranscriptSlug(w.Root)

	if _, err := record.TranscriptLocate(w, id); err == nil || !strings.HasPrefix(err.Error(), "0 transcripts") {
		t.Fatalf("none: %v", err)
	}
	for _, bad := range []string{"", "a/b", "../x", "a b", "a*"} {
		if _, err := record.TranscriptLocate(w, bad); err == nil || !strings.Contains(err.Error(), "no session id") {
			t.Errorf("id %q: %v", bad, err)
		}
	}

	// another project's session with this id: found, and refused
	other := transcriptPut(t, home, "-some-other-project", id)
	if _, err := record.TranscriptLocate(w, id); err == nil || !strings.Contains(err.Error(), "another project") {
		t.Fatalf("another project's transcript: %v", err)
	}
	// this project's too: two carry the id, so neither is taken, not the first
	own := transcriptPut(t, home, mine, id)
	if _, err := record.TranscriptLocate(w, id); err == nil || !strings.HasPrefix(err.Error(), "2 transcripts") {
		t.Fatalf("two transcripts: %v", err)
	}
	os.Remove(other)
	if got, err := record.TranscriptLocate(w, id); err != nil || got != own {
		t.Fatalf("this project's: %q %v", got, err)
	}
	// another session's file in the same directory is never the answer
	transcriptPut(t, home, mine, "ffffffff-0000")
	if got, err := record.TranscriptLocate(w, id); err != nil || got != own {
		t.Fatalf("with another session beside it: %q %v", got, err)
	}
	// a file that cannot be read does not count
	if os.Getuid() != 0 {
		os.Chmod(own, 0)
		if _, err := record.TranscriptLocate(w, id); err == nil || !strings.HasPrefix(err.Error(), "0 transcripts") {
			t.Errorf("unreadable: %v", err)
		}
		os.Chmod(own, 0o644)
	}
	// no HOME: nothing is found, and nothing under the working directory is read
	c.SetEnv("HOME", "")
	if _, err := record.TranscriptLocate(w, id); err == nil {
		t.Error("no HOME: a transcript was found")
	}
}

// A session started in the main checkout is this project's when the caller stands in a linked worktree of
// it, and a session started through a link to the root is this project's by the root's real path.
func TestTranscriptLocateWorktreeAndLink(t *testing.T) {
	const id = "wt-1"
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	for _, args := range [][]string{
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "one"},
		{"worktree", "add", "-q", "--detach", filepath.Join(w.Root, "wt"), "HEAD"},
	} {
		if out := base.Git(w, w.Root, args...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %+v", args, out)
		}
	}
	own := transcriptPut(t, home, record.TranscriptSlug(w.Root), id)
	inWT := w
	inWT.Root = filepath.Join(w.Root, "wt")
	inWT.Cwd = inWT.Root
	inWT.FS = base.OSFS(inWT.Cwd)
	if got, err := record.TranscriptLocate(inWT, id); err != nil || got != own {
		t.Fatalf("from a linked worktree: %q %v", got, err)
	}

	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(w.Root, link); err != nil {
		t.Fatal(err)
	}
	viaLink := w
	viaLink.Root = link
	if got, err := record.TranscriptLocate(viaLink, id); err != nil || got != own {
		t.Fatalf("a root given through a link: %q %v", got, err)
	}
}

// A project directory that cannot be listed may hold a second transcript with the id: the lookup is refused,
// and is not answered by the one transcript it can see.
func TestTranscriptLocateUnlistedProject(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	const id = "un-1"
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	own := transcriptPut(t, home, record.TranscriptSlug(w.Root), id)
	shut := filepath.Dir(transcriptPut(t, home, "-some-other-project", "another"))
	os.WriteFile(filepath.Join(home, ".claude", "projects", "notes.txt"), []byte("x"), 0o644) // a file beside them holds none
	if got, err := record.TranscriptLocate(w, id); err != nil || got != own {
		t.Fatalf("while every project can be listed: %q %v", got, err)
	}
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	for _, mode := range []os.FileMode{0o111, 0} {
		os.Chmod(shut, mode)
		if got, err := record.TranscriptLocate(w, id); err == nil {
			t.Errorf("a project that cannot be listed (mode %o): %q", mode, got)
		}
	}
}

// A root whose real path cannot be resolved does not vouch for a transcript named for that path: the
// session is another project's, for the lookup and for the timed decisions alike.
func TestTranscriptRootUnresolved(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory: nothing to check")
	}
	const id = "ur-1"
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	above, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	real := filepath.Join(above, "Shut", "Proj")
	if err := os.MkdirAll(real, 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(above, "link")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	own := transcriptPut(t, home, record.TranscriptSlug(real), id)
	at := w
	at.Root, at.Cwd, at.FS = link, link, base.OSFS(link) // told of no project: every closed listing refuses
	if got, err := record.TranscriptLocate(at, id); err != nil || got != own {
		t.Fatalf("while the root resolves: %q %v", got, err)
	}
	if !record.DecOursTranscriptDir(at, filepath.Dir(own)) {
		t.Fatal("while the root resolves, the directory is this project's")
	}
	shut := filepath.Dir(real)
	t.Cleanup(func() { os.Chmod(shut, 0o755) })
	os.Chmod(shut, 0o111)
	if got, err := record.TranscriptLocate(at, id); err == nil {
		t.Errorf("the root's real path cannot be resolved: %q", got)
	}
	if record.DecOursTranscriptDir(at, filepath.Dir(own)) {
		t.Error("the root's real path cannot be resolved, and the directory was taken for this project's")
	}
}
