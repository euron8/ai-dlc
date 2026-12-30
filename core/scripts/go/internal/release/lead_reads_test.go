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
			words := strings.Join(cmd.Argv[1:], " ")
			if strings.HasSuffix(words, "cat-file --batch") { // which blobs it asks for is on its standard input
				words += "\n" + string(cmd.Stdin)
			}
			all = append(all, cmd.Dir+"\x00"+words)
		}
		return run(cmd)
	}
	return &all
}

// leadAskedTwice lists the questions about commits that were asked again in the main checkout. Bytes that two
// commits share are asked for once as well.
func leadAskedTwice(l *leadLab, all []string) (twice []string, files, batches int) {
	seen := map[string]bool{}
	for _, a := range all {
		dir, words, _ := strings.Cut(a, "\x00")
		if dir != l.w.Root {
			continue
		}
		if strings.Contains(words, "ls-tree ") {
			files++
		}
		asked := []string{words}
		if _, ids, ok := strings.Cut(words, "cat-file --batch\n"); ok { // a question for each blob it names
			batches++
			asked = nil
			for _, id := range strings.Fields(ids) {
				asked = append(asked, "blob "+id)
			}
		}
		for _, q := range asked {
			if seen[q] {
				twice = append(twice, q)
			}
			seen[q] = true
		}
	}
	return twice, files, batches
}

// A stamp asks one question about a commit once: what was read is handed on. A commit's version file and ledgers come
// from one listing, and its parents and message from one log. A member's pick starts one checkout for the files the base
// holds and one rm for those it lacks, and neither with no path. Its claim still reads the release and the members for
// itself, in the release's worktree.
func TestLeadStampReadsOnce(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name  string
		files int    // listings: of a version file and three ledgers, or of a whole commit
		reads int    // of those listings, the ones whose bytes one batch then read
		gone  string // of the files a release builds itself, those the base lacks
		make  func(l *leadLab) []string
	}{
		{"three on the base", 6, 5, "", func(l *leadLab) []string {
			return []string{l.member("A", "", "", map[string]string{"a": "a\n"}), l.member("B", "one text", "more", map[string]string{"b": "b\n"}), l.member("C", "", "", map[string]string{"c": "c\n"})}
		}},
		{"two on an older main and one on the second", 9, 6, "", func(l *leadLab) []string {
			a, b := l.member("A", "", "", map[string]string{"a": "a\n"}), l.member("B", "one text", "more", map[string]string{"tool.txt": "a\nb\nc\nd\nB\n"})
			c := l.commit(b, leadPH+": C\n\nC body\n", map[string]string{
				leadChangelogPath: strings.Replace(l.file(b, leadChangelogPath), "- B text\n", "- B text\n\n### C\n\n- C text\n", 1),
				leadBacklogPath:   strings.Replace(l.file(b, leadBacklogPath), "two text\n", "two text\nand more\n", 1)})
			l.moveMain(l.commit(l.base, "1.5.1: later\n", map[string]string{"tool.txt": "M\nb\nc\nd\ne\n", leadVersionPath: "1.5.1\n"}))
			return []string{a, b, c}
		}},
		{"a base with no archive", 5, 3, leadArchivePath, func(l *leadLab) []string {
			l.moveMain(l.commit(l.base, "1.5.0: later\n", map[string]string{leadArchivePath: leadLabGone}))
			return []string{l.member("A", "", "", map[string]string{"a": "a\n"})}
		}},
	} {
		l := newLeadLab(t)
		members := c.make(l)
		all := l.asked()
		base := l.want(LeadStamp, 0, "", append([]string{"--version", "1.6.0", "--branch", "rel"}, members...)...).Values["base"]
		twice, files, batches := leadAskedTwice(l, *all)
		if len(twice) > 0 || files != c.files || batches != c.reads {
			t.Errorf("%s: %d listings and %d batches, want %d and %d; asked again: %q", c.name, files, batches, c.files, c.reads, twice)
		}
		for _, a := range *all {
			if strings.Contains(a, "cat-file blob ") {
				t.Errorf("%s: a blob read by itself: %q", c.name, a)
			}
		}
		var checkouts, removes []string
		for _, a := range *all {
			dir, words, _ := strings.Cut(a, "\x00")
			if strings.HasPrefix(words, "checkout ") {
				checkouts = append(checkouts, words)
			}
			if strings.HasPrefix(words, "rm ") {
				removes = append(removes, words)
			}
			if (strings.HasPrefix(words, "checkout ") || strings.HasPrefix(words, "rm ")) && strings.HasSuffix(words, " --") {
				t.Errorf("%s: started with no path: %q", c.name, words)
			}
			for _, sha := range members {
				if dir == l.w.Root && words == "rev-list --no-walk --parents "+sha {
					t.Errorf("%s: the parents of member %s were asked for apart from its message", c.name, sha)
				}
			}
		}
		wantRm := len(members)
		if c.gone == "" {
			wantRm = 0
		}
		if len(checkouts) != len(members) {
			t.Errorf("%s: %d checkouts, want %d: %q", c.name, len(checkouts), len(members), checkouts)
		}
		for _, words := range checkouts {
			if !strings.HasPrefix(words, "checkout -q "+base+" -- ") {
				t.Errorf("%s: a checkout that is not of the base's files: %q", c.name, words)
			}
		}
		if len(removes) != wantRm {
			t.Errorf("%s: %d removals, want %d: %q", c.name, len(removes), wantRm, removes)
		}
		for _, words := range removes {
			if want := "rm -q --cached --ignore-unmatch -- " + c.gone; words != want {
				t.Errorf("%s: removed by %q, want %q", c.name, words, want)
			}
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

// A member's pick on a base that holds none of the files a release builds itself starts no checkout, for one with no path
// would move HEAD, and removes all four with one rm. No stamp can be made on such a base, so the pick is asked itself.
func TestLeadPickOnABareBase(t *testing.T) {
	basetest.Beside(t)
	l := newLeadLab(t)
	bare := l.commit(l.base, "bare\n", map[string]string{leadVersionPath: leadLabGone, leadChangelogPath: leadLabGone, leadBacklogPath: leadLabGone, leadArchivePath: leadLabGone})
	sha := l.commit(bare, "tidy\n", map[string]string{"a": "a\n", leadChangelogPath: "# Changes\n"})
	l.git("checkout", "-q", bare)
	all := l.asked()
	d := &leadDesk{W: l.w}
	r := &leadRelease{Tree: leadRepo{l.w, l.w.Root}, Base: bare, Ways: map[string]string{}}
	m := leadMember{SHA: sha, Short: leadShort(sha), Parent: bare, Its: map[string]leadSideChange{"a": {}, leadChangelogPath: {}}, Held: map[string]bool{}}
	if err := d.pick(r, m, 1, []string{"a"}, map[string]bool{}); err != nil {
		t.Fatal(err)
	}
	var started []string
	for _, a := range *all {
		if _, words, _ := strings.Cut(a, "\x00"); strings.HasPrefix(words, "checkout ") || strings.HasPrefix(words, "rm ") {
			started = append(started, words)
		}
	}
	want := "rm -q --cached --ignore-unmatch -- " + leadChangelogPath + " " + leadBacklogPath + " " + leadArchivePath + " " + leadVersionPath
	if len(started) != 1 || started[0] != want {
		t.Errorf("started %q, want %q alone", started, want)
	}
	if staged := l.git("diff", "--cached", "--name-only", bare); staged != "a" || l.there(l.w.Root+"/"+leadChangelogPath) || l.rev("HEAD") != bare {
		t.Errorf("after the pick: staged %q, the changelog there %v, HEAD %s", staged, l.there(l.w.Root+"/"+leadChangelogPath), l.rev("HEAD"))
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

// The one listing of a commit's four files fails where one of its ledgers is no plain file. That stops nothing by itself:
// what is judged from the version file alone, before a ledger is read, is still answered first, on the base and on a
// member's older parent.
func TestLeadStampJudgesBeforeTheLedgers(t *testing.T) {
	basetest.Beside(t)
	l := newLeadLab(t)
	bad := l.commit(l.base, "x: no changelog file\n", map[string]string{leadChangelogPath: leadLabGone, leadChangelogPath + "/x": "x\n"})
	l.moveMain(bad)
	l.want(LeadStamp, 1, "S1", "--branch", "rel", "nowhere")
	l.moveMain(l.commit(bad, "1.5.0: repaired\n", map[string]string{leadChangelogPath + "/x": leadLabGone, leadChangelogPath: leadLabLog}))
	at := len(l.c.Stderr())
	l.want(LeadStamp, 1, "S1", "--branch", "rel", l.commit(bad, "v\n", map[string]string{leadVersionPath: "1.6.0\n"}))
	if s := l.c.Stderr()[at:]; !strings.Contains(s, "changes "+leadVersionPath) {
		t.Errorf("the member's parent: %s", s)
	}
	// Without that change the ledger that cannot be read is what stops the stamp: the member holds it too.
	tidy := l.commit(bad, "tidy\n", map[string]string{"a": "a\n"})
	at = len(l.c.Stderr())
	l.want(LeadStamp, 2, "", "--branch", "rel", tidy)
	if s := l.c.Stderr()[at:]; !strings.Contains(s, leadChangelogPath+" is not a plain file in commit "+tidy) {
		t.Errorf("the ledger: %s", s)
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
	twice, _, _ := leadAskedTwice(l, *all)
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
