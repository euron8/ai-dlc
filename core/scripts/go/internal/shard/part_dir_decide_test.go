package shard

import (
	"strings"
	"testing"

	"ai-dlc/internal/record"
)

func TestPartDirRead(t *testing.T) {
	for _, c := range []struct {
		artifact, pass, sprint string
		name, inSprint, state  string
		bad                    string
	}{
		{artifact: "x/planning-artifacts/s3/arch.md", pass: "2", name: "arch", inSprint: "3", state: "/w/x"},
		{artifact: "/r/planning-artifacts/s12/arch/", pass: "2", sprint: "12", name: "arch", inSprint: "12", state: "/r"},
		{artifact: "/r/planning-artifacts/s3/requirements-subject.md", pass: "1", name: "requirements", inSprint: "3", state: "/r"},
		{artifact: "carry-over-evaluation.md", pass: "1", sprint: "4", name: "coe", inSprint: "4"},
		{artifact: "/r/planning-artifacts/prd.md", pass: "1", sprint: "4", name: "prd", inSprint: "4"},
		{artifact: "/r/planning-artifacts/s3x/prd.md", pass: "1", sprint: "4", name: "prd", inSprint: "4", state: "/r"},
		{artifact: "/r/planning-artifacts/s3.md", pass: "1", sprint: "4", name: "s3", inSprint: "4"}, // a file, not a sprint
		{artifact: "/r/planning-artifacts/s3/prd.md", pass: "1", sprint: "4", bad: "disagrees"},
		{artifact: "prd.md", pass: "1", bad: "pass --sprint"},
		{artifact: "prd.md", pass: "01", sprint: "1", bad: "no leading zero"},
		{artifact: "prd.md", pass: "10000", sprint: "1", bad: "at most 4 digits"},
		{artifact: "prd.md", pass: "1", sprint: "s1", bad: "--sprint must be"},
		{artifact: "/", pass: "1", sprint: "1", bad: "cannot derive"},
		{artifact: "a/..", pass: "1", sprint: "1", bad: "cannot derive"},
		{artifact: "prd-adversarial.md", pass: "1", sprint: "1", bad: "adversarial series"},
		{artifact: "prd-adversarial-notes.md", pass: "1", sprint: "1", name: "prd-adversarial-notes", inSprint: "1"},
		{artifact: "prd-repair-p1.md", pass: "1", sprint: "1", bad: "repair, elicitation or party"},
		{artifact: "x-party-p1.md", pass: "1", sprint: "1", bad: "repair, elicitation or party"},
	} {
		a, bad := partDirRead(c.artifact, c.pass, c.sprint, "/w")
		if c.bad != "" {
			if bad == nil || !strings.Contains(bad.Reason, c.bad) || bad.Exit != 2 {
				t.Errorf("%s %s %s: %v", c.artifact, c.pass, c.sprint, bad)
			}
			continue
		}
		if bad != nil || a.name != c.name || a.sprint != c.inSprint || a.state != c.state {
			t.Errorf("%s: %+v %v", c.artifact, a, bad)
		}
		if strings.HasSuffix(a.path, "/") || a.subject != (c.name == "requirements") {
			t.Errorf("%s: %+v", c.artifact, a)
		}
	}
}

// The command is quoted for a shell, and gives the sprint only for an artifact whose path names none.
func TestPartDirCall(t *testing.T) {
	for _, c := range []struct{ artifact, dir, want, at string }{
		{"/r/a b/prd.md", "/r/st/planning-artifacts/s7", "'/r/a b/prd.md' 3 --sprint 7", "s7/shards/prd-p3"},
		{"/r/st/planning-artifacts/s7/prd.md", "/r/st/planning-artifacts/s7", "/r/st/planning-artifacts/s7/prd.md 3", "s7/shards/prd-p3"},
		{"/r/st/planning-artifacts/s6/prd.md", "/r/st/planning-artifacts/s7", "/r/st/planning-artifacts/s6/prd.md 3", "s6/shards/prd-p3"},
		{"/r/st/planning-artifacts/prd.md", "/r/st/planning-artifacts/s7", "/r/st/planning-artifacts/prd.md 3 --sprint 7", "s7/shards/prd-p3"},
		{"/r/carry-over-evaluation.md", "/r/st/planning-artifacts/s7", "/r/carry-over-evaluation.md 3 --sprint 7", "s7/shards/coe-p3"},
		{"/r/requirements-subject.md", "/r/st/planning-artifacts/s7", "/r/requirements-subject.md 3 --sprint 7", "s7/shards/requirements-p3"},
		{"/r/x-party.md", "/r/st/planning-artifacts/s7", "/r/x-party.md 3 --sprint 7", ""},
		{"/r/prd.md", "/r/papers", "/r/prd.md 3 --sprint <N>", ""},
	} {
		if c.at != "" {
			c.at = "/r/st/planning-artifacts/" + c.at
		}
		if got := PartDirAt(c.artifact, c.dir, 3); got != c.at {
			t.Errorf("%s opens %q, want %q", c.artifact, got, c.at)
		}
		if got := PartDirCall(c.artifact, c.dir, 3); got != "scripts/ai-dlc/go/ai-dlc part dir "+c.want {
			t.Errorf("%s: %s", c.artifact, got)
		}
	}
}

// The state directory a path names is the repository's own only under the same spelling of its parent.
func TestPartDirOwned(t *testing.T) {
	a := partDirAsk{artifact: "x.md", state: "/w/R/st"}
	for _, c := range []struct {
		parent, top string
		own         bool
	}{{"/w/r", "/w/r", true}, {"/w/R", "/w/r", false}, {"/w/r2", "/w/r", false}, {"/w", "/w/r", false}} {
		bad := a.owned(c.parent, c.top)
		if (bad == nil) != c.own || bad != nil && (bad.Exit != 1 || !strings.Contains(bad.Reason, "whose parent is "+c.parent+", but the write ledger for this repository is under "+c.top)) {
			t.Errorf("%s and %s: %v", c.parent, c.top, bad)
		}
	}
}

// A refusal names a path as the request spelled the state directory.
func TestPartDirSaid(t *testing.T) {
	s := partDirSeries{state: "/real/st", said: "/r/ln/../st", sprint: "3", name: "prd"}
	if got := s.refuse(1, partDirFacts{holds: true}, 2).Reason; !strings.Contains(got, ": /r/ln/../st/planning-artifacts/s3/shards/prd-p1 is non-empty") {
		t.Error(got)
	}
	if got := s.as("/other"); got != "/other" {
		t.Error(got)
	}
}

// A pass is spent by a ledger row, a merged record or content, and by nothing near those (must-nots 13, 34).
func TestPartDirSpent(t *testing.T) {
	s := partDirSeries{state: "/r/st", sprint: "3", name: "prd"}
	for _, c := range []struct {
		path string
		want bool
	}{
		{"st/planning-artifacts/s3/shards/prd-p1/a.md", true},
		{"st/planning-artifacts/s3/shards/prd-p10/a.md", false},
		{"st/planning-artifacts/s3/shards/prd-p1", false},
		{"st/planning-artifacts/s30/shards/prd-p1/a.md", false},
		{"st/planning-artifacts/s3/shards/xprd-p1/a.md", false},
		{"x/st/planning-artifacts/s3/shards/prd-p1/a.md", false},
	} {
		if got := s.written([]string{"other", c.path}, 1); got != c.want {
			t.Errorf("%s: %v", c.path, got)
		}
	}
	for _, c := range []struct {
		names []string
		want  bool
	}{
		{nil, false}, {[]string{".era"}, false}, {[]string{".era", ".map"}, false}, {[]string{".map"}, false},
		{[]string{".era", ".map", "a.md"}, true}, {[]string{".manifest"}, true}, {[]string{".maps"}, true},
	} {
		if got := partDirHolds(c.names); got != c.want {
			t.Errorf("%v: %v", c.names, got)
		}
	}
	if got := s.spent(1, partDirFacts{}); got != "" {
		t.Error(got)
	}
	both := s.refuse(1, partDirFacts{written: true, merged: true}, 4).Reason
	if strings.Contains(both, "unmerged") || !strings.Contains(both, "take pass 4 ") {
		t.Error(both)
	}
}

func TestPartSubjectExpect(t *testing.T) {
	shas := []record.PartSubjectSHA{{Stem: "SPEC", SHA256: "aa1"}, {Stem: "prd", SHA256: "bb2"}}
	for _, c := range []struct {
		list, bad string
		exit      int
	}{
		{"SPEC=aa1 prd=bb2", "", 0},
		{"prd@BB2\n\tSPEC@AA1\n", "", 0},
		{"SPEC=aa1", "stem prd 0 time(s)", 2},
		{"SPEC=aa1 prd=bb2 prd@bb2", "stem prd 2 time(s)", 2},
		{"SPEC=aa1 prd=bb3", "prd is not the reviewed bytes", 1},
		{"SPEC=aa1 prd=bb2@", "prd is not the reviewed bytes", 1}, // the hash is all after the first separator
		{"SPEC=aa1 prdbb2", "token 'prdbb2'", 2},
		{"SPEC=aa1 =bb2", "token '=bb2'", 2},
		{"SPEC=aa1 prd2=bb2", "names stem 'prd2'", 2},
	} {
		bad := partSubjExpect(c.list, shas)
		if (bad == nil) != (c.bad == "") || bad != nil && (!strings.Contains(bad.Reason, c.bad) || bad.Exit != c.exit) {
			t.Errorf("%q: %v", c.list, bad)
		}
	}
}

func TestPartSubjectRows(t *testing.T) {
	f := func(stem string) record.PartSubjectFile {
		return record.PartSubjectFile{Stem: stem, Path: stem + "-path"}
	}
	m := PartDocMap{Rows: []record.PartSectionRow{{Ordinal: "1", First: 1, Last: 1, Heading: "## A"}, {Ordinal: "2", First: 3, Last: 3, Heading: "## B"}}}
	data := []byte("a\nb\nc")
	for _, c := range []struct {
		file record.PartSubjectFile
		m    PartDocMap
		want int
	}{
		{f("prd"), m, 2},
		{f("SPEC"), m, 1}, // a spec is never cut
		{f("prd"), PartDocMap{Serial: "one part"}, 1},
		{f("prd"), PartDocMap{}, 1},
	} {
		rows := partSubjRowsOf(c.file, data, c.m)
		if len(rows) != c.want || c.want == 1 && (!partSubjWhole(rows[0]) || rows[0].First != 1 || rows[0].Last != 3) {
			t.Errorf("%+v: %+v", c.file, rows)
		}
	}
	rows := partSubjRowsOf(f("prd"), data, m)
	if !partSubjReproduces("prd", rows, m.Rows) || partSubjReproduces("prd", rows, m.Rows[:1]) || partSubjReproduces("prd", rows[:1], m.Rows) {
		t.Error("a split is held to the map's rows")
	}
	ten := make([]record.PartSubjectRow, 10)
	if partSubjNumber(ten) != "" || ten[0].Ordinal != "01" || ten[9].Ordinal != "10" {
		t.Errorf("%+v", ten)
	}
	if got := partSubjNumber(rows[:1]); got != "the subject maps to one part (prd ## A, lines 1-1)" {
		t.Error(got)
	}
	for in, want := range map[string]string{"3": "3", "s3": "3", "s": "", "": "", "ss3": "", "3a": "", "s03": "03"} {
		if got, ok := partSubjSprint(in); ok != (want != "") || ok && got != want {
			t.Errorf("sprint %q: %q %v", in, got, ok)
		}
	}
}
