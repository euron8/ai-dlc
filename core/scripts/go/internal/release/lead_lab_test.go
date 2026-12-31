package release

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// leadLab is a test's own release desk: a main checkout, a bare origin, a release home, and a stand-in for
// the GitHub client that does its squash on the origin. Nothing outside the test's directories is reached.
type leadLab struct {
	t            *testing.T
	w            base.World
	c            *basetest.Control
	origin, home string
	tree         string // the linked worktree of a lab of newLeadLabLinked
	base         string // origin's main at the start
	pulls        []leadLabPull
	ghFails      string // the gh word that does its work and then answers 1
	ghCalls      []string
	unwrapped    func(base.Cmd) base.Out // the World's own, before any stand-in or wrapper of a test
}

type leadLabPull struct{ number, branch, state, head, title, merge string }

const (
	leadLabLog  = "# Changes\n\n## [1.5.0] - 2029-01-01\n\n### Old\n\n- old\n\n## [1.4.0] - 2028-01-01\n\n### Older\n\n- older\n"
	leadLabLive = "# Backlog\n\npreamble\n\n## BL-1 \u2014 one\n\none text\nverify: manual\n\n## BL-2 \u2014 two\n\ntwo text\nverify: manual\n"
	leadLabArch = "# Archive\n\n## BL-0 \u2014 nought\n\n**LANDED (v1.4.0).** done\nverify: manual\n"
	// leadLabHook keeps what it was started with and exits as the file hook.exit of the common directory says.
	leadLabHook = testSh + "d=$(git rev-parse --path-format=absolute --git-common-dir)\ncat > \"$d/hook.lines\"\nprintf '%s|' \"$@\" > \"$d/hook.args\"\npwd -P > \"$d/hook.pwd\"\n" +
		"echo words >&2\n[ ! -f \"$d/hook.exit\" ] || exit \"$(cat \"$d/hook.exit\")\"\n"
)

// labMade is the desk every lab begins from: the main checkout, detached, and its origin. labLinked is that desk with a linked
// worktree, detached at its base, which a test checks out elsewhere: a shape.
var (
	labBase, labLinkedBase string // the commits of labMade and labLinked, once each is made
	labMade                = basetest.Prepare(func(m *basetest.Making) (err error) {
		labBase, err = labDesk(m)
		return err
	})
	labLinked = basetest.Prepare(func(m *basetest.Making) (err error) {
		if labLinkedBase, err = labDesk(m); err != nil {
			return err
		}
		_, err = gitRuns(m.World, []string{"worktree", "add", "-q", "--detach", m.Place(labTree)})
		return err
	})
)

// labDesk makes the desk in m and gives the commit origin's main starts at.
func labDesk(m *basetest.Making) (string, error) {
	root, origin := m.World.Root, m.Place(labOrigin)
	err := layFiles(root, map[string]string{leadVersionPath: "1.5.0\n", leadChangelogPath: leadLabLog, leadBacklogPath: leadLabLive, leadArchivePath: leadLabArch,
		"tool.txt": "a\nb\nc\nd\ne\n", leadHook: leadLabHook})
	if err == nil {
		err = os.Chmod(filepath.Join(root, leadHook), 0o755)
	}
	if err != nil {
		return "", err
	}
	return gitRuns(m.World, []string{"config", "user.name", "t"}, []string{"config", "user.email", "t@example.invalid"},
		[]string{"config", "core.hooksPath", root + "/." + "githooks"}, []string{"config", "gc.auto", "0"}, []string{"config", "maintenance.auto", "false"},
		[]string{"add", "-A"}, []string{"commit", "-q", "-m", "1.5.0: base"}, []string{"init", "-q", "--bare", "-b", "main", origin},
		[]string{"remote", "add", "origin", origin}, []string{"push", "-q", "--no-verify", "origin", "main"},
		[]string{"checkout", "-q", "--detach"}, []string{"branch", "-q", "-D", "main"}, []string{"rev-parse", "--verify", "HEAD"})
}

const (
	labOrigin = "origin.git"
	labTree   = "linked"
)

func newLeadLab(t *testing.T) *leadLab {
	t.Helper()
	return leadLabFrom(t, labMade, &labBase, nil)
}

// newLeadLabLinked is a lab whose desk has its linked worktree at the path that at gives for the release home, or beside the
// desk when at is nil.
func newLeadLabLinked(t *testing.T, at func(home string) string) *leadLab {
	t.Helper()
	return leadLabFrom(t, labLinked, &labLinkedBase, at)
}

// labStampTree is where a stamp of the release r makes its worktree.
func labStampTree(home string) string { return home + "/r/tree" }

func leadLabFrom(t *testing.T, made *basetest.Prepared, start *string, at func(home string) string) *leadLab {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := dir + "/home of releases"
	var opts []basetest.Option
	if at != nil {
		opts = append(opts, basetest.At(labTree, at(home)))
	}
	w, c, places := made.CopyToChange(t, basetest.BetweenRuns, opts...)
	l := &leadLab{t: t, w: w, c: c, origin: places[labOrigin], tree: places[labTree], home: home, base: *start}
	c.SetEnv(leadHomeEnv, l.home)
	c.SetEnv("TMPDIR", t.TempDir())
	run := w.Run
	l.unwrapped = run
	l.w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "gh" {
			return l.gh(cmd.Argv[1:])
		}
		return run(cmd)
	}
	return l
}

func (l *leadLab) git(args ...string) string {
	l.t.Helper()
	return strings.TrimSuffix(git(l.t, l.w, args...), "\n")
}

// move checks the desk's linked worktree out, detached, at rev. The start is the test's own, so it goes past what a test put
// over the World's Run, the variables of another caller among it (callersGit).
func (l *leadLab) move(rev string) {
	l.t.Helper()
	// Git takes an empty directory for the World's root, the desk's main checkout.
	if l.tree == "" {
		l.t.Fatal("this lab has no linked worktree to move: newLeadLabLinked makes one")
	}
	w := l.w
	w.Run = l.unwrapped
	if out := base.Git(w, l.tree, "checkout", "-q", "--detach", rev); out.Err != nil || out.Exit != 0 {
		l.t.Fatalf("checkout %s in %s: exit %d, %v: %s", rev, l.tree, out.Exit, out.Err, out.Stderr)
	}
}

func (l *leadLab) rev(name string) string { l.t.Helper(); return l.git("rev-parse", "--verify", name) }

// commit makes a commit on a parent without touching a work tree, in one start of git. A text of leadLabGone takes a
// file out. The objects lie in a pack, and the ref git makes the commit under is gone when it answers;
// it is one name, so a lab makes one commit at a time.
func (l *leadLab) commit(parent, message string, files map[string]string) string {
	l.t.Helper()
	data := func(text string) string { return "data " + itoa(len(text)) + "\n" + text + "\n" }
	quoted := strings.NewReplacer("\\", "\\\\", "\"", "\\\"", "\n", "\\n")
	gone, held := "", ""
	for path, text := range files {
		mode := "100644"
		if path == leadHook {
			mode = "100755"
		}
		path = "\"" + quoted.Replace(path) + "\""
		if text == leadLabGone {
			gone += "D " + path + "\n"
		} else {
			held += "M " + mode + " inline " + path + "\n" + data(text)
		}
	}
	const made = "refs/lab/made"
	cmd := exec.Command("git", "-C", l.w.Root, "-c", "fastimport.unpackLimit=0", "fast-import", "--quiet", "--force", "--date-format=now")
	cmd.Dir, cmd.Env = l.w.Root, basetest.CleanEnv()
	cmd.Stdin = strings.NewReader("commit " + made + "\nmark :1\ncommitter t <t@example.invalid> now\n" + data(message) + "from " + parent + "\n" + gone + held +
		"\nget-mark :1\nreset " + made + "\nfrom " + strings.Repeat("0", 40) + "\n\n")
	out, err := cmd.CombinedOutput()
	if err != nil {
		l.t.Fatalf("git fast-import on %s: %v: %s", parent, err, out)
	}
	return strings.TrimSuffix(string(out), "\n")
}

const leadLabGone = "\x00gone"

// file is a file of a commit.
func (l *leadLab) file(rev, path string) string {
	l.t.Helper()
	return git(l.t, l.w, "show", rev+":"+path)
}

// member is a unit's commit on origin's first main: release text, a line under an entry, and code.
func (l *leadLab) member(name, entryLine, line string, files map[string]string) string {
	l.t.Helper()
	all := map[string]string{leadChangelogPath: string(claimSwap([]byte(leadLabLog), "# Changes\n\n", "# Changes\n\n## ["+leadPH+"]\n\n### "+name+"\n\n- "+name+" text\n\n"))}
	if line != "" {
		all[leadBacklogPath] = string(claimSwap([]byte(leadLabLive), entryLine+"\n", entryLine+"\n"+line+"\n"))
	}
	for p, text := range files {
		all[p] = text
	}
	return l.commit(l.base, leadPH+": "+name+"\n\n"+name+" body\n\nCo-Authored-By: T <t@example.invalid>\n", all)
}

// moveMain puts a commit on origin's main.
func (l *leadLab) moveMain(sha string) {
	l.t.Helper()
	l.git("push", "-q", "--no-verify", "origin", sha+":refs/heads/main")
}

// want runs a verb and checks its exit and its outcome.
func (l *leadLab) want(run func(base.World, []string) base.Result, exit int, outcome string, args ...string) base.Result {
	l.t.Helper()
	before := len(l.c.Stderr())
	r := run(l.w, args)
	if r.Exit != exit || r.Values["outcome"] != outcome {
		l.t.Fatalf("%v: exit %d outcome %q, want %d %q\n%s", args, r.Exit, r.Values["outcome"], exit, outcome, l.c.Stderr()[before:])
	}
	return r
}

func (l *leadLab) state(rel string) string {
	b, err := os.ReadFile(l.home + "/" + rel)
	if err != nil {
		return "no file"
	}
	return string(b)
}

func (l *leadLab) there(path string) bool { _, err := os.Lstat(path); return err == nil }

// shell runs a line as the lead's shell would.
func (l *leadLab) shell(line string) {
	l.t.Helper()
	cmd := exec.Command("bash", "-c", line)
	cmd.Dir, cmd.Env = l.t.TempDir(), basetest.CleanEnv()
	if out, err := cmd.CombinedOutput(); err != nil {
		l.t.Fatalf("%s: %v: %s", line, err, out)
	}
}

func (l *leadLab) gh(args []string) base.Out {
	l.ghCalls = append(l.ghCalls, strings.Join(args, " "))
	opt := func(name string) string {
		for i, a := range args {
			if a == name && i+1 < len(args) {
				return args[i+1]
			}
		}
		return ""
	}
	if len(args) < 3 || args[0] != "pr" {
		l.t.Errorf("gh %v: no stand-in answers this", args)
		return base.Out{Exit: 99}
	}
	find := func(number string) *leadLabPull {
		for i := range l.pulls {
			if l.pulls[i].number == number {
				return &l.pulls[i]
			}
		}
		l.t.Errorf("gh %v: no pull request %s", args, number)
		return &leadLabPull{}
	}
	out := ""
	switch args[1] {
	case "list":
		for _, p := range l.pulls {
			if p.branch == opt("--head") {
				out += p.number + " " + p.state + " " + p.head + "\n"
			}
		}
	case "create":
		l.pulls = append(l.pulls, leadLabPull{number: itoa(41 + len(l.pulls)), branch: opt("--head"), state: "OPEN", title: opt("--title"),
			head: l.git("-C", l.origin, "rev-parse", "refs/heads/"+opt("--head"))})
	case "merge":
		p := find(args[2])
		body, err := os.ReadFile(opt("--body-file"))
		if err != nil {
			l.t.Error(err)
		}
		p.merge = l.git("-C", l.origin, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit-tree", "-p", "refs/heads/main", "-m", opt("--subject"), "-m", string(body), p.head+"^{tree}")
		l.git("-C", l.origin, "update-ref", "refs/heads/main", p.merge)
		p.state = "MERGED"
	case "view":
		out = find(args[2]).merge + "\n"
	default:
		l.t.Errorf("gh %v: no stand-in answers this", args)
		return base.Out{Exit: 99}
	}
	if l.ghFails == args[1] {
		return base.Out{Exit: 1, Stderr: []byte("gh failed\n")}
	}
	return base.Out{Stdout: []byte(out)}
}

// callersGit makes every command a step starts inherit the git variables of a caller that stands in another
// repository, less those the step takes away.
func callersGit(l *leadLab) {
	run := l.w.Run
	l.w.Run = func(c base.Cmd) base.Out {
		drop := map[string]bool{}
		for _, n := range c.Unset {
			drop[n] = true
		}
		env := []string{}
		for _, n := range []string{"GIT_DIR", "GIT_WORK_TREE", "GIT_INDEX_FILE", "GIT_COMMON_DIR", "GIT_OBJECT_DIRECTORY", "GIT_PREFIX"} {
			if !drop[n] {
				env = append(env, n+"=/nowhere")
			}
		}
		c.Env = append(env, c.Env...)
		return run(c)
	}
}
