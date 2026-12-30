package release

import (
	"sort"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

var (
	backlogTextCiteLog = backlogTextCiteChangelog
	// The tree the citation cases read, beside the ledger, its archive and the version file.
	backlogTextCiteTree = map[string]string{
		"core/a.txt":       "one\nthe held phrase\nthree  \t four\nfive\n",
		"core/x/same.md":   "same\n",
		"scripts/same.md":  "same\n",
		"core/x/unique.md": "unique line\n",
		"README" + ".md":   "read me\n",
		backlogTextCiteLog: "# Changes\n\n## [1.5.0]\n\n- a noted change\n- see \"only quoted\" here\n",
	}
	backlogTextCiteOld = entry("1", "**PARTIAL (v1.4.0).** core/a.txt:1 \"gone\"\nverify: manual")
)

// backlogTextCiteCases: the live ledger at the base and now, the archive at the base and now, and the codes rule CITE1
// answers, sorted.
var backlogTextCiteCases = []struct {
	name, was, now, archWas, archNow, want string
}{
	{"phrase held", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2 \"held phrase\""), "", "", ""},
	{"phrase in backticks", "", entry("2", "**LANDED (v1.5.0).** `core/a.txt:2` \"held phrase\""), "", "", ""},
	{"phrase on another line", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:1 \"held phrase\""), "", "", "STALE-LINE"},
	{"phrase in another case", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2 \"Held phrase\""), "", "", "STALE-LINE"},
	{"blanks collapse", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:3 \" three four\""), "", "", ""},
	{"no-break space does not", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:3 \"three\u00a0four\""), "", "", "STALE-LINE"},
	{"a phrase of blanks", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:3 \"  \""), "", "", "STALE-LINE"},
	{"range", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:1-2 \"one the held\""), "", "", ""},
	{"range beside it", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:3-4 \"held phrase\""), "", "", "STALE-LINE"},
	{"range backwards", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:3-1 \"held phrase\""), "", "", "STALE-LINE"},
	{"range past the end", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2-9 \"held phrase\""), "", "", "STALE-LINE"},
	{"line past the end", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:9 \"held phrase\""), "", "", "STALE-LINE"},
	{"line zero", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:0 \"one\""), "", "", "STALE-LINE"},
	{"no phrase", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2"), "", "", "NO-PHRASE"},
	{"curly quotes bind no phrase", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2 “held phrase”"), "", "", "NO-PHRASE"},
	{"a tab binds no phrase", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2\t\"held phrase\""), "", "", "NO-PHRASE"},
	{"carriage return", "", entry("2", "**LANDED (v1.5.0).** core/a.txt:2 \"held phrase\"\r"), "", "", ""},
	{"no such file", "", entry("2", "**LANDED (v1.5.0).** core/none.txt:2 \"held phrase\""), "", "", "NO-FILE"},
	{"no such file and no phrase", "", entry("2", "**LANDED (v1.5.0).** core/none.txt:2"), "", "", "NO-FILE"},
	{"ambiguous bare name", "", entry("2", "**LANDED (v1.5.0).** same.md:1 \"same\""), "", "", "NO-FILE"},
	{"unique bare name", "", entry("2", "**LANDED (v1.5.0).** unique.md:1 \"unique\""), "", "", ""},
	{"bare name at the top", "", entry("2", "**LANDED (v1.5.0).** README.md:1 \"read me\""), "", "", ""},
	{"consumer path", "", entry("2", "**LANDED (v1.5.0).** _bmad"+"-output/x.md:1 and _bmad"+"-output/x.md:1 \"y\""), "", "", ""},
	{"changelog by line", "", entry("2", "**LANDED (v1.5.0).** "+backlogTextCiteLog+":5 \"a noted change\""), "", "", "MOVING-LINE"},
	{"ledger by line", "", entry("2", "**LANDED (v1.5.0).** "+ledgerRel+":5"), "", "", "MOVING-LINE"},
	{"changelog by phrase", "", entry("2", "**LANDED (v1.5.0).** "+backlogTextCiteLog+" \"a noted change\""), "", "", ""},
	{"changelog phrase absent", "", entry("2", "**LANDED (v1.5.0).** "+backlogTextCiteLog+" \"never written\""), "", "", "PHRASE-ABSENT"},
	{"changelog phrase only quoted", "", entry("2", "**LANDED (v1.5.0).** "+backlogTextCiteLog+" \"only quoted\""), "", "", "PHRASE-ABSENT"},
	{"ledger by phrase", "", entry("2", "plain words here\n**LANDED (v1.5.0).** "+ledgerRel+" \"plain words\""), "", "", ""},
	{"ledger phrase answers itself", "", entry("2", "**LANDED (v1.5.0).** "+ledgerRel+" \"plain words\""), "", "", "PHRASE-ABSENT"},
	{"ledger phrase in the archive", "", entry("2", "**LANDED (v1.5.0).** "+ledgerRel+" \"old words\""), entry("9", "old words"), entry("9", "old words"), ""},
	{"ledger phrase naming the changelog", "", entry("2", "see "+backlogTextCiteLog+" now\n**LANDED (v1.5.0).** "+ledgerRel+" \"see "+backlogTextCiteLog+" now\""), "", "", "PHRASE-ABSENT"},
	{"longer name is no moving file", "", entry("2", "**LANDED (v1.5.0).** OLD-"+backlogTextCiteLog+" \"never written\""), "", "", ""},
	{"failure line", "", entry("2", "Failure caught: core/a.txt:1 \"held\""), "", "", "STALE-LINE"},
	{"outcome paragraph", "", entry("2", "Outcome measured: x\nand core/a.txt:1 \"held\"\n\ncore/a.txt:1 \"held\""), "", "", "STALE-LINE"},
	{"plain line", "", entry("2", "core/a.txt:1 \"held\""), "", "", ""},
	{"receipt line", "", entry("2", "verify: sh echo '**LANDED (v1' core/a.txt:1 \"held\""), "", "", ""},
	{"unchanged entry", backlogTextCiteOld, backlogTextCiteOld, "", "", ""},
	{"open entry, an old line", backlogTextCiteOld, backlogTextCiteOld + "more\n", "", "", ""},
	{"open entry, a new line", backlogTextCiteOld, backlogTextCiteOld + "**PARTIAL (v1.5.0).** core/a.txt:1 \"gone too\"\n", "", "", "STALE-LINE"},
	{"closed entry, an old line", backlogTextCiteOld, backlogTextCiteOld + "**LANDED (v1.5.0).**\n", "", "", "STALE-LINE"},
	{"closed by the placeholder, an old line", backlogTextCiteOld, backlogTextCiteOld + "**LANDED (v" + backlogPlaceholder + ").**\n", "", "", "STALE-LINE"},
	{"closed entry, an old bare line", entry("1", "**PARTIAL (v1).** core/a.txt:1"), entry("1", "**PARTIAL (v1).** core/a.txt:1\n**LANDED (v1.5.0).**"), "", "", ""},
	{"only blank lines changed", backlogTextCiteOld, strings.Replace(backlogTextCiteOld, "verify", "\n \t\nverify", 1), "", "", ""},
	{"moved to the archive", backlogTextCiteOld, "", "", backlogTextCiteOld, ""},
	{"moved and stamped", backlogTextCiteOld, "", "", backlogTextCiteOld + "**LANDED (v1.5.0).**\n", "STALE-LINE"},
	{"old archive entry", "", "", entry("9", "**LANDED (v1.0).** core/a.txt:1 \"gone\""), entry("9", "**LANDED (v1.0).** core/a.txt:1 \"gone\""), ""},
	{"archive line by number", "", entry("2", "**LANDED (v1.5.0).** "+archiveRel+":2 \"old words\""), entry("9", "old words"), entry("9", "old words"), ""},
	{"archive line citing itself", "", "", "", entry("2", "**LANDED (v1.5.0).** "+archiveRel+":2 \"LANDED\""), "STALE-LINE"},
	{"after a section heading", "", entry("2", "x") + "## Notes\n**LANDED (v1.5.0).** core/a.txt:1 \"held\"\n", "", "", ""},
	{"after a deeper heading", "", entry("2", "x") + "### Notes\n**LANDED (v1.5.0).** core/a.txt:1 \"held\"\n", "", "", "STALE-LINE"},
}

const backlogTextCiteHead = "# Backlog\n\n"

// backlogTextCiteLive puts one entry that never changes under a case's live ledger, so the ledger always has one.
func backlogTextCiteLive(s string) string {
	return backlogTextCiteHead + entry("100", "verify: manual") + s
}

func backlogTextCiteCodes(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, strings.TrimPrefix(f.Text[:strings.IndexByte(f.Text, ':')], "CITE-"))
	}
	sort.Strings(out)
	return strings.Join(out, " ")
}

func TestBacklogTextCiteJudge(t *testing.T) {
	tracked := []string{ledgerRel, archiveRel}
	for p := range backlogTextCiteTree {
		tracked = append(tracked, p)
	}
	read := func(rel string) ([]byte, bool) {
		s, ok := backlogTextCiteTree[rel]
		return []byte(s), ok
	}
	for _, c := range backlogTextCiteCases {
		got, _ := backlogTextCiteJudge(
			backlogTextCiteDoc{Rel: ledgerRel, Path: "L", Now: []byte(backlogTextCiteLive(c.now)), Base: []byte(backlogTextCiteLive(c.was))},
			backlogTextCiteDoc{Rel: archiveRel, Path: "A", Now: []byte(c.archNow), Base: []byte(c.archWas)}, tracked, read)
		if backlogTextCiteCodes(got) != c.want {
			t.Errorf("%s: %+v, want %q", c.name, got, c.want)
		}
	}
	// A tracked file that is not there.
	got, _ := backlogTextCiteJudge(backlogTextCiteDoc{Rel: ledgerRel, Now: []byte(entry("2", "**LANDED (v1).** core/gone.txt:1 \"x\" "+backlogTextCiteLog+" \"y\""))},
		backlogTextCiteDoc{Rel: archiveRel}, append(tracked, "core/gone.txt"), func(string) ([]byte, bool) { return nil, false })
	if backlogTextCiteCodes(got) != "NO-FILE NO-FILE" {
		t.Errorf("files that cannot be read: %+v", got)
	}
}

func TestBacklogTextCiteRuleOverATree(t *testing.T) {
	w, _, _ := rotWorldToChange(t)
	for p, text := range backlogTextCiteTree {
		put(t, w, p, text)
	}
	old := entry("9", "**LANDED (v1.0).** core/a.txt:1 \"never there\"")
	put(t, w, ledgerRel, backlogTextCiteLive(backlogTextCiteOld))
	put(t, w, archiveRel, old)
	backlogTextCommit(t, w, "base")
	git(t, w, "branch", "trunk")
	git(t, w, "checkout", "-q", "--detach")

	if v := backlogCiteRule(backlogTextRun(t, w, "trunk")); v.Err != nil || len(v.Findings) != 0 || len(v.Notes) != 1 {
		t.Fatalf("nothing changed: %+v", v)
	}
	put(t, w, ledgerRel, backlogTextCiteLive(""))
	put(t, w, archiveRel, old+entry("1", "x\n**LANDED (v1.5.0).** core/a.txt:1 \"held phrase\""))
	backlogTextCommit(t, w, "closed")
	r := backlogTextRun(t, w, "trunk")
	v := backlogCiteRule(r)
	if v.Err != nil || backlogTextCiteCodes(v.Findings) != "STALE-LINE" {
		t.Fatalf("a stale close: %+v", v)
	}
	f := v.Findings[0]
	if f.Rule != "CITE1" || !strings.HasSuffix(f.Path, archiveRel) || f.Line != 5 || !strings.Contains(f.Text, "at line(s) 2") {
		t.Errorf("finding: %+v", f)
	}
	r.Reentered = true
	if v = backlogCiteRule(r); v.Err != nil || len(v.Findings) != 0 || !strings.Contains(v.Notes[0], "SKIPPED") {
		t.Errorf("re-entered: %+v", v)
	}
}
