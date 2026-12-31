package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const stubBacklogRel = stubBacklogDir + "/" + stubBacklogName

func stubPut(t *testing.T, w base.World, rel, text string) {
	t.Helper()
	at := filepath.Join(w.Root, rel)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// stubWorld is a project with a core list, a backlog and nothing else.
func stubWorld(t *testing.T, opts ...basetest.Option) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.World(t, opts...)
	stubSeed(t, w)
	return w, c
}

// stubWorldToChange is stubWorld for a test that then changes the repository with git itself.
func stubWorldToChange(t *testing.T, why basetest.WhyChange) (base.World, *basetest.Control) {
	t.Helper()
	w, c := basetest.WorldToChange(t, why)
	stubSeed(t, w)
	return w, c
}

func stubSeed(t *testing.T, w base.World) {
	t.Helper()
	dir := "core/skills/ai-dlc/"
	if w.Layout == base.Installed {
		dir = ".claude/skills/ai-dlc/"
	}
	stubPut(t, w, dir+"core-manifest.md", "core_manifest:\n  - scripts/ai-dlc/*\n")
	stubPut(t, w, stubBacklogRel, "- Item 7: feed (OPEN)\n")
}

func stubCommit(t *testing.T, w base.World) string {
	t.Helper()
	for _, args := range [][]string{{"add", "-A"}, {"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "c"}} {
		if out := w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git"}, args...)}); out.Err != nil || out.Exit != 0 {
			t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
		}
	}
	out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "rev-parse", "HEAD"}})
	return strings.TrimSuffix(string(out.Stdout), "\n")
}

// stubWant checks the exit, the skip word and the named counts of one answer.
func stubWant(t *testing.T, label string, r base.Result, exit int, reason string, values ...string) {
	t.Helper()
	if r.Exit != exit || r.Reason != reason || (r.Status == "SKIP") != (reason != "") {
		t.Errorf("%s: exit %d, status %q, reason %q; want exit %d, reason %q", label, r.Exit, r.Status, r.Reason, exit, reason)
	}
	for i := 0; i+1 < len(values); i += 2 {
		if got := r.Values[values[i]]; got != values[i+1] {
			t.Errorf("%s: %s is %q, want %q", label, values[i], got, values[i+1])
		}
	}
}

func TestStubAuditBothLayouts(t *testing.T) {
	for label, opts := range map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}} {
		w, c := stubWorld(t, opts...)
		stubPut(t, w, "src/good.py", strings.Join(stubGood, "\n"))
		stubPut(t, w, "src/bad.py", "x = 1\n# TODO\n")
		stubPut(t, w, "scripts/ai-dlc/own.py", "# TODO\n")
		stubWant(t, label+": four elements", StubAudit(w, []string{"src/good.py"}), 0, "", "audited", "1", "markers", "1", "findings", "0")
		r := StubAudit(w, []string{"src/bad.py", "scripts/ai-dlc/own.py", "README.md"})
		stubWant(t, label+": none", r, 1, "", "given", "3", "hot", "2", "exempt", "1", "exempt-paths", "scripts/ai-dlc/own.py", "audited", "1", "findings", "1")
		if len(r.Findings) != 1 || r.Findings[0].Path != "src/bad.py" || r.Findings[0].Line != 2 || r.Findings[0].Rule != StubRuleItemRef {
			t.Errorf("%s: findings %+v", label, r.Findings)
		}
		if out := c.Stdout(); !strings.Contains(out, "EXEMPT scripts/ai-dlc/own.py") || !strings.Contains(out, "3 path(s) given, 2 hot-path, 1 dropped upstream-owned") {
			t.Errorf("%s: stdout %q", label, out)
		}
	}
}

func TestStubAuditNothingAudited(t *testing.T) {
	w, c := stubWorld(t)
	stubPut(t, w, "scripts/ai-dlc/own.py", "# TODO\n")
	stubPut(t, w, "src/empty.py", "")
	stubPut(t, w, "src/dir.py/x", "")
	stubPut(t, w, "src/file", "")
	stubWant(t, "only an owned file", StubAudit(w, []string{"scripts/ai-dlc/own.py"}), 0, "empty", "audited", "0")
	stubWant(t, "only a document", StubAudit(w, []string{"README.md"}), 0, "empty", "hot", "0")
	stubWant(t, "files that are not there", StubAudit(w, []string{"src/gone.py", "src/file/x.py", "src/dir.py"}), 0, "empty",
		"missing", "3", "missing-paths", "src/gone.py\nsrc/file/x.py\nsrc/dir.py")
	if !strings.Contains(c.Stdout(), "UNREADABLE src/gone.py") || !strings.Contains(c.Stderr(), "EXAMINED NOTHING") {
		t.Errorf("stdout %q, stderr %q", c.Stdout(), c.Stderr())
	}
	stubWant(t, "an empty file is audited", StubAudit(w, []string{"src/empty.py"}), 0, "", "audited", "1")
	if r := StubAudit(w, nil); r.Exit != 2 {
		t.Errorf("no arguments: exit %d", r.Exit)
	}
}

func TestStubAuditUnresolvedStaysInScope(t *testing.T) {
	w, c := basetest.World(t) // no core list anywhere
	stubPut(t, w, "scripts/ai-dlc/own.py", "# TODO\n")
	r := StubAudit(w, []string{"scripts/ai-dlc/own.py"})
	stubWant(t, "no core list", r, 1, "", "unresolved", "1", "unresolved-paths", "scripts/ai-dlc/own.py", "audited", "1", "exempt", "0")
	if !strings.Contains(c.Stdout(), "UNRESOLVED scripts/ai-dlc/own.py") || !strings.Contains(c.Stderr(), "WARN") {
		t.Errorf("stdout %q, stderr %q", c.Stdout(), c.Stderr())
	}
}

func TestStubAuditManifest(t *testing.T) {
	w, _ := stubWorld(t)
	stubPut(t, w, "lib/a.py", "# TODO\n")
	stubPut(t, w, "tests/fixtures/f/a.py", "# TODO\n")
	stubPut(t, w, "mine.md", "core_manifest:\n  - hooks/*\n  - scripts/ai-dlc/*\n")
	stubPut(t, w, "none.md", "nothing\n")
	stubPut(t, w, "up/reconcile/setup-sites.md", "core_manifest:\n  - hooks/*\n")
	stubPut(t, w, "up/fixture-manifest.md", "core_manifest:\n  - fixtures/f/*\n")
	stubPut(t, w, ".claude/hooks/h.py", "# TODO\n")
	stubWant(t, "the project's own list", StubAudit(w, []string{".claude/hooks/h.py"}), 1, "", "exempt", "0")
	stubWant(t, "a named list", StubAudit(w, []string{"--manifest", "mine.md", ".claude/hooks/h.py", "lib/a.py"}), 1, "", "exempt", "1", "audited", "1")
	stubWant(t, "a named list, absolute", StubAudit(w, []string{"--manifest", w.Root + "/mine.md", ".claude/hooks/h.py"}), 0, "empty", "exempt", "1")
	stubWant(t, "a list with its fixtures beside it", StubAudit(w, []string{"--manifest", "up/reconcile/setup-sites.md", "tests/fixtures/f/a.py", ".claude/hooks/h.py"}), 0, "empty", "exempt", "2")
	for _, m := range []string{"none.md", "gone.md", "up"} {
		stubWant(t, "a named list that is none: "+m, StubAudit(w, []string{"--manifest", m, "scripts/ai-dlc/own.py", "lib/a.py"}), 1, "", "unresolved", "2", "exempt", "0")
	}
}

func TestStubAuditBacklog(t *testing.T) {
	w, c := stubWorld(t)
	stubPut(t, w, "src/a.py", strings.Join(stubGood, "\n"))
	stubPut(t, w, "src/none.py", "# TODO\n")
	stubPut(t, w, "src/clean.py", "x = 1\n")
	stubPut(t, w, "closed.md", "- Item 7: the OPEN question (CLOSED)\n")
	stubPut(t, w, "empty.md", "")
	stubWant(t, "a title that holds OPEN", StubAudit(w, []string{"--backlog", "closed.md", "src/a.py"}), 1, "")
	stubWant(t, "an empty backlog", StubAudit(w, []string{"--backlog", "empty.md", "src/a.py"}), 1, "")
	r := StubAudit(w, []string{"--backlog", "gone.md", "src/none.py", "src/a.py"})
	stubWant(t, "a cited item, no backlog", r, 2, "", "findings", "1")
	if len(r.Findings) != 1 || !strings.Contains(c.Stderr(), "src/a.py:4 cites Item 7") {
		t.Errorf("findings %+v, stderr %q", r.Findings, c.Stderr())
	}
	stubWant(t, "a backlog that is a directory", StubAudit(w, []string{"--backlog", "src", "src/a.py"}), 2, "")
	stubWant(t, "no item cited, no backlog", StubAudit(w, []string{"--backlog", "gone.md", "src/clean.py"}), 0, "")
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	if err := os.Chmod(filepath.Join(w.Root, stubBacklogRel), 0); err != nil {
		t.Fatal(err)
	}
	stubWant(t, "a backlog that cannot be read", StubAudit(w, []string{"src/a.py"}), 2, "")
	if err := os.Chmod(filepath.Join(w.Root, "src/clean.py"), 0); err != nil {
		t.Fatal(err)
	}
	stubWant(t, "a file that cannot be read", StubAudit(w, []string{"src/clean.py"}), 2, "")
}

func TestStubAuditRoot(t *testing.T) {
	w, _ := stubWorld(t, basetest.In("sub"))
	stubPut(t, w, "src/bad.py", "# TODO\n")
	stubPut(t, w, "sub/other/src/bad.py", "x = 1\n")
	stubWant(t, "from the project root, wherever the caller stands", StubAudit(w, []string{"src/bad.py"}), 1, "")
	stubWant(t, "--root from where the caller stands", StubAudit(w, []string{"--root", "other", "src/bad.py"}), 0, "", "audited", "1")
	stubWant(t, "a root that is not there", StubAudit(w, []string{"--root", "gone", "src/bad.py"}), 2, "")
	stubWant(t, "a root that is a file", StubAudit(w, []string{"--root", "../src/bad.py", "src/bad.py"}), 2, "")
}

func TestStubAuditChangedFrom(t *testing.T) {
	w, _ := stubWorldToChange(t, basetest.OnlyThisTest)
	stubPut(t, w, "src/old.py", "# TODO\n")
	stubPut(t, w, "src/deleted.py", "x = 1\n")
	from := stubCommit(t, w)
	accented, broken := "src/f\u00e9\u3000ed.py", "src/two\nlines.py"
	stubPut(t, w, accented, "# TODO\n")
	stubPut(t, w, broken, "# TODO\n")
	stubPut(t, w, "scripts/ai-dlc/own.py", "# TODO\n")
	if err := os.Remove(filepath.Join(w.Root, "src/deleted.py")); err != nil {
		t.Fatal(err)
	}
	to := stubCommit(t, w)

	r := StubAudit(w, []string{"--changed-from", from})
	stubWant(t, "a range", r, 1, "", "given", "4", "hot", "4", "audited", "0", "findings", "2", "exempt", "1", "missing-paths", "src/deleted.py")
	if len(r.Findings) != 2 || r.Findings[0].Path != accented || r.Findings[1].Path != `"src/two\nlines.py"` {
		t.Errorf("findings %+v", r.Findings)
	}
	stubWant(t, "a range with its head", StubAudit(w, []string{"--changed-from", from, to}), 1, "", "given", "4")
	for _, bad := range [][]string{{to, to}, {"nosuch"}, {from, "nosuch"}, {from + ".." + to}, {from, "src/old.py"}} {
		stubWant(t, "a range that gives no paths: "+strings.Join(bad, " "), StubAudit(w, append([]string{"--changed-from"}, bad...)), 2, "")
	}
	stubWant(t, "a root inside the repository", StubAudit(w, []string{"--root", "src", "--changed-from", from}), 2, "")

	// A name git prints in quotes, with no finding in it: alone it is nothing audited.
	w, c := stubWorldToChange(t, basetest.BetweenRuns)
	from = stubCommit(t, w)
	stubPut(t, w, "src/f\u00e9.py", "x = 1\n")
	stubCommit(t, w)
	stubWant(t, "a quoted name alone", StubAudit(w, []string{"--changed-from", from}), 0, "empty", "given", "1", "audited", "0")
	if !strings.Contains(c.Stdout(), "UNCOUNTED ") || !strings.Contains(c.Stderr(), "EXAMINED NOTHING") {
		t.Errorf("stdout %q, stderr %q", c.Stdout(), c.Stderr())
	}
	stubWant(t, "the same, named by the caller", StubAudit(w, []string{"src/f\u00e9.py"}), 0, "", "audited", "1")
	stubPut(t, w, "src/plain.py", "x = 1\n")
	stubCommit(t, w)
	stubWant(t, "beside a plain name", StubAudit(w, []string{"--changed-from", from}), 0, "", "given", "2", "audited", "1")

	bare, _ := basetest.World(t)
	if err := os.RemoveAll(filepath.Join(bare.Root, ".git")); err != nil {
		t.Fatal(err)
	}
	stubWant(t, "no repository", StubAudit(bare, []string{"--changed-from", "HEAD"}), 2, "")
}

// The caller's environment points git at another repository: the range is not read, there or in the root's own.
func TestStubAuditRefusesCallersGit(t *testing.T) {
	w, _ := stubWorldToChange(t, basetest.OnlyThisTest)
	from := stubCommit(t, w)
	stubPut(t, w, "src/bad.py", "# TODO\n")
	stubCommit(t, w)
	other, _ := basetest.World(t)
	for name, value := range map[string]string{"GIT_DIR": "/.git", "GIT_WORK_TREE": "", "GIT_INDEX_FILE": "/index", "GIT_COMMON_DIR": "/.git"} {
		w = basetest.Inherit(w, name, other.Root+value)
	}
	if out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"git", "cat-file", "-e", from}}); out.Exit == 0 {
		t.Fatal("the environment does not hide the root's repository, so this test shows nothing")
	}
	if r := base.Call(w, StubAuditVerb, "--changed-from", from); r.Exit != 2 || !strings.Contains(string(r.PrintedErr), "GIT_DIR names "+other.Root) {
		t.Errorf("GIT_DIR set: exit %d %s", r.Exit, r.PrintedErr)
	}
}

func TestStubAuditRegistered(t *testing.T) {
	w, _ := stubWorld(t)
	stubPut(t, w, "src/bad.py", "# TODO\n")
	stubWant(t, "called by name", base.Call(w, StubAuditVerb, "src/bad.py"), 1, "", "findings", "1")
}
