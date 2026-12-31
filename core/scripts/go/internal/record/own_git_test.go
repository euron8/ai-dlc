package record

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const ownGitSays = "GIT_DIR names"

// The rotation moved the lines and staged the archive in the other repository, where the script stopped at git add.
func TestSnapshotRotateRefusesAnothersGitDir(t *testing.T) {
	f := snapshotRotateWorld(t)
	f.put(f.history, "# History\n\n## one\na\n\n## two\nb\n")
	twin := basetest.Twin(t, f.w)
	theirs, plain := basetest.Held(t, twin), f.w
	f.w = basetest.Inherit(plain, "GIT_DIR", twin)
	f.refused(2, ownGitSays, "--keep-entries", "1", "--apply")
	f.refused(2, ownGitSays, "--keep-entries", "1")
	f.w = basetest.Inherit(plain, "GIT_DIR", twin+"/nowhere")
	f.refused(2, "names no git repository", "--keep-entries", "1", "--apply")
	f.w = basetest.Inherit(plain, "GIT_DIR", "")
	f.refused(2, "names no git repository", "--keep-entries", "1", "--apply")
	if basetest.Held(t, twin) != theirs {
		t.Error("the other repository changed")
	}
	f.w = basetest.Inherit(basetest.Inherit(plain, "GIT_DIR", f.w.Root+"/.git"), "GIT_INDEX_FILE", twin+"/index")
	f.run(0, "--keep-entries", "1", "--apply")
	if f.w = plain; !f.isStaged() || basetest.Held(t, twin) != theirs {
		t.Errorf("its own GIT_DIR: the archive is staged: %v", f.isStaged())
	}
}

// Files in no repository are still rotated, and nothing is staged; a GIT_DIR that names one is not theirs.
func TestSnapshotRotateOutsideARepository(t *testing.T) {
	f := snapshotRotateWorld(t)
	twin := basetest.Twin(t, f.w)
	if err := os.RemoveAll(filepath.Join(f.w.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	f.put(f.history, "# History\n\n## one\na\n\n## two\nb\n")
	theirs, plain := basetest.Held(t, twin), f.w
	f.w = basetest.Inherit(plain, "GIT_DIR", twin)
	f.refused(2, "git finds no repository at", "--keep-entries", "1", "--apply")
	f.w = plain
	f.run(0, "--keep-entries", "1", "--apply")
	if !strings.Contains(f.get(f.archive), "## ") || basetest.Held(t, twin) != theirs {
		t.Error("the lines were not moved, or the other repository changed")
	}
}

func TestSnapshotUpdateBranchIsTheProjects(t *testing.T) {
	f := snapshotUpdateWorldToChange(t, basetest.OnlyThisTest)
	git := func(w base.World, args ...string) {
		t.Helper()
		if out := base.Git(w, w.Root, args...); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %q: %s", args, out.Stderr)
		}
	}
	twin := basetest.Twin(t, f.w)
	git(basetest.Inherit(f.w, "GIT_DIR", twin), "symbolic-ref", "HEAD", "refs/heads/theirs")
	call := func(w base.World) base.Result {
		return SnapshotUpdate(w, []string{"--init", "handoff.md", "7", "--gate-passed", "gate-2", "abc", "2026-01-02T03:04:05Z", "handoff.md"})
	}
	if got := call(basetest.Inherit(f.w, "GIT_DIR", twin)); got.Exit != 2 || !strings.Contains(f.c.Stderr(), ownGitSays) {
		t.Errorf("another's GIT_DIR: exit %d: %s", got.Exit, f.c.Stderr())
	}
	if _, err := os.Lstat(f.snap); err == nil {
		t.Fatal("a refusal wrote the snapshot")
	}
	if got := call(basetest.Inherit(f.w, "GIT_REFERENCE_BACKEND", "files://"+twin)); got.Exit != 0 {
		t.Fatalf("exit %d: %s", got.Exit, f.c.Stderr())
	}
	if text, err := os.ReadFile(f.snap); err != nil || strings.Contains(string(text), "theirs") || !strings.Contains(string(text), "main") {
		t.Errorf("the snapshot's branch, %v:\n%s", err, text)
	}
}

// Another project's session is not this one's because GIT_DIR names that project, whether the transcript is looked
// for or named; and where the pushes and the merges are recorded does not follow it.
func TestTranscriptIsNotAnothersByGitDir(t *testing.T) {
	const id = "0a1b2c3d-aaaa-bbbb-cccc-000000000001"
	w, c := basetest.World(t)
	home := t.TempDir()
	c.SetEnv("HOME", home)
	c.SetEnv(decSessionEnv, id)
	twin := basetest.Twin(t, w)
	dir := filepath.Join(home, ".claude", "projects", TranscriptSlug(filepath.Dir(twin)))
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, id+".jsonl"), []byte("{}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	for _, r := range []struct{ name, value, says string }{
		{"GIT_DIR", twin, ownGitSays}, {"GIT_DIR", w.Root + "/.git", "another project"},
		{"GIT_COMMON_DIR", twin, "another project"}, {"", "", "another project"},
	} {
		in := w
		if r.name != "" {
			in = basetest.Inherit(w, r.name, r.value)
		}
		if got, err := TranscriptLocate(in, id); err == nil || !strings.Contains(err.Error(), r.says) {
			t.Errorf("%s=%s: %q, %v", r.name, r.value, got, err)
		}
		if _, val, err := (&decRun{w: in, cflag: "--dir", cval: dir}).corpus("dir"); err == nil || !strings.Contains(err.Error(), r.says) {
			t.Errorf("%s=%s, named: %q, %v", r.name, r.value, val, err)
		}
		if got, err := GitCommonDir(in, w.Root); err != nil || got != w.Root+"/.git" {
			t.Errorf("%s=%s: the common directory is %q, %v", r.name, r.value, got, err)
		}
		if got, err := MergeLeadPath(in, w.Root, "s1-2"); err != nil || !strings.HasPrefix(got, w.Root+"/.git/") {
			t.Errorf("%s=%s: the lead's record is %q, %v", r.name, r.value, got, err)
		}
	}
}

// A commit of the project is read as the project holds it: what HEAD names does not follow the caller's variables.
func TestRecordReadsHeadOfTheProject(t *testing.T) {
	w := newWorldToChange(t, basetest.OnlyThisTest).w
	commit := func(msg string) string {
		t.Helper()
		if out := base.Git(w, w.Root, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", msg); out.Err != nil || out.Exit != 0 {
			t.Fatal(string(out.Stderr))
		}
		return strings.TrimSpace(string(base.Git(w, w.Root, "rev-parse", "HEAD").Stdout))
	}
	first := commit("one")
	twin := basetest.Twin(t, w)
	head := commit("two")
	for name, value := range map[string]string{"GIT_DIR": twin, "GIT_REFERENCE_BACKEND": basetest.Refs(t, w, w.Root+"/.git", first)} {
		in := basetest.Inherit(w, name, value)
		if r, err := sprintRefOpen(in, w.Root, "HEAD"); err != nil || r.full != head {
			t.Errorf("%s: a tree at HEAD: %+v, %v", name, r, err)
		}
		if got, err := prepushHead(in, w.Root, ""); err != nil || got != head {
			t.Errorf("%s: the head of a push: %q, %v, want %q", name, got, err, head)
		}
	}
}
