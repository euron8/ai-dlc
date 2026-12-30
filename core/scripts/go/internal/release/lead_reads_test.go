package release

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// asked notes every git command a step starts, as the directory's name and the words.
func (l *leadLab) asked() *[]string {
	var all []string
	run := l.w.Run
	l.w.Run = func(cmd base.Cmd) base.Out {
		if cmd.Argv[0] == "git" {
			all = append(all, cmd.Dir+"\x00"+strings.Join(cmd.Argv[1:], " "))
		}
		return run(cmd)
	}
	return &all
}

// leadAskedTwice lists the questions about commits that were asked again in the main checkout. Bytes that two
// commits share are asked for once as well.
func leadAskedTwice(l *leadLab, all []string) (twice []string, files int) {
	seen := map[string]bool{}
	for _, a := range all {
		dir, words, _ := strings.Cut(a, "\x00")
		if dir != l.w.Root {
			continue
		}
		if strings.Contains(words, "ls-tree ") {
			files++
		}
		if seen[words] {
			twice = append(twice, words)
		}
		seen[words] = true
	}
	return twice, files
}

// A stamp asks one question about a commit once: what was read is handed on. Its claim still reads the
// release and the members for itself, in the release's worktree.
func TestLeadStampReadsOnce(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name  string
		files int // listings: of a version file, of three ledgers, or of a whole commit
		make  func(l *leadLab) []string
	}{
		{"three on the base", 10, func(l *leadLab) []string {
			return []string{l.member("A", "", "", map[string]string{"a": "a\n"}), l.member("B", "one text", "more", map[string]string{"b": "b\n"}), l.member("C", "", "", map[string]string{"c": "c\n"})}
		}},
		{"two on an older main and one on the second", 14, func(l *leadLab) []string {
			a, b := l.member("A", "", "", map[string]string{"a": "a\n"}), l.member("B", "one text", "more", map[string]string{"tool.txt": "a\nb\nc\nd\nB\n"})
			c := l.commit(b, leadPH+": C\n\nC body\n", map[string]string{
				leadChangelogPath: strings.Replace(l.file(b, leadChangelogPath), "- B text\n", "- B text\n\n### C\n\n- C text\n", 1),
				leadBacklogPath:   strings.Replace(l.file(b, leadBacklogPath), "two text\n", "two text\nand more\n", 1)})
			l.moveMain(l.commit(l.base, "1.5.1: later\n", map[string]string{"tool.txt": "M\nb\nc\nd\ne\n", leadVersionPath: "1.5.1\n"}))
			return []string{a, b, c}
		}},
		{"a base with no archive", 8, func(l *leadLab) []string {
			l.moveMain(l.commit(l.base, "1.5.0: later\n", map[string]string{leadArchivePath: leadLabGone}))
			return []string{l.member("A", "", "", map[string]string{"a": "a\n"})}
		}},
	} {
		l := newLeadLab(t)
		members := c.make(l)
		all := l.asked()
		l.want(LeadStamp, 0, "", append([]string{"--version", "1.6.0", "--branch", "rel"}, members...)...)
		twice, files := leadAskedTwice(l, *all)
		if len(twice) > 0 || files != c.files {
			t.Errorf("%s: %d listings, want %d; asked again: %q", c.name, files, c.files, twice)
		}
		for _, sha := range members {
			own := 0
			for _, a := range *all {
				if strings.HasPrefix(a, l.home+"/rel/tree\x00") && strings.Contains(a, " ls-tree ") && strings.Contains(a, sha) {
					own += len(strings.Fields(a[strings.Index(a, " -- ")+4:]))
				}
			}
			if own < 3 && len(members) > 1 { // a claim compares the members of a release that has several
				t.Errorf("%s: the claim read %d files of member %s itself", c.name, own, sha)
			}
		}
	}
}

// A base whose version file cannot be read stops a stamp before it looks at a member, with a version or without.
func TestLeadStampReadsTheBaseFirst(t *testing.T) {
	basetest.Beside(t)
	l := newLeadLab(t)
	good := l.commit(l.base, "tidy\n", map[string]string{"a": "a\n"})
	l.want(LeadStamp, 1, "S1", "--branch", "rel", "nowhere") // the base can be read, so the member is judged
	gone := l.commit(l.base, "x: gone\n", map[string]string{leadVersionPath: leadLabGone})
	base := l.commit(gone, "x: a directory in its place\n", map[string]string{leadVersionPath + "/x": "x\n"})
	l.moveMain(base)
	for _, args := range [][]string{{"nowhere"}, {good}, {l.commit(base, "tidy\n", map[string]string{"b": "b\n"})}, {"--version", "1.6.0", "nowhere"}} {
		at := len(l.c.Stderr())
		l.want(LeadStamp, 2, "", append([]string{"--branch", "rel"}, args...)...)
		if s := l.c.Stderr()[at:]; !strings.Contains(s, leadVersionPath+" is not a plain file in commit "+base) {
			t.Errorf("%q: the refusal does not name the base %s:\n%s", args, base, s)
		}
		if l.there(l.home + "/rel") {
			t.Errorf("%q: the release's directory was made", args)
		}
	}
}

// Status looks each stamp up once and origin's main once, however many releases there are.
func TestLeadStatusReadsOnce(t *testing.T) {
	basetest.Beside(t)
	l := newLeadLab(t)
	for _, n := range []string{"A", "B", "C"} {
		l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "rel-"+n, l.member(n, "", "", map[string]string{n: "x\n"}))
	}
	later := l.commit(l.base, "1.5.0: later\n", map[string]string{"later": "l\n"})
	l.moveMain(later)
	l.git("fetch", "-q", "origin", later)
	all := l.asked()
	if r := l.want(LeadStatus, 0, ""); r.Values["releases"] != "3" {
		t.Fatalf("%+v", r)
	}
	twice, _ := leadAskedTwice(l, *all)
	commits := 0
	for _, a := range *all {
		if strings.HasPrefix(a, l.w.Root+"\x00rev-parse --verify --quiet ") {
			commits++
		}
	}
	if len(twice) > 0 || commits != 4 {
		t.Errorf("%d commits looked up, want 4; asked again: %q", commits, twice)
	}
}

// What status read for one release answers for the next one only while it is about the same commits.
func TestLeadStatusReadsAgain(t *testing.T) {
	basetest.Beside(t)
	stamp := func(l *leadLab, n string) string {
		return l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "rel-"+n, l.member(n, "", "", map[string]string{n: "x\n"})).Values["stamp"]
	}
	landing := func(l *leadLab, stamp string) string {
		return l.git("commit-tree", "-p", l.base, "-m", "1.6.0: landed", stamp+"^{tree}")
	}
	// before calls do just before the nth of status's git commands that hold the word.
	before := func(l *leadLab, word string, n int, do func()) {
		run := l.w.Run
		l.w.Run = func(cmd base.Cmd) base.Out {
			if strings.Contains(strings.Join(cmd.Argv, " "), word) {
				if n--; n == 0 {
					do()
				}
			}
			return run(cmd)
		}
	}
	said := func(l *leadLab, want string) {
		t.Helper()
		at := len(l.c.Stdout())
		l.want(LeadStatus, 0, "")
		if out := l.c.Stdout()[at:]; strings.Count(out, "  landed: ") != 1 || !strings.Contains(out, want) {
			t.Errorf("status lacks %q:\n%s", want, out)
		}
	}

	l := newLeadLab(t) // the later name landed below main's top, and the earlier one stands on that top
	b := landing(l, stamp(l, "B"))
	l.moveMain(l.commit(b, "1.7.0: more\n", map[string]string{"more": "m\n", leadVersionPath: "1.7.0\n"}))
	l.want(LeadStamp, 0, "", "--version", "1.8.0", "--branch", "rel-A", l.member("A", "", "", map[string]string{"A": "x\n"}))
	said(l, "  landed: "+b+" ")

	l = newLeadLab(t) // origin's main moves while status runs
	stamp(l, "A")
	b = landing(l, stamp(l, "B"))
	before(l, "ls-remote", 2, func() { l.moveMain(b) })
	said(l, "  landed: "+b+" ")

	l = newLeadLab(t) // main's top is the release's base itself, and holds the tree
	b = landing(l, stamp(l, "A"))
	l.moveMain(b)
	if err := os.WriteFile(l.home+"/rel-A/base", []byte(b+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	said(l, "  landed: "+b+" ")

	l = newLeadLab(t) // the state names another stamp by the time the release is read
	at := stamp(l, "A")
	none := strings.Repeat("5", 40)
	before(l, "--verify --quiet "+at, 1, func() {
		if err := os.WriteFile(l.home+"/rel-A/"+leadStampFile, []byte(none+"\n"), 0o644); err != nil {
			t.Error(err)
		}
	})
	from := len(l.c.Stderr())
	l.want(LeadStatus, 2, "")
	if s := l.c.Stderr()[from:]; !strings.Contains(s, "names the stamp "+none+", which this repository does not hold") {
		t.Errorf("status said %q", s)
	}
}
