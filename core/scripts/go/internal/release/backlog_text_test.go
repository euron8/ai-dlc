package release

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The tree the anchor cases read: a tracked path and its text.
var backlogTextAnchorTree = map[string]string{
	"core/a.txt":   "# header words\nanchor_word one\nother_word two\n",
	"core/b.txt":   "first\nsecond_word\n",
	"scripts/c.py": "#!/usr/bin/env interp\nbody_word\n",
}

// backlogTextAnchorCases are receipts and what rule R10 answers: the path read with no anchor, "" for none.
var backlogTextAnchorCases = []struct {
	name, receipt, unanchored string
	tracked                   bool
}{
	{"grep alone", `grep -q bad core/a.txt`, "core/a.txt", true},
	{"inverted grep alone", `! grep -q bad core/a.txt`, "core/a.txt", true},
	{"anchored grep", `grep -q anchor_word core/a.txt || exit 9; ! grep -q bad core/a.txt`, "", true},
	{"anchor on another path", `grep -q anchor_word core/b.txt || exit 9; ! grep -q bad core/a.txt`, "core/a.txt", true},
	{"anchor after the read", `! grep -q bad core/a.txt; grep -q anchor_word core/a.txt || exit 9`, "core/a.txt", true},
	{"exit 99", `grep -q anchor_word core/a.txt || exit 99; grep bad core/a.txt`, "core/a.txt", true},
	{"exit 1", `grep -q anchor_word core/a.txt || exit 1; grep bad core/a.txt`, "core/a.txt", true},
	{"existence is no anchor", `[ -f core/a.txt ] || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"short pattern", `grep -q abc core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"four characters", `grep -q abcd core/a.txt || exit 9; grep bad core/a.txt`, "", true},
	{"class name is no word", `grep -q '^[[:blank:]]*x' core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"accented letters are no word", `grep -q 'éèàü' core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"text of the first line", `grep -q '^# header' core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"interpreter line", `grep -q '^#!/usr/bin/other' scripts/c.py || exit 9; grep bad scripts/c.py`, "scripts/c.py", true},
	{"grep -v is no anchor", `grep -qv anchor_word core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"grep -L is no anchor", `grep -qL anchor_word core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"loud grep is no anchor", `grep anchor_word core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"group with exit 9", `grep -q anchor_word core/a.txt || { echo gone; exit 9; }; grep bad core/a.txt`, "", true},
	{"group with no exit 9", `grep -q anchor_word core/a.txt || { echo gone; }; exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"group with a conditional exit 9", `grep -q anchor_word core/a.txt || { false && exit 9; }; grep bad core/a.txt`, "core/a.txt", true},
	{"exit 9 in a subshell", `grep -q anchor_word core/a.txt || (exit 9); grep bad core/a.txt`, "core/a.txt", true},
	{"exit 9 in the background", `grep -q anchor_word core/a.txt || exit 9 & grep bad core/a.txt`, "core/a.txt", true},
	{"anchor in a subshell", `(grep -q anchor_word core/a.txt || exit 9); grep bad core/a.txt`, "core/a.txt", true},
	{"if then exit 9", `if ! grep -q anchor_word core/a.txt; then exit 9; fi; grep bad core/a.txt`, "", true},
	{"if then exit 1", `if ! grep -q anchor_word core/a.txt; then exit 1; fi; grep bad core/a.txt`, "core/a.txt", true},
	{"chain ending in exit 9", `[ -f core/a.txt ] && grep -q anchor_word core/a.txt && true || exit 9; grep bad core/a.txt`, "", true},
	{"right side of an or", `true || grep -q anchor_word core/a.txt || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"capture not empty", `s="$(sed -n '/anchor_word/p' core/a.txt)"; [ -n "$s" ] || exit 9; echo "$s"`, "", true},
	{"capture never tested", `s="$(sed -n '/anchor_word/p' core/a.txt)"; echo "$s"`, "core/a.txt", true},
	{"count above zero", `n=$(grep -c anchor_word core/a.txt); [ "$n" -gt 0 ] || exit 9`, "", true},
	{"count of one or more", `n=$(grep -c anchor_word core/a.txt); [ "$n" -ge 1 ] || exit 9`, "", true},
	{"count of zero or more", `n=$(grep -c anchor_word core/a.txt); [ "$n" -ge 0 ] || exit 9`, "core/a.txt", true},
	{"count with zeros in front", `n=$(grep -c anchor_word core/a.txt); [ "$n" -ge 00 ] || exit 9`, "core/a.txt", true},
	{"count in place", `[ "$(grep -c anchor_word core/a.txt)" -gt 0 ] || exit 9; grep bad core/a.txt`, "", true},
	{"read piped to grep dot", `awk '/anchor_word/' core/a.txt | grep -q . || exit 9; grep bad core/a.txt`, "", true},
	{"read piped to loud grep", `awk '/anchor_word/' core/a.txt | grep . || exit 9; grep bad core/a.txt`, "core/a.txt", true},
	{"rewrite compared", `sed 's/anchor_word/x/' core/a.txt > "$T"; cmp -s core/a.txt "$T" && exit 9; grep bad core/a.txt`, "", true},
	{"rewrite not compared", `sed 's/anchor_word/x/' core/a.txt > "$T"; grep bad core/a.txt`, "core/a.txt", true},
	{"grep over a capture", `c="$(grep -v '^#' core/a.txt)"; grep -q anchor_word <<<"$c" || exit 9; echo ok`, "", true},
	{"not empty over grep -v", `c="$(grep -v '^#' core/a.txt)"; [ -n "$c" ] || exit 9; echo ok`, "core/a.txt", true},
	{"path in a variable", `F=core/a.txt; grep -q anchor_word "$F" || exit 9; grep bad ./core/a.txt`, "", true},
	{"path in an unknown variable", `grep bad "$F"`, "", false},
	{"redirected input", `awk '/bad/' < core/a.txt`, "core/a.txt", true},
	{"cat", `cat core/a.txt | grep bad`, "core/a.txt", true},
	{"path with a doubled slash", `grep bad core//a.txt`, "core/a.txt", true},
	{"path with dots inside", `grep bad core/./a.txt`, "core/a.txt", true},
	{"untracked path", `grep bad core/none.txt`, "", false},
	{"no-break space in the path", "grep bad core/a.txt\u00a0", "", false},
	{"git grep", `git grep -q bad -- core/a.txt`, "core/a.txt", true},
	{"git grep of an old commit", `git grep -q bad v1 -- core/a.txt`, "", false},
	{"git show HEAD", `git show HEAD` + `:core/a.txt | grep -q bad`, "core/a.txt", true},
	{"git show @", `git show @` + `:core/a.txt | grep -q bad`, "core/a.txt", true},
	{"git show index", `git show :core/a.txt | grep -q bad`, "core/a.txt", true},
	{"git show an old commit", `git show v1` + `:core/a.txt | grep -q bad`, "", false},
	{"read in a substitution", `test "$(grep -c bad core/a.txt)" = 0`, "core/a.txt", true},
	{"quoted text is no command", `echo 'grep bad core/a.txt'`, "", false},
	{"anchor in a comment", `s=$(grep anchor_word core/a.txt); echo x # ; [ -n "$s" ] || exit 9`, "core/a.txt", true},
	{"hash inside a word", `s=$(grep anchor_word core/a.txt); echo x#y; [ -n "$s" ] || exit 9`, "", true},
	{"driver", `bash core/a.txt`, "", false},
	{"empty", ``, "", false},
	{"tab between words", "grep -q\tanchor_word\tcore/a.txt || exit\t9; grep bad core/a.txt", "", true},
	{"carriage return after exit 9", "grep -q anchor_word core/a.txt || exit 9\r", "core/a.txt", true},
	{"curly quotes do not quote", "grep -q “anchor_word core/a.txt” || exit 9; grep bad core/a.txt", "core/a.txt", true},
}

func backlogTextAnchorFirst(path string) (string, bool) {
	t, ok := backlogTextAnchorTree[path]
	return strings.SplitN(t, "\n", 2)[0], ok
}

func backlogTextAnchorTracked() backlogTextTracked {
	var paths []string
	for p := range backlogTextAnchorTree {
		paths = append(paths, p)
	}
	return backlogTextTrack(paths)
}

func TestBacklogTextAnchorRead(t *testing.T) {
	for _, c := range backlogTextAnchorCases {
		a, ok := backlogTextAnchorRead(c.receipt, backlogTextAnchorTracked(), backlogTextAnchorFirst)
		if !ok || a.Unanchored != c.unanchored || a.Tracked != c.tracked {
			t.Errorf("%s: %+v %v, want unanchored %q tracked %v", c.name, a, ok, c.unanchored, c.tracked)
		}
	}
	if _, ok := backlogTextAnchorRead("grep \x01 core/a.txt", backlogTextAnchorTracked(), backlogTextAnchorFirst); ok {
		t.Error("a control byte was read")
	}
	for _, s := range []string{"grep x `ls`", `grep x "$F"`, `case x in x) ;; esac`, `cat <<E`, `echo "open`, `grep -r x core`, `echo ${x`, `echo $(x`} {
		if a, _ := backlogTextAnchorRead(s, backlogTextAnchorTracked(), backlogTextAnchorFirst); !a.Partial {
			t.Errorf("%q reads as fully read", s)
		}
	}
	gone := func(string) (string, bool) { return "", false }
	if a, _ := backlogTextAnchorRead(`grep -q anchor_word core/a.txt || exit 9`, backlogTextAnchorTracked(), gone); a.Unanchored == "" {
		t.Error("a file that cannot be read took an anchor")
	}
}

// backlogTextPartialCases are ledgers at version 1.5.0 and the entries rule R12 names.
var backlogTextPartialCases = []struct {
	name, ledger, want string
	closing            int
}{
	{"manual", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: manual"), "", 0},
	{"manual with a reason", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: manual -- why"), "", 0},
	{"manual and a full stop", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: manual."), "", 0},
	{"manual and a carriage return", pre + entry("1", "**PARTIAL (v1.5.0).** half\r\nverify: manual\r"), "", 0},
	{"manual after a tab", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify:\tmanual"), "", 0},
	{"manual after a no-break space", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify:\u00a0manual"), "BL-1", 0},
	{"longer word", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: manually"), "BL-1", 0},
	{"capital", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: Manual"), "BL-1", 0},
	{"sh", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: sh true") + entry("2", "verify: sh true"), "BL-1", 0},
	{"has", pre + entry("1", "**PARTIAL (v1.5.0).** half\nverify: has VERSION \"1.5\""), "BL-1", 0},
	{"no receipt", pre + entry("1", "**PARTIAL (v1.5.0).** half"), "BL-1", 0},
	{"partial with no version", pre + entry("1", "**PARTIAL.** half\nverify: sh true"), "BL-1", 0},
	{"partial in lower case", pre + entry("1", "**Partial (v1.5.0).** half\nverify: sh true"), "", 0},
	{"partial mid-line", pre + entry("1", "it is **PARTIAL (v1.5.0).**\nverify: sh true"), "", 0},
	{"partial after a break", pre + entry("1", "<br>**PARTIAL (v1.5.0).**\nverify: sh true"), "BL-1", 0},
	{"partial in a fence", pre + entry("1", "```\n**PARTIAL (v1.5.0).**\n```\nverify: sh true"), "", 0},
	{"partial in a section after the entry", pre + entry("1", "verify: sh true") + "## Notes\n**PARTIAL (v1.5.0).**\n", "BL-1", 0},
	{"closing at the tree's version", pre + entry("1", "**LANDED (v1.5.0).**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "", 1},
	{"closing above the tree's version", pre + entry("1", "**PARTIAL (v1.4.0).**\nverify: sh true\n**LANDED (v1.10.0).**"), "", 1},
	{"landed below the tree's version", pre + entry("1", "**LANDED (v1.4.9).**\n**PARTIAL (v1.5.0).**\nverify: sh true"), "BL-1", 0},
	{"landed with a sha", pre + entry("1", "**LANDED (v1.6.0, verified abcdef1).**\n**PARTIAL (v1.5.0).**\nverify: sh true"), "BL-1", 0},
	{"landed placeholder", pre + entry("1", "**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.5.0).**\nverify: sh true"), "", 1},
	{"closing line in a fence", pre + entry("1", "```\n**LANDED (v1.6.0).**\n```\n**PARTIAL (v1.5.0).**\nverify: sh true"), "BL-1", 0},
	{"closing line in a section", pre + entry("1", "**PARTIAL (v1.5.0).**\nverify: sh true") + "## Notes\n**LANDED (v1.6.0).**\n", "BL-1", 0},
	{"fenced manual before sh", pre + entry("1", "**PARTIAL (v1.5.0).**\n```\nverify: manual\n```\nverify: sh true"), "BL-1", 0},
	{"fenced sh before manual", pre + entry("1", "**PARTIAL (v1.5.0).**\n```\nverify: sh true\n```\nverify: manual"), "BL-1", 0},
	{"placeholder, then a number", pre + entry("1", "**LANDED (v"+backlogPlaceholder+").**\n**LANDED (v1.4.9).**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"number, then a placeholder", pre + entry("1", "**LANDED (v1.4.9).**\n**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"placeholder and more, then a placeholder", pre + entry("1", "**LANDED (v"+backlogPlaceholder+"; batch 1).**\n**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"word for a version, then a placeholder", pre + entry("1", "**LANDED (vnext).**\n**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"placeholder, and a number in a section", pre + entry("1", "**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true") + "## Notes\n**LANDED (v1.6.0).**\n", "BL-1", 0},
	{"placeholder after a break", pre + entry("1", "<br>**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"placeholder below a fence that the entry's heading ends", pre + entry("0", "```\nopen") + entry("1", "**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"placeholder in a fence, then a placeholder and more", pre + entry("1", "```\n**LANDED (v"+backlogPlaceholder+").**\n```\n**LANDED (v"+backlogPlaceholder+"; x).**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "BL-1", 0},
	{"two placeholders", pre + entry("1", "**LANDED (v"+backlogPlaceholder+").**\n**LANDED (v"+backlogPlaceholder+").**\n**PARTIAL (v1.4.0).**\nverify: sh true"), "", 1},
}

func backlogTextLabels(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, f.Text[:strings.IndexByte(f.Text, ' ')])
	}
	return strings.Join(out, " ")
}

func TestBacklogTextPartials(t *testing.T) {
	for _, c := range backlogTextPartialCases {
		got, _, closing := backlogTextPartials(backlogTextSpans(backlogParse([]byte(c.ledger), "1.5.0")), "1.5.0", "L")
		if backlogTextLabels(got) != c.want || closing != c.closing {
			t.Errorf("%s: %+v, %d closing, want %q, %d closing", c.name, got, closing, c.want, c.closing)
		}
	}
}

// backlogTextLandedCases are ledgers and the entries rule R14 names.
var backlogTextLandedCases = []struct{ name, ledger, want string }{
	{"no close line", pre + entry("1", "verify: manual"), ""},
	{"version", pre + entry("1", "**LANDED (v1.5.0).** text"), ""},
	{"placeholder", pre + entry("1", "**LANDED (v"+backlogPlaceholder+").** (batch 1)"), ""},
	{"after a break", pre + entry("1", "<br>**LANDED (v1.5.0).**"), ""},
	{"sha", pre + entry("1", "**LANDED (v1.5.0, verified abcdef1).**"), ""},
	{"sha and carriage return", pre + entry("1", "**LANDED (v1.5.0).**\r"), ""},
	{"sha of six", pre + entry("1", "**LANDED (v1.5.0, verified abcdef).**"), "BL-1"},
	{"sha ending the line", pre + entry("1", "**LANDED (v1.5.0, verified abcdef1"), "BL-1"},
	{"sha in capitals", pre + entry("1", "**LANDED (v1.5.0, verified ABCDEF1).**"), "BL-1"},
	{"date for a sha", pre + entry("1", "**LANDED (v1.5.0, verified 2026-01-02).**"), "BL-1"},
	{"placeholder and more", pre + entry("1", "**LANDED (v"+backlogPlaceholder+"; batch 1).**"), "BL-1"},
	{"no full stop", pre + entry("1", "**LANDED (v1.5.0)**"), "BL-1"},
	{"no-break space", pre + entry("1", "**LANDED (v1.5.0,\u00a0verified abcdef1).**"), "BL-1"},
	{"no-break space before the parenthesis", pre + entry("1", "**LANDED\u00a0(v1.5.0; x).**"), ""},
	{"full-width stop", pre + entry("1", "**LANDED (v1.5.0)\uff0e**"), "BL-1"},
	{"word for a version", pre + entry("1", "**LANDED (vnext).**"), "BL-1"},
	{"only the first is read", pre + entry("1", "**LANDED (v1.5.0).**\n**LANDED (v1.4.0; x).**"), ""},
	{"a bad first", pre + entry("1", "**LANDED (v1.4.0; x).**\n**LANDED (v1.5.0).**"), "BL-1"},
	{"bad in a fence", pre + entry("1", "```\n**LANDED (v1.4.0; x).**\n```\n**LANDED (v1.5.0).**"), "BL-1"},
	{"bad after a fence", pre + entry("1", "```\n**LANDED (v1.5.0).**\n```\n**LANDED (v1.4.0; x).**"), "BL-1"},
	{"bad in a section", pre + entry("1", "verify: manual") + "## Notes\n**LANDED (v1.4.0; x).**\n", "BL-1"},
	{"partial form", pre + entry("1", "**PARTIAL (v"+backlogPlaceholder+"; batch 1).**\nverify: manual"), ""},
	{"before any entry", "**LANDED (vnext).**\n" + entry("1", "verify: manual"), ""},
}

func TestBacklogTextLandedLines(t *testing.T) {
	for _, c := range backlogTextLandedCases {
		d := backlogParse([]byte(c.ledger), "1.5.0")
		got, _ := backlogTextLandedLines(d, backlogTextSpans(d), "L")
		if backlogTextLabels(got) != c.want {
			t.Errorf("%s: %+v, want %q", c.name, got, c.want)
		}
	}
}

func TestBacklogTextShas(t *testing.T) {
	doc := "**LANDED (v1.0, verified abcdef1).**\n<br>**LANDED (v1.1, verified abcdef12) x\n**LANDED (v1.1, verified abcdef1).**\n" +
		"**LANDED (v1, verified abcdef).**\n**PARTIAL (v1, verified 1234567).**\nx **LANDED (v1, verified 2345678).**\n" +
		"**LANDED (v1, verified 2026-01-02).**\n**LANDED (v1, verified 3456789\n**LANDED (v1, verified 456789a\u00a0)\n**LANDED (v1,\u00a0verified 56789ab)\n"
	var got []string
	for _, s := range backlogTextShas([]byte(doc)) {
		got = append(got, s.Sha)
	}
	if strings.Join(got, " ") != "abcdef1 abcdef12 3456789 456789a" {
		t.Errorf("shas: %v", got)
	}
	if add := backlogTextAddedShas([]byte(doc), []byte("**LANDED (v0.9, verified abcdef1) old\n"), nil); len(add) != 3 || add[0].Sha != "abcdef12" || add[0].Line != 2 {
		t.Errorf("added: %+v", add)
	}
	// A sha the base held at the end of its line is not held: the same sha with a byte after it is judged.
	if add := backlogTextAddedShas([]byte("**LANDED (v1, verified abcdef1).**\n"), []byte("**LANDED (v1, verified abcdef1\n")); len(add) != 1 {
		t.Errorf("a base line ending at its sha: %+v", add)
	}
	if add := backlogTextAddedShas([]byte("**LANDED (v1, verified abcdef1\n"), []byte("x\n")); len(add) != 1 {
		t.Errorf("an added line ending at its sha: %+v", add)
	}
}

// backlogTextRun opens the ledger of a test tree as a run against the commit base names.
func backlogTextRun(t *testing.T, w base.World, baseRef string) *backlogRun {
	t.Helper()
	l, err := backlogLedgerOpen(w, "")
	if err != nil {
		t.Fatal(err)
	}
	r := &backlogRun{W: w, L: l, Base: baseRef, Head: strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n"), Limits: backlogPushLimits}
	if r.BaseID, _, err = backlogCommit(w, l.Top, baseRef); err != nil {
		t.Fatal(err)
	}
	if out := backlogGit(w, l.Top, "merge-base", baseRef, "HEAD"); out.Exit == 0 {
		r.MergeBase = strings.TrimRight(string(out.Stdout), "\n")
	}
	return r
}

func backlogTextCommit(t *testing.T, w base.World, msg string) string {
	t.Helper()
	git(t, w, "add", "-A")
	git(t, w, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", msg)
	return strings.TrimRight(git(t, w, "rev-parse", "HEAD"), "\n")
}

func backlogTextRuleNames(v backlogVerdict) string {
	var out []string
	for _, f := range v.Findings {
		out = append(out, f.Rule)
	}
	return strings.Join(out, " ")
}

func TestBacklogTextRulesOverATree(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	for p, text := range backlogTextAnchorTree {
		put(t, w, p, text)
	}
	put(t, w, ledgerRel, pre+entry("1", "verify: manual"))
	root := backlogTextCommit(t, w, "root")
	git(t, w, "branch", "trunk")
	git(t, w, "checkout", "-q", "--detach")
	side := backlogTextCommit(t, w, "side")

	// Quiet: an anchored receipt, a sha on the base, one of each good form.
	put(t, w, ledgerRel, pre+
		entry("1", "verify: sh grep -q anchor_word core/a.txt || exit 9; ! grep -q bad core/a.txt")+
		entry("2", "**PARTIAL (v1.5.0).**\nverify: manual")+
		entry("3", "**LANDED (v1.5.0, verified "+root[:9]+").**\nverify: manual"))
	backlogTextCommit(t, w, "good")
	v := backlogTextRules(backlogTextRun(t, w, "trunk"))
	if v.Err != nil || len(v.Findings) != 0 || len(v.Notes) != 4 {
		t.Fatalf("quiet tree: %+v", v)
	}

	bad := pre +
		entry("1", "verify: sh ! grep -q bad core/a.txt") +
		entry("2", "**PARTIAL (v1.5.0).**\nverify: sh true") +
		entry("3", "**LANDED (v1.5.0; x).**\nverify: manual") +
		entry("4", "**LANDED (v1.5.0, verified "+side[:9]+").**\nverify: manual") +
		entry("5", "**LANDED (v1.5.0, verified 0123456).**\nverify: manual")
	put(t, w, ledgerRel, bad)
	put(t, w, archiveRel, entry("6", "**LANDED (v1.5.0, verified "+side+").**\nverify: manual"))
	backlogTextCommit(t, w, "bad")
	r := backlogTextRun(t, w, "trunk")
	v = backlogTextRules(r)
	if v.Err != nil || backlogTextRuleNames(v) != "R12 R14 R10 R11 R11 R11" {
		t.Fatalf("bad tree: %v %+v", v.Err, v)
	}
	for _, f := range v.Findings {
		want := r.L.Path
		if strings.Contains(f.Text, side) {
			want = filepath.Join(r.L.Dir, "backlog.archive"+backlogMD)
		}
		if f.Path != want || f.Line < 1 {
			t.Errorf("%s names %s:%d, want a line of %s", f.Rule, f.Path, f.Line, want)
		}
	}
	if !strings.Contains(v.Findings[3].Text, "is not on trunk") || !strings.Contains(v.Findings[4].Text, "does not name a commit") {
		t.Errorf("R11: %+v", v.Findings[3:])
	}

	// R10's ceiling: at it, a note; one over, every finding.
	r.Limits.Unanchored = 1
	if v = backlogTextRules(r); strings.Contains(backlogTextRuleNames(v), "R10") {
		t.Errorf("at the ceiling: %+v", v.Findings)
	}
	r.Limits.Unanchored = 0

	// Started by a receipt: the text rules judge, the added shas are left to the outer run.
	r.Reentered = true
	if v = backlogTextRules(r); v.Err != nil || backlogTextRuleNames(v) != "R12 R14 R10" {
		t.Errorf("re-entered: %v %s", v.Err, backlogTextRuleNames(v))
	}
	r.Reentered = false

	// A sha that only moved to the archive is not added.
	git(t, w, "branch", "-f", "trunk", root)
	git(t, w, "checkout", "-q", "-B", "work", root)
	put(t, w, ledgerRel, pre+entry("1", "verify: manual")+entry("4", "**LANDED (v1.5.0, verified "+side[:9]+").**\nverify: manual"))
	backlogTextCommit(t, w, "old base")
	git(t, w, "branch", "-f", "trunk")
	put(t, w, ledgerRel, pre+entry("1", "verify: manual"))
	put(t, w, archiveRel, entry("4", "<br>**LANDED (v1.5.0, verified "+side[:9]+").**\nverify: manual"))
	backlogTextCommit(t, w, "rotated")
	if v = backlogTextRules(backlogTextRun(t, w, "trunk")); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("a moved sha: %+v", v)
	}
}

func TestBacklogTextRulesCannotJudge(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	put(t, w, ledgerRel, pre+entry("1", "**PARTIAL (v1.5.0).**\nverify: sh true"))
	r := backlogTextRun(t, w, "no-such-ref")
	// Not committed yet and no base: an error, and what could be read is still judged.
	if v := backlogTextRules(r); v.Err == nil || !strings.Contains(v.Err.Error(), "R11: the base ref") || backlogTextRuleNames(v) != "R12" {
		t.Errorf("no base: %+v", v)
	}
	if v := backlogCiteRule(r); v.Err == nil {
		t.Errorf("no base: %+v", v)
	}
	r = backlogTextRun(t, w, "HEAD")
	if v := backlogTextRules(r); v.Err == nil || !strings.Contains(v.Err.Error(), "not in the commit") {
		t.Errorf("a ledger that is not committed: %+v", v)
	}
	put(t, w, ledgerRel, "# Backlog\n\nno entries\n")
	backlogTextCommit(t, w, "empty")
	r = backlogTextRun(t, w, "HEAD")
	if backlogTextRules(r).Err == nil || backlogCiteRule(r).Err == nil {
		t.Error("a ledger with no entry and no marker was judged")
	}
	put(t, w, ledgerRel, "# Backlog\n\n"+BacklogEmptyMarker+"\n")
	backlogTextCommit(t, w, "declared empty")
	r = backlogTextRun(t, w, "HEAD")
	if v := backlogTextRules(r); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("declared empty: %+v", v)
	}
	if v := backlogCiteRule(r); v.Err != nil || len(v.Findings) != 0 {
		t.Errorf("declared empty: %+v", v)
	}
	// An archive that is a directory cannot be read.
	if err := os.MkdirAll(filepath.Join(w.Root, archiveRel), 0o755); err != nil {
		t.Fatal(err)
	}
	if v := backlogCiteRule(r); v.Err == nil {
		t.Errorf("an archive that cannot be read: %+v", v)
	}
}
