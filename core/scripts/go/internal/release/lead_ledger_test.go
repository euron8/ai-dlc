package release

import (
	"errors"
	"fmt"
	"strings"
	"testing"
)

var leadPH = backlogPlaceholder

func leadRow1(err error) string {
	var no *leadRefusal
	if errors.As(err, &no) {
		return no.Row
	}
	if err != nil {
		return "error"
	}
	return ""
}

func leadMust(t *testing.T, kind, text string) []leadPart {
	t.Helper()
	p, bad := leadCut(kind, []byte(text), "x")
	if bad != nil {
		t.Fatalf("%q: %v", text, bad)
	}
	return p
}

func TestLeadCut(t *testing.T) {
	log := "# C\n\nwords\n\n\n## [1.1.0] - d\n\n### A\n\n- a\n\n## Notes\nx\n## [1.1.0] again\n\n\n\n"
	parts := leadMust(t, leadCutChangelog, log)
	var got []string
	for _, p := range parts {
		got = append(got, fmt.Sprintf("%s/%d/%d", leadKeyName(p.Key), len(p.Text), p.Blanks))
	}
	if want := "@prelude/11/2 [1.1.0]/27/1 ## Notes/11/0 [1.1.0] no. 2/17/3"; strings.Join(got, " ") != want {
		t.Errorf("parts %q, want %q", strings.Join(got, " "), want)
	}
	if leadJoin(parts) != log {
		t.Error("the parts do not join back")
	}
	if p := leadMust(t, leadCutBacklog, "## BL-12 x\n## BL-12a y\n##  z\n## z\n### n\n"); p[1].ID != "BL-12" || p[2].Key != "BL-12"+leadOccMark+"2" || p[3].ID != "##  z" || len(p) != 5 {
		t.Errorf("entries: %+v", p)
	}
	for _, text := range []string{"", "\n", "\n\n## BL-1 a\n", "## BL-1 a\n\n", "a\n"} {
		if got := leadJoin(leadMust(t, leadCutBacklog, text)); got != text {
			t.Errorf("%q joins to %q", text, got)
		}
	}
	for _, text := range []string{"## BL-1 a", "a\n## BL-1 a\nb", "a\x00b\n", "a\xffb\n"} {
		if _, bad := leadCut(leadCutBacklog, []byte(text), "x"); bad == nil || bad.Row != "S10" {
			t.Errorf("%q was cut: %v", text, bad)
		}
	}
	// A line that ends in a carriage return is that line; a tab line is no empty line.
	if p := leadMust(t, leadCutBacklog, "## BL-1 a\r\n\t\n\n"); p[1].Text != "## BL-1 a\r\n\t\n" || p[1].Blanks != 1 {
		t.Errorf("%+v", p)
	}
}

// leadMergeSaid is a merge that answers what the test says.
func leadMergeSaid(text string, clean bool) leadMerge {
	return func(_, _, _ string) (string, bool, error) { return text, clean, nil }
}

func leadQuiet(string) {}

func TestLeadApply(t *testing.T) {
	base := "# B\n\n## BL-1 a\n\none\n\n## BL-2 b\n\ntwo\n"
	from := leadMust(t, leadCutBacklog, base)
	delta := func(member string) []leadChange { return leadDelta(from, leadMust(t, leadCutBacklog, member)) }
	edit := func(old, now string) string {
		if strings.Count(base, old) != 1 {
			t.Fatalf("%q", old)
		}
		return strings.Replace(base, old, now, 1)
	}
	run := func(merge leadMerge, members ...string) (string, error) {
		l := leadListOf(leadMust(t, leadCutBacklog, base))
		var err error
		for i, m := range members {
			if l, err = leadApply(l, delta(m), "m"+itoa(i+1), "S9", leadBacklogPath, merge, leadQuiet); err != nil {
				return "", err
			}
		}
		return l.text(0), nil
	}
	never := leadMergeSaid("", false)
	for _, c := range []struct {
		name    string
		merge   leadMerge
		members []string
		want    string // the text, or a row
	}{
		{"no change", never, []string{base}, base},
		{"one entry changed", never, []string{edit("one\n", "one\nmore\n")}, edit("one\n", "one\nmore\n")},
		{"two entries, two members", never, []string{edit("one\n", "ONE\n"), edit("two\n", "TWO\n")}, strings.Replace(edit("one\n", "ONE\n"), "two\n", "TWO\n", 1)},
		{"an entry added goes last", never, []string{edit("## BL-2", "## BL-3 c\n\nthree\n\n## BL-2")}, base + "\n## BL-3 c\n\nthree\n"},
		{"an entry taken out", never, []string{"# B\n\n## BL-2 b\n\ntwo\n"}, "# B\n\n## BL-2 b\n\ntwo\n"},
		{"one id added twice", never, []string{base + "\n## BL-3 c\n", base + "\n## BL-3 d\n"}, "S9"},
		{"one entry changed twice, merged", leadMergeSaid("## BL-1 a\n\nboth\n", true), []string{edit("one\n", "ONE\n"), edit("one\n", "uno\n")}, edit("one\n", "both\n")},
		{"one entry changed twice, not clean", never, []string{edit("one\n", "ONE\n"), edit("one\n", "uno\n")}, "S9"},
		{"changed, then taken out", never, []string{edit("one\n", "ONE\n"), "# B\n\n## BL-2 b\n\ntwo\n"}, "S9"},
		{"changed, then taken out, whatever a merge says", leadMergeSaid("", true), []string{edit("one\n", "ONE\n"), "# B\n\n## BL-2 b\n\ntwo\n"}, "S9"},
		{"taken out, then changed", never, []string{"# B\n\n## BL-2 b\n\ntwo\n", edit("one\n", "ONE\n")}, "S9"},
	} {
		got, err := run(c.merge, c.members...)
		if err != nil {
			got = leadRow1(err)
		}
		if got != c.want {
			t.Errorf("%s: %q, want %q", c.name, got, c.want)
		}
	}
	if _, err := run(func(_, _, _ string) (string, bool, error) { return "", true, errors.New("no git") }, edit("one\n", "ONE\n"), edit("one\n", "uno\n")); leadRow1(err) != "error" {
		t.Errorf("a merge that could not run: %v", err)
	}
}

func TestLeadBuild(t *testing.T) {
	from := leadLedgers{
		Changelog: leadFile{[]byte("# C\n\n## [1.5.0] - d\n\n### Old\n\n- old\n"), true},
		Backlog:   leadFile{[]byte("# B\n\n## BL-1 a\n\none\n\n**PARTIAL (v" + leadPH + ").** the base's own\n\n## BL-2 b\n\ntwo\n\n\n"), true},
	}
	member := func(name, block, line string) leadMemberText {
		m := leadMemberText{SHA: name, Short: name, Parent: "p", Its: from, Was: from}
		if block != "" {
			m.Its.Changelog.Data = claimSwap(from.Changelog.Data, "# C\n\n", "# C\n\n## ["+leadPH+"]\n\n"+block+"\n")
		}
		if line != "" {
			m.Its.Backlog.Data = claimSwap(from.Backlog.Data, "two\n", "two\n\n"+line+"\n")
		}
		return m
	}
	block := func(n string) string { return "### " + n + "\n\n- " + n + "\n" }
	never := leadMergeSaid("", false)
	got, err := leadBuild(from, []leadMemberText{member("a", block("A"), "**LANDED (v"+leadPH+").** x"), member("b", block("B"), "")}, "1.6.0", "2026-01-02", never, leadQuiet)
	if err != nil {
		t.Fatal(err)
	}
	if want := "# C\n\n## [1.6.0] - 2026-01-02\n\n### A\n\n- A\n\n### B\n\n- B\n\n## [1.5.0] - d\n\n### Old\n\n- old\n"; string(got.Changelog.Data) != want {
		t.Errorf("changelog %q", got.Changelog.Data)
	}
	// Only what a member wrote is stamped: the placeholder the base holds is the base's.
	if want := string(claimSwap(from.Backlog.Data, "two\n", "two\n\n**LANDED (v1.6.0).** x\n")); string(got.Backlog.Data) != want {
		t.Errorf("backlog %q", got.Backlog.Data)
	}
	if got.Archive.Has {
		t.Error("an archive nobody holds was made")
	}
	built := member("c", block("A")+"\n"+block("C"), "")
	built.Parent, built.Was = "a", member("a", block("A"), "").Its
	two := built
	two.Its.Changelog.Data = claimSwap(from.Changelog.Data, "# C\n\n", "# C\n\n## ["+leadPH+"]\n\n### A\n\n- A\n\n## ["+leadPH+"]\n\n### B\n\n- B\n\n## ["+leadPH+"]\n\n### D\n\n- D\n\n")
	on := two // made on one section, and holding two that are neither that one
	on.Was.Changelog.Data = claimSwap(from.Changelog.Data, "# C\n\n", "# C\n\n## ["+leadPH+"]\n\n### Z\n\n- Z\n\n")
	on.Its.Changelog.Data = claimSwap(from.Changelog.Data, "# C\n\n", "# C\n\n## ["+leadPH+"]\n\n### A\n\n- A\n\n## ["+leadPH+"]\n\n### B\n\n- B\n\n")
	prose := member("d", "words\n\n"+block("D"), "")
	for _, c := range []struct {
		name, version, row string
		members            []leadMemberText
	}{
		{"a member made on another adds its own section alone", "1.6.0", "", []leadMemberText{member("a", block("A"), ""), built}},
		{"release text and no version", "", "S6", []leadMemberText{member("a", block("A"), "")}},
		{"a placeholder close and no version", "", "S6", []leadMemberText{member("a", "", "**LANDED (v"+leadPH+").** x")}},
		{"a versioned close and no version", "", "", []leadMemberText{member("a", "", "**LANDED (v1.2.0).** x")}},
		{"a version and no release text", "1.6.0", "S6", []leadMemberText{member("a", "", "x")}},
		{"a version the changelog has", "1.5.0", "S5", []leadMemberText{member("a", block("A"), "")}},
		{"two sections of its own", "1.6.0", "S6", []leadMemberText{two}},
		{"two sections of its own on another's one", "1.6.0", "S6", []leadMemberText{on}},
		{"text above the first heading, alone", "1.6.0", "", []leadMemberText{prose}},
		{"text above the first heading, of two", "1.6.0", "S6", []leadMemberText{prose, member("a", block("A"), "")}},
	} {
		out, err := leadBuild(from, c.members, c.version, "2026-01-02", never, leadQuiet)
		if leadRow1(err) != c.row {
			t.Errorf("%s: %v, want %q", c.name, err, c.row)
		}
		if c.name == "a member made on another adds its own section alone" && strings.Count(string(out.Changelog.Data), "### A\n") != 1 {
			t.Errorf("%s: %q", c.name, out.Changelog.Data)
		}
	}
}

func TestLeadMessage(t *testing.T) {
	ms := []leadMemberMessage{
		{"s1", leadPH + ": first", "\nbody one\n\nCo-Authored-By: A\n"},
		{"s2", "1.6.0: second", "co-authored-by: B\nCo-Authored-By: A\n\ntail\n\n"},
	}
	subj, body, err := leadMessage("1.6.0", "", ms, []string{"Consumer candidate: X"}, 2)
	want := "== first ==\n\nbody one\n\n== second ==\n\ntail\n\nConsumer candidate: X\n\nMembers (commit, subject):\n- s1 first\n- s2 second\n\nCo-Authored-By: A\nco-authored-by: B\n"
	if err != nil || subj != "1.6.0: first" || body != want {
		t.Errorf("%q %q %v", subj, body, err)
	}
	subj, body, err = leadMessage("", "my words", ms[:1], nil, 1)
	if err != nil || subj != "my words" || strings.Contains(body, "Members") {
		t.Errorf("one member, one section: %q %q %v", subj, body, err)
	}
	if _, body, err = leadMessage("", "my words", ms, nil, 0); err != nil || !strings.Contains(body, "\nMembers (commit, subject):\n- s1 first\n") {
		t.Errorf("two members, no section: %q %v", body, err)
	}
	if _, _, err := leadMessage("1.6.0", leadPH+": ", ms, nil, 0); err == nil {
		t.Error("an empty subject was taken")
	}
	for in, want := range map[string]string{leadPH + " \u2014 x": "x", leadPH + " x": "x", leadPH + "x": leadPH + "x", "1.6.0: x": "x", "1.6.1: x": "1.6.1: x", "1.6.0 x": "1.6.0 x"} {
		if got := leadPlainSubject(in, "1.6.0"); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}

func TestLeadStampText(t *testing.T) {
	in := "**LANDED (v" + leadPH + ").** a\n<br>**PARTIAL (v" + leadPH + ").**\n text v" + leadPH + "\n"
	want := "**LANDED (v1.6.0).** a\n<br>**PARTIAL (v" + leadPH + ").**\n text v" + leadPH + "\n"
	if got := leadStampText(in, "1.6.0"); got != want {
		t.Errorf("%q", got)
	}
	if n := leadPlaceholders([]byte(in)); n != 2 {
		t.Errorf("%d status lines hold the placeholder, want 2", n)
	}
}
