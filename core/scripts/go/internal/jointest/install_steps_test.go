package jointest

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/update"
)

// stepsStub stands in for the entry files of the Go programs in stepsWorld. It logs the project and the call, and
// answers from the directory it is given: a file named after the verb holds the exit on its first line and what is
// printed on the others. With no such file it answers as a verb that did its work.
const stepsStub = `#!/bin/bash
prog="${0##*/}"
printf '%s|%s|%s\n' "$AI_DLC_PROJECT_ROOT" "$prog" "$*" >> "$STEPS_DIR/log"
case "$prog $*" in
  *" --prefix") verb=prefix ;;
  *) verb="$1${2:+_$2}" ;;
esac
if [ -f "$STEPS_DIR/$verb" ]; then
  tail -n +2 "$STEPS_DIR/$verb"
  exit "$(head -1 "$STEPS_DIR/$verb")"
fi
case "$verb" in
  settings_check) echo model_window_needed=no ;;
  settings_merge) [ -e "$AI_DLC_PROJECT_ROOT/.claude/settings.json" ] || echo '{}' > "$AI_DLC_PROJECT_ROOT/.claude/settings.json" ;;
  settings_unmerge) echo removed=no ;;
  prefix) echo '<!-- made by us' ;;
  sync_ignore) echo removed=no ;;
esac
`

// linkedShape is a repository with one commit and a linked worktree of it, detached: what a test that needs a linked worktree
// begins from. A test that has made further commits moves the worktree with checkout.
var linkedShape = basetest.Prepare(func(m *basetest.Making) error {
	repo := m.Place("repo")
	return stepsMake(m.World, []stepsCall{
		{m.World.Root, []string{"init", "-q", repo}},
		{repo, []string{"commit", "-q", "--allow-empty", "-m", "a commit"}},
		{repo, []string{"worktree", "add", "-q", "--detach", m.Place("linked")}},
	})
})

// unbornShape is a repository with no commit and a linked worktree of it, on an unborn branch: what a test begins from that
// runs its subject before the first commit and needs a second worktree after it, which checkout moves there.
var unbornShape = basetest.Prepare(func(m *basetest.Making) error {
	repo := m.Place("repo")
	return stepsMake(m.World, []stepsCall{
		{m.World.Root, []string{"init", "-q", repo}},
		{repo, []string{"worktree", "add", "-q", "--orphan", "-b", "second", m.Place("linked")}},
	})
})

type stepsCall struct {
	dir  string
	args []string
}

// stepsMake runs git for a preparation, call by call.
func stepsMake(w base.World, calls []stepsCall) error {
	for _, c := range calls {
		if o := w.Run(base.Cmd{Dir: c.dir, Argv: append(slices.Clone(stepsGit), c.args...)}); o.Err != nil || o.Exit != 0 {
			return fmt.Errorf("git %q: exit %d, %v: %s", c.args, o.Exit, o.Err, o.Stderr)
		}
	}
	return nil
}

// stepsTracked is where the distribution is and which of its files the stand-in takes. The first test that asks reads it, for a
// preparation is given no test.
var stepsTracked struct {
	once       sync.Once
	from, list string
}

// stepsMade is the two committed repositories every stepsWorld begins from: the stand-in distribution, and another one.
var stepsMade = basetest.Prepare(func(m *basetest.Making) error {
	dist, other := m.Place("dist"), m.Place("other")
	put := func(path string, b []byte, mode os.FileMode) error {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return err
		}
		return errors.Join(os.WriteFile(path, b, 0o644), os.Chmod(path, mode))
	}
	if err := errors.Join(os.MkdirAll(filepath.Join(other, "project"), 0o755), os.MkdirAll(filepath.Join(other, "un-works"), 0o755)); err != nil {
		return err
	}
	n := 0
	for _, p := range strings.Split(strings.TrimSuffix(stepsTracked.list, "\x00"), "\x00") {
		b, err := os.ReadFile(filepath.Join(stepsTracked.from, p))
		if err != nil {
			return fmt.Errorf("tracked and unreadable: %w", err)
		}
		if err := put(filepath.Join(dist, p), b, 0o644); err != nil {
			return err
		}
		n++
	}
	if n < 50 {
		return fmt.Errorf("the distribution tracks %d files the installer copies", n)
	}
	if err := errors.Join(
		put(filepath.Join(dist, "core/scripts/plain.txt"), []byte("plain\n"), 0o644),
		put(filepath.Join(dist, "core/scripts/go/go.mod"), []byte("module stand-in\n"), 0o644),
		put(filepath.Join(dist, "core/scripts/go/ai-dlc"), []byte(stepsStub), 0o755),
		put(filepath.Join(dist, "core/scripts/go/ai-dlc-update"), []byte(stepsStub), 0o755),
	); err != nil {
		return err
	}
	return stepsMake(m.World, []stepsCall{
		{m.World.Root, []string{"init", "-q", other}},
		{other, []string{"commit", "-q", "--allow-empty", "-m", "other"}},
		{m.World.Root, []string{"init", "-q", dist}},
		{dist, []string{"add", "-A"}},
		{dist, []string{"commit", "-q", "-m", "stand-in"}},
	})
})

// stepsWorld is a small distribution of its own: every tracked file the three scripts copy, with the Go tree cut
// down to stand-ins, committed. It lets a verb fail on demand, which the real programs do not.
type stepsWorld struct {
	t               *testing.T
	env, caller     []string // caller: what a script's caller may have exported, which must change nothing
	tmp, dist, stub string
}

var stepsGit = []string{"git", "-c", "init.defaultBranch=main", "-c", "user.name=join", "-c", "user.email=join@example.invalid", "-c", "commit.gpgsign=false"}

func newStepsWorld(t *testing.T) *stepsWorld {
	t.Helper()
	stepsTracked.once.Do(func() {
		from := installDistRoot(t)
		stepsTracked.from = from
		stepsTracked.list = installMust(t, installEnv(t, t.TempDir(), t.TempDir()), from, "git", "ls-files", "-z", "--", "VERSION", "scripts", "templates", "patterns", "core",
			":(exclude)core/scripts", ":(exclude)core/fixtures")
	})
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	s := &stepsWorld{t: t, tmp: tmp, dist: filepath.Join(tmp, "dist"), stub: filepath.Join(tmp, "stub")}
	s.env = append(installEnv(t, tmp, filepath.Join(tmp, "programs")), "STEPS_DIR="+s.stub)
	s.mkdir(s.stub)
	other := filepath.Join(tmp, "other") // another repository, and a directory where the project's name leads as well
	stepsMade.Copy(t, basetest.At("dist", s.dist), basetest.At("other", other))
	s.caller = []string{"CDPATH=" + other, "GIT_DIR=" + filepath.Join(other, ".git")}
	return s
}

func (s *stepsWorld) git(dir string, args ...string) string {
	s.t.Helper()
	return installMust(s.t, s.env, dir, append(slices.Clone(stepsGit), args...)...)
}

func (s *stepsWorld) mkdir(dir string) {
	s.t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		s.t.Fatal(err)
	}
}

func (s *stepsWorld) write(path, text string) {
	s.t.Helper()
	s.mkdir(filepath.Dir(path))
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

// run starts one of the three scripts with the given answers in place, and returns its output, its exit and the
// calls it made.
func (s *stepsWorld) run(answers map[string]string, script string, args ...string) (string, int, []string) {
	s.t.Helper()
	if err := os.RemoveAll(s.stub); err != nil {
		s.t.Fatal(err)
	}
	s.write(filepath.Join(s.stub, "log"), "")
	for verb, text := range answers {
		s.write(filepath.Join(s.stub, verb), text)
	}
	out, rc := installRun(s.t, append(slices.Clone(s.env), s.caller...), s.tmp, append([]string{"bash", filepath.Join(s.dist, "scripts", script)}, args...)...)
	log, err := os.ReadFile(filepath.Join(s.stub, "log"))
	if err != nil {
		s.t.Fatal(err)
	}
	return out, rc, strings.Split(strings.TrimSpace(string(log)), "\n")
}

// project is an empty project the installer accepts.
func (s *stepsWorld) project(name string) string {
	p := filepath.Join(s.tmp, name)
	s.mkdir(filepath.Join(p, "_bmad"))
	return p
}

func stepsHas(path string) bool {
	_, err := os.Lstat(path)
	return err == nil
}

func stepsText(path string) string {
	b, _ := os.ReadFile(path)
	return string(b)
}

// stepsSame fails when a directory of the project is not, file for file, what the stand-in distribution tracks.
func (s *stepsWorld) stepsSame(src, dir string) {
	s.t.Helper()
	want := installTracked(s.t, s.env, s.dist, src)
	if len(want) == 0 {
		s.t.Fatalf("the distribution tracks no file under %s", src)
	}
	if d := installDiff(want, installOnDisk(s.t, dir)); d != nil {
		s.t.Errorf("%s:\n%s", dir, strings.Join(d, "\n"))
	}
}

// stepsStamp fails unless the update's own reader takes the project's stamp and finds these values in it.
func stepsStamp(t *testing.T, proj, version, commit, skillVersion, skillCommit string) {
	t.Helper()
	p, err := update.ProjOpen(base.RealWorld(), proj)
	if err != nil {
		t.Fatal(err)
	}
	s, present, err := update.StampRead(p)
	if err != nil || !present {
		t.Errorf("%s: the update cannot read the stamp (present %v): %v", proj, present, err)
		return
	}
	got := []string{s.Version.Value, s.Commit.Value, s.SkillVersion.Value, s.SkillCommit.Value}
	if want := []string{version, commit, skillVersion, skillCommit}; !slices.Equal(got, want) {
		t.Errorf("%s: the update reads %q from the stamp, want %q", proj, got, want)
	}
}

// TestGitVarsAreDropped: each script drops, in one statement, every name the Go programs drop.
func TestGitVarsAreDropped(t *testing.T) {
	dist := installDistRoot(t)
	want := "\nunset " + strings.Join(base.GitVars(), " ") + "\n"
	for _, name := range []string{"install.sh", "uninstall.sh", "bootstrap-update-skill.sh"} {
		b, err := os.ReadFile(filepath.Join(dist, "scripts", name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(strings.ReplaceAll(string(b), " \\\n  ", " "), want) {
			t.Errorf("scripts/%s does not hold this line, or holds it with other names:%s", name, want)
		}
	}
}

// TestInstallBelowTheTop: a project that is a directory of a larger repository is refused before the first write or
// delete, by the installer and by the bootstrap; one at a top, a linked worktree's or a symlink's too, is taken.
func TestInstallBelowTheTop(t *testing.T) {
	basetest.Beside(t)
	s := newStepsWorld(t)
	top, tree := filepath.Join(s.tmp, "larger"), filepath.Join(s.tmp, "tree")
	linkedShape.Copy(t, basetest.At("repo", top), basetest.At("linked", tree))
	below := s.project("larger/it's a sub")
	refused := func(name, want string, args ...string) {
		t.Helper()
		before := installListing(t, top)
		out, rc, calls := s.run(nil, args[0], append([]string{below}, args[1:]...)...)
		if rc != 1 || !strings.Contains(out, want) || strings.Contains(out, "/ai-dlc-update") || installListing(t, top) != before || !slices.Equal(calls, []string{""}) {
			t.Errorf("%s: exit %d, changed %v, calls %q\n%s", name, rc, installListing(t, top) != before, calls, out)
		}
	}
	const larger = "the project is the directory it's a sub/ of a larger repository"
	refused("a first install", larger, "install.sh")
	s.write(filepath.Join(below, ".claude/.ai-dlc-version"), "version: 0.1.0\ncommit: abc1234\n")
	refused("a reinstall", larger, "install.sh")
	refused("a first bootstrap", larger, "bootstrap-update-skill.sh")
	s.write(filepath.Join(below, ".claude/skills/ai-dlc-update/theirs.md"), "kept\n")
	s.write(filepath.Join(below, "scripts/ai-dlc/go/theirs.go"), "kept\n")
	refused("a second bootstrap", larger, "bootstrap-update-skill.sh")
	refused("a bootstrap with --force", larger, "bootstrap-update-skill.sh", "--force")

	// git fails there: what it cannot tell is not taken for a project in no repository.
	config := stepsText(filepath.Join(top, ".git/config"))
	s.write(filepath.Join(top, ".git/config"), "[\n")
	for _, script := range []string{"install.sh", "bootstrap-update-skill.sh"} {
		refused("a damaged repository, "+script, "git cannot read the repository at "+top+", so "+script+" cannot tell", script)
		refused("a damaged repository, "+script, "bad config", script)
	}
	s.write(filepath.Join(top, ".git/config"), config)

	link := filepath.Join(s.tmp, "link")
	s.mkdir(filepath.Join(tree, "_bmad"))
	if err := os.Symlink(tree, link); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{tree, link} {
		if out, rc, _ := s.run(nil, "install.sh", p); rc != 0 || !stepsHas(filepath.Join(p, ".claude/.ai-dlc-version")) {
			t.Errorf("%s: exit %d\n%s", p, rc, out)
		}
		if out, rc, _ := s.run(nil, "bootstrap-update-skill.sh", p, "--force"); rc != 0 || !strings.Contains(out, "Bootstrap complete") {
			t.Errorf("bootstrap, %s: exit %d\n%s", p, rc, out)
		}
	}
}

// TestBelowTheTopIsOneText: install.sh and the bootstrap hold the refusal byte for byte, and no other file holds it.
func TestBelowTheTopIsOneText(t *testing.T) {
	basetest.Beside(t)
	from := installDistRoot(t)
	const first, asks, last = "# A project below its repository's top is refused", "if ! ai_dlc_" + "below=", "if [ -n \"$ai_dlc_" + "below\" ]; then\n"
	_, block, _ := strings.Cut(stepsText(filepath.Join(from, "scripts/install.sh")), first)
	head, tail, found := strings.Cut(block, last)
	tail, _, ended := strings.Cut(tail, "\nfi\n")
	block = first + head + last + tail + "\nfi\n"
	if !found || !ended || !strings.Contains(head, asks) {
		t.Fatalf("install.sh does not hold the refusal as this test reads it:\n%s", block)
	}
	tracked := installMust(t, installEnv(t, t.TempDir(), t.TempDir()), from, "git", "ls-files", "-z")
	var hold []string
	for _, p := range strings.Split(strings.TrimSuffix(tracked, "\x00"), "\x00") {
		text := stepsText(filepath.Join(from, p))
		if !strings.Contains(text, asks) {
			continue
		}
		hold = append(hold, p)
		if strings.Count(text, block) != 1 || strings.Count(text, asks) != 1 {
			t.Errorf("%s: the refusal differs from the one in install.sh", p)
		}
	}
	if want := []string{"scripts/bootstrap-update-skill.sh", "scripts/install.sh"}; !slices.Equal(hold, want) {
		t.Errorf("the refusal stands in %q, want %q", hold, want)
	}
}

// TestInstallSteps: what the installer and the uninstaller do on each answer of the verbs they call, and what a
// reinstall keeps, archives and removes.
func TestInstallSteps(t *testing.T) {
	basetest.Beside(t)
	s := newStepsWorld(t)
	proj := s.project("project")
	stamp := filepath.Join(proj, ".claude/.ai-dlc-version")
	s.write(filepath.Join(s.dist, "core/skills/ai-dlc-update/stray.md"), "untracked\n")
	s.write(filepath.Join(s.dist, "core/scripts/go/stray.go"), "untracked\n")

	const own = "the project's own\n"
	s.write(filepath.Join(proj, "CLAUDE.md"), own)
	const hook = ".githooks/pre-push"
	s.write(filepath.Join(proj, hook), own)
	if err := os.Chmod(filepath.Join(proj, hook), 0o750); err != nil {
		t.Fatal(err)
	}
	hookBack := func(p string) bool { // the project's own hook, its bytes and its mode
		st, err := os.Lstat(filepath.Join(p, hook))
		return err == nil && st.Mode() == 0o750 && stepsText(filepath.Join(p, hook)) == own
	}

	// Without Go nothing is written.
	before := installListing(t, proj)
	{
		out, rc, _ := s.run(map[string]string{"verbs": "2\n"}, "install.sh", proj)
		if rc != 1 || !strings.Contains(out, "Nothing was written to "+proj) || installListing(t, proj) != before {
			t.Errorf("no Go: exit %d, project changed %v\n%s", rc, installListing(t, proj) != before, out)
		}
	}

	// A first install: every call, in order, on the project.
	out, rc, calls := s.run(map[string]string{"settings_check": "0\nmodel_window_needed=yes\n"}, "install.sh", "project")
	if rc != 0 || !strings.Contains(out, "No AI_DLC_MODEL_<FAMILY>_WINDOW is declared") || !stepsHas(stamp) {
		t.Fatalf("first install: exit %d\n%s", rc, out)
	}
	commit := strings.TrimSpace(s.git(s.dist, "rev-parse", "--short", "HEAD"))
	if !strings.Contains(stepsText(stamp), "\ncommit: "+commit+"\n") {
		t.Errorf("the stamp does not name the commit %s:\n%s", commit, stepsText(stamp))
	}
	version := strings.TrimSpace(stepsText(filepath.Join(s.dist, "VERSION")))
	stepsStamp(t, proj, version, commit, version, commit)
	args := " --settings " + proj + "/.claude/settings.json --template " + s.dist + "/templates/settings.json.template"
	want := []string{"ai-dlc|verbs", "ai-dlc-update|verbs", "ai-dlc-update|settings check" + args, "ai-dlc-update|settings merge" + args,
		"ai-dlc|sync ignore", "ai-dlc|sync agents", "ai-dlc-update|ignore check"}
	for i := range want {
		want[i] = proj + "|" + want[i]
	}
	if !slices.Equal(calls, want) {
		t.Errorf("calls:\n%s\nwant:\n%s", strings.Join(calls, "\n"), strings.Join(want, "\n"))
	}
	s.stepsSame("core/skills/ai-dlc-update", filepath.Join(proj, ".claude/skills/ai-dlc-update"))
	s.stepsSame("core/scripts", filepath.Join(proj, "scripts/ai-dlc"))
	if stepsHas(filepath.Join(proj, "tests")) || stepsHas(filepath.Join(proj, ".claude/skills/ai-dlc/gates")) {
		t.Error("the install still makes tests/ or gates/")
	}
	// Every flat file of the skill arrives or says beside itself that it does not ship.
	flat, _ := filepath.Glob(filepath.Join(s.dist, "core/skills/ai-dlc/*.*"))
	if len(flat) == 0 {
		t.Fatal("no flat file under core/skills/ai-dlc")
	}
	for _, f := range flat {
		name := filepath.Base(f)
		if strings.HasSuffix(name, ".not-shipped") {
			continue
		}
		if stepsHas(filepath.Join(proj, ".claude/skills/ai-dlc", name)) == stepsHas(f+".not-shipped") {
			t.Errorf("%s: shipped and marked not-shipped, or neither", name)
		}
	}

	copyOf := func(name string) string {
		p := filepath.Join(s.tmp, name)
		installMust(t, s.env, s.tmp, "cp", "-Rp", proj, p)
		return p
	}
	if stepsText(filepath.Join(proj, hook)) != stepsText(filepath.Join(s.dist, "core/git-hooks/pre-push")) {
		t.Error("the pre-push hook in the project is not the one that ships")
	}
	// After one install the archive holds only originals: they come back and it goes.
	p := copyOf("un-one")
	if out, rc, _ := s.run(nil, "uninstall.sh", p, "--force"); rc != 0 || stepsText(filepath.Join(p, "CLAUDE.md")) != own || !hookBack(p) || stepsHas(filepath.Join(p, "docs/pre-ai-dlc")) || strings.Contains(out, "pre-ai-dlc-kept") {
		t.Errorf("uninstall after one install: exit %d, CLAUDE.md %q\n%s", rc, stepsText(filepath.Join(p, "CLAUDE.md")), out)
	}

	// What an older release and the project's people left behind.
	ours, hooks := filepath.Join(proj, "scripts/ai-dlc"), filepath.Join(proj, ".claude/hooks")
	s.write(filepath.Join(ours, "go/dropped.go"), "dropped\n")
	s.write(filepath.Join(ours, "plain.txt"), "edited here\n")
	s.write(filepath.Join(ours, "theirs.sh"), "the project's\n")
	s.write(filepath.Join(hooks, "ai-dlc-old.sh"), "old\n")
	s.write(filepath.Join(hooks, "theirs.sh"), "the project's\n")
	s.write(filepath.Join(proj, ".claude/skills/ai-dlc-update/SKILL.md"), "edited here\n")

	// A settings step that does not answer ends the install with what the settings still name in place.
	if err := os.Remove(stamp); err != nil {
		t.Fatal(err)
	}
	for name, answers := range map[string]map[string]string{
		"the merge fails":  {"settings_merge": "2\nit cannot be read\n"},
		"no window line":   {"settings_check": "0\nfine\n"},
		"two window lines": {"settings_check": "0\nmodel_window_needed=no\nmodel_window_needed=yes\n"},
	} {
		out, rc, _ := s.run(answers, "install.sh", proj)
		if rc != 1 || !strings.Contains(out, "failed to merge settings.json") {
			t.Errorf("%s: exit %d\n%s", name, rc, out)
		}
		if stepsText(filepath.Join(hooks, "ai-dlc-old.sh")) != "old\n" || stepsText(filepath.Join(ours, "plain.txt")) != "edited here\n" || stepsHas(stamp) {
			t.Errorf("%s: the old hook or scripts/ai-dlc is gone, or the project is stamped", name)
		}
	}

	// A path that could not be judged warns; a check that judged nothing ends the install before the stamp.
	out, rc, _ = s.run(map[string]string{"ignore_check": "2\nno path was judged: unchecked=nothing\n"}, "install.sh", proj)
	if rc != 2 || stepsHas(stamp) || !strings.Contains(out, "before the version stamp") {
		t.Errorf("no path judged: exit %d, stamped %v\n%s", rc, stepsHas(stamp), out)
	}
	// That run got past the settings, so it replaced and archived.
	if stepsHas(filepath.Join(hooks, "ai-dlc-old.sh")) || stepsText(filepath.Join(hooks, "theirs.sh")) != "the project's\n" {
		t.Error("the old hook is still there, or the project's own hook is not as it was")
	}
	s.stepsSame("core/scripts", ours)
	for path, text := range map[string]string{
		"scripts/ai-dlc/go/dropped.go": "dropped\n", "scripts/ai-dlc/plain.txt": "edited here\n", "scripts/ai-dlc/theirs.sh": "the project's\n",
		".claude/hooks/ai-dlc-old.sh": "old\n", ".claude/skills/ai-dlc-update/SKILL.md": "edited here\n",
	} {
		found, _ := filepath.Glob(filepath.Join(proj, "docs/pre-ai-dlc/*/_divergence", path))
		if !slices.ContainsFunc(found, func(f string) bool { return stepsText(f) == text }) {
			t.Errorf("no archive holds %s as it was (%d copies)", path, len(found))
		}
	}
	out, rc, _ = s.run(map[string]string{"ignore_check": "2\nunchecked=docs/a b.md\n", "sync_ignore": "1\n", "sync_agents": "2\n"}, "install.sh", proj)
	if rc != 0 || !stepsHas(stamp) {
		t.Errorf("warnings only: exit %d, stamped %v\n%s", rc, stepsHas(stamp), out)
	}
	for _, line := range []string{"unchecked=docs/a b.md", "WARNING: the paths named by unchecked=", "WARNING: transient-state ignore rules were not written", "WARNING: agent definitions were not fully rendered (exit 2"} {
		if !strings.Contains(out, line) {
			t.Errorf("warnings only: no %q in\n%s", line, out)
		}
	}

	// Uninstall. A copy of the project is taken apart for each answer.
	agents := filepath.Join(proj, ".claude/agents")
	s.write(filepath.Join(agents, "dev.md"), "---\nname: dev\n---\n<!-- made by us, do not edit -->\n")
	s.write(filepath.Join(agents, "theirs.md"), "---\nname: theirs\n---\nnot <!-- made by us\n")
	s.write(filepath.Join(proj, "tests/fixtures/old/run.sh"), "old\n")
	p = copyOf("un-no-go")
	before = installListing(t, p)
	out, rc, _ = s.run(map[string]string{"verbs": "2\n"}, "uninstall.sh", p, "--force")
	if rc != 1 || !strings.Contains(out, "Nothing was removed from "+p) || installListing(t, p) != before {
		t.Errorf("uninstall without Go: exit %d\n%s", rc, out)
	}
	for name, c := range map[string]struct {
		answers  map[string]string
		dev      bool // the generated definition stays
		has, not []string
	}{
		"un-works": {map[string]string{"settings_unmerge": "0\nkept=aiDlcRoles.dev\nkept=aiDlcModels.my own\nremoved=no\n"}, false,
			[]string{"\n      aiDlcRoles.dev\n      aiDlcModels.my own\n", "Un-merged AI/DLC hooks", "/un-works/tests/fixtures (tests an older AI/DLC"}, []string{"WARNING"}},
		"un-removed":      {map[string]string{"settings_unmerge": "0\nremoved=yes\n", "prefix": "0\n"}, true, []string{"removed it", "no .claude/agents/ file is removed"}, []string{"Consumer-tuned"}},
		"un-merge-fails":  {map[string]string{"settings_unmerge": "2\nit cannot be read\n", "prefix": "2\n<!-- made by us\n"}, true, []string{"was NOT un-merged (exit 2", "delete every command naming", "it cannot be read", "no .claude/agents/ file is removed"}, []string{"Consumer-tuned"}},
		"un-merge-silent": {map[string]string{"settings_unmerge": "0\n"}, false, []string{"was NOT un-merged (exit 0"}, nil},
	} {
		p := copyOf(name)
		bare := name == "un-merge-silent" // as if the project had had no hook: only later archives hold one, ours
		if bare {
			firsts, _ := filepath.Glob(filepath.Join(p, "docs/pre-ai-dlc/*"))
			if err := os.Remove(filepath.Join(firsts[0], "_divergence", hook)); err != nil {
				t.Fatal(err)
			}
		}
		out, rc, calls := s.run(c.answers, "uninstall.sh", name, "--force")
		if slices.ContainsFunc(calls, func(c string) bool { return !strings.HasPrefix(c, p+"|") }) {
			t.Errorf("%s: a verb was run on another directory: %q", name, calls)
		}
		if rc != 0 {
			t.Errorf("%s: exit %d\n%s", name, rc, out)
		}
		for _, line := range c.has {
			if !strings.Contains(out, line) {
				t.Errorf("%s: no %q in\n%s", name, line, out)
			}
		}
		for _, line := range c.not {
			if strings.Contains(out, line) {
				t.Errorf("%s: %q in\n%s", name, line, out)
			}
		}
		if stepsHas(filepath.Join(p, ".claude/agents/dev.md")) != c.dev || !stepsHas(filepath.Join(p, ".claude/agents/theirs.md")) {
			t.Errorf("%s: the generated definition stays %v, want %v; the project's own must stay", name, !c.dev, c.dev)
		}
		// More than one install: the original comes from the first archive, and the archives are kept.
		if got := stepsText(filepath.Join(p, "CLAUDE.md")); got != own || stepsHas(filepath.Join(p, "QUICKSTART.md")) {
			t.Errorf("%s: CLAUDE.md is not the project's, or our QUICKSTART.md came back: %q", name, got)
		}
		if hookBack(p) == bare || stepsHas(filepath.Join(p, ".githooks")) == bare {
			t.Errorf("%s: the project had a hook %v, and after uninstall it reads %q", name, !bare, stepsText(filepath.Join(p, hook)))
		}
		kept, _ := filepath.Glob(filepath.Join(p, "docs/pre-ai-dlc-kept-*/*/_divergence/scripts/ai-dlc/theirs.sh"))
		if len(kept) != 1 || stepsHas(filepath.Join(p, "docs/pre-ai-dlc")) || !strings.Contains(out, "/docs/pre-ai-dlc-kept-") {
			t.Errorf("%s: %d kept copies of the project's file in scripts/ai-dlc\n%s", name, len(kept), out)
		}
		if stepsHas(filepath.Join(p, "scripts/ai-dlc")) || stepsHas(filepath.Join(p, ".claude/skills/ai-dlc-update")) || !stepsHas(filepath.Join(p, ".claude/hooks/theirs.sh")) {
			t.Errorf("%s: a directory of ours is left, or the project's hook is gone", name)
		}
	}

	// Our block in .gitignore is taken out by `sync ignore --remove`: what is said of each answer. The project's own agent
	// files that a definition replaced stay where they were kept, and are named.
	const gone, stays = "Removed AI/DLC transient-state block", "was not taken out of .gitignore (exit "
	for name, c := range map[string]struct {
		answer   string // "": there is no .gitignore, and nothing is asked
		has      string
		replaced bool
	}{
		"ig-removed":  {"0\nremoved=yes\n", gone, true},
		"ig-no-block": {"0\nremoved=no\n", "", false},
		"ig-open":     {"1\nno line closes it\n", "  no line closes it\n  WARNING: the AI/DLC block " + stays + "1", true},
		"ig-unread":   {"2\n", stays + "2", false},
		"ig-silent":   {"0\n", stays + "0", false},
		"ig-no-file":  {"", "", false},
	} {
		p, answers := copyOf(name), map[string]string{"settings_unmerge": "0\nremoved=no\n"}
		at := filepath.Join(p, ".gitignore")
		if err := os.RemoveAll(at); err != nil {
			t.Fatal(err)
		}
		if c.answer != "" {
			answers["sync_ignore"] = c.answer
			s.write(at, own)
		}
		s.write(at+".ai-dlc-new", own)
		if c.replaced {
			s.write(filepath.Join(p, ".claude/agents-replaced/dev.2.md"), own)
		}
		out, rc, calls := s.run(answers, "uninstall.sh", p, "--force")
		asked := slices.ContainsFunc(calls, func(l string) bool { return strings.HasSuffix(l, "|ai-dlc|sync ignore --remove") })
		if rc != 0 || asked != (c.answer != "") || stepsHas(at) != asked || !strings.Contains(out, c.has) || strings.Contains(out, gone) != (c.has == gone) ||
			strings.Contains(out, stays) != strings.Contains(c.has, stays) || strings.Contains(out, "which may still hold the AI/DLC block") != strings.Contains(c.has, stays) || stepsText(at+".ai-dlc-new") != own {
			t.Errorf("%s: exit %d, asked %v, or what was done is not said, or a file of the project's is gone:\n%s", name, rc, asked, out)
		}
		if stepsHas(filepath.Join(p, ".claude/agents-replaced/dev.2.md")) != c.replaced || strings.Contains(out, "\n      dev.2.md\n") != c.replaced {
			t.Errorf("%s: the project's replaced agent file is gone or is not named:\n%s", name, out)
		}
	}

	// A distribution inside the directory that is replaced, or removed, is refused with nothing changed.
	p = s.project("inside")
	s.write(filepath.Join(p, ".claude/skills/ai-dlc/SKILL.md"), "ours\n")
	s.mkdir(filepath.Join(p, "scripts"))
	installMust(t, s.env, s.tmp, "cp", "-Rp", s.dist, filepath.Join(p, "scripts/ai-dlc"))
	s.dist = filepath.Join(p, "scripts/ai-dlc")
	before = installListing(t, p)
	spelled := []string{p}
	if other := filepath.Join(s.tmp, "INSIDE"); stepsHas(other) { // a disk that takes either case for one name
		spelled = append(spelled, other)
	}
	for _, script := range []string{"install.sh", "uninstall.sh"} {
		for _, name := range spelled {
			if out, rc, _ := s.run(nil, script, name, "--force"); rc != 1 || !strings.Contains(out, "Move the clone out") || installListing(t, p) != before {
				t.Errorf("%s from inside scripts/ai-dlc: exit %d\n%s", script, rc, out)
			}
		}
	}
}

// stepsState is what a project's own files are: for each name the link it is, or its mode and its bytes.
func stepsState(t *testing.T, proj string, names []string) string {
	t.Helper()
	var out []string
	for _, name := range names {
		p := filepath.Join(proj, name)
		st, err := os.Lstat(p)
		if err != nil {
			out = append(out, name+": "+err.Error())
			continue
		}
		link, _ := os.Readlink(p)
		out = append(out, name+": "+st.Mode().String()+" "+link+" "+stepsText(p))
	}
	return strings.Join(out, "\n")
}

// TestUninstallGivesBack: the project's own files, links and team roles included, are after install and uninstall what
// they were, and an archive goes only when nothing in it is missing from the project.
func TestUninstallGivesBack(t *testing.T) {
	basetest.Beside(t)
	s := newStepsWorld(t)
	p := s.project("given back")
	files := map[string]string{"AGENTS.md": "their agents\n", "tools/pre-push": "their hook\n", "notes.md": "their notes\n", ".claude/schemas/audit-anchors.json": "their schema\n", "QUICKSTART.md": "their start\n",
		".claude/team-roles/dev.md": "their dev\n", ".claude/team-roles/designer.md": "their designer\n", ".claude/team-roles/appendix/more.md": "their more\n"}
	links := map[string]string{"CLAUDE.md": "AGENTS.md", ".githooks/pre-push": "../tools/pre-push", ".claude/team-roles/linked.md": "../../notes.md",
		".claude/team-roles/pm.md": "../../notes.md", "docs/coding-conventions.md": "../nowhere.md",
		".github/workflows/validate-ci-gates.yml": "../../notes.md", ".claude/rules/upstream-routing.md": "../../notes.md", ".claude/schemas/sprint-status.json": "../../notes.md",
		".claude/session-driver/ai-dlc-session-driver.sh": "../../notes.md", "docs/ai-dlc-feedback.md": "../nowhere.md", "docs/ai-dlc-patterns/own.md": "../../notes.md"}
	var names []string
	for name, text := range files {
		s.write(filepath.Join(p, name), text)
		names = append(names, name)
	}
	for name, to := range links {
		s.mkdir(filepath.Dir(filepath.Join(p, name)))
		if err := os.Symlink(to, filepath.Join(p, name)); err != nil {
			t.Fatal(err)
		}
		names = append(names, name)
	}
	slices.Sort(names)
	behind := []string{"AGENTS.md", "notes.md", "tools/pre-push", ".claude/team-roles/designer.md", ".claude/team-roles/linked.md"}
	before, untouched := stepsState(t, p, names), stepsState(t, p, behind)
	if out, rc, _ := s.run(nil, "install.sh", p); rc != 0 || stepsText(filepath.Join(p, "CLAUDE.md")) == "their agents\n" {
		t.Fatalf("install: exit %d\n%s", rc, out)
	}
	if got := stepsState(t, p, behind); got != untouched || stepsHas(filepath.Join(p, "nowhere.md")) {
		t.Errorf("install wrote through a link, or took a file it does not replace:\n%s\nwant\n%s", got, untouched)
	}
	out, rc, _ := s.run(nil, "uninstall.sh", p, "--force")
	if got := stepsState(t, p, names); rc != 0 || got != before {
		t.Errorf("after uninstall (exit %d):\n%s\nwant\n%s\n%s", rc, got, before, out)
	}
	if left, _ := filepath.Glob(filepath.Join(p, "docs/pre-ai-dlc*")); left != nil {
		t.Errorf("every original is back, and an archive is left: %v", left)
	}

	// Installed, taken out by hand with the archive left behind, changed, installed again: the later original comes back
	// and the earlier one is kept.
	p = s.project("twice")
	claude := filepath.Join(p, "CLAUDE.md")
	for _, text := range []string{"first\n", "second\n"} {
		for _, d := range []string{".claude", "scripts", ".githooks", "CLAUDE.md", "QUICKSTART.md", "docs/coding-conventions.md", "docs/ai-dlc-patterns"} {
			if err := os.RemoveAll(filepath.Join(p, d)); err != nil {
				t.Fatal(err)
			}
		}
		s.write(claude, text)
		if out, rc, _ := s.run(nil, "install.sh", p); rc != 0 {
			t.Fatalf("install over %q: exit %d\n%s", text, rc, out)
		}
	}
	out, rc, _ = s.run(nil, "uninstall.sh", p, "--force")
	if got := stepsText(claude); rc != 0 || got != "second\n" {
		t.Errorf("uninstall: exit %d, CLAUDE.md is %q, want the later original\n%s", rc, got, out)
	}
	kept, _ := filepath.Glob(filepath.Join(p, "docs/pre-ai-dlc-kept-*/*/CLAUDE.md"))
	if len(kept) != 2 || stepsText(kept[0]) != "first\n" {
		t.Errorf("the earlier original is not kept: %v\n%s", kept, out)
	}

	// An install that stops while it archives has changed nothing of the project's, and the next one still knows all of it.
	p = s.project("stopped")
	claude = filepath.Join(p, "CLAUDE.md")
	dev := filepath.Join(p, ".claude/team-roles/dev.md")
	s.write(filepath.Join(p, "AGENTS.md"), "their agents\n")
	s.write(dev, "their dev\n")
	if err := errors.Join(os.Symlink("AGENTS.md", claude), os.Chmod(dev, 0)); err != nil {
		t.Fatal(err)
	}
	names = []string{"AGENTS.md", "CLAUDE.md", ".claude/team-roles/dev.md", ".claude/skills/ai-dlc/SKILL.md"}
	before = stepsState(t, p, names)
	if out, rc, _ := s.run(nil, "install.sh", p); rc == 0 || stepsState(t, p, names) != before {
		t.Errorf("install with a file it cannot read: exit %d, the project has\n%s\nwant\n%s\n%s", rc, stepsState(t, p, names), before, out)
	}
	if err := os.Chmod(dev, 0o644); err != nil {
		t.Fatal(err)
	}
	before = stepsState(t, p, names)
	for _, script := range []string{"install.sh", "uninstall.sh"} {
		if out, rc, _ = s.run(nil, script, p, "--force"); rc != 0 {
			t.Fatalf("%s after the stopped install: exit %d\n%s", script, rc, out)
		}
	}
	if got := stepsState(t, p, names); got != before {
		t.Errorf("after the stopped install, another and uninstall:\n%s\nwant\n%s\n%s", got, before, out)
	}

	// The skill is taken out by hand and the rest of ours is not: what comes back is the project's, not ours.
	p = s.project("half out")
	claude = filepath.Join(p, "CLAUDE.md")
	s.write(claude, "own\n")
	for _, script := range []string{"install.sh", "install.sh", "uninstall.sh"} {
		if err := errors.Join(os.RemoveAll(filepath.Join(p, ".claude/skills")), os.RemoveAll(filepath.Join(p, "scripts/ai-dlc"))); script == "install.sh" && err != nil {
			t.Fatal(err)
		}
		if script == "uninstall.sh" {
			s.write(filepath.Join(p, ".claude/skills/ai-dlc/SKILL.md"), "ours\n")
		}
		if out, rc, _ = s.run(nil, script, p, "--force"); rc != 0 {
			t.Fatalf("%s: exit %d\n%s", script, rc, out)
		}
	}
	if got := stepsText(claude); got != "own\n" {
		t.Errorf("CLAUDE.md is %.40q, want the project's\n%s", got, out)
	}
	for _, name := range []string{"QUICKSTART.md", ".githooks/pre-push", "docs/coding-conventions.md", ".claude/schemas", ".claude/team-roles"} {
		if stepsHas(filepath.Join(p, name)) {
			t.Errorf("%s: a file of ours was given back as the project's", name)
		}
	}

	// An uninstall that stops, among the files it removes or while it gives them back, gives all of them back when it is run again.
	for _, stop := range []string{"removing", "giving back"} {
		p = s.project("stopped " + stop)
		names = []string{"CLAUDE.md", ".githooks/pre-push", ".claude/team-roles/dev.md"}
		for _, name := range names {
			s.write(filepath.Join(p, name), "their "+name+"\n")
		}
		before = stepsState(t, p, names)
		if out, rc, _ = s.run(nil, "install.sh", p); rc != 0 {
			t.Fatalf("%s: install: exit %d\n%s", stop, rc, out)
		}
		blocked, mode := filepath.Join(p, ".githooks"), os.FileMode(0o755)
		if stop == "giving back" {
			held, _ := filepath.Glob(filepath.Join(p, "docs/pre-ai-dlc/*/_divergence/.githooks/pre-push"))
			if len(held) != 1 {
				t.Fatalf("the project's hook is not in one archive: %v", held)
			}
			blocked, mode = held[0], 0o644
		}
		for i, m := range []os.FileMode{mode &^ 0o666, mode} {
			if err := os.Chmod(blocked, m); err != nil {
				t.Fatal(err)
			}
			if out, rc, _ = s.run(nil, "uninstall.sh", p, "--force"); (rc == 0) != (i == 1) {
				t.Errorf("uninstall stopped %s, run %d: exit %d\n%s", stop, i+1, rc, out)
			}
		}
		if got := stepsState(t, p, names); got != before || stepsHas(filepath.Join(p, ".claude/skills")) {
			t.Errorf("uninstall stopped %s and run again:\n%s\nwant\n%s\n%s", stop, got, before, out)
		}
	}
}

// TestBootstrapSteps: what the bootstrap lands, which stamp lines it writes, and what it refuses.
func TestBootstrapSteps(t *testing.T) {
	basetest.Beside(t)
	s := newStepsWorld(t)
	version := strings.TrimSpace(stepsText(filepath.Join(s.dist, "VERSION")))
	commit := strings.TrimSpace(s.git(s.dist, "rev-parse", "--short", "HEAD"))
	pair := "skill_version: " + version + "\nskill_commit: " + commit + "\n"
	s.write(filepath.Join(s.dist, "core/skills/ai-dlc-update/stray.md"), "untracked\n")
	s.write(filepath.Join(s.dist, "core/scripts/go/stray.go"), "untracked\n")

	const head, tail = "version: 0.9.0\ncommit: abc1234\n", "installed_at: then\nupstream: here\n"
	for name, c := range map[string]struct{ stamp, want string }{
		"both-lines":   {head + "skill_version: 0.8.0\nskill_commit: 1234abc\n" + tail, head + pair + tail},
		"no-lines":     {head + tail, head + pair + tail},
		"one-line":     {"skill_version: 0.8.0\n" + head + tail, head + pair + tail},
		"legacy":       {"0.9.0 @ abc1234\n", "0.9.0 @ abc1234\n"},
		"empty-commit": {"version: 0.9.0\ncommit:\n", "version: 0.9.0\ncommit:\n"},
		"none":         {"", ""},
	} {
		p := s.project(name)
		s.write(filepath.Join(p, ".claude/theirs.txt"), "the project's\n")
		stamp := filepath.Join(p, ".claude/.ai-dlc-version")
		if c.stamp != "" {
			s.write(stamp, c.stamp)
		}
		out, rc, calls := s.run(nil, "bootstrap-update-skill.sh", p)
		if rc != 0 || calls[0] != "" {
			t.Errorf("%s: exit %d, calls %q\n%s", name, rc, calls, out)
		}
		if got := stepsText(stamp); got != c.want || stepsHas(stamp) != (c.want != "") {
			t.Errorf("%s: the stamp reads\n%s\nwant\n%s", name, got, c.want)
		}
		if c.stamp != c.want {
			stepsStamp(t, p, "0.9.0", "abc1234", version, commit)
		}
		if warned := strings.Contains(out, "WARNING"); warned != (c.stamp == c.want) {
			t.Errorf("%s: warned %v\n%s", name, warned, out)
		}
		s.stepsSame("core/skills/ai-dlc-update", filepath.Join(p, ".claude/skills/ai-dlc-update"))
		s.stepsSame("core/scripts/go", filepath.Join(p, "scripts/ai-dlc/go"))
	}

	// A stamp that is a link is not written through.
	p := s.project("link")
	s.write(filepath.Join(p, "elsewhere"), head)
	s.mkdir(filepath.Join(p, ".claude"))
	if err := os.Symlink("../elsewhere", filepath.Join(p, ".claude/.ai-dlc-version")); err != nil {
		t.Fatal(err)
	}
	if out, rc, _ := s.run(nil, "bootstrap-update-skill.sh", p); rc != 0 || stepsText(filepath.Join(p, "elsewhere")) != head {
		t.Errorf("a linked stamp: exit %d\n%s", rc, out)
	}

	// Either directory alone refuses without --force; with it both are replaced whole and nothing else changes.
	p = filepath.Join(s.tmp, "both-lines")
	goDir := filepath.Join(p, "scripts/ai-dlc/go")
	s.write(filepath.Join(goDir, "extra.go"), "extra\n")
	s.write(filepath.Join(p, "scripts/ai-dlc/old.sh"), "old\n")
	if err := os.RemoveAll(filepath.Join(p, ".claude/skills/ai-dlc-update")); err != nil {
		t.Fatal(err)
	}
	if out, rc, _ := s.run(nil, "bootstrap-update-skill.sh", p); rc != 2 || !stepsHas(filepath.Join(goDir, "extra.go")) || stepsHas(filepath.Join(p, ".claude/skills/ai-dlc-update")) {
		t.Errorf("an existing Go tree: exit %d\n%s", rc, out)
	}
	if out, rc, _ := s.run(nil, "bootstrap-update-skill.sh", p, "--force"); rc != 0 || !stepsHas(filepath.Join(p, "scripts/ai-dlc/old.sh")) {
		t.Errorf("--force: exit %d\n%s", rc, out)
	}
	s.stepsSame("core/scripts/go", goDir)
	s.stepsSame("core/skills/ai-dlc-update", filepath.Join(p, ".claude/skills/ai-dlc-update"))

	// A distribution with uncommitted changes names no commit for what would land.
	s.write(filepath.Join(s.dist, "core/scripts/go/go.mod"), "module changed\n")
	p = s.project("dirty")
	s.write(filepath.Join(p, ".claude/theirs.txt"), "the project's\n")
	before := installListing(t, p)
	if out, rc, _ := s.run(nil, "bootstrap-update-skill.sh", p); rc != 1 || installListing(t, p) != before {
		t.Errorf("uncommitted changes: exit %d\n%s", rc, out)
	}
}
