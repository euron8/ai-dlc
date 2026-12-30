package jointest

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// pullJoin is a release repository and a project one release behind it. Every step is started through the project's own launch,
// as a session starts it, and the release brings a changed Go source.
type pullJoin struct {
	t             *testing.T
	tr            *tree
	dist, project string
	block, after  string // while the file is there, a build waits; the first git after the release's file is written waits
	env           []string
	asked         string // what the stub of gh was asked
}

func (j *pullJoin) put(root, rel, text string, mode os.FileMode) {
	j.t.Helper()
	at := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		j.t.Fatal(err)
	}
	if err := os.WriteFile(at, []byte(text), mode); err != nil {
		j.t.Fatal(err)
	}
}

func (j *pullJoin) git(dir string, args ...string) string {
	j.t.Helper()
	return strings.TrimSpace(installMust(j.t, j.env, dir, append([]string{"git"}, args...)...))
}

// step is one `pull` step in the project, ready to be started.
func (j *pullJoin) step(args ...string) (*exec.Cmd, *bytes.Buffer, *bytes.Buffer) {
	c := exec.Command(filepath.Join(j.project, "scripts/ai-dlc/go/ai-dlc-update"), append([]string{"pull"}, args...)...)
	c.Dir, c.Env, c.ExtraFiles = j.project, j.env, []*os.File{j.tr.held}
	var out, errOut bytes.Buffer
	c.Stdout, c.Stderr = &out, &errOut
	return c, &out, &errOut
}

// ends runs a step and fails when its exit is another.
func (j *pullJoin) ends(exit int, args ...string) (string, string) {
	j.t.Helper()
	c, out, errOut := j.step(args...)
	err := c.Run()
	var ended *exec.ExitError
	if err != nil && !errors.As(err, &ended) {
		j.t.Fatal(err)
	}
	if got := c.ProcessState.ExitCode(); got != exit {
		j.t.Fatalf("pull %v: exit %d, want %d\n%s\n%s", args, got, exit, out, errOut)
	}
	return out.String(), errOut.String()
}

const pullJoinSays = "the incoming release's program runs"

func newPullJoin(t *testing.T) *pullJoin {
	from := installDistRoot(t)
	tr := newTree(t)
	top := filepath.Dir(tr.src)
	j := &pullJoin{t: t, tr: tr, dist: filepath.Join(top, "release"), project: filepath.Join(top, "project"), block: filepath.Join(top, "block"), after: filepath.Join(top, "after"), asked: filepath.Join(top, "gh.log")}
	j.env = append(tr.env(true), "GOPROXY=off", "GOTOOLCHAIN=local", "GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null", "GIT_CONFIG_NOSYSTEM=1",
		"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.invalid", "GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.invalid")

	// A build waits while the file `block` is there, and says in `block.on` that it does. No wait outlives this program.
	pid := strconv.Itoa(os.Getpid())
	stub, err := os.ReadFile(filepath.Join(tr.gobin, "go"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Remove(j.block); os.Remove(j.after) }) // a test that failed leaves no build waiting
	j.put(tr.gobin, "go", strings.Replace(string(stub), "#!/bin/sh\n", "#!/bin/sh\nwhile [ \"$1\" = build ] && [ -e '"+j.block+"' ] && kill -0 "+pid+" 2>/dev/null; do : > '"+j.block+".on'; sleep 0.05; done\n", 1), 0o755)
	realGit, err := exec.LookPath("git")
	if err != nil {
		t.Fatal(err)
	}
	j.put(tr.gobin, "git", "#!/bin/sh\nif [ -e '"+j.after+"' ] && [ \"$(cat '"+j.project+"/.claude/skills/ai-dlc/steps/plain.md')\" = 'plain 2' ] && mkdir '"+j.after+".on' 2>/dev/null; then\n"+
		"  while [ -e '"+j.after+"' ] && kill -0 "+pid+" 2>/dev/null; do sleep 0.05; done\nfi\nexec '"+realGit+"' \"$@\"\n", 0o755)
	j.put(tr.gobin, "gh", "#!/bin/sh\necho \"$@\" >> '"+j.asked+"'\n[ \"$2\" != create ] || echo https://example.invalid/pull/7\n", 0o755)

	goAt := filepath.Join(j.dist, "core/scripts/go")
	if err := os.MkdirAll(filepath.Dir(goAt), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tr.src, goAt); err != nil {
		t.Fatal(err)
	}
	err = filepath.WalkDir(goAt, func(p string, d os.DirEntry, err error) error {
		switch {
		case err != nil:
			return err
		case d.IsDir() && d.Name() == "testdata":
			if err := os.RemoveAll(p); err != nil {
				return err
			}
			return filepath.SkipDir
		case strings.HasSuffix(p, "_test.go"):
			return os.Remove(p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	for _, rel := range []string{
		"core/skills/ai-dlc/core-manifest.md", "core/skills/ai-dlc/steps/gate-validation.md", "core/skills/ai-dlc/escalations.md",
		"core/schemas/pipeline-state-paths.json", "core/schemas/provenance-block.json",
		"core/skills/ai-dlc-update/reconcile/setup-sites.md", "core/skills/ai-dlc-update/reconcile/push-refusals.tsv",
		"templates/settings.json.template",
	} {
		text, err := os.ReadFile(filepath.Join(from, rel))
		if err != nil {
			t.Fatal(err)
		}
		j.put(j.dist, rel, string(text), 0o644)
	}
	j.put(j.dist, "VERSION", "1.0.0\n", 0o644)
	j.put(j.dist, "core/skills/ai-dlc/steps/plain.md", "plain 1\n", 0o644)
	j.git(j.dist, "init", "-q", "-b", "main")
	j.git(j.dist, "add", "-A")
	j.git(j.dist, "commit", "-qm", "1.0.0")
	was := j.git(j.dist, "rev-parse", "HEAD")

	// The project is what that release's files make it.
	err = filepath.WalkDir(filepath.Join(j.dist, "core"), func(p string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		text, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if to, ok := base.MapToInstalled(strings.TrimPrefix(p, j.dist+"/")); ok {
			j.put(j.project, to, string(text), info.Mode().Perm())
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	j.put(j.project, ".claude/.ai-dlc-version", "version: 1.0.0\ncommit: "+was+"\nskill_version: 1.0.0\nskill_commit: "+was+"\nupstream: file://"+j.dist+"\n", 0o644)
	j.put(j.project, ".claude/skills/ai-dlc/extensions/own.md", "own\n", 0o644)
	j.put(j.project, "mine.md", "mine 1\n", 0o644)
	j.git(top, "init", "-q", "--bare", "-b", "main", filepath.Join(top, "origin.git"))
	j.git(j.project, "init", "-q", "-b", "main")
	j.git(j.project, "add", "-A")
	j.git(j.project, "commit", "-qm", "project")
	j.git(j.project, "remote", "add", "origin", "file://"+filepath.Join(top, "origin.git"))
	j.git(j.project, "push", "-q", "origin", "main")

	j.put(j.dist, "VERSION", "1.1.0\n", 0o644)
	j.put(j.dist, "core/skills/ai-dlc/steps/plain.md", "plain 2\n", 0o644)
	j.put(goAt, "internal/update/join_mark.go", "package update\n\nimport \"os\"\n\nfunc init() { os.Stderr.WriteString(\""+pullJoinSays+"\\n\") }\n", 0o644)
	j.git(j.dist, "add", "-A")
	j.git(j.dist, "commit", "-qm", "1.1.0")
	return j
}

// stopped starts a step, sends it TERM once the file `on` says that a command of it waits, and fails when it ends otherwise than by
// that signal, or leaves its lock.
func (j *pullJoin) stopped(on string, args ...string) {
	j.t.Helper()
	c, out, errOut := j.step(args...)
	if err := c.Start(); err != nil {
		j.t.Fatal(err)
	}
	ended := make(chan error, 1)
	go func() { ended <- c.Wait() }()
	var err error
	for waits := true; waits; {
		select {
		case err = <-ended:
			waits = false
		case <-time.After(20 * time.Millisecond):
			if _, no := os.Stat(on); no == nil {
				c.Process.Signal(syscall.SIGTERM)
				err, waits = <-ended, false
			}
		}
	}
	if got := c.ProcessState.ExitCode(); got != 143 {
		j.t.Fatalf("a step stopped by TERM: exit %d (%v)\n%s\n%s", got, err, out, errOut)
	}
	if _, err := os.Lstat(filepath.Join(j.project, ".git/ai-dlc-pull/driver.go.lock")); !errors.Is(err, os.ErrNotExist) {
		j.t.Errorf("the stopped step left its lock: %v", err)
	}
}

// A pull from its first step to its pull request, by the project's own programs. TERM stops the first apply while the incoming
// release's program is being built, and the second one when it has written the release's files; the third goes on from there.
func TestPullJoin(t *testing.T) {
	basetest.Beside(t)
	j := newPullJoin(t)
	pair := []string{j.git(j.dist, "rev-parse", "HEAD~1"), j.git(j.dist, "rev-parse", "HEAD")}
	step := func(name string) (string, string) {
		t.Helper()
		return j.ends(0, append([]string{name}, pair...)...)
	}
	has := func(what, text, want string) {
		t.Helper()
		if !strings.Contains(text, want) {
			t.Errorf("%s does not say %q:\n%s", what, want, text)
		}
	}
	text := func(rel string) string {
		t.Helper()
		b, err := os.ReadFile(filepath.Join(j.project, rel))
		if err != nil {
			t.Fatal(err)
		}
		return string(b)
	}
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	const plain, records = ".claude/skills/ai-dlc/steps/plain.md", ".git/ai-dlc-pull/"
	j.put(j.project, "mine.md", "mine 2\n", 0o644)

	out, _ := j.ends(0, "resolve")
	has("resolve", out, "RESOLVE base="+pair[0]+" theirs="+pair[1]+"\n")
	step("dry-run")

	// Git receives the caller's GIT_DIR: another repository's is refused, the project's own is not.
	env := j.env
	j.env = append(slices.Clip(env), "GIT_DIR="+j.dist+"/.git")
	if _, errOut := j.ends(2, "resolve"); !strings.Contains(errOut, "GIT_DIR") {
		t.Errorf("the refusal does not name GIT_DIR:\n%s", errOut)
	}
	j.env = env

	apply := append([]string{"apply"}, pair...)
	j.put(j.block, "", "", 0o644)
	j.stopped(j.block+".on", apply...)
	must(os.Remove(j.block))
	has("the record of what the stopped apply wrote", text(records+"pull-writes"), pair[1])
	if got := text(plain); got != "plain 1\n" {
		t.Errorf("the stopped apply wrote the release: %q", got)
	}

	j.put(j.after, "", "", 0o644)
	j.stopped(j.after+".on", apply...)
	must(os.Remove(j.after))
	id := j.git(j.project, "hash-object", plain)
	if has("the record of an apply stopped after its write", text(records+"pull-writes"), "\n"+plain+"\t"+id+"\n"); text(plain) != "plain 2\n" {
		t.Errorf("the stop came before the write: %q", text(plain))
	}
	if strings.Contains(text(records+"pull-writes"), "mine.md") {
		t.Error("the record names the operator's own file")
	}

	out, _ = step("gate")
	has("gate", out, "GATE OK\n")
	out, errOut := step("apply")
	next := "scripts/ai-dlc/go/ai-dlc-update pull finish " + strings.Join(pair, " ")
	has("apply", out, "NEXT "+next+"\n")
	if got := text(plain); got != "plain 2\n" || strings.Contains(errOut, pullJoinSays) {
		t.Errorf("after the apply the step file is %q, and it says\n%s", got, errOut)
	}
	if _, errOut = step("finish"); !strings.Contains(errOut, pullJoinSays) {
		t.Errorf("the finish is not the incoming release's program:\n%s", errOut)
	}
	has("the stamp", text(".claude/.ai-dlc-version"), "version: 1.1.0\ncommit: "+pair[1][:7])

	j.env = append(slices.Clip(env), "GIT_DIR="+j.project+"/.git")
	out, errOut = step("deliver")
	j.env = env
	has("deliver", out, "DECIDE pr https://example.invalid/pull/7 opened\n")
	if strings.Contains(out, "REFUSED") {
		t.Errorf("deliver refused something:\n%s\n%s", out, errOut)
	}
	branch := j.git(j.project, "rev-parse", "--abbrev-ref", "HEAD")
	if here, there := j.git(j.project, "rev-parse", "HEAD"), j.git(j.project, "ls-remote", "origin", "refs/heads/"+branch); !strings.HasPrefix(there, here+"\t") {
		t.Errorf("the branch at origin is %q, and the project is at %s", there, here)
	}
	took := "\n" + j.git(j.project, "diff", "--name-only", "main", "HEAD") + "\n"
	for _, rel := range []string{plain, ".claude/.ai-dlc-version", "scripts/ai-dlc/go/internal/update/join_mark.go"} {
		has("the commit", took, "\n"+rel+"\n")
	}
	if strings.Contains(took, "\nmine.md\n") || text("mine.md") != "mine 2\n" {
		t.Errorf("the operator's own change is in the commit or gone:\n%s", took)
	}
	b, err := os.ReadFile(j.asked)
	if err != nil {
		t.Fatal(err)
	}
	has("the pull request", string(b), "pr create --base main --head "+branch+" ")
}
