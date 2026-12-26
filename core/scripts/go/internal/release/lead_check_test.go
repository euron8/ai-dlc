package release

import (
	"strings"
	"testing"
)

func TestLeadRaw(t *testing.T) {
	z, a := strings.Repeat("0", 40), strings.Repeat("a", 40)
	rec := ":100644 100755 " + a + " " + z + " M\x00a file\n x\x00"
	m, err := leadRaw([]byte(rec + ":000000 100644 " + z + " " + a + " A\x00b\x00"))
	if err != nil || len(m) != 2 || m["a file\n x"] != (leadSideChange{"100644 " + a, "100755 " + z}) {
		t.Errorf("%+v, %v", m, err)
	}
	if m, err := leadRaw(nil); err != nil || len(m) != 0 {
		t.Errorf("no change: %v %v", m, err)
	}
	for _, bad := range []string{rec[:len(rec)-10], "x\x00y\x00", ":100644 100755 " + a + " " + z + " M\x00\x00"} {
		if _, err := leadRaw([]byte(bad)); err == nil {
			t.Errorf("%q was read", bad)
		}
	}
}

func TestLeadCode(t *testing.T) {
	ch := func(old, now string) leadSideChange { return leadSideChange{old, now} }
	type m = map[string]leadSideChange
	a := leadMemberPaths{Short: "a", Its: m{"x": ch("1", "2"), leadBacklogPath: ch("1", "9")}, Behind: m{}}
	b := leadMemberPaths{Short: "b", Its: m{"y": ch("1", "3")}, Behind: m{}}
	for _, c := range []struct {
		name    string
		release m
		members []leadMemberPaths
		wrong   string
		several string
	}{
		{"each path its member's", m{"x": ch("1", "2"), "y": ch("1", "3"), leadVersionPath: ch("1", "7")}, []leadMemberPaths{a, b}, "", ""},
		{"a path missing", m{"x": ch("1", "2")}, []leadMemberPaths{a, b}, "y: b has 3, the release 1", ""},
		{"another text", m{"x": ch("1", "5"), "y": ch("1", "3")}, []leadMemberPaths{a, b}, "x: a has 2, the release 5", ""},
		{"a path no member touches", m{"x": ch("1", "2"), "y": ch("1", "3"), "z": ch("1", "4")}, []leadMemberPaths{a, b}, "z: no member touches it", ""},
		{"two members", m{"x": ch("1", "8")}, []leadMemberPaths{a, {Short: "c", Its: m{"x": ch("1", "4")}, Behind: m{}}}, "", "x a c"},
		{"a member and the base", m{"x": ch("1", "8")}, []leadMemberPaths{{Short: "c", Its: m{"x": ch("0", "4")}, Behind: m{"x": ch("0", "1")}}}, "", "x c the base"},
		{"a member's change that the base has already", m{}, []leadMemberPaths{{Short: "c", Its: m{"x": ch("0", "4")}, Behind: m{"x": ch("0", "4")}}}, "", "x c the base"},
	} {
		wrong, several, _ := leadCode(c.release, c.members)
		var sides []string
		for _, p := range leadSorted(several) {
			sides = append(sides, p+" "+several[p])
		}
		if (c.wrong == "") != (len(wrong) == 0) || !strings.Contains(strings.Join(wrong, "|"), c.wrong) || strings.Join(sides, "|") != c.several {
			t.Errorf("%s: wrong %q, several %q", c.name, wrong, sides)
		}
	}
}

func TestLeadTextShapes(t *testing.T) {
	open, shut := strings.Repeat("<", 7)+" a\n", strings.Repeat(">", 7)+" b\n"
	for text, want := range map[string]bool{open + "x\n" + shut: true, open: false, shut: false, " " + open + shut: false, open[:7] + "\n" + shut: false} {
		if leadConflicted([]byte(text)) != want {
			t.Errorf("%q conflicted: %v", text, !want)
		}
	}
	for _, c := range []struct {
		path, text string
		want       bool
	}{{"a." + "sh", "", true}, {"a", "#!/bin/bash\nx", true}, {"a", "#!/usr/bin/env sh", true}, {"a", "#!/bin/bash -e\n", false}, {"a", "x\n#!/bin/sh\n", false}, {"a.sh.txt", "", false}} {
		if leadIsShell(c.path, []byte(c.text)) != c.want {
			t.Errorf("%s %q is shell: %v", c.path, c.text, !c.want)
		}
	}
}

func TestLeadJudgeChangelog(t *testing.T) {
	base := "# C\n\n## [1.5.0] - d\n\n- old\n\n## [1.4.0] - d\n\n- older\n"
	cut := func(s string) []leadPart { return leadMust(t, leadCutChangelog, s) }
	rel := strings.Replace(base, "# C\n\n", "# C\n\n## [1.6.0] - d\n\n- new\n\n", 1)
	fixed := strings.Replace(base, "- older\n", "- older, fixed\n", 1)
	fix := [][]leadChange{leadDelta(cut(base), cut(fixed))}
	for _, c := range []struct {
		name, release, version string
		deltas                 [][]leadChange
		want                   string
	}{
		{"the base and the new section", rel, "1.6.0", nil, ""},
		{"no version and no change", base, "", nil, ""},
		{"a new section with no version", rel, "", nil, "neither the base nor a member"},
		{"an old section changed", strings.Replace(rel, "- old\n", "- odd\n", 1), "1.6.0", nil, "no member changed it"},
		{"an old section lost", strings.Replace(rel, "## [1.4.0] - d\n\n- older\n", "", 1), "1.6.0", nil, "[1.4.0]: missing"},
		{"out of order", "# C\n\n## [1.6.0] - d\n\n- new\n\n## [1.4.0] - d\n\n- older\n\n## [1.5.0] - d\n\n- old\n", "1.6.0", nil, "out of the base's order"},
		{"an empty line more", strings.Replace(rel, "- old\n\n", "- old\n\n\n", 1), "1.6.0", nil, "empty lines after it"},
		{"a member's fix of an old section", strings.Replace(rel, "- older\n", "- older, fixed\n", 1), "1.6.0", fix, ""},
		{"that fix lost", rel, "1.6.0", fix, "a member changed it"},
	} {
		wrong, _, _ := leadJudgeChangelog(cut(base), cut(c.release), c.deltas, c.version)
		if (c.want == "") != (len(wrong) == 0) || !strings.Contains(strings.Join(wrong, "|"), c.want) {
			t.Errorf("%s: %q, want %q", c.name, wrong, c.want)
		}
	}
	other := [][]leadChange{fix[0], leadDelta(cut(base), cut(strings.Replace(base, "- older\n", "- older, also\n", 1)))}
	if wrong, several, _ := leadJudgeChangelog(cut(base), cut(strings.Replace(rel, "- older\n", "- any\n", 1)), other, "1.6.0"); len(wrong) != 0 || strings.Join(several, "") != "[1.4.0]" {
		t.Errorf("two members on one section: %q %q", wrong, several)
	}
}

func TestLeadJudgeStamped(t *testing.T) {
	l := func(log, live string) leadLedgers {
		return leadLedgers{Changelog: leadFile{[]byte(log), true}, Backlog: leadFile{[]byte(live), true}}
	}
	for _, c := range []struct {
		name string
		l    leadLedgers
		want bool
	}{
		{"stamped", l("# C\n\n## [1.6.0] - 2026-01-02\n", "a v"+leadPH+" in prose\n"), true},
		{"another version", l("## [1.5.0] - 2026-01-02\n", ""), false},
		{"no day", l("## [1.6.0]\n", ""), false},
		{"text after the day", l("## [1.6.0] - 2026-01-02 x\n", ""), false},
		{"a placeholder heading below", l("## [1.6.0] - 2026-01-02\n## ["+leadPH+"]\n", ""), false},
		{"a status line", l("## [1.6.0] - 2026-01-02\n", "**LANDED (v"+leadPH+").**\n"), false},
		{"a status line after a break", l("## [1.6.0] - 2026-01-02\n", "<br>**PARTIAL (v"+leadPH+").**\n"), false},
		{"empty", l("", ""), false},
	} {
		if bad := leadJudgeStamped("1.6.0", c.l); (bad == nil) != c.want {
			t.Errorf("%s: %v", c.name, bad)
		}
	}
}

func TestLeadJudgeBacklog(t *testing.T) {
	cut := func(s string) []leadPart { return leadMust(t, leadCutBacklog, s) }
	base, arch := "# B\n\n## BL-1 a\n\none\nverify: x\n\n## BL-2 b\n\ntwo\n", "# A\n\n## BL-0 z\n\nzero\n"
	line := "\n**LANDED (v" + leadPH + ").** done\n"
	its := strings.Replace(base, "two\n", "two\n"+line, 1)
	done := strings.ReplaceAll("## BL-2 b\n\ntwo\n"+line, leadPH, "1.6.0")
	judge := func(live, archive, version string) (lost, misplaced []string) {
		lost, misplaced, _ = leadJudgeBacklog([]leadBacklogFile{
			{Name: "B", Base: cut(base), Release: cut(live), Members: []leadMemberParts{{cut(base), cut(its)}}},
			{Name: "A", Base: cut(arch), Release: cut(archive)}}, version)
		return lost, misplaced
	}
	stay, moved := strings.Replace(base, "## BL-2 b\n\ntwo\n", done, 1), strings.Replace(base, "\n## BL-2 b\n\ntwo\n", "", 1)
	for _, c := range []struct{ name, live, archive, version, lost, misplaced string }{
		{"closed and moved", moved, arch + "\n" + done, "1.6.0", "", ""},
		{"closed and kept", stay, arch, "1.6.0", "", ""},
		{"the member's line lost", base, arch, "1.6.0", "BL-2: 0 line(s) more", "BL-2: its text is not its member's"},
		{"an entry in both files", stay, arch + "\n" + done, "1.6.0", "BL-2: ", "1 time(s) in " + leadBacklogPath},
		{"an entry lost", moved, arch, "1.6.0", "BL-2: ", "BL-2: 0 time(s)"},
		{"an old entry lost from the archive", stay, "# A\n", "1.6.0", "BL-0: ", "BL-0: missing from " + leadArchivePath},
		{"another line for one", strings.Replace(stay, "one\n", "uno\n", 1), arch, "1.6.0", "", "BL-1: its text is not the base's"},
		{"a verify line lost", strings.Replace(stay, "verify: x", "verity: x", 1), arch, "1.6.0", "", "verify lines: 0, expected 1"},
		{"an open entry moved", strings.Replace(stay, "\n## BL-1 a\n\none\nverify: x\n", "", 1), arch + "\n## BL-1 a\n\none\nverify: x\n", "1.6.0", "", "BL-1: moved to the archive with no landed line"},
	} {
		lost, misplaced := judge(c.live, c.archive, c.version)
		if (c.lost == "") != (len(lost) == 0) || !strings.Contains(strings.Join(lost, "|"), c.lost) {
			t.Errorf("%s: lost %q, want %q", c.name, lost, c.lost)
		}
		if (c.misplaced == "") != (len(misplaced) == 0) || !strings.Contains(strings.Join(misplaced, "|"), c.misplaced) {
			t.Errorf("%s: misplaced %q, want %q", c.name, misplaced, c.misplaced)
		}
	}
	if _, misplaced := judge(moved, arch+"\n"+done, ""); !strings.Contains(strings.Join(misplaced, "|"), "by a release with no version") {
		t.Errorf("moved without a version: %q", misplaced)
	}
	marked := []byte("# B\n\n" + BacklogEmptyMarker + "\n")
	if got, was := leadWithoutMarker(marked, []byte(base)); !was || strings.Contains(string(got), BacklogEmptyMarker) {
		t.Errorf("the marker of an emptied backlog stays: %q", got)
	}
	if _, was := leadWithoutMarker(marked, marked); was {
		t.Error("the marker the base has was taken for the rotation's")
	}
	if _, was := leadWithoutMarker([]byte(base+BacklogEmptyMarker+"\n"), []byte(base)); was {
		t.Error("a marker under an entry is that entry's line")
	}
}

func TestLeadUnnamed(t *testing.T) {
	a, b := "PC-S"+"1-A", "PC-S"+"2"
	diff := "diff --git a/x b/x\n+++ b/" + b + "\n@@ -1 +1 @@\n-" + b + "\n+see " + a + ".\n+" + a + "\n"
	if missing, n := leadUnnamed(diff, "s\n\nNot-discharged: "+a+"\n"); len(missing) != 0 || n != 1 {
		t.Errorf("named: %v of %d", missing, n)
	}
	if missing, _ := leadUnnamed(diff, "s\n\n"+a+"B\n"); strings.Join(missing, "") != a {
		t.Errorf("a longer id names it: %v", missing)
	}
	if missing, _ := leadUnnamed("diff --git a/x b/x\n@@ -1 +1 @@\n+++ "+a+"\n", "s"); len(missing) != 1 {
		t.Errorf("an added line that opens with two plus signs was skipped: %v", missing)
	}
}
