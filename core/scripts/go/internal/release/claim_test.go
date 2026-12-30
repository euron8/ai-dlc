package release

import (
	"os"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
)

// at is the desk's World standing in a linked worktree checked out at a commit.
func (l *leadLab) at(sha string) base.World {
	l.t.Helper()
	dir := l.t.TempDir() + "/tree"
	l.git("worktree", "add", "-q", "--detach", dir, sha)
	w := l.w
	w.Root, w.Cwd = dir, dir
	return w
}

// claimed runs the claim and gives its rules and its values.
func (l *leadLab) claimed(w base.World, args ...string) (string, base.Result) {
	r := ClaimCheck(w, args)
	return claimSaid(r.Findings), r
}

func (l *leadLab) release(parent, version, message string) string {
	return l.commit(parent, message, map[string]string{leadVersionPath: version + "\n",
		leadChangelogPath: strings.Replace(l.file(parent, leadChangelogPath), "# Changes\n\n", "# Changes\n\n## ["+version+"] - d\n\n### "+version+"\n\n- x\n\n", 1)})
}

func TestClaimOnCommits(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	one := l.release(l.base, "1.6.0", "1.6.0: one\n")
	two := l.release(one, "1.7.0", "1.7.0: two\n")
	lost := l.commit(l.base, "a\n", map[string]string{leadChangelogPath: "# Changes\n\n## [1.5.0] - x\n"})
	back := l.commit(lost, "1.6.0: put back\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: strings.Replace(leadLabLog, "# Changes\n\n", "# Changes\n\n## [1.6.0] - d\n\n", 1)})
	odd := l.commit(lost, "1.6.0: an old number nobody released\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: "# Changes\n\n## [1.6.0] - d\n\n## [1.5.0] - x\n\n## [1.2.0] - y\n"})
	mark := strings.Repeat("<", 7) + " a\n" + strings.Repeat(">", 7) + " b\n"
	cited := "Not-discharged: " + "PC-S" + "9 x"
	for _, c := range []struct {
		name, tip string
		args      []string
		want      string
	}{
		{"one release", one, []string{"--range", l.base + "..HEAD"}, ""},
		{"no release", l.commit(l.base, "plain\n", map[string]string{"x": "x\n"}), []string{"--range", l.base + "..HEAD"}, ""},
		{"two releases in one range", two, []string{"--range", l.base + "..HEAD"}, "C"},
		{"the second alone", two, []string{"--commit", "HEAD"}, ""},
		{"a released heading taken away", lost, []string{"--range", l.base + "..HEAD"}, "C"},
		{"that heading put back beside a new one", back, []string{"--range", lost + "..HEAD"}, ""},
		{"an old heading that never was", odd, []string{"--range", lost + "..HEAD"}, "C"},
		{"a subject of another version", l.release(l.base, "1.6.0", "1.7.0: one\n"), []string{"--commit", "HEAD"}, "A"},
		{"a version file alone", l.commit(l.base, "x\n", map[string]string{leadVersionPath: "1.6.0\n"}), []string{"--commit", "HEAD"}, "B"},
		{"no version file", l.commit(l.base, "x\n", map[string]string{leadVersionPath: leadLabGone}), []string{"--commit", "HEAD"}, "B"},
		{"a committed conflict", l.commit(l.base, "x\n", map[string]string{"dir/f x": mark}), []string{"--commit", "HEAD"}, "E"},
		{"half a conflict", l.commit(l.base, "x\n", map[string]string{"f": mark[:10]}), []string{"--commit", "HEAD"}, ""},
		{"a misspelled citation", l.commit(l.base, "x\n\n"+cited+"\n", nil), []string{"--commit", "HEAD"}, "F"},
		{"a long subject", l.commit(l.base, strings.Repeat("x", 801)+"\n", nil), []string{"--commit", "HEAD"}, "H"},
	} {
		got, r := l.claimed(l.at(c.tip), c.args...)
		exit := 0
		if c.want != "" {
			exit = 1
		}
		if got != c.want || r.Exit != exit {
			t.Errorf("%s: %q exit %d, want %q\n%v", c.name, got, r.Exit, c.want, r.Findings)
		}
	}
	// A changelog or a version file that is no text is not judged, at the tip and at the base of a range.
	for name, bad := range map[string]string{"NUL": "\x00", "no UTF-8": "\xff"} {
		for _, path := range []string{leadChangelogPath, leadVersionPath} {
			text := strings.Replace(l.file(one, path), "1.6.0", "1.6.0"+bad, 1)
			if path == leadChangelogPath {
				text = l.file(one, path) + "- a" + bad + "\n"
			}
			tip := l.commit(l.base, "1.6.0: one\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(one, leadChangelogPath), path: text})
			if _, r := l.claimed(l.at(tip), "--commit", "HEAD"); r.Exit != 2 {
				t.Errorf("%s in %s: %+v, want Exit 2", name, path, r)
			}
			merge := l.git("commit-tree", "-p", l.base, "-p", one, "-m", "m", tip+"^{tree}")
			atTip := 2
			if path == leadVersionPath { // a merge is not judged, and the tip gives the range its changelog alone
				atTip = 0
			}
			if _, r := l.claimed(l.at(merge), "--range", l.base+"..HEAD"); r.Exit != atTip {
				t.Errorf("%s in %s of a merge at the tip: %+v, want Exit %d", name, path, r, atTip)
			}
			next := l.commit(tip, "plain\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(one, leadChangelogPath)})
			if _, r := l.claimed(l.at(next), "--range", l.base+"..HEAD"); r.Exit != 2 {
				t.Errorf("%s in %s between the ends: %+v, want Exit 2", name, path, r)
			}
			want := 2
			if path == leadVersionPath { // a base's version file is not read
				want = 0
			}
			if _, r := l.claimed(l.at(next), "--range", tip+"..HEAD"); r.Exit != want {
				t.Errorf("%s in %s of the base: %+v, want Exit %d", name, path, r, want)
			}
		}
	}
	w := l.at(one)
	for _, args := range [][]string{{"--range", "HEAD"}, {"--range", "HEAD...HEAD"}, {"--range", "nope..HEAD"}, {"--commit", "nope"}, {"--commit"}, {"--commit", "HEAD", "--range", "HEAD..HEAD"}, {"--commit", "HEAD", "--commit", "HEAD"}, {"x"}} {
		if _, r := l.claimed(w, args...); r.Exit != 2 {
			t.Errorf("%v: %+v, want Exit 2", args, r)
		}
	}
	w.Layout = base.Installed
	if _, r := l.claimed(w); r.Exit != 2 || r.Values["outcome"] != claimOutside {
		t.Errorf("an installed tree: %+v", r)
	}
}

// Without arguments the claim judges what the branch adds to origin's main, and what it carries of a local
// main that was not pushed.
func TestClaimOnABranch(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	callersGit(l)
	one := l.release(l.base, "1.6.0", "1.6.0: one\n")
	local := l.commit(l.base, "kept local\n", map[string]string{"l": "l\n"})
	branch := l.release(local, "1.6.0", "1.6.0: one\n")
	run := func(tip, want string, values map[string]string) {
		t.Helper()
		got, r := l.claimed(l.at(tip))
		if got != want {
			t.Errorf("%q, want %q: %v", got, want, r.Findings)
		}
		for k, v := range values {
			if r.Values[k] != v {
				t.Errorf("%s is %q, want %q", k, r.Values[k], v)
			}
		}
	}
	run(one, "", map[string]string{"range": claimDefault, "checked": "1", "arm_c": claimRan, "arm_d": claimNotRun, "arm_g": claimNone, "outcome": ""})
	run(l.base, "", map[string]string{"range": claimHead, "checked": "1"})
	l.git("branch", "main", local)
	run(one, "", map[string]string{"arm_d": claimRan})
	run(branch, "D", map[string]string{"outcome": "refused", "checked": "2"})
	l.git("update-ref", "-d", claimOriginMain)
	run(branch, "", map[string]string{"range": claimHead, "arm_c": claimRan, "arm_d": claimNotRun, "checked": "1"})
	l.git("checkout", "-q", "main")
	if _, r := l.claimed(l.w); r.Values["arm_d"] != claimOnMain {
		t.Errorf("on main: %+v", r.Values)
	}
}

// A bundle on real commits: its members named and compared, not named, and not there.
func TestClaimBundleOnCommits(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	a, b := l.member("First", "one text", "**PARTIAL (v"+leadPH+").** x", nil), l.member("Second", "two text", "y", nil)
	stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", a, b).Values["stamp"]
	files := map[string]string{leadVersionPath: "1.6.0\n", leadBacklogPath: l.file(stamp, leadBacklogPath), leadChangelogPath: l.file(stamp, leadChangelogPath)}
	members := "\nMembers (commit, subject):\n- " + a + " First\n- " + b + " Second\n"
	broken := map[string]string{}
	for k, v := range files {
		broken[k] = v
	}
	broken[leadBacklogPath] = strings.Replace(files[leadBacklogPath], "\ny\n", "\n", 1)
	for _, c := range []struct {
		name, message string
		files         map[string]string
		want, arm     string
	}{
		{"its members' text", "1.6.0: x\n" + members, files, "", claimJudged},
		{"a member's line lost", "1.6.0: x\n" + members, broken, "G", claimJudged},
		{"no member named", "1.6.0: x\n", files, "", claimNoNames},
		{"a bundle that names no member", "1.6.0: a bundle\n", files, "G", claimNoNames},
		{"a member that is not here", "1.6.0: x\n\nMembers:\n- " + strings.Repeat("1", 40) + "\n", files, "G", claimJudged},
		{"a member named twice", "1.6.0: x\n\nMembers:\n- " + a + "\n- " + a + "\n- " + b + "\n", files, "G", claimJudged},
	} {
		got, r := l.claimed(l.at(l.commit(l.base, c.message, c.files)), "--range", l.base+"..HEAD")
		if got != c.want || r.Values["arm_g"] != c.arm {
			t.Errorf("%s: %q %q, want %q %q: %v", c.name, got, r.Values["arm_g"], c.want, c.arm, r.Findings)
		}
	}
	// A ledger of a bundle that is no text is not compared.
	for _, bad := range []string{"\x00", "\xff"} {
		for _, path := range []string{leadBacklogPath, leadArchivePath} {
			odd := map[string]string{leadArchivePath: l.file(stamp, leadArchivePath)}
			for k, v := range files {
				odd[k] = v
			}
			odd[path] += bad + "\n"
			if _, r := l.claimed(l.at(l.commit(l.base, "1.6.0: x\n"+members, odd)), "--range", l.base+"..HEAD"); r.Exit != 2 {
				t.Errorf("%s ending in %q: %+v, want Exit 2", path, bad, r)
			}
		}
	}
}

func TestClaimPushedTree(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	callersGit(l)
	one, zeros := l.release(l.base, "1.6.0", "1.6.0: one\n"), strings.Repeat("0", 40)
	line := func(sha string) string { return "x " + sha + " refs/heads/x " + zeros + "\n" }
	w := l.at(one)
	run := func(in string) base.Result { l.c.SetStdin([]byte(in)); return ClaimPushedTree(w, nil) }
	for _, c := range []struct {
		name, in      string
		exit          int
		status, value string
	}{
		{"the tree of HEAD", line(one), 0, "", ""},
		{"no line", "", 0, "SKIP", ""},
		{"a deletion alone", line(zeros), 0, "SKIP", ""},
		{"a deletion and another tree", line(zeros) + line(l.base), 1, "", "pushed-tree"},
		{"HEAD's tree and another", line(one) + line(l.base), 1, "", "pushed-tree"},
		{"an object that is not here", line(strings.Repeat("1", 40)), 2, "", ""},
		{"not git's line", "x\n", 2, "", ""},
	} {
		if r := run(c.in); r.Exit != c.exit || r.Status != c.status || r.Values["outcome"] != c.value {
			t.Errorf("%s: %+v", c.name, r)
		}
	}
	put(t, w, "left", "x\n")
	if r := run(line(one)); r.Exit != 1 || r.Values["outcome"] != "dirty-tree" {
		t.Errorf("a file that is in no commit: %+v", r)
	}
	os.Remove(w.Root + "/left")
	// Alone, it refuses an input that may never end; the file beside it is read.
	ends, err := syscall.Socketpair(syscall.AF_UNIX, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	socket, other := os.NewFile(uintptr(ends[0]), "socket"), os.NewFile(uintptr(ends[1]), "other")
	other.Close()
	defer socket.Close()
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer null.Close()
	held, ended := w, w
	held.Stdin, ended.Stdin = socket, null
	if r := ClaimPushedTree(held, nil); r.Exit != 2 || !strings.Contains(l.c.Stderr(), "was not read") {
		t.Errorf("a socket: %+v", r)
	}
	if r := ClaimPushedTree(ended, nil); r.Exit != 0 || r.Status != "SKIP" {
		t.Errorf("the null device: %+v", r)
	}
	// The one word `check` runs both rules, each with git's lines.
	l.c.SetStdin([]byte(line(l.base)))
	base.RunProgram(w, "ai-dlc-release", []string{"check"})
	if out := l.c.Stdout() + l.c.Stderr(); !strings.Contains(out, "pushed-tree: refs/heads/x:") || !strings.Contains(out, ClaimVerb+": PASS") {
		t.Errorf("the group: %s", out)
	}
}

// What a citation quotes is looked for in the release's file; a file that is no text holds nothing.
func TestClaimCitedFile(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	cited := BacklogCiteTokens("Fix sites: `core/tool.txt:2` \"the phrase\"")[0]
	for text, want := range map[string]bool{"a\nthe phrase\n": true, "the phrase\na\n": false, "a\nthe phrase\n\x00": false, "a\nthe phrase \xff\n": false} {
		sha := l.commit(l.base, "x\n", map[string]string{"core/tool.txt": text})
		if ok, err := claimResolver(&commitFiles{leadRepo: leadRepo{l.w, l.w.Root}}, sha)(cited); ok != want || err != nil {
			t.Errorf("%q: %v %v, want %v", text, ok, err, want)
		}
	}
}

// A git attribute that hides a ledger's lines from a diff hides nothing from the stamp or from the claim.
func TestClaimAndStampUnderAttributes(t *testing.T) {
	t.Parallel()
	for _, attribute := range []string{"-diff", "diff=blank"} {
		l := newLeadLab(t)
		l.git("config", "diff.blank.textconv", "true")
		put(t, l.w, ".git/info/attributes", "*"+backlogMD+" "+attribute+"\n")
		id := "PC-S" + "12-OLD"
		a, b := l.member("First", "one text", "more", nil), l.member("Second", "two text", "see "+id, nil)
		l.want(LeadStamp, 1, "S13", "--version", "1.6.0", "--branch", "r", a, b)
		stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", "--not-discharged", id, a, b).Values["stamp"]
		message := l.git("log", "-1", "--format=%B", stamp)
		if !strings.Contains(message, "\nMembers (commit, subject):\n") {
			t.Errorf("%s: the message names no members:\n%s", attribute, message)
		}
		if got, r := l.claimed(l.at(stamp), "--range", l.base+"..HEAD"); got != "" || r.Values["arm_g"] != claimJudged {
			t.Errorf("%s: %q %q, want a bundle that was compared", attribute, got, r.Values["arm_g"])
		}
		files := map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(stamp, leadChangelogPath), leadBacklogPath: strings.Replace(l.file(stamp, leadBacklogPath), "\nmore\n", "\n", 1)}
		if got, _ := l.claimed(l.at(l.commit(l.base, message+"\n", files)), "--range", l.base+"..HEAD"); got != "G" {
			t.Errorf("%s: a member's line lost: %q, want G", attribute, got)
		}
		// A section the release files itself is told on one line, whatever its title holds.
		before := len(l.c.Stdout())
		if got, _ := l.claimed(l.at(l.commit(l.base, message+"\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(stamp, leadChangelogPath),
			leadBacklogPath: l.file(stamp, leadBacklogPath) + "\n## Mine\u2028forged\n\nz\n", leadArchivePath: l.file(stamp, leadArchivePath)})), "--range", l.base+"..HEAD"); got != "" {
			t.Errorf("%s: a section the release files: %q, want none", attribute, got)
		}
		if said := l.c.Stdout()[before:]; !strings.Contains(said, `Mine\u2028forged`) || strings.Contains(said, "\u2028") {
			t.Errorf("%s: the filed section is told as %q", attribute, said)
		}
		// One member that brings two sections is named too.
		two := l.member("Third", "", "", map[string]string{leadChangelogPath: strings.Replace(leadLabLog, "# Changes\n\n", "# Changes\n\n## ["+leadPH+"]\n\n### Third\n\n- c\n\n### Fourth\n\n- d\n\n", 1)})
		alone := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "s", two).Values["stamp"]
		if message := l.git("log", "-1", "--format=%B", alone); !strings.Contains(message, "\nMembers (commit, subject):\n") {
			t.Errorf("%s: two sections of one member, and the message names no member:\n%s", attribute, message)
		}
	}
}

// Two members that change one line do not merge, whatever way of merging a setting or an attribute names.
func TestLeadStampMergesAsText(t *testing.T) {
	t.Parallel()
	for _, c := range []struct{ setting, attribute, third, outcome string }{
		{"text", "", "a\nb\nc\nd\nTWO\n", ""},
		{"union", "", "TWO\nb\nc\nd\ne\n", "S2"},
		{"text", "merge=union", "TWO\nb\nc\nd\ne\n", "S3"},
		{"text", "merge", "a\nb\nc\nd\nTWO\n", ""},
	} {
		l := newLeadLab(t)
		l.git("config", "merge.default", c.setting)
		if c.attribute != "" {
			put(t, l.w, ".git/info/attributes", "tool.txt "+c.attribute+"\n")
		}
		exit := 0
		if c.outcome != "" {
			exit = 1
		}
		l.want(LeadStamp, exit, c.outcome, "--version", "1.6.0", "--branch", "r",
			l.member("First", "one text", "more", map[string]string{"tool.txt": "ONE\nb\nc\nd\ne\n"}), l.member("Second", "two text", "more", map[string]string{"tool.txt": c.third}))
	}
}

// A way of merging that an attribute named while a member was picked is seen, also when a later member took the
// attribute away. One that is on a file no two sides change refuses nothing.
func TestLeadStampSeesAPassingAttribute(t *testing.T) {
	t.Parallel()
	const attrs = "." + "gitattributes"
	one, two := map[string]string{"tool.txt": "ONE\nb\nc\nd\ne\n"}, map[string]string{"tool.txt": "TWO\nb\nc\nd\ne\n"}
	apart := map[string]string{"tool.txt": "a\nb\nc\nd\nTWO\n"}
	for _, c := range []struct {
		name, attribute string
		second          map[string]string
		outcome         string
	}{
		{"one line, joined by the attribute", "tool.txt merge=union\n", two, "S3"},
		{"two lines, the attribute there all the same", "tool.txt merge=union\n", apart, "S3"},
		{"the attribute on a file one member changes", "alone.txt merge=union\n", apart, ""},
		{"the plain way", "tool.txt merge\n", apart, ""},
	} {
		l := newLeadLab(t)
		l.base = l.commit(l.base, "attributes\n", map[string]string{attrs: c.attribute, "alone.txt": "a\n"})
		l.moveMain(l.base)
		c.second["alone.txt"] = "b\n"
		a, b := l.member("First", "one text", "more", one), l.member("Second", "two text", "more", c.second)
		exit := 0
		if c.outcome != "" {
			exit = 1
		}
		last := l.member("Third", "", "", map[string]string{attrs: leadLabGone})
		before := len(l.c.Stderr())
		l.want(LeadStamp, exit, c.outcome, "--version", "1.6.0", "--branch", "r", a, b, last)
		if said := l.c.Stderr()[before:]; c.outcome != "" && !strings.Contains(said, "  | tool.txt is merged by the attribute merge=union\n") {
			t.Errorf("%s: the refusal reads: %s", c.name, said)
		}
	}
	// A member that takes the attribute away before the others are picked: none of them was merged by it.
	l := newLeadLab(t)
	l.base = l.commit(l.base, "attributes\n", map[string]string{attrs: "tool.txt merge=union\n"})
	l.moveMain(l.base)
	l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", l.member("Third", "", "", map[string]string{attrs: leadLabGone}),
		l.member("First", "one text", "more", map[string]string{"tool.txt": "ONE\nb\nc\nd\ne\n"}), l.member("Second", "two text", "more", map[string]string{"tool.txt": "a\nb\nc\nd\nTWO\n"}))
	// The attribute comes or goes with a member itself. git goes by what was there before that member's pick.
	for _, c := range []struct {
		name, base, first, second string // the attributes file: "" as it was, leadLabGone taken out
		line                      string
		exit                      int
		outcome                   string
	}{
		{"the second takes it away", "tool.txt merge=union\n", "", leadLabGone, "TWO\nb\nc\nd\ne\n", 1, "S3"},
		{"the first brings it", "", "tool.txt merge=union\n", "", "TWO\nb\nc\nd\ne\n", 1, "S3"},
		{"the second brings it, one line", "", "", "tool.txt merge=union\n", "TWO\nb\nc\nd\ne\n", 1, "S2"},
		{"the second brings it, two lines", "", "", "tool.txt merge=union\n", "a\nb\nc\nd\nTWO\n", 0, ""},
	} {
		l := newLeadLab(t)
		l.git("config", "merge.renormalize", "true") // under it git would go by what the member brings
		if c.base != "" {
			l.base = l.commit(l.base, "attributes\n", map[string]string{attrs: c.base})
			l.moveMain(l.base)
		}
		files := []map[string]string{{"tool.txt": one["tool.txt"]}, {"tool.txt": c.line}}
		for i, text := range []string{c.first, c.second} {
			if text != "" {
				files[i][attrs] = text
			}
		}
		if r := LeadStamp(l.w, []string{"--version", "1.6.0", "--branch", "r", l.member("First", "one text", "more", files[0]), l.member("Second", "two text", "more", files[1])}); r.Exit != c.exit || r.Values["outcome"] != c.outcome {
			t.Errorf("%s: exit %d outcome %q, want %d %q\n%s", c.name, r.Exit, r.Values["outcome"], c.exit, c.outcome, l.c.Stderr())
		}
	}
}

// Two members' edits of one line that meet under the name a third gave the file are seen by the attribute of that
// name, and a file one member renames and another renames or removes is a conflict, whatever git's settings say.
func TestLeadStampAcrossARename(t *testing.T) {
	t.Parallel()
	text := func(line string) string {
		return strings.Repeat("above\n", 9) + line + "\n" + strings.Repeat("below\n", 9)
	}
	was, two := text("ten"), text("TWO")
	for _, c := range []struct {
		name string
		a, b map[string]string
	}{
		{"two names", map[string]string{"d/big.txt": leadLabGone, "one.txt": was}, map[string]string{"d/big.txt": leadLabGone, "two.txt": two}},
		{"removed, then renamed", map[string]string{"d/big.txt": leadLabGone}, map[string]string{"d/big.txt": leadLabGone, "two.txt": two}},
		{"two files removed, then renamed", map[string]string{"d/big.txt": leadLabGone, "d/k.txt": leadLabGone}, map[string]string{"d/big.txt": leadLabGone, "two.txt": two, "d/k.txt": leadLabGone, "three.txt": two + "k\n"}},
		{"renamed, then removed", map[string]string{"d/big.txt": leadLabGone, "two.txt": two}, map[string]string{"d/big.txt": leadLabGone}},
		{"its directory renamed, then a file added", map[string]string{"d/big.txt": leadLabGone, "e/big.txt": was, "d/k.txt": leadLabGone, "e/k.txt": was + "k\n"}, map[string]string{"d/new.txt": "new\n"}},
	} {
		l := newLeadLab(t)
		l.git("config", "merge.renames", "false")
		l.git("config", "merge.directoryRenames", "false")
		l.git("config", "merge.renameLimit", "1")
		l.base = l.commit(l.base, "big\n", map[string]string{"d/big.txt": was, "d/k.txt": was + "k\n"})
		l.moveMain(l.base)
		if r := LeadStamp(l.w, []string{"--branch", "r", l.commit(l.base, "a\n", c.a), l.commit(l.base, "b\n", c.b)}); r.Exit != 1 || r.Values["outcome"] != "S2" {
			t.Errorf("%s: exit %d %q, want 1 S2", c.name, r.Exit, r.Values["outcome"])
		}
	}
	l := newLeadLab(t)
	l.base = l.commit(l.base, "big\n", map[string]string{"big.txt": text("ten")})
	l.moveMain(l.base)
	moves := l.member("First", "one text", "more", map[string]string{"big.txt": leadLabGone, "moved.txt": text("ten")})
	edits := l.commit(moves, leadPH+": Third\n", map[string]string{"moved.txt": text("ONE"), "." + "gitattributes": "moved.txt merge=union\n"})
	l.want(LeadStamp, 1, "S3", "--version", "1.6.0", "--branch", "r", moves, edits, l.member("Second", "two text", "more", map[string]string{"big.txt": text("TWO")}))
	l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", moves, edits)
}

// The claim judges the commit a push sends, not what a replace ref shows for it, and finds an old heading
// in the changelog's own bytes.
func TestClaimReadsTheCommitItself(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	good, bad := l.release(l.base, "1.6.0", "1.6.0: one\n"), l.release(l.base, "1.6.0", "1.7.0: one\n")
	w := l.at(bad)
	l.git("replace", bad, good)
	if got, _ := l.claimed(w, "--range", l.base+"..HEAD"); got != "A" {
		t.Errorf("a commit with a replace ref: %q, want A", got)
	}
	// The subject and the heading are right and the version file is not: only the file's own bytes show it.
	bad = l.commit(good, "1.6.0: one\n", map[string]string{leadVersionPath: "1.5.9\n"})
	w = l.at(bad)
	l.git("replace", bad, good)
	if shown := l.file(bad, leadVersionPath); shown != "1.6.0\n" {
		t.Fatalf("the replace ref is not in force: git shows %q", shown)
	}
	if got, _ := l.claimed(w, "--commit", bad); got != "A B" {
		t.Errorf("a version file behind a replace ref: %q, want A B", got)
	}
	// A grafts file that gives the tip another parent hides no commit of the range.
	l.git("replace", "-d", bad)
	tip := l.commit(bad, "docs: x\n", map[string]string{"z": "z\n"})
	l.git("config", "advice.graftFileDeprecated", "false")
	put(t, l.w, ".git/info/grafts", tip+" "+l.base+"\n")
	if n := l.git("rev-list", "--count", l.base+".."+tip); n != "1" {
		t.Fatalf("the grafts file is not in force: git counts %s", n)
	}
	if _, r := l.claimed(l.at(tip), "--range", l.base+"..HEAD"); r.Exit != 1 || r.Values["checked"] != "3" {
		t.Errorf("a range behind a grafts file: exit %d, %s commit(s) judged, want 1 and 3", r.Exit, r.Values["checked"])
	}
	l = newLeadLab(t)
	l.git("config", "diff.blank.textconv", "true")
	put(t, l.w, ".git/info/attributes", "*"+backlogMD+" diff=blank\n")
	lost := l.commit(l.base, "a\n", map[string]string{leadChangelogPath: "# Changes\n\n## [1.5.0] - x\n"})
	back := l.commit(lost, "1.6.0: put back\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: strings.Replace(leadLabLog, "# Changes\n\n", "# Changes\n\n## [1.6.0] - d\n\n", 1)})
	if got, r := l.claimed(l.at(back), "--range", lost+"..HEAD"); got != "" || r.Exit != 0 {
		t.Errorf("an old heading put back, under a textconv: %q %+v", got, r)
	}
}

// Another process moves origin's main or HEAD once the claim has read them: the rules judge the commits that were
// read first.
func TestClaimReadsEachNameOnce(t *testing.T) {
	t.Parallel()
	l := newLeadLab(t)
	local := l.commit(l.base, "kept local\n", map[string]string{"l": "l\n"})
	l.git("branch", "main", local)
	mark := strings.Repeat("<", 7) + " a\n" + strings.Repeat(">", 7) + " b\n"
	for _, c := range []struct {
		name, tip, want string
		word            string // the git command after which the name moves
		move            func(w base.World)
	}{
		{"origin's main", l.release(local, "1.6.0", "1.6.0: one\n"), "D", "for-each-ref",
			func(base.World) { l.git("update-ref", claimOriginMain, local) }},
		{"HEAD", l.commit(l.base, "x\n", map[string]string{"f": mark}), "E", "rev-parse",
			func(w base.World) {
				if out := base.Git(l.w, w.Root, "checkout", "-q", "--detach", l.base); out.Exit != 0 {
					t.Fatalf("%s", out.Stderr)
				}
			}},
	} {
		l.git("update-ref", claimOriginMain, l.base)
		w := l.at(c.tip)
		if got, r := l.claimed(w); got != c.want {
			t.Fatalf("%s, nothing moved: %q, want %q: %+v", c.name, got, c.want, r)
		}
		run, moved := w.Run, false
		w.Run = func(cmd base.Cmd) base.Out {
			out := run(cmd)
			said := strings.Join(cmd.Argv, " ")
			if !moved && strings.Contains(said, c.word) && (strings.Contains(said, claimOriginMain) || strings.Contains(said, "HEAD^{commit}")) {
				moved = true
				c.move(w)
			}
			return out
		}
		if got, r := l.claimed(w); got != c.want || !moved {
			t.Errorf("%s moved (%v): %q, want %q: %+v", c.name, moved, got, c.want, r)
		}
	}
}
