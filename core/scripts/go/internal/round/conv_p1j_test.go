package round

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

const (
	convP1JName1 = "coe-adversarial-p1.md"
	convP1JName2 = "coe-adversarial-p2.md"
)

// open writes an opening pass that carries the era line and gives the series of it and a clean closing pass.
func (s convJ3Scene) open(major, body string, lines ...string) []string {
	return []string{s.pass(convP1JName1, convKDay1, major, base.EraToken+"\n"+body, append(lines, "verdict: EXIT_CONDITION_NOT_MET")...),
		s.pass(convP1JName2, convKDay2, "0", "")}
}

func TestConvArmP1J(t *testing.T) {
	basetest.Beside(t)
	s := convJ3Scene{convKTestScene(t)}
	n, a1, a2, a3, x, y := convJ3TestSha("a"), convJ3TestSha("2"), convJ3TestSha("3"), convJ3TestSha("6"), convJ3TestSha("4"), convJ3TestSha("5")
	const f = convP1JName1 + "#F-"
	doc := func(before, after, source string) string {
		return convJ3TestEntry("doc", before, after, source, "repaired")
	}
	series := s.open("3", convJ3TestDoc("F-1", "F-2", "F-3"))
	r := s.asks("no record", "p1j!", series...)
	if r.findings[0].Path != series[0] || strings.Count(r.failText, "is on no linked repair entry of pass 1") != 3 {
		t.Errorf("no record: %+v", r.findings)
	}
	s.asks("the opening pass alone", "", series[0])
	// The chain runs through both records, out of order.
	chain := func(extra string) {
		s.at("coe-repair-p1.md", doc(a2, a3, f+"3")+extra+doc(n, a1, f+"1"))
		s.at("coe-serial-repair-p1.md", doc(a1, a2, f+"2"))
	}
	chain("")
	s.asks("a chain", "", series...)
	s.open("5", convJ3TestDoc("F-1", "F-2", "F-3", "F-4", "F-5"))
	chain(doc(x, y, f+"5"))
	r = s.asks("two off the chain", "p1j!", series...)
	for id, open := range map[string]bool{"1": false, "2": false, "3": false, "4": true, "5": true} {
		if strings.Contains(r.failText, f+id+" is") != open {
			t.Errorf("F-%s open is wanted %v: %s", id, open, r.failText)
		}
	}
	chain(convJ3TestEntry("doc", x, y, f+"5", "Escalated") + convJ3TestEntry("doc", "", "", f+"4", "escalated"))
	s.asks("both escalated", "", series...)
	chain(convJ3TestEntry("doc", x, y, f+"5", "escalated") + doc(n, n, f+"4"))
	s.asks("a finding whose bytes the pass itself saw", "p1j!", series...)
	chain(convJ3TestEntry("doc", x, y, f+"5", "escalated") + doc(a3, a3, f+"4"))
	s.asks("a finding a repair of the artifact already closed", "", series...)
	chain(convJ3TestEntry("doc", x, y, f+"5", "escalated") + convJ3TestEntry("other", a3, a3, f+"4", "repaired"))
	s.asks("the same of another artifact", "p1j!", series...)

	s.open("1", convJ3TestDoc("F-1"), "artifact_sha: "+x, "part_sha: 1="+n)
	chain("")
	s.asks("a repair of a part", "", series...)
	s.open("1", convJ3TestDoc("F-1"), "artifact_sha: "+x)
	s.asks("the same with no part sha", "p1j!", series...)
	s.open("0", convJ3TestDoc("F-1")+"### C-1 CRITICAL\n", "findings_critical: 2")
	if r = s.asks("a CRITICAL", "p1j!", series...); !strings.Contains(r.failText, "#C-1 is") || strings.Contains(r.failText, "have no key") {
		t.Errorf("a CRITICAL: %s", r.failText)
	}
	s.open("1", convJ3TestDoc("F-1"), "findings_critical: 1")
	if r = s.asks("a CRITICAL no key names", "p1j!", series...); !strings.Contains(r.failText, "1 of findings_critical 1 and findings_major 1") {
		t.Errorf("no key: %s", r.failText)
	}
	s.open("2", convJ3TestDoc("F-1"))
	if r = s.asks("a MAJOR no key names", "p1j!", series...); !strings.Contains(r.failText, "1 of findings_critical 0 and findings_major 2") {
		t.Errorf("no key: %s", r.failText)
	}

	// The era.
	plain := s.pass(convP1JName1, convKDay1, "1", convJ3TestDoc("F-9"), "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("no era line", "P1J pre-era", series...)
	s.pass(convP1JName1, convKDay1, "1", base.EraToken+"\r\n"+convJ3TestDoc("F-9"), "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("an era line with a carriage return", "P1J pre-era", series...)
	s.at("shards/coe-p1/.era", base.EraToken+"\n")
	s.asks("the era in the shard directory", "p1j!", plain, series[1])
	third := s.pass("coe-adversarial-p3.md", convKDay3, "0", "")
	restart := s.pass(convP1JName2, convKDay2, "2", convJ3TestDoc("F-1", "F-2"), "verdict: EXIT_CONDITION_NOT_MET")
	s.at("coe-repair-p2.md", doc(n, a1, convP1JName2+"#F-1"))
	mark := base.EraRestart + " 2"
	for era, want := range map[string]string{
		base.EraToken + "\n" + mark + "\n":         "p1j!",
		base.EraToken + "\n":                       "P1J pre-era",
		base.EraToken + "\n" + mark + "2\n":        "P1J pre-era",
		base.EraToken + "\n" + mark + "\v\n":       "P1J pre-era",
		mark + "\n":                                "P1J pre-era",
		base.EraToken + "\u00a0\n" + mark + "\n":   "P1J pre-era",
		base.EraToken + "\n " + mark + "\nother\n": "P1J pre-era",
	} {
		s.at("shards/coe-p2/.era", era)
		r = s.asks("a restart: "+era, want, restart, third)
		if want == "p1j!" && (!strings.Contains(r.failText, convP1JName2+"#F-2 is on no linked repair entry of pass 2") || strings.Contains(r.failText, "#F-1 is")) {
			t.Errorf("a restart: %s", r.failText)
		}
	}
	s.drop("shards/coe-p2")
	s.asks("a restart without an era file", "P1J pre-era", restart, third)
	two := s.pass("coe-adversarial-p01.md", convKDay1, "1", convJ3TestDoc("F-1"), "verdict: EXIT_CONDITION_NOT_MET")
	s.at("shards/coe-p01/.era", base.EraToken+"\n"+base.EraRestart+" 01\n")
	s.asks("a pass number with a zero before it", "P1J pre-era", two, third)
	odd := s.pass("draft-adversarial-p1.md", convKDay1, "0", "", "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("a first file of another series", "P1J ambiguous", odd, third)
	s.asks("a series of another name", "", odd, s.pass("draft-adversarial-p2.md", convKDay2, "0", ""))

	if os.Getuid() != 0 {
		for file, want := range map[string]string{"coe-repair-p2.md": "stop", "shards/coe-p2/.era": "stop"} {
			s.at("shards/coe-p2/.era", base.EraToken+"\n"+mark+"\n")
			at := filepath.Join(s.w.Root, convKTestSprint, file)
			if err := os.Chmod(at, 0); err != nil {
				t.Fatal(err)
			}
			s.asks("cannot be read: "+file, want, restart, third)
			if err := os.Chmod(at, 0o644); err != nil {
				t.Fatal(err)
			}
		}
		era := filepath.Join(s.w.Root, convKTestSprint, "shards/coe-p1/.era")
		s.pass(convP1JName1, convKDay1, "1", base.EraToken+"\n"+convJ3TestDoc("F-9"), "verdict: EXIT_CONDITION_NOT_MET")
		for mode, want := range map[os.FileMode]string{0: "stop", 0o644: "p1j!"} {
			if err := os.Chmod(era, mode); err != nil {
				t.Fatal(err)
			}
			s.asks("pass 1's era file, "+mode.String(), want, series...)
		}
	}
}

func TestConvArmP1JLongName(t *testing.T) {
	basetest.Beside(t)
	s := convJ3Scene{convKTestScene(t)}
	p1 := s.pass("carry-over-evaluation-adversarial-p1.md", convKDay1, "1", base.EraToken+"\n"+convJ3TestDoc("F-1"), "verdict: EXIT_CONDITION_NOT_MET")
	s.asks("the series' other name", "p1j!", p1, s.pass("carry-over-evaluation-adversarial-p2.md", convKDay2, "0", ""))
}

// A record a parallel repair was joined into: a header, one part per shard file, and a serial repair's tail.
func TestConvArmP1JJoinedRecord(t *testing.T) {
	basetest.Beside(t)
	s := convJ3Scene{convKTestScene(t)}
	n, asm, s2, t2 := convJ3TestSha("a"), convJ3TestSha("7"), convJ3TestSha("8"), convJ3TestSha("9")
	ent := func(artifact, before, after, source string) string {
		return convJ3TestEntry(artifact, before, after, source, "repaired")
	}
	type part struct{ Name, Text string }
	assembled := "partition-document" + ".sh" + ": ASSEMBLED: doc sha256="
	join := func(line, before, after, tail string, parts ...part) {
		s.drop("shards/coe-repair-p1")
		text := "# doc repair\n\n" + line + "\n\n- artifact: doc\n- artifact_sha_before: " + before + "\n- artifact_sha_after: " + after + "\n\n"
		for _, p := range parts {
			s.at("shards/coe-repair-p1/"+p.Name, p.Text)
			text += "<!-- shard: " + p.Name + " -->\n" + p.Text + "\n"
		}
		s.at("coe-repair-p1.md", text+tail)
	}
	// opened gives an opening pass with one MAJOR per key.
	opened := func(keys ...string) []string {
		body := ""
		for _, k := range keys {
			file, id, _ := strings.Cut(k, "#")
			body += "## Shard: section " + strings.TrimSuffix(file, ".md") + "\n" + convJ3TestDoc(id)
		}
		return s.open(convItoa(len(keys)), body)
	}
	good := []part{
		{"1.md", ent("doc", n, n, "1.md#F-1")},
		{"2.md", ent("sections/2.md", n, s2, "2.md#F-1")},
		{"03.md", ent("doc", n, n, "3.md#F-1")},
		{"4.md", ent("sections/2.md", s2, s2, "4.md#F-1")},
		{"5.md", ent("doc", n, n, "coe-p1/05.md#F-1")},
	}
	tail := ent("doc", asm, t2, "6.md#F-1")
	series := opened("1.md#F-1", "2.md#F-1", "3.md#F-1", "4.md#F-1", "5.md#F-1", "6.md#F-1")
	join(assembled+asm, n, asm, tail, good...)
	s.asks("every part answers its own shard", "", series...)

	open := func(name string, want ...string) {
		t.Helper()
		r := s.asks(name, "p1j!", series...)
		if got := strings.Count(r.failText, " is on no linked"); got != len(want) {
			t.Errorf("%s: %d open, want %v: %s", name, got, want, r.failText)
		}
		for _, k := range want {
			if !strings.Contains(r.failText, k+" is on no linked") {
				t.Errorf("%s: %s is not open: %s", name, k, r.failText)
			}
		}
	}
	parts := []string{"1.md#F-1", "3.md#F-1", "5.md#F-1"}
	join("", n, asm, tail, good...)
	open("no assembly line", parts...)
	join(assembled+t2, n, asm, tail, good...)
	open("an assembly line of other bytes", parts...)
	join(assembled+asm, s2, asm, tail, good...)
	open("a header that starts elsewhere", parts...)
	join(assembled+asm, t2, asm, "", good...)
	open("a header that is not linked", append(parts, "6.md#F-1")...)
	join(assembled+asm, n, asm, tail, good...)
	s.drop("shards/coe-repair-p1/03.md")
	open("a part whose file is gone", "3.md#F-1")
	s.at("shards/coe-repair-p1/03.md/x", "")
	open("a part whose file is a directory", "3.md#F-1")
	s.drop("shards/coe-repair-p1/03.md")
	record := filepath.Join(s.w.Root, convKTestSprint, "coe-repair-p1.md")
	text, err := os.ReadFile(record)
	if err != nil {
		t.Fatal(err)
	}
	s.at("shards/coe-repair-p1/x/1.md", "x")
	s.at("coe-repair-p1.md", strings.Replace(string(text), "<!-- shard: 1.md", "<!-- shard: x/1.md", 1))
	open("a part named by a path", "1.md#F-1", "3.md#F-1")

	series = opened("1.md#F-1", "3.md#F-1", "4.md#F-1", "5.md#F-1", "5.md#F-2", "5.md#F-3")
	last := strings.TrimSuffix(ent("doc", n, n, "5.md#F-1"), "\n")
	beyond := "- artifact: doc\n- artifact_sha_before: " + n + "\n- artifact_sha_after: " + n + "\n- source: 5.md#F-3\n- disposition: repaired\n"
	join(assembled+asm, n, asm, beyond, good[0], part{"2.md", ent("sections/2.md", n, s2, "2.md#F-9")},
		part{"3.md", ent("doc", n, n, "3.md#F-1") + ent("doc", n, n, "5.md#F-2")}, part{"4.md", ent("other", s2, s2, "4.md#F-1")}, part{"5.md", last})
	open("another shard's key, another artifact, and the tail", "4.md#F-1", "5.md#F-2", "5.md#F-3")

	series = opened("1.md#F-1")
	join(assembled+asm, n, asm, "", part{"1.md", ent("other", n, n, "1.md#F-1")})
	open("a part of another artifact", "1.md#F-1")
	join(assembled+asm, n, asm, "", part{"1.md", ent("doc", s2, s2, "1.md#F-1")})
	open("a part that kept other bytes", "1.md#F-1")
	if os.Getuid() != 0 {
		join(assembled+asm, n, asm, "", good[0])
		if err := os.Chmod(filepath.Join(s.w.Root, convKTestSprint, "shards/coe-repair-p1/1.md"), 0); err != nil {
			t.Fatal(err)
		}
		s.asks("a part whose file cannot be read", "stop", series...)
	}
}

func TestConvP1JDeclared(t *testing.T) {
	for _, r := range []struct {
		header, settled string
		want            int
	}{{"3", "1", 3}, {"1", "3", 3}, {"", "2", 2}, {"2", "", 2}, {"", "", 0}, {"é", "\v2", 0}} {
		if got := convP1JDeclared(r.header, r.settled); got != r.want {
			t.Errorf("%q %q: %d", r.header, r.settled, got)
		}
	}
	for stem, want := range map[string]bool{"coe": true, "carry-over-evaluation": true, "COE": false, "coé": false, "coe2": false, "": false} {
		if convP1JSeries(stem) != want {
			t.Errorf("%q is wanted %v", stem, want)
		}
	}
}

func TestConvP1JTokens(t *testing.T) {
	n, a, b, c := convJ3TestSha("a"), convJ3TestSha("1"), convJ3TestSha("2"), convJ3TestSha("3")
	ent := func(artifact, before, after, source string) string {
		return convJ3TestEntry(artifact, before, after, source, "repaired")
	}
	assembled := "partition-document" + ".sh" + ": ASSEMBLED: doc sha256=" + a + "\n"
	header := func(before string) string {
		return assembled + "- artifact: doc\n- artifact_sha_before: " + before + "\n- artifact_sha_after: " + a + "\n<!-- shard: 1.md -->\n"
	}
	rows := []struct {
		name, want string
		texts      []string
	}{
		{"moved", "k", []string{ent("doc", n, a, "k")}},
		{"an entry above every triple", "", []string{"- source: k\n- disposition: repaired\n" + ent("doc", b, c, "x")}},
		{"another disposition", "", []string{convJ3TestEntry("doc", n, a, "k", "skipped")}},
		{"escalated above every triple", "k", []string{"- source: k\n- disposition: ESCALATED\n"}},
		{"bytes put back to what the pass saw", "x y", []string{ent("doc", n, a, "x") + ent("doc", a, n, "y") + ent("doc", n, n, "k")}},
		{"kept, of the second artifact to end there", "x y k", []string{ent("doc", n, a, "x") + ent("two", n, a, "y") + ent("two", a, a, "k")}},
		{"kept, with no artifact", "x", []string{ent("", n, a, "x") + ent("", a, a, "k")}},
		{"a reached sha and none after", "x", []string{ent("doc", n, a, "x") + ent("doc", a, "", "k")}},
		{"a part", "1.md#k", []string{header(n) + ent("doc", n, n, "1.md#k")}},
		{"a part of the second record", "x 1.md#k", []string{ent("doc", n, b, "x"), header(n) + ent("doc", n, n, "1.md#k")}},
		{"the same with the first record off the chain", "1.md#k", []string{ent("doc", b, c, "x"), header(n) + ent("doc", n, n, "1.md#k")}},
		{"a part of a header that is not linked", "", []string{header(b) + ent("doc", b, b, "1.md#k")}},
		{"a part that kept bytes a linked repair produced", "x 9.md#k", []string{ent("doc", n, b, "x"), header(b) + ent("doc", b, b, "9.md#k")}},
		{"the second record alone on the chain", "k", []string{ent("doc", b, c, "x"), ent("doc", n, a, "k")}},
		{"a part whose shas are written two ways", "", []string{header(n) + ent("doc", n, "doc="+n, "1.md#k")}},
		{"a part that moved from other bytes", "", []string{header(n) + ent("doc", b, c, "1.md#k")}},
	}
	for _, r := range rows {
		var records []convP1JRecord
		for _, text := range r.texts {
			records = append(records, convP1JRecord{Rec: record.ConvRepairParse([]byte(text)), Parts: map[int]int{1: 50}})
		}
		if got := strings.Join(convP1JTokens(records, convJ3Notarized(n)), " "); got != r.want {
			t.Errorf("%s: %q, want %q", r.name, got, r.want)
		}
	}
}

func TestConvP1JPart(t *testing.T) {
	base := func() convP1JRecord {
		return convP1JRecord{Parts: map[int]int{1: 3, 2: 3}, Rec: record.ConvRepairRecord{Header: 1, Assembled: "s",
			Triples: []record.ConvRepairTriple{{Artifact: "doc", After: "s", Line: 1}, {Artifact: "doc", Line: 13, Shard: 2}},
			Shards:  []record.ConvRepairShard{{Name: "01.md", Line: 3}, {Name: "cross-02.md", Line: 10}}}}
	}
	for name, c := range map[string]struct {
		change func(*convP1JRecord)
		want   string
	}{
		"its last line":       {func(*convP1JRecord) {}, "cross-2.md"},
		"past its last line":  {func(r *convP1JRecord) { r.Rec.Triples[1].Line = 14 }, ""},
		"before the last":     {func(r *convP1JRecord) { r.Rec.Triples[1].Shard, r.Rec.Triples[1].Line = 1, 9 }, "1.md"},
		"no header":           {func(r *convP1JRecord) { r.Rec.Header = 0 }, ""},
		"above every marker":  {func(r *convP1JRecord) { r.Rec.Triples[1].Shard = 0 }, ""},
		"no assembly line":    {func(r *convP1JRecord) { r.Rec.Assembled, r.Rec.Triples[0].After = "", "" }, ""},
		"another assembly":    {func(r *convP1JRecord) { r.Rec.Assembled = "t" }, ""},
		"another artifact":    {func(r *convP1JRecord) { r.Rec.Triples[1].Artifact = "other" }, ""},
		"no artifact on both": {func(r *convP1JRecord) { r.Rec.Triples[0].Artifact, r.Rec.Triples[1].Artifact = "", "" }, ""},
		"no file":             {func(r *convP1JRecord) { delete(r.Parts, 2) }, ""},
	} {
		r := base()
		c.change(&r)
		if got := convP1JPart(r, 1); got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
	for name, want := range map[string]bool{"1.md": true, "": false, "a/1.md": false, "é.md": true} {
		if convP1JPartFile(name) != want {
			t.Errorf("%q is wanted %v", name, want)
		}
	}
}
