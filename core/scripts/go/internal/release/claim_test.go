package release

import (
	"os"
	"slices"
	"strings"
	"syscall"
	"testing"

	"ai-dlc/internal/base"
)

// at is the desk's World standing in its linked worktree checked out at a commit. There is one such worktree: an earlier
// World of at then stands at this commit too.
func (l *leadLab) at(sha string) base.World {
	l.t.Helper()
	l.move(sha)
	w := l.w
	w.Root, w.Cwd = l.tree, l.tree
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
	l := newLeadLabLinked(t, nil)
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
		// A row names its commit and no worktree is made for it; but the arm E reads the files of HEAD, whatever is named.
		w := l.w
		if c.want == "E" || c.name == "half a conflict" {
			w = l.at(c.tip)
		}
		args := []string{c.args[0], strings.Replace(c.args[1], "HEAD", c.tip, 1)}
		got, r := l.claimed(w, args...)
		exit := 0
		if c.want != "" {
			exit = 1
		}
		if got != c.want || r.Exit != exit {
			t.Errorf("%s: %q exit %d, want %q\n%v", c.name, got, r.Exit, c.want, r.Findings)
		}
	}
	// A changelog or a version file that is no text is not judged, at the tip and at the base of a range. What is no text is
	// one question; where it is asked is the rows'.
	for text, want := range map[string]bool{"1.6.0\n": true, "1.6.0\x00\n": false, "1.6.0\xff\n": false} {
		if err := leadTextJudge([]byte(text), one, leadVersionPath); (err == nil) != want {
			t.Errorf("%q is text: %v", text, err)
		}
	}
	versions, log := "1.6.0\n", l.file(one, leadChangelogPath)
	for path, text := range map[string]string{leadChangelogPath: log + "- a\x00\n", leadVersionPath: "1.6.0\x00\n"} {
		tip := l.commit(l.base, "1.6.0: one\n", map[string]string{leadVersionPath: versions, leadChangelogPath: log, path: text})
		merge := l.git("commit-tree", "-p", l.base, "-p", one, "-m", "m", tip+"^{tree}")
		next := l.commit(tip, "plain\n", map[string]string{leadVersionPath: versions, leadChangelogPath: log})
		other := 2 // a merge is not judged and the tip gives the range its changelog alone, and a base's version file is not read
		if path == leadVersionPath {
			other = 0
		}
		for _, c := range []struct {
			name, flag, subject string
			exit                int
		}{
			{"the commit", "--commit", tip, 2},
			{"a merge at the tip", "--range", l.base + ".." + merge, other},
			{"between the ends", "--range", l.base + ".." + next, 2},
			{"the base", "--range", tip + ".." + next, other},
		} {
			if _, r := l.claimed(l.w, c.flag, c.subject); r.Exit != c.exit {
				t.Errorf("%s holds a NUL, %s: %+v, want Exit %d", path, c.name, r, c.exit)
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
	l := newLeadLabLinked(t, nil)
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
		got, r := l.claimed(l.w, "--range", l.base+".."+l.commit(l.base, c.message, c.files))
		if got != c.want || r.Values["arm_g"] != c.arm {
			t.Errorf("%s: %q %q, want %q %q: %v", c.name, got, r.Values["arm_g"], c.want, c.arm, r.Findings)
		}
	}
	// A ledger of a bundle that is no text is not compared. TestClaimOnCommits holds what is no text.
	for _, path := range []string{leadBacklogPath, leadArchivePath} {
		odd := map[string]string{leadArchivePath: l.file(stamp, leadArchivePath)}
		for k, v := range files {
			odd[k] = v
		}
		odd[path] += "\x00\n"
		if _, r := l.claimed(l.w, "--range", l.base+".."+l.commit(l.base, "1.6.0: x\n"+members, odd)); r.Exit != 2 {
			t.Errorf("%s with a NUL: %+v, want Exit 2", path, r)
		}
	}
}

func TestClaimPushedTree(t *testing.T) {
	t.Parallel()
	l := newLeadLabLinked(t, nil)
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
		// One member that brings two sections is named, as several members are: only the count of the sections says it.
		one := l.member("First", "one text", "more\nsee "+id, map[string]string{leadChangelogPath: strings.Replace(leadLabLog, "# Changes\n\n", "# Changes\n\n## ["+leadPH+"]\n\n### First\n\n- c\n\n### Fourth\n\n- d\n\n", 1)})
		l.want(LeadStamp, 1, "S13", "--version", "1.6.0", "--branch", "r", one)
		stamp := l.want(LeadStamp, 0, "", "--version", "1.6.0", "--branch", "r", "--not-discharged", id, one).Values["stamp"]
		message := l.git("log", "-1", "--format=%B", stamp)
		if !strings.Contains(message, "\nMembers (commit, subject):\n") {
			t.Errorf("%s: the message names no members:\n%s", attribute, message)
		}
		if got, r := l.claimed(l.w, "--range", l.base+".."+stamp); got != "" || r.Values["arm_g"] != claimJudged {
			t.Errorf("%s: %q %q, want a bundle that was compared", attribute, got, r.Values["arm_g"])
		}
		files := map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(stamp, leadChangelogPath), leadBacklogPath: strings.Replace(l.file(stamp, leadBacklogPath), "\nmore\n", "\n", 1)}
		if got, _ := l.claimed(l.w, "--range", l.base+".."+l.commit(l.base, message+"\n", files)); got != "G" {
			t.Errorf("%s: a member's line lost: %q, want G", attribute, got)
		}
		// A section the release files itself is told on one line, whatever its title holds.
		before := len(l.c.Stdout())
		if got, _ := l.claimed(l.w, "--range", l.base+".."+l.commit(l.base, message+"\n", map[string]string{leadVersionPath: "1.6.0\n", leadChangelogPath: l.file(stamp, leadChangelogPath),
			leadBacklogPath: l.file(stamp, leadBacklogPath) + "\n## Mine\u2028forged\n\nz\n", leadArchivePath: l.file(stamp, leadArchivePath)})); got != "" {
			t.Errorf("%s: a section the release files: %q, want none", attribute, got)
		}
		if said := l.c.Stdout()[before:]; !strings.Contains(said, `Mine\u2028forged`) || strings.Contains(said, "\u2028") {
			t.Errorf("%s: the filed section is told as %q", attribute, said)
		}
	}
}

// Two members that change one line do not merge, whatever way of merging a setting or an attribute names.
func TestLeadStampMergesAsText(t *testing.T) {
	t.Parallel()
	const five = "a\nb\nc\nd\ne\n"
	l := newLeadLab(t)
	l.git("config", "merge.default", "union")
	l.want(LeadStamp, 1, "S2", "--version", "1.6.0", "--branch", "r",
		l.member("First", "one text", "more", map[string]string{"tool.txt": "ONE\nb\nc\nd\ne\n"}), l.member("Second", "two text", "more", map[string]string{"tool.txt": "TWO\nb\nc\nd\ne\n"}))
	// One stamp under both attributes: the way that joins is named, the plain way and a file with no attribute are not.
	put(t, l.w, ".git/info/attributes", "tool.txt merge=union\nplain.txt merge\n")
	l.base = l.commit(l.base, "files\n", map[string]string{"plain.txt": five, "none.txt": five})
	l.moveMain(l.base)
	first, second := "ONE\nb\nc\nd\ne\n", "a\nb\nc\nd\nTWO\n"
	named := l.refusedS3(l.member("First", "one text", "more", map[string]string{"tool.txt": first, "plain.txt": first, "none.txt": first}),
		l.member("Second", "two text", "more", map[string]string{"tool.txt": "TWO\nb\nc\nd\ne\n", "plain.txt": second, "none.txt": second}))
	if named != "tool.txt" {
		t.Errorf("named as merged by an attribute: %q, want tool.txt", named)
	}
}

// refusedS3 is the files, in order, that a stamp of the members refuses as merged by the attribute union.
func (l *leadLab) refusedS3(members ...string) string {
	l.t.Helper()
	before := len(l.c.Stderr())
	l.want(LeadStamp, 1, "S3", append([]string{"--version", "1.6.0", "--branch", "r"}, members...)...)
	var out []string
	for _, line := range strings.Split(l.c.Stderr()[before:], "\n") {
		if what, ok := strings.CutPrefix(line, "  | "); ok {
			path, ok := strings.CutSuffix(what, " is merged by the attribute merge=union")
			if !ok {
				l.t.Errorf("the refusal also says %q", what)
			}
			out = append(out, path)
		}
	}
	return strings.Join(out, " ")
}

// A way of merging that an attribute named while a member was picked is seen, also when a later member took the
// attribute away. One that is on a file no two sides change refuses nothing. git goes by what was there before a
// member's pick, so an attribute that a member brings or takes away counts from the next one on. Each case is a
// directory with a file and an attributes file of its own, and one stamp judges them all.
func TestLeadStampSeesAPassingAttribute(t *testing.T) {
	t.Parallel()
	const attrs, union = "." + "gitattributes", "f merge=union\n"
	const one, two, apart = "ONE\nb\nc\nd\ne\n", "TWO\nb\nc\nd\ne\n", "a\nb\nc\nd\nTWO\n"
	type row struct {
		name                                string
		base, before, first, second, behind string // the attributes file: "" as it was, leadLabGone taken out
		line                                string // the second member's text
		named                               bool
	}
	stamped := func(rows []row) (l *leadLab, members []string) {
		l = newLeadLab(t)
		l.git("config", "merge.renormalize", "true") // under it git would go by what the member brings
		var at [5]map[string]string
		for i := range at {
			at[i] = map[string]string{}
		}
		for _, r := range rows {
			at[0][r.name+"/f"] = "a\nb\nc\nd\ne\n"
			if r.name != "alone" {
				at[2][r.name+"/f"] = one
			}
			at[3][r.name+"/f"] = r.line
			for i, text := range []string{r.base, r.before, r.first, r.second, r.behind} {
				if text != "" {
					at[i][r.name+"/"+attrs] = text
				}
			}
		}
		l.base = l.commit(l.base, "attributes\n", at[0])
		l.moveMain(l.base)
		if len(at[1]) > 0 {
			members = append(members, l.member("Before", "", "", at[1]))
		}
		members = append(members, l.member("First", "one text", "more", at[2]), l.member("Second", "two text", "more", at[3]))
		if len(at[4]) > 0 {
			members = append(members, l.member("Behind", "", "", at[4]))
		}
		return l, members
	}
	rows := []row{
		{"alone", union, "", "", "", leadLabGone, "b\n", false}, // one member changes it
		{"apart", union, "", "", "", leadLabGone, apart, true},  // two lines, the attribute there all the same
		{"away", union, "", "", leadLabGone, "", two, true},
		{"brought", "", "", union, "", "", two, true},
		{"gone", union, leadLabGone, "", "", "", apart, false}, // taken away before the others are picked
		{"joined", union, "", "", "", leadLabGone, two, true},  // one line, joined by the attribute
		{"late", "", "", "", union, "", apart, false},          // the second brings it
		{"plain", "f merge\n", "", "", "", leadLabGone, apart, false},
	}
	var quiet []row
	var want []string
	for _, r := range rows {
		if r.named {
			want = append(want, r.name+"/f")
		} else {
			quiet = append(quiet, r)
		}
	}
	l, members := stamped(rows)
	if got := l.refusedS3(members...); got != strings.Join(want, " ") {
		t.Errorf("refused as merged by the attribute: %q, want %q", got, want)
	}
	// Without the named ones the same stamp passes.
	l, members = stamped(quiet)
	l.want(LeadStamp, 0, "", append([]string{"--version", "1.6.0", "--branch", "r"}, members...)...)
	// The attribute that the second brings does not join the one line it changes.
	l, members = stamped([]row{{"late", "", "", "", union, "", two, false}})
	l.want(LeadStamp, 1, "S2", append([]string{"--version", "1.6.0", "--branch", "r"}, members...)...)
}

// Two members' edits of one line that meet under the name a third gave the file are seen by the attribute of that
// name, and a file one member renames and another renames or removes is a conflict, whatever git's settings say.
func TestLeadStampAcrossARename(t *testing.T) {
	t.Parallel()
	text := func(line string) string {
		return strings.Repeat("above\n", 9) + line + "\n" + strings.Repeat("below\n", 9)
	}
	// Each case is a directory, and one stamp refuses them all. No line of a case is a line of another, so that git pairs
	// no file across them.
	base, a, b, want := map[string]string{}, map[string]string{}, map[string]string{}, []string{}
	for _, c := range []struct {
		name string
		a, b string // what each member does: a file and the text it gives it, "-" for none, "was", "two", or "k" for the second file's
		left string // the files left unmerged
	}{
		{"two-names", "d/big=- one=was", "d/big=- two=two", "d/big one two"},
		{"removed-then-renamed", "d/big=-", "d/big=- two=two", "two"},
		{"two-removed-then-renamed", "d/big=- d/k=-", "d/big=- two=two d/k=- three=k", "three two"},
		{"renamed-then-removed", "d/big=- two=two", "d/big=-", "two"},
		{"directory-renamed-then-a-file-added", "d/big=- e/big=was d/k=- e/k=kwas", "d/new=new", "e/new"},
	} {
		say := func(s string) string { return strings.ReplaceAll(s, "\n", " "+c.name+"\n") }
		texts := map[string]string{"-": leadLabGone, "was": say(text("ten")), "two": say(text("TWO")), "kwas": say(strings.ReplaceAll(text("ten"), "o", "0") + "k\n"),
			"k": say(strings.ReplaceAll(text("TWO"), "o", "0") + "k\n"), "new": "new\n"}
		base[c.name+"/d/big"], base[c.name+"/d/k"] = texts["was"], texts["kwas"]
		for to, does := range map[*map[string]string]string{&a: c.a, &b: c.b} {
			for _, one := range strings.Fields(does) {
				path, what, _ := strings.Cut(one, "=")
				(*to)[c.name+"/"+path] = texts[what]
			}
		}
		for _, p := range strings.Fields(c.left) {
			want = append(want, "  | "+c.name+"/"+p)
		}
	}
	lab := newLeadLab(t)
	lab.git("config", "merge.renames", "false")
	lab.git("config", "merge.directoryRenames", "false")
	lab.git("config", "merge.renameLimit", "1")
	lab.base = lab.commit(lab.base, "big\n", base)
	lab.moveMain(lab.base)
	before := len(lab.c.Stderr())
	lab.want(LeadStamp, 1, "S2", "--branch", "r", lab.commit(lab.base, "a\n", a), lab.commit(lab.base, "b\n", b))
	var left []string
	for _, line := range strings.Split(lab.c.Stderr()[before:], "\n") {
		if strings.HasPrefix(line, "  | ") {
			left = append(left, line)
		}
	}
	slices.Sort(want)
	if strings.Join(left, "\n") != strings.Join(want, "\n") {
		t.Errorf("left unmerged:\n%s\nwant:\n%s", strings.Join(left, "\n"), strings.Join(want, "\n"))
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
	l := newLeadLabLinked(t, nil)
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
	l = newLeadLabLinked(t, nil)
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
	l := newLeadLabLinked(t, nil)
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
