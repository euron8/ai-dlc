package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// A name that differs from a stamped release's in letter case, or in how a letter is spelled where the disk
// takes both for one, is that release's name: nothing is stamped or restacked under it.
func TestLeadOneNameOneRelease(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a := l.commit(l.base, "a\n", map[string]string{"x": "x\n"})
	b := l.commit(l.base, "b\n", map[string]string{"tool.txt": "a\nb\nc\nd\nE\n"})
	const stored, spelled = "caf\u00e9", "cafe\u0301"
	foo := l.want(LeadStamp, 0, "", "--branch", "foo", a).Values["stamp"]
	l.want(LeadStamp, 0, "", "--branch", stored, a)
	l.want(LeadStamp, 0, "", "--branch", "rel", b)
	names := []string{"Foo"}
	if l.there(l.home + "/" + spelled) {
		names = append(names, spelled)
	} else {
		t.Log("this disk holds the two spellings apart: that row is skipped")
	}
	refused := func() {
		t.Helper()
		for _, n := range names {
			l.want(LeadStamp, 1, "S12", "--branch", n, b)
			l.want(LeadRestack, 1, "S12", "--release", "rel", "--branch", n)
		}
	}
	refused()
	// A release that was moved to another name keeps its directory; the name it has now is taken as well.
	l.want(LeadRestack, 1, "S12", "--release", "rel", "--branch", "Rel")
	l.want(LeadRestack, 0, "", "--release", "rel", "--branch", "rel")
	l.want(LeadRestack, 0, "", "--release", "rel", "--branch", "other")
	l.want(LeadRestack, 1, "S12", "--release", "rel", "--branch", "Other")
	l.want(LeadRestack, 0, "", "--release", "rel", "--branch", "other")
	l.want(LeadStamp, 1, "S12", "--branch", "Other", b)
	l.want(LeadStamp, 1, "S12", "--branch", "REL", b)
	// A landed release keeps its record and has no worktree.
	l.git("worktree", "remove", l.home+"/foo/tree")
	l.git("worktree", "remove", l.home+"/"+stored+"/tree")
	refused()
	l.moveMain(l.commit(l.base, "main moves\n", map[string]string{"tool.txt": "A\nb\nc\nd\ne\n"}))
	refused()
	before := len(l.c.Stderr())
	l.want(LeadRestack, 1, "S12", "--release", "rel", "--branch", "Rel")
	if said := l.c.Stderr()[before:]; !strings.Contains(said, "choose another name") {
		t.Errorf("the remedy for the name of the release itself: %s", said)
	}
	if l.state("foo/stamp") != foo+"\n" || l.state("foo/branch") != "foo\n" || l.state("foo/members") != a+"\n" {
		t.Errorf("the record of foo: %q %q %q", l.state("foo/stamp"), l.state("foo/branch"), l.state("foo/members"))
	}
}

// leadForeign is another repository than a lab's desk, with one commit and a detached linked worktree: a shape.
var leadForeign = basetest.Prepare(func(m *basetest.Making) error {
	if err := layFiles(m.World.Root, map[string]string{"f": "f\n"}); err != nil {
		return err
	}
	_, err := gitRuns(m.World, []string{"add", "-A"}, []string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "f"},
		[]string{"worktree", "add", "-q", "--detach", m.Place(labTree)})
	return err
})

// What stands where a stamp's worktree goes, and is a link or another repository's, is left as it is.
func TestLeadLeavesWhatItDidNotMake(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name          string
		foreign, link bool
		at            string // the link's place in the release home
	}{
		{"a link to a worktree of this repository", false, true, "r/tree"},
		{"a link to a worktree of another", true, true, "r/tree"},
		{"a worktree of another repository", true, false, ""},
		{"a release directory that is a link", false, true, "r"},
	} {
		dir, err := filepath.EvalSymlinks(t.TempDir())
		if err != nil {
			t.Fatal(err)
		}
		tree, to := dir+"/tree", dir+"/tree"
		// The worktree where a stamp would make its own, of this repository or of another, comes with a prepared copy.
		place := func(home string) string {
			if !c.link {
				tree = labStampTree(home)
			}
			return tree
		}
		var l *leadLab
		if c.foreign {
			l = newLeadLab(t)
			leadForeign.Copy(t, basetest.At(labTree, place(l.home)))
		} else {
			l = newLeadLabLinked(t, place)
		}
		if c.at == "r" {
			to = dir
		}
		if err := os.MkdirAll(filepath.Dir(l.home+"/"+c.at+"x"), 0o755); err != nil {
			t.Fatal(err)
		}
		if c.link {
			if err := os.Symlink(to, l.home+"/"+c.at); err != nil {
				t.Fatal(err)
			}
		}
		put(t, base.World{Root: tree}, "work", "unsaved\n")
		l.want(LeadStamp, 2, "", "--branch", "r", l.commit(l.base, "a\n", map[string]string{"x": "x\n"}))
		if b, err := os.ReadFile(tree + "/work"); err != nil || string(b) != "unsaved\n" {
			t.Errorf("%s: the file in it: %q %v", c.name, b, err)
		}
	}
}

// A name that names no commit is an answer. A commit that cannot be read is an error, and is never passed
// over in favour of another release.
func TestLeadUnreadableCommit(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	r := leadRepo{l.w, l.w.Root}
	for _, rev := range []string{"nope", strings.Repeat("1", 40), l.rev("HEAD^{tree}"), l.rev("HEAD:tool.txt"), "", "-x"} {
		if sha, ok, err := r.commit(rev); sha != "" || ok || err != nil {
			t.Errorf("%q: %q %v %v", rev, sha, ok, err)
		}
	}
	// git's other failures: with no word (a history that does not reach so far), and with exit 1 and a word.
	if _, _, err := r.commit("HEAD@{99}"); err == nil {
		t.Error("exit 128 is no error")
	}
	odd := r
	odd.W.Run = func(base.Cmd) base.Out { return base.Out{Exit: 1, Stderr: []byte("error: something else\n")} }
	if _, _, err := odd.commit("HEAD"); err == nil {
		t.Error("exit 1 with a complaint is no error")
	}
	one := l.want(LeadStamp, 0, "", "--branch", "one", l.commit(l.base, "a\n", map[string]string{"x": "x\n"})).Values["stamp"]
	l.want(LeadStamp, 0, "", "--branch", "two", l.commit(l.base, "b\n", map[string]string{"y": "y\n"}))
	l.want(LeadPush, 2, "")
	object := l.w.Root + "/.git/objects/" + one[:2] + "/" + one[2:]
	if err := os.Chmod(object, 0); err != nil {
		t.Fatal(err)
	}
	if f, err := os.Open(object); err == nil {
		f.Close()
		t.Skip("this user reads a file of mode 0")
	}
	if _, _, err := r.commit(one); err == nil {
		t.Error("a commit that cannot be read is no error")
	}
	l.want(LeadPush, 2, "")
	l.want(LeadStamp, 2, "", "--branch", "three", one)
}

// When a clock hour is repeated, one reading stands for two instants, and a gate of either is live.
func TestLeadGateLiveInARepeatedHour(t *testing.T) {
	zone, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Skip(err)
	}
	for _, hour := range []int{4, 5, 6, 7} {
		start := time.Date(2026, 11, 1, hour, 30, 0, 0, time.UTC)
		marker := []byte("10 " + start.In(zone).Format("Mon Jan _2 15:04:05 2006") + "\n")
		if !leadGateLive(marker, zone, func(int) (time.Time, bool) { return start, true }) {
			t.Errorf("a gate started %v, marker %q, is not live", start, marker)
		}
	}
}

// Whatever a name holds, a text that has it is printed on one line, quoted.
func TestLeadNamesOnOneLine(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	name := "x\nrelease stamp: stamped"
	l.want(LeadStamp, 2, "", "--branch", "r", "--subject-file", l.home+"/"+name, l.base)
	if err := l.c.Stderr(); !strings.Contains(err, `/x\nrelease stamp: stamped is not there`) || strings.Contains(err, "\nrelease stamp: stamped") {
		t.Errorf("the error reads: %s", err)
	}
	put(t, l.w, "q", "<<<<"+"<<< a\n>>>>"+">>> b\n")
	one := l.commit(l.base, "a\n", map[string]string{name: "<<<<" + "<<< a\n"})
	two := l.commit(one, "b\n", map[string]string{name: "<<<<" + "<<< a\n>>>>" + ">>> b\n"})
	l.want(LeadStamp, 1, "S3", "--branch", "r", one, two)
	if err := l.c.Stderr(); !strings.Contains(err, `  | "x\nrelease stamp: stamped holds a conflict marker"`) || strings.Contains(err, "\nrelease stamp: stamped") {
		t.Errorf("the refusal reads: %s", err)
	}
	// An opening that cannot be put back says so on one line, whatever the error holds.
	was := l.rev("HEAD")
	put(t, l.w, "tool.txt", "mine\n")
	d := &leadDesk{W: l.w, Verb: LeadWindowOpenVerb, Main: commitFiles{leadRepo: leadRepo{l.w, l.w.Root + "/no\nrelease stamp: stamped"}}, Home: l.home}
	if err := os.WriteFile(l.home+"/"+leadWindowFile, []byte(leadWindow{"r", one, was, "now", "s"}.text()), 0o644); err != nil {
		t.Fatal(err)
	}
	before := len(l.c.Stderr())
	d.putBack(l.w, one, was)
	if err := l.c.Stderr()[before:]; !strings.Contains(err, `\nrelease stamp: stamped`) || strings.Count(err, "\n") != 1 {
		t.Errorf("the failed return reads: %s", err)
	}
	// The push line is printed to be run, so a home that cannot stand in one line is refused.
	l.c.SetEnv(leadHomeEnv, l.home+"\nx")
	l.want(LeadStatus, 2, "")
	if l.there(l.home + "\nx") {
		t.Error("a refused home was made")
	}
}
