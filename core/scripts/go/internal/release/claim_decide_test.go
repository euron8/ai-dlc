package release

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// claimSaid is the rules of findings, one word each, in order.
func claimSaid(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, strings.TrimPrefix(f.Rule, claimRulePrefix))
	}
	return strings.Join(out, " ")
}

func TestClaimNames(t *testing.T) {
	log := []byte("# Changes\n\n## [1.6.0] - 2026-01-02\n\n## [1.5.0]\n")
	for _, c := range []struct {
		name, subject, version string
		changelog              []byte
		want                   string
	}{
		{"one version in all three", "1.6.0: a thing", "1.6.0\n", log, ""},
		{"a subject that claims none", "a thing", "1.6.0\n", log, ""},
		{"a version in mid-subject is a mention", "after 1.5.0: a thing", "1.6.0\n", log, ""},
		{"a v-version anywhere is a claim", "a thing (v1.5.0)", "1.6.0\n", log, "A"},
		{"another version at the start", "1.7.0: a thing", "1.6.0\n", log, "A"},
		{"a space before the version makes it a mention", " 1.7.0: a thing", "1.6.0\n", log, ""},
		{"space bytes in the version file", "1.6.0: a", " 1.6.0\t\r\n\n", log, ""},
		{"a no-break space is no space byte", "a", "1.6.0\u00a0\n", log, "B"},
		{"a NUL in the version file", "a", "1.6.0\x00\n", log, "B"},
		{"the changelog's top is another", "1.5.0: a", "1.5.0\n", log, "B"},
		{"the heading must open its line", "1.6.0: a", "1.6.0\n", []byte(" ## [1.6.0]\n## [1.5.0]\n"), "B"},
		{"no heading at all", "a", "1.6.0\n", []byte("# Changes\n"), "B"},
		{"a placeholder heading is no version", "a", "1.6.0\n", []byte("## [" + backlogPlaceholder + "]\n\n## [1.6.0]\n"), ""},
		{"an empty version file", "1.6.0: a", "\n", log, "B"},
		{"800 bytes", strings.Repeat("x", 800), "1.6.0\n", log, ""},
		{"801 bytes", strings.Repeat("x", 801), "1.6.0\n", log, "H"},
		{"bytes are counted, not letters", strings.Repeat("\u00e9", 401), "1.6.0\n", log, "H"},
	} {
		got := claimSaid(claimNames(claimCommit{Short: "abc", Subject: c.subject, Version: []byte(c.version), HasVersion: true, Changelog: c.changelog}))
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if got := claimSaid(claimNames(claimCommit{Subject: "a", Changelog: log})); got != "B" {
		t.Errorf("no version file: %q, want B", got)
	}
}

func TestClaimCitations(t *testing.T) {
	id := "PC-S" + "7-ABC"
	exact := "Not-discharged: " + id
	for _, c := range []struct{ name, message, want string }{
		{"the exact line in the body", "subject\n\n" + exact + "\n", ""},
		{"no citation", "subject\n\nbody " + id + "\n", ""},
		{"in the subject", exact + "\n", "F1"},
		{"another capital", "s\n\nnot-discharged: " + id + "\n", "F3"},
		{"text after the id", "s\n\n" + exact + " because\n", "F3"},
		{"two on two lines", "s\n\n" + exact + "\n" + exact + " x\n", "F4"},
		{"the byte 1", "s\n\na\x01b\n", "F3"},
		{"a NUL is not that byte", "s\n\na\x00b\n", ""},
	} {
		var got []string
		for _, f := range claimCitations("abc", c.message) {
			got = append(got, strings.TrimPrefix(f.Rule, claimRulePrefix)+itoa(f.Line))
		}
		if strings.Join(got, " ") != c.want {
			t.Errorf("%s: %v, want %q", c.name, got, c.want)
		}
	}
}

func TestClaimRange(t *testing.T) {
	log := func(vs ...string) []byte {
		s := "# C\n\n"
		for _, v := range vs {
			s += "## [" + v + "] - d\n\n- x\n\n"
		}
		return []byte(s)
	}
	gone, added := claimRange(log("0.9.0", "0.8.0"), log("0.11.0", "0.10.0", "0.9.0"))
	if strings.Join(gone, " ") != "0.8.0" || strings.Join(added, " ") != "0.10.0 0.11.0" {
		t.Errorf("gone %v, added %v", gone, added)
	}
	if _, added := claimRange(log("0.8.0"), log("0.10.0", "0.9.0", "0.8.0")); strings.Join(added, " ") != "0.9.0 0.10.0" {
		t.Errorf("not in the order of versions: %v", added)
	}
	if gone, added := claimRange(log("0.9.0"), log("0.9.0", "0.9.0")); len(gone)+len(added) != 0 {
		t.Errorf("a heading written twice: gone %v, added %v", gone, added)
	}
	for _, c := range []struct {
		v, top string
		want   bool
	}{{"0.9.0", "0.10.0", true}, {"0.10.0", "0.9.0", false}, {"0.10.0", "0.10.0", true}, {"0.1.0", "", false}} {
		if got := claimMayBeRestored(c.v, c.top); got != c.want {
			t.Errorf("%s may be restored under %q: %v", c.v, c.top, got)
		}
	}
	if got := claimShared([]string{"a", "b", "c"}, []string{"c", "a"}); strings.Join(got, "") != "ac" {
		t.Errorf("shared: %v", got)
	}
}

func TestClaimMessageReaders(t *testing.T) {
	a, b := strings.Repeat("a", 40), "0123abc"
	got := claimMembers("s\n\nMembers (commit, subject):\n- " + a + " one\n- x" + b + " " + b + " two\n-" + b + "\n \t\n- " + b + " after the end\nMembersx\n- " + b + "\n")
	if strings.Join(got, " ") != a+" "+b {
		t.Errorf("members: %v", got)
	}
	if got := claimMembers("Members:\n- 012345\n- \u00e9" + b + "\n"); strings.Join(got, " ") != b {
		t.Errorf("six digits, and a letter that is not ASCII before seven: %v", got)
	}
	for s, want := range map[string]bool{"1.6.0: a Bundle of two": true, "1.6.0 bundle": true, "a bundle": false, "1.6.0: a thing": false} {
		if claimIsBundle(s) != want {
			t.Errorf("%q names a bundle: %v", s, !want)
		}
	}
	log := "REL one\n\n+### a\n+### b\n-### c\n+#### d\nREL two\n+### e\n"
	if n := claimSectionsAdded(log); n["one"] != 2 || n["two"] != 1 || len(n) != 2 {
		t.Errorf("sections added: %v", n)
	}
}

func TestClaimPushRefs(t *testing.T) {
	a, z := strings.Repeat("a", 40), strings.Repeat("0", 40)
	got, err := claimPushRefs([]byte("main " + a + " refs/heads/x " + z + "\nHEAD~1 of it " + a + " refs/heads/y " + a + "\n(delete) " + z + " refs/heads/z " + a + "\n"))
	if err != nil || len(got) != 3 || got[1].LocalRef != "HEAD~1 of it" || !claimZeroSHA(got[2].LocalSHA) || claimZeroSHA(got[0].LocalSHA) {
		t.Errorf("%+v, %v", got, err)
	}
	if got, err := claimPushRefs(nil); err != nil || got != nil {
		t.Errorf("no line: %v, %v", got, err)
	}
	for _, bad := range []string{"\n", "main " + a + " refs/heads/x\n", "main " + a[1:] + " refs/heads/x " + z + "\n", "main " + a + "  " + z + "\n",
		"main " + a + " refs/heads/x " + z + "\n\n", "main " + strings.ToUpper(a) + " refs/heads/x " + z + "\n", "main " + a + " refs/heads/x " + z + "\r\n"} {
		if _, err := claimPushRefs([]byte(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
	if claimZeroSHA("") {
		t.Error("no name is no zero name")
	}
}

// claimWorldOf is a bundle over a base of two entries and one release section. Each member is a function
// from the base's three files to its own.
type claimEdit func(l claimLedgers) claimLedgers

var claimBaseLedgers = claimLedgers{
	Backlog:   []byte("# B\n\n## BL-1 one\n\none text\n\n## BL-2 two\n\ntwo text\n"),
	Archive:   []byte("# A\n\n## BL-0 old\n\n**LANDED (v0.1.0).**\n"),
	Changelog: []byte("# C\n\n## [1.5.0] - d\n\n### Old\n\n- old\n"),
}

func claimSwap(b []byte, old, now string) []byte {
	if strings.Count(string(b), old) != 1 {
		panic(fmt.Sprintf("%q is not in the text once", old))
	}
	return []byte(strings.Replace(string(b), old, now, 1))
}

// claimAdds is a member that adds release text and a status line under an entry.
func claimAdds(id, name string) claimEdit {
	return func(l claimLedgers) claimLedgers {
		l.Changelog = claimSwap(l.Changelog, "# C\n\n", "# C\n\n## ["+backlogPlaceholder+"]\n\n### "+name+"\n\n- "+name+" text\n\n")
		l.Backlog = claimSwap(l.Backlog, "## BL-"+id+" ", "## BL-"+id+" ")
		at := map[string]string{"1": "one text\n", "2": "two text\n"}[id]
		l.Backlog = claimSwap(l.Backlog, at, at+"\n**PARTIAL (v"+backlogPlaceholder+").** "+name+"\n")
		return l
	}
}

func TestClaimBundleJudge(t *testing.T) {
	a, b := claimAdds("1", "First")(claimBaseLedgers), claimAdds("2", "Second")(claimBaseLedgers)
	good := claimLedgers{
		Backlog: []byte("# B\n\n## BL-1 one\n\none text\n\n**PARTIAL (v1.6.0).** First\n\n## BL-2 two\n\ntwo text\n\n**PARTIAL (v1.6.0).** Second\n"),
		Archive: claimBaseLedgers.Archive,
		Changelog: []byte("# C\n\n## [1.6.0] - d\n\n### First\n\n- First text\n\n### Second\n\n- Second text\n\n" +
			"## [1.5.0] - d\n\n### Old\n\n- old\n"),
	}
	bundle := func(rel claimLedgers) claimBundle {
		return claimBundle{Release: rel, Base: claimBaseLedgers, Version: "1.6.0",
			Members:  []claimMember{{"aaa", -1, a, claimBaseLedgers}, {"bbb", -1, b, claimBaseLedgers}},
			Resolves: func(BacklogCite) (bool, error) { return false, nil }}
	}
	edit := func(f func(l *claimLedgers)) claimLedgers { l := good; f(&l); return l }
	for _, c := range []struct {
		name string
		rel  claimLedgers
		want string // what the one finding holds; "" for none
	}{
		{"as its members", good, ""},
		{"a member's entry line lost", edit(func(l *claimLedgers) { l.Backlog = claimSwap(l.Backlog, "**PARTIAL (v1.6.0).** Second\n", "") }), "BL-2: differs from member bbb"},
		{"a base entry changed", edit(func(l *claimLedgers) { l.Archive = claimSwap(l.Archive, "BL-0 old", "BL-0 odd") }), "BL-0: no member changed it"},
		{"an entry lost", edit(func(l *claimLedgers) { l.Archive = []byte("# A\n") }), "BL-0: in the base, not in the release"},
		{"an entry twice", edit(func(l *claimLedgers) { l.Archive = append(append([]byte{}, l.Archive...), "\n## BL-1 one\n"...) }), "BL-1: its heading stands more than once"},
		{"a released section changed", edit(func(l *claimLedgers) { l.Changelog = claimSwap(l.Changelog, "- old\n", "- odd\n") }), "changelog 1.5.0: no member changed it"},
		{"a member's release line lost", edit(func(l *claimLedgers) { l.Changelog = claimSwap(l.Changelog, "- Second text\n", "") }), "its members add it 1"},
		{"the placeholder section left", edit(func(l *claimLedgers) {
			l.Changelog = claimSwap(l.Changelog, "## [1.6.0]", "## ["+backlogPlaceholder+"]\n\n## [1.6.0]")
		}), "still holds a `## ["},
		{"an entry the release files itself", edit(func(l *claimLedgers) { l.Backlog = append(append([]byte{}, l.Backlog...), "\n## BL-9 new\n"...) }), ""},
		{"entries moved to the archive are the same entries", edit(func(l *claimLedgers) {
			l.Backlog = []byte("# B\n\n## BL-1 one\n\none text\n\n**PARTIAL (v1.6.0).** First\n")
			l.Archive = append(append([]byte{}, l.Archive...), "\n## BL-2 two\n\ntwo text\n\n**PARTIAL (v1.6.0).** Second\n"...)
		}), ""},
	} {
		finds, _, n, err := claimBundleJudge(bundle(c.rel))
		if err != nil {
			t.Fatal(err)
		}
		if c.want == "" && len(finds) > 0 {
			t.Errorf("%s: %q", c.name, finds)
		}
		if c.want != "" && !strings.Contains(strings.Join(finds, "\n"), c.want) {
			t.Errorf("%s: %q does not say %q", c.name, finds, c.want)
		}
		if c.name == "as its members" && (n.Member != 2 || n.Block != 1 || n.Base < 4) {
			t.Errorf("counts: %+v", n)
		}
	}
}

// Two members that change one entry: every line stands as often as the base and both changes make it.
func TestClaimBundleSeveral(t *testing.T) {
	a, b := claimAdds("1", "First")(claimBaseLedgers), claimAdds("1", "Second")(claimBaseLedgers)
	rel := func(lines string) claimBundle {
		return claimBundle{Base: claimBaseLedgers, Version: "1.6.0", Members: []claimMember{{"aaa", -1, a, claimBaseLedgers}, {"bbb", -1, b, claimBaseLedgers}},
			Release: claimLedgers{Backlog: claimSwap(claimBaseLedgers.Backlog, "one text\n", "one text\n"+lines), Archive: claimBaseLedgers.Archive,
				Changelog: claimSwap(claimBaseLedgers.Changelog, "# C\n\n", "# C\n\n## [1.6.0] - d\n\n### First\n\n- First text\n\n### Second\n\n- Second text\n\n")},
			Resolves: func(BacklogCite) (bool, error) { return false, nil }}
	}
	first, second := "\n**PARTIAL (v1.6.0).** First\n", "\n**PARTIAL (v1.6.0).** Second\n"
	for _, c := range []struct {
		lines string
		finds int
	}{{first + second, 0}, {second + first, 0}, {first, 1}, {first + second + second, 1}} {
		finds, _, n, err := claimBundleJudge(rel(c.lines))
		if err != nil || len(finds) != c.finds || n.Multi != 1 {
			t.Errorf("%q: %q, %+v, %v; want %d finding(s)", c.lines, finds, n, err, c.finds)
		}
	}
}

// A line of evidence whose citation moved is the member's line when the release holds what it quotes; which
// of two equal lines is paired with which changes nothing.
func TestClaimMovedCitations(t *testing.T) {
	cite := func(n string) string { return "Fix sites: `core/tool.txt:" + n + "` \"the phrase\"" }
	if len(BacklogCiteTokens(cite("3"))) != 1 || BacklogCiteSkeleton(cite("3")) != BacklogCiteSkeleton(cite("4")) {
		t.Fatalf("the seed is no citation: %+v", BacklogCiteTokens(cite("3")))
	}
	holds := true
	b := &claimBundle{Resolves: func(BacklogCite) (bool, error) { return holds, nil }}
	for _, c := range []struct {
		member, release string
		holds, want     bool
	}{
		{cite("3"), cite("3"), false, true},
		{cite("3"), cite("7"), true, true},
		{cite("3"), cite("7"), false, false},
		{cite("3"), cite("7-9"), true, false},
		{cite("3"), strings.Replace(cite("7"), "Fix", "Fox", 1), true, false},
	} {
		holds = c.holds
		if got, err := b.claimMoved(c.member, c.release); err != nil || got != c.want {
			t.Errorf("%q to %q, held %v: %v, %v", c.member, c.release, c.holds, got, err)
		}
	}
	holds = true
	count := func(ls ...string) (map[string]int, map[string]bool) {
		n, ev := map[string]int{}, map[string]bool{}
		for _, l := range ls {
			n[l]++
			ev[l] = true
		}
		return n, ev
	}
	left := func(want, got []string) int {
		w, we := count(want...)
		g, ge := count(got...)
		if err := b.claimCancel(w, g, we, ge); err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, l := range append(claimLinesOf(w), claimLinesOf(g)...) {
			if w[l] != g[l] {
				n++
			}
		}
		return n
	}
	if n := left([]string{cite("3"), cite("4")}, []string{cite("8"), cite("9")}); n != 0 {
		t.Errorf("two moved lines leave %d", n)
	}
	if n := left([]string{cite("3"), cite("3")}, []string{cite("8"), cite("9")}); n != 0 {
		t.Errorf("one line twice, moved to two places, leaves %d", n)
	}
	if n := left([]string{cite("3"), cite("4")}, []string{cite("8")}); n == 0 {
		t.Error("a line that is lost was paired away")
	}
	holds = false
	if n := left([]string{cite("3")}, []string{cite("8")}); n == 0 {
		t.Error("a citation that quotes nothing in the release was paired away")
	}
	holds = true
	body := func(cited string) string { return "## BL-1 x\n\n" + cited + "\n" }
	if same, err := b.claimSame("BL-1", body("**PARTIAL (v1.0.0).** "+cite("3")), body("**PARTIAL (v1.0.0).** "+cite("8"))); !same || err != nil {
		t.Errorf("an evidence line whose citation moved: %v %v", same, err)
	}
	if same, err := b.claimSame("BL-1", body(cite("3")), body(cite("8"))); same || err != nil {
		t.Errorf("a line that is no evidence and changed: %v %v", same, err)
	}
}
