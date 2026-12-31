package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// selfupRepo is a project with one commit on its branch, and helpers that stop the test on an error.
type selfupRepo struct {
	t    testing.TB
	w    base.World
	run  selfupRun
	head string
	on   string
	c    *basetest.Control
}

func selfupRepoMake(t *testing.T, why basetest.WhyChange, files map[string]string) *selfupRepo {
	t.Helper()
	return selfupRepoOn(t, why).first(files)
}

// selfupOneMade is a repository whose one commit holds the file a, and selfupOneHead and selfupOneOn are that commit and its branch.
var (
	selfupOneHead, selfupOneOn string

	selfupOneMade = basetest.Prepare(func(m *basetest.Making) error {
		r := selfupRepoOver(preparing{}, m.World, m.Control).first(map[string]string{"a": "a1"})
		selfupOneHead, selfupOneOn = r.head, r.on
		return nil
	}, basetest.Installed())
)

// selfupRepoCopied is the repository of a copy of selfupOneMade.
func selfupRepoCopied(t *testing.T, w base.World, c *basetest.Control) *selfupRepo {
	t.Helper()
	r := selfupRepoOver(t, w, c)
	r.head, r.on = selfupOneHead, selfupOneOn
	return r
}

// first makes the repository's first commit, of these files.
func (r *selfupRepo) first(files map[string]string) *selfupRepo {
	r.t.Helper()
	for p, body := range files {
		r.put(p, body)
	}
	r.git("add", "-A")
	r.git("commit", "-q", "-m", "one")
	r.head = r.git("rev-parse", "HEAD")
	r.on = r.git("symbolic-ref", "--short", "HEAD")
	return r
}

// selfupRepoOn is a repository with nothing in it yet.
func selfupRepoOn(t *testing.T, why basetest.WhyChange) *selfupRepo {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, basetest.Installed())
	return selfupRepoOver(t, w, c)
}

// selfupRepoOver is the repository that w stands in.
func selfupRepoOver(t testing.TB, w base.World, c *basetest.Control) *selfupRepo {
	r := &selfupRepo{t: t, w: w, c: c}
	r.run = func(c base.Cmd) base.Out {
		c.Dir = w.Root
		c.Unset = append(DistGitVars(), c.Unset...)
		return w.Run(c)
	}
	return r
}

func (r *selfupRepo) git(args ...string) string {
	r.t.Helper()
	got, err := selfupGit(r.run, base.Cmd{}, args...)
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSuffix(got, "\n")
}

func (r *selfupRepo) put(p, body string) {
	r.t.Helper()
	f := filepath.Join(r.w.Root, p)
	if err := os.MkdirAll(filepath.Dir(f), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(f, []byte(body), 0o644); err != nil {
		r.t.Fatal(err)
	}
}

func (r *selfupRepo) read(p string) string {
	b, err := os.ReadFile(filepath.Join(r.w.Root, p))
	if err != nil {
		return "<" + filepath.Base(p) + " is not there>"
	}
	return string(b)
}

func (r *selfupRepo) blob(body string) string {
	r.t.Helper()
	got, err := selfupGit(r.run, base.Cmd{Stdin: []byte(body)}, "hash-object", "-w", "--stdin")
	if err != nil {
		r.t.Fatal(err)
	}
	return strings.TrimSuffix(got, "\n")
}

func (r *selfupRepo) commit(entries ...selfupEntry) selfupCommit {
	return selfupCommit{Parent: r.head, Entries: entries, Message: "two\n", Index: filepath.Join(r.w.Root, ".git", "own.index")}
}

func TestSelfupCommitLeavesTheProjectAlone(t *testing.T) {
	basetest.Beside(t)
	r := selfupRepoMake(t, basetest.OnlyThisTest, map[string]string{"a": "a1", "gone": "g", "file": "f", "mine": "m1", "part": "p1"})
	r.put("mine", "m2")
	r.git("add", "mine")
	r.put("part", "p2")
	r.put("new of mine", "n")
	before := r.git("status", "--porcelain")
	c, err := selfupCommitMake(r.run, r.w.FS, r.commit(
		selfupEntry{"a", "100755", r.blob("a2")}, selfupEntry{"gone", "", ""}, selfupEntry{"file", "", ""},
		selfupEntry{"file/under", "100644", r.blob("u")}, selfupEntry{"d/ne\nw \u00e9", "100644", r.blob("w")}))
	if err != nil {
		t.Fatal(err)
	}
	if after := r.git("status", "--porcelain"); after != before || r.git("rev-parse", "HEAD") != r.head || r.read("a") != "a1" {
		t.Errorf("the commit alone changed the project:\n%s\nwas\n%s", after, before)
	}
	if got := r.git("-c", "core.quotePath=false", "diff-tree", "-r", "-z", "--no-renames", "--name-status", r.head, c); got != "M\x00a\x00A\x00d/ne\nw \u00e9\x00D\x00file\x00A\x00file/under\x00D\x00gone\x00" {
		t.Errorf("the commit holds %q", got)
	}
	if got := r.git("ls-tree", c, "a"); !strings.HasPrefix(got, "100755 ") {
		t.Errorf("mode: %s", got)
	}
	if err := selfupBranchMake(r.run, "u/x", c); err != nil {
		t.Fatal(err)
	}
	if selfupBranchMake(r.run, "u/x", c) == nil {
		t.Error("the branch was made twice")
	}
	if moved, words, err := selfupSwitch(r.run, "u/x"); err != nil || !moved {
		t.Fatal(words, err)
	}
	if r.read("a") != "a2" || r.read("mine") != "m2" || r.read("part") != "p2" || r.read("new of mine") != "n" || r.read("gone") == "g" {
		t.Error("after the switch the slice is not there or work beside it is lost")
	}
	if got := r.git("status", "--porcelain"); got != before {
		t.Errorf("after the switch status is\n%s\nwas\n%s", got, before)
	}
	if moved, words, err := selfupSwitch(r.run, r.on); err != nil || !moved {
		t.Fatal(words, err)
	}
	if got := r.git("status", "--porcelain"); got != before || r.read("a") != "a1" {
		t.Errorf("back again status is\n%s\nwas\n%s", got, before)
	}
	if selfupBranchDrop(r.run, "u/x", r.head) == nil {
		t.Error("a branch at another commit was deleted")
	}
	if err := selfupBranchDrop(r.run, "u/x", c); err != nil {
		t.Error(err)
	}
}

// Each kind of work that can stand where the slice goes stops the whole move.
func TestSelfupSwitchRefuses(t *testing.T) {
	basetest.Beside(t)
	r := selfupRepoMake(t, basetest.BetweenRuns, map[string]string{"a": "a1", "z": "z1", ".gitignore": "ign/\n"})
	c, err := selfupCommitMake(r.run, r.w.FS, r.commit(selfupEntry{"a", "100644", r.blob("a2")},
		selfupEntry{"ign/f", "100644", r.blob("theirs")}, selfupEntry{"u", "100644", r.blob("theirs")}, selfupEntry{"z", "100644", r.blob("z2")}))
	if err != nil {
		t.Fatal(err)
	}
	if err := selfupBranchMake(r.run, "x", c); err != nil {
		t.Fatal(err)
	}
	for _, k := range []struct {
		name, path, body string
		stage            bool
	}{{"ignored", "ign/f", "MINE", false}, {"untracked", "u", "MINE", false}, {"changed", "z", "MINE", false}, {"staged", "z", "MINE", true}} {
		r.put(k.path, k.body)
		if k.stage {
			r.git("add", k.path)
		}
		moved, words, err := selfupSwitch(r.run, "x")
		if err != nil || moved || !strings.Contains(words, k.path) {
			t.Errorf("%s: moved %v, %q, %v", k.name, moved, words, err)
		}
		if r.read(k.path) != "MINE" || r.read("a") != "a1" || r.git("symbolic-ref", "--short", "HEAD") != r.on {
			t.Errorf("%s: something moved", k.name)
		}
		r.git("reset", "-q", "--hard")
		os.RemoveAll(filepath.Join(r.w.Root, "ign"))
		os.Remove(filepath.Join(r.w.Root, "u"))
	}
	// The exit of the project's own hook after a move is not a refusal.
	r.put(".git/hooks/post-checkout", "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(r.w.Root, ".git/hooks/post-checkout"), 0o755); err != nil {
		t.Fatal(err)
	}
	if moved, words, err := selfupSwitch(r.run, "x"); err != nil || !moved || r.read("a") != "a2" {
		t.Errorf("a hook after the move: moved %v, %q, %v", moved, words, err)
	}
}

func TestSelfupCommitSigns(t *testing.T) {
	basetest.Beside(t)
	w, ctl, _ := selfupOneMade.CopyToChange(t, basetest.BetweenRuns)
	r := selfupRepoCopied(t, w, ctl)
	signer := func(body string) {
		r.put(".git/signer", "#!/bin/sh\n"+body)
		if err := os.Chmod(filepath.Join(r.w.Root, ".git/signer"), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	// What git asks of a gpg: the signature on stdout, and this word on the status stream it names, 2.
	signer("cat >/dev/null\necho '-----BEGIN PGP SIGNATURE-----'\necho made\necho '-----END PGP SIGNATURE-----'\necho >&2\necho '[GNUPG:] SIG_CREATED ' >&2\n")
	c := r.commit(selfupEntry{"a", "100644", r.blob("a2")})
	signed := func(id string) bool { return strings.Contains(r.git("cat-file", "commit", id), "\ngpgsig ") }
	id, err := selfupCommitMake(r.run, r.w.FS, c)
	if err != nil || signed(id) {
		t.Errorf("not asked for: %v, signed %v", err, err == nil && signed(id))
	}
	r.git("config", "gpg.program", filepath.Join(r.w.Root, ".git/signer"))
	r.git("config", "commit.gpgSign", "yes")
	if id, err = selfupCommitMake(r.run, r.w.FS, c); err != nil || !signed(id) {
		t.Errorf("asked for: %v", err)
	}
	signer("exit 1\n")
	if _, err = selfupCommitMake(r.run, r.w.FS, c); err == nil {
		t.Error("a failing signer made a commit")
	}
	waited := false
	hangs := func(c base.Cmd) base.Out {
		if c.Timeout > 0 {
			waited, c.Timeout = c.Timeout == selfupSignWait, 200*time.Millisecond
		}
		return r.run(c)
	}
	signer("sleep 600\n")
	if _, err = selfupCommitMake(hangs, r.w.FS, c); err == nil || !waited {
		t.Errorf("a signer that waits: %v, bounded %v", err, waited)
	}
	r.git("config", "commit.gpgSign", "perhaps")
	if _, err = selfupCommitMake(r.run, r.w.FS, c); err == nil {
		t.Error("a setting that is neither yes nor no was passed over")
	}
	if r.git("rev-parse", "HEAD") != r.head || r.git("status", "--porcelain") != "" {
		t.Error("the project moved")
	}
}

func TestSelfupIndexInfoRefuses(t *testing.T) {
	id := selfupID("a")
	for name, c := range map[string]selfupCommit{
		"no parent":    {Entries: []selfupEntry{{"a", "100644", id}}},
		"nothing":      {Parent: id},
		"no path":      {Parent: id, Entries: []selfupEntry{{"", "100644", id}}},
		"a NUL":        {Parent: id, Entries: []selfupEntry{{"a\x00b", "100644", id}}},
		"twice":        {Parent: id, Entries: []selfupEntry{{"a", "100644", id}, {"a", "", ""}}},
		"a short id":   {Parent: id, Entries: []selfupEntry{{"a", "100644", "abc"}}},
		"a repository": {Parent: id, Entries: []selfupEntry{{"a", "160000", id}}},
	} {
		if _, _, err := selfupIndexInfo(c); err == nil {
			t.Errorf("%s: accepted", name)
		}
	}
}

// git lets a file take a directory's place, and the other way round, without a word: what it takes out with it
// was never in the commit's list.
func TestSelfupCommitTakesNoNeighbour(t *testing.T) {
	basetest.Beside(t)
	r := selfupRepoMake(t, basetest.OnlyThisTest, map[string]string{"file": "f", "dir/one": "1", "dir/two": "2"})
	for name, e := range map[string]selfupEntry{"over a file": {"file/under", "100644", r.blob("u")}, "over a directory": {"dir", "100644", r.blob("u")}} {
		if _, err := selfupCommitMake(r.run, r.w.FS, r.commit(e)); err == nil || !strings.Contains(err.Error(), "not in it") {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A checkout that fails without a word has still not moved.
func TestSelfupSwitchSilentRefusal(t *testing.T) {
	basetest.Beside(t)
	w, ctl, _ := selfupOneMade.Copy(t)
	r := selfupRepoCopied(t, w, ctl)
	silent := func(c base.Cmd) base.Out {
		if c.Argv[1] == "checkout" {
			return base.Out{Exit: 1}
		}
		return r.run(c)
	}
	if moved, _, err := selfupSwitch(silent, "x"); moved || err != nil {
		t.Errorf("moved %v, %v", moved, err)
	}
}
