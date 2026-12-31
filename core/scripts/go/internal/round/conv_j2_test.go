package round

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

func convJ2TestSha(c string) string { return strings.Repeat(c, 64) }

func TestConvJ2Paths(t *testing.T) {
	const plan = "/r/docs/planning-artifacts/"
	for path, want := range map[string]bool{
		"/r/" + convJ2Spec: true, convJ2Spec: true, "/r/x" + convJ2Spec: false, "/r/spec.md": false,
		plan + "s5/a.md": true, plan + "s5/x/a.md": true, plan + "s5-b/a.md": true, plan + "s5": false, plan + "s5.md": false,
		plan + "s/a.md": false, plan + "S5/a.md": false, plan + "s\u00e95/a.md": false, plan + "prd.md": false,
		"/planning-artifacts/sx/planning-artifacts/s1/a": true, "planning-artifacts/s5/a.md": false,
	} {
		if got := convJ2InSubject(path); got != want {
			t.Errorf("%q in a sprint: %v", path, got)
		}
	}
	for name, want := range map[string][2]bool{
		"prd-repair-p1.md": {true, true}, "-repair-p.md": {true, true}, "a-repair-adv-p1.md": {false, true},
		"repair.md": {false, true}, ".a-repair-p1.md": {false, false}, "a-repair-p1.txt": {false, false}, "a-Repair-p1.md": {false, false},
		"a-repair-p": {false, false}, "a-r\u00e9pair-p1.md": {false, false}, "": {false, false},
	} {
		if got := [2]bool{convJ2RepairName(name), convJ2SubjectName(name)}; got != want {
			t.Errorf("%q: %v", name, got)
		}
	}
	a := convJ2TestSha("a")
	for v, want := range map[string]bool{a: true, a[1:]: false, a + "a": false, a[1:] + "g": false, a[1:] + "\u00e9": false, a[2:] + "\u00e9": false, a[1:] + "\v": false} {
		if got := convJ2IsSha(v); got != want {
			t.Errorf("%q is a sha: %v", v, got)
		}
	}
}

func TestConvJ2Token(t *testing.T) {
	words := convJ2LowAll([]string{"SPEC=ABC", "arch@DEF", "SPEC=X", "Y=", "BARE"})
	if want := []string{"SPEC=abc", "arch@def", "SPEC=x", "Y=", "bare"}; !reflect.DeepEqual(words, want) {
		t.Errorf("lowered: %q", words)
	}
	for stem, want := range map[string]string{"SPEC": "abc", "spec": "", "SPE": "", "arch": "def", "Y": "", "bare": "", "PEC": "", "no": ""} {
		if got := convJ2Token(stem, words); got != want {
			t.Errorf("%s: %q, want %q", stem, got, want)
		}
	}
}

func TestConvJ2Walk(t *testing.T) {
	chain := func(n int) (l []convJ2Link) {
		for i := 0; i < n; i++ {
			l = append(l, convJ2Link{convItoa(i), convItoa(i + 1), "r" + convItoa(i)})
		}
		return l
	}
	for _, c := range []struct {
		name, to string
		links    []convJ2Link
		end      string
		forks    string
		once     string
	}{
		{"no link", "1", nil, "incomplete", "", "incomplete"},
		{"one", "1", chain(1), "complete", "", "complete"},
		{"out of order", "2", []convJ2Link{{"1", "2", "b"}, {"0", "1", "a"}}, "complete", "", "complete"},
		{"a break", "3", []convJ2Link{{"0", "1", "a"}, {"2", "3", "b"}}, "incomplete", "", "incomplete"},
		{"backwards", "1", []convJ2Link{{"1", "0", "a"}}, "incomplete", "", "incomplete"},
		{"sixty-three", "63", chain(63), "complete", "", "complete"},
		{"sixty-four", "64", chain(64), "incomplete", "", "incomplete"},
		{"a fork", "1", []convJ2Link{{"0", "1", "a"}, {"0", "2", "b"}}, "fork", "a b", "fork"},
		{"a fork past the end", "1", append(chain(1), convJ2Link{"1", "2", "b"}, convJ2Link{"1", "3", "c"}), "complete", "", "complete"},
		{"one pair twice", "1", []convJ2Link{{"0", "1", "a"}, {"0", "1", "b"}}, "fork", "a b", "complete"},
		{"beside one that changes nothing", "1", []convJ2Link{{"0", "0", "a"}, {"0", "1", "b"}}, "fork", "a b", "complete"},
		{"a circle", "9", []convJ2Link{{"0", "1", "a"}, {"1", "0", "b"}}, "incomplete", "", "incomplete"},
	} {
		end, forks := convJ2Walk("0", c.to, c.links)
		if end != c.end || strings.Join(forks, " ") != c.forks {
			t.Errorf("%s: %s %v", c.name, end, forks)
		}
		if end, _ := convJ2Walk("0", c.to, convJ2Once(c.links)); end != c.once {
			t.Errorf("%s, once each: %s", c.name, end)
		}
	}
	if !strings.Contains(convJ2What(convJ2Fork, []string{"a", "b"}), "(a b)") || !strings.Contains(convJ2What(convJ2Incomplete, nil), "no chain") {
		t.Error("how a walk ended")
	}
}

func TestConvJ2Entries(t *testing.T) {
	text := "artifact_sha_before: lost\n" +
		"- **artifact:** `a.md` (the first)\n- artifact_sha_before: AA\n- artifact_sha_before: BB\n- artifact_sha_after:\n- artifact_sha_after: SPEC=CC\varch@DD\n- artifact_sha_after: 22\n" +
		"artifact:\nartifact_sha_before: EE\n" +
		"artifact: b.md\ndisposition: x\nedit: y\nderivation: z\nartifact_sha_after: FF\n" +
		"  ```\nartifact: q.md\nedit: q\n  ```\nartifact_sha_before: 11\n" +
		"artifact: c.md\ndisposition: x\nedit: y\n~~~\nderivation: z\n~~~\n" +
		"artifact: d.md\u00a0x\nderivation: z\n"
	// Whole: every entry, a quoted one too.
	want := []convJ2Entry{
		{"a.md", []string{"aa"}, []string{"SPEC=cc", "arch@dd"}},
		{"b.md", nil, []string{"ff"}},
		{"q.md", []string{"11"}, nil},
		{"c.md", nil, nil},
		{"d.md\u00a0x", nil, nil},
	}
	if got := convJ2Entries([]byte(text), false); !reflect.DeepEqual(got, want) {
		t.Errorf("whole: %q", got)
	}
	// Own: only the entry that is structured itself, the quoted lines not read.
	want = []convJ2Entry{{"b.md", []string{"11"}, []string{"ff"}}}
	if got := convJ2Entries([]byte(text), true); !reflect.DeepEqual(got, want) {
		t.Errorf("own: %q", got)
	}
	entry := func(artifact string) string {
		return "artifact: " + artifact + "\ndisposition: x\nedit: y\nderivation: z\n"
	}
	a, b := convJ2Entry{Artifact: "a.md"}, convJ2Entry{Artifact: "b.md"}
	for _, c := range []struct {
		name, text string
		want       []convJ2Entry
	}{
		{"a line of inline backticks opens no fence", entry("a.md") + "```sh x``` ran\n" + entry("b.md"), []convJ2Entry{a, b}},
		{"an entry quoted three backticks in four", entry("a.md") + "````\n```\n" + entry("q.md") + "```\n````\n" + entry("b.md"), []convJ2Entry{a, b}},
		{"an entry below a fence that never closes", entry("a.md") + "```\n" + entry("b.md"), []convJ2Entry{a}},
	} {
		if got := convJ2Entries([]byte(c.text), true); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestConvJ2FenceReaders(t *testing.T) {
	for text, want := range map[string]int{
		"a\n\v```\n": 2, "\f~~~\n": 1, "\r```\n": 1, "  \v```\n": 1, "```\n~~~\n\v```\n": 3,
		"\t```\n": 0, "  ~~~\n": 0, "```\r\n": 0, "x\v```\n": 0, "\v``\n": 0, "": 0,
	} {
		if got := convJ2OddFence([]byte(text)); got != want {
			t.Errorf("%q: line %d, want %d", text, got, want)
		}
	}
	entry := func(artifact string) string {
		return "artifact: " + artifact + "\ndisposition: x\nedit: y\nderivation: z\n"
	}
	a, b := convJ2Entry{Artifact: "a.md"}, convJ2Entry{Artifact: "b.md"}
	for _, c := range []struct {
		name, text string
		want       []convJ2Entry
	}{
		{"no fence", entry("a.md"), nil},
		{"every fence closed", entry("a.md") + "```\n" + entry("q.md") + "```\n", nil},
		{"an entry below the open fence", entry("a.md") + "```\n" + entry("b.md"), []convJ2Entry{a, b}},
		{"a closed quotation above the open fence stays quoted", "```\n" + entry("q.md") + "```\n" + entry("a.md") + "````\n" + entry("b.md") + "```\n", []convJ2Entry{a, b}},
		{"an entry below the open fence without its labels", entry("a.md") + "```\nartifact: q.md\n", []convJ2Entry{a}},
	} {
		if got := convJ2OpenEntries([]byte(c.text)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: %q", c.name, got)
		}
	}
}

func TestConvJ2Listed(t *testing.T) {
	text := "file: SPEC a/b.md\nfile:\tarch  c d.md \n file: x y\nfile: alone\nfile:x y\nFile: x y\nfile:\u00a0x y\nfile: last z"
	want := [][2]string{{"SPEC", "a/b.md"}, {"arch", "c d.md"}, {"x", "y"}, {"last", "z"}}
	if got := convJ2Listed([]byte(text)); !reflect.DeepEqual(got, want) {
		t.Errorf("%q", got)
	}
}

func TestConvJ2Rows(t *testing.T) {
	a, b := convJ2TestSha("a"), convJ2TestSha("b")
	moved := []convJ2Moved{{"SPEC", "s/" + convJ2Spec, a, b}, {"arch", "s/x.md", a, b}}
	count := func(e convJ2Entry, over string) string {
		s := ""
		for _, r := range convJ2Rows(e, over, "/r/m", "/r", "rec", moved) {
			s += r.Stem + " "
		}
		return s
	}
	lists := convJ2Entry{"", []string{"SPEC=" + a, "arch=" + a}, []string{"SPEC=" + b, "arch@" + b}}
	one := convJ2Entry{"", []string{a}, []string{b}}
	for _, c := range []struct {
		name string
		e    convJ2Entry
		over string
		want string
	}{
		{"lists over the subject", lists, "/r/m", "SPEC arch "},
		{"a pair over the subject", one, "/r/m", ""},
		{"a pair over a file", one, "/r/s/x.md", "arch "},
		{"lists over a file", lists, "/r/s/x.md", ""},
		{"two words over a file", convJ2Entry{"", []string{a, a}, []string{b}}, "/r/s/x.md", ""},
		{"another file", one, "/r/s/y.md", ""},
		{"no sha after", convJ2Entry{"", []string{a}, nil}, "/r/s/x.md", ""},
		{"no sha before", convJ2Entry{"", nil, []string{b}}, "/r/s/x.md", ""},
		{"another case of the stem", convJ2Entry{"", []string{"spec=" + a}, []string{"spec=" + b}}, "/r/m", ""},
	} {
		if got := count(c.e, c.over); got != c.want {
			t.Errorf("%s: %q", c.name, got)
		}
	}
	link := func(x, y string) convJ2Row { return convJ2Row{"SPEC", convJ2Link{x, y, "r"}} }
	c := convJ2TestSha("c")
	for _, k := range []struct {
		name string
		rows []convJ2Row
		want string
	}{
		{"carried", []convJ2Row{link(a, b)}, ""},
		{"beside a same pair and one that changes nothing", []convJ2Row{link(a, a), link(a, b), link(a, b)}, ""},
		{"another stem's", []convJ2Row{{"arch", convJ2Link{a, b, "r"}}}, "no chain"},
		{"a fork", []convJ2Row{link(a, b), link(a, c)}, "forks"},
	} {
		if got := convJ2Unproved(moved[0], k.rows); (k.want == "") != (got == "") || !strings.Contains(got, k.want) {
			t.Errorf("%s: %q", k.name, got)
		}
	}
	if got := convJ2Unproved(convJ2Moved{"SPEC", "a b.md", a, b}, []convJ2Row{link(a, b)}); !strings.Contains(got, "blank") {
		t.Errorf("a path with a blank: %q", got)
	}
}

func TestConvJ2StoryIDs(t *testing.T) {
	const table = "| id | Story ID |\n|---|:-:|\n"
	for _, c := range []struct{ name, text, ids, unread string }{
		{"the column, not the row's own id", table + "| ST319-2.3-01 | 2.3a |\n| ST319-2.3-02 | 2.3a |\n| ST319-1.1-01 | 1.1 |\n", "1.1 2.3a", ""},
		{"a sprint prefix", table + "| S5-1.1-AC1 | S323-1.1 |\n", "1.1", ""},
		{"a backtick row", "| `story` | story |\n|--|--|\n| `S1.1-AC1` | 4.5 |\n", "4.5", ""},
		{"two ids in a cell", table + "| ST1-1 | 1.1, 1.2 |\n| ST1-2 | none |\n", "", "1.1, 1.2"},
		{"a row of another kind", table + "| 1.1 | 1.1 |\n", "", ""},
		{"a row cut short", table + "| ST1-1\n", "", ""},
		{"no such column, under a heading", "## Story 2.3a: x\n| id | case |\n|--|--|\n| S1.1-AC1 | y |\n", "2.3a", ""},
		{"another heading ends it", "## Story 2.3\n### Notes\n| S1.1-AC1 | y |\n", "", ""},
		{"text does not end it", "## Story 2.3\nNotes\n| S1.1-AC1 | y |\n", "2.3", ""},
		{"text ends a table", "## Story 2.3\n" + table + "x\n| ST1-1 | 9.9 |\n", "2.3", ""},
		{"a no-break space in the head", "| id | story\u00a0id |\n|--|--|\n| ST1-1 | 1.1 |\n", "", ""},
		{"an accented id", table + "| ST1-1 | 1.1\u00e9 |\n", "", "1.1\u00e9"},
		{"a vertical tab beside the id", table + "| ST1-1 | 1.1\v |\n", "", "1.1\v"},
		{"a heading cut at a NUL", "## \x00 Story 2.3\n| S1.1-AC1 | y |\n", "", ""},
		{"no bar after the last cell", table + "| ST1-1 | 1.1\n", "", ""},
		{"nothing", "", "", ""},
	} {
		ids, unread := convJ2StoryIDs([]byte(c.text))
		if strings.Join(ids, " ") != c.ids || strings.Join(unread, " ") != c.unread {
			t.Errorf("%s: %q %q", c.name, ids, unread)
		}
	}
	if got := convJ2StoryDiff([]string{"1", "2"}, []string{"2", "3", "4"}); got != "-1 +3 +4" {
		t.Errorf("diff: %q", got)
	}
	if got := convJ2StoryDiff([]string{"1"}, []string{"1"}); got != "" {
		t.Errorf("no diff: %q", got)
	}
}

// convJ2TestTriple is one structured entry of a repair record.
func convJ2TestTriple(artifact, before, after string) string {
	return "artifact: " + artifact + "\nartifact_sha_before: " + before + "\nartifact_sha_after: " + after + "\n" + convHTestGood
}

// convJ2TestMet writes a one-pass series that met over an artifact.
func convJ2TestMet(t *testing.T, w base.World, artifact, sha string) {
	t.Helper()
	convTestPut(t, w, convHTestDir+"a-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0",
		"artifact: "+artifact, "artifact_sha: "+sha, "invoked_at: "+convHTestAfter))
}

// convJ2TestRun runs the arm over that series; seen is what it found.
func convJ2TestRun(t *testing.T, w base.World, stamp func(string) (string, string)) (seen string, res *base.Result) {
	t.Helper()
	r := convTestOpen(t, w, convModeFull, "--series", convHTestDir+"a-adversarial-")
	r.j2.stamp = stamp
	res = r.convArmJ2()
	for _, f := range r.findings {
		if strings.Count(f.Text, "Fix:") != 1 {
			t.Errorf("%s", f.Text)
		}
	}
	return convHTestSeen(r), res
}

func TestConvArmJ2One(t *testing.T) {
	basetest.Beside(t)
	const spec = convHTestDir + convJ2Spec
	was, mid := convSha([]byte("one\n")), convJ2TestSha("c")
	disk := convSha([]byte("two\n"))
	other := convJ2TestSha("d")
	type files map[string]string
	one := func(text string) files { return files{"a-repair-p1.md": text} }
	first, later := convJ2TestTriple(spec, was, mid), convJ2TestTriple(spec, mid, disk)
	forked := convJ2TestTriple(spec, mid, other)
	fork := []string{"FAIL converge-j2", "a-repair-p1.md a-repair-p1.md", "history forks"}
	odd := func(line string) []string {
		return []string{"FAIL converge-j2", "cannot all be read", "a-repair-p1.md: line " + line + " holds a code fence behind a blank that is no plain space"}
	}
	for _, c := range []struct {
		name          string
		artifact, sha string
		files         files
		want          []string
	}{
		{"unmoved", spec, disk, nil, nil},
		{"unmoved, raised letters and a blank after", spec, base.UpperASCII(disk) + " ", nil, nil},
		{"moved", spec, was, nil, []string{"FAIL converge-j2", convJ2Spec, was, disk, "no chain"}},
		{"moved, a carriage return after the path", spec + "\r", was, nil, []string{"FAIL"}},
		{"moved, found from the pass upward", convJ2Spec, was, nil, []string{"FAIL"}},
		{"repaired", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, base.UpperASCII(disk))}, nil},
		{"repaired twice", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid), "b-repair-p9.md": convJ2TestTriple(spec, mid, disk)}, nil},
		{"a record of another name", spec, was, files{"a-repair-adv.md": convJ2TestTriple(spec, was, disk)}, []string{"no chain"}},
		{"a record not structured", spec, was, files{"a-repair-p1.md": strings.Replace(convJ2TestTriple(spec, was, disk), "derivation", "d", 1)}, []string{"no chain"}},
		{"a record over another file", spec, was, files{"a-repair-p1.md": convJ2TestTriple(convHTestDir+"a-adversarial-p1.md", was, disk)}, []string{"no chain"}},
		{"the same file, spelled otherwise", spec, was, files{"a-repair-p1.md": convJ2TestTriple("./"+spec, was, disk)}, []string{"no chain"}},
		{"a fork", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was, mid)}, []string{"FAIL", "a-repair-p1.md b-repair-p1.md", "forks"}},
		{"a fork behind a NUL", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was+"\x00x", mid)}, []string{"FAIL", "b-repair-p1.md: line 2 holds a NUL"}},
		{"a fork behind a wide blank", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was+"\u00a0x", mid)}, []string{"FAIL", "line 2 holds a blank", "`artifact_sha_before`"}},
		{"a fork whose sha opens with a letter", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was, "\u00e9"+mid[1:])}, []string{"FAIL", "line 3 holds a character outside ASCII"}},
		{"a fork whose sha a vertical tab and a pair follow", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was, "\u00e9"+mid[1:]+"\vx=1")}, []string{"FAIL", "line 3 holds a character outside ASCII"}},
		{"one repair in two records", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk), "b-repair-p1.md": convJ2TestTriple(spec, was, disk)}, nil},
		{"a later entry completes it", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid) + convJ2TestTriple(spec, mid, disk+" x")}, nil},
		{"a later entry over another file", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid) + convJ2TestTriple("x.md", mid, disk)}, []string{"no chain"}},
		{"a later entry not structured itself", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid) + "artifact: " + spec + "\nartifact_sha_before: " + mid + "\nartifact_sha_after: " + disk + "\n"}, []string{"no chain"}},
		{"a later entry does not undo a whole chain", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, disk) + convJ2TestTriple(spec, was, mid)}, nil},
		{"a later entry below a line of inline backticks", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid) + "```x``` text\n" + convJ2TestTriple(spec, mid, disk)}, nil},
		{"a later entry only quoted, three backticks in four", spec, was, files{"a-repair-p1.md": convJ2TestTriple(spec, was, mid) + "````\n```\n" + convJ2TestTriple(spec, mid, disk) + "```\n````\n"}, []string{"FAIL converge-j2", "no chain of repair records"}},
		{"refused now: a needed later entry below a fence that a marker with words after it does not close", spec, was, one(first + "```\nx\n``` done\n" + later), []string{"FAIL converge-j2", "no chain of repair records"}},
		{"refused now: a needed later entry in a record with a fence mark behind a vertical tab", spec, was, one(first + "\v```\nx\n\v```\n" + later), odd("7")},
		{"a fence mark behind a vertical tab closes nothing and is named", spec, was, one(first + "```\n~~~\n\v```\n" + later + "```\n"), odd("9")},
		{"a fence mark behind a tab closes", spec, was, one(first + "```\n~~~\n\t```\n" + later + "```\n"), nil},
		{"a fence mark behind a vertical tab where the first entry reaches the disk", spec, was, one(convJ2TestTriple(spec, was, disk) + "```\n\v```\n"), nil},
		{"a fork below a fence left open", spec, was, one(first + later + "````\nx\n```\n" + forked), fork},
		{"refused now: a fork below a bare fence that never closes", spec, was, one(first + later + "```\n" + forked), fork},
		{"a fork below a marker with words after it", spec, was, one(first + later + "```\nx\n``` done\n" + forked), fork},
		{"a second start only quoted in a closed fence", spec, was, one(first + later + "````\n" + forked + "````\n"), nil},
		{"a fence left open whose lower entry would complete the chain", spec, was, one(first + "```\n" + later), []string{"FAIL converge-j2", "no chain of repair records"}},
		{"an entry between fence marks behind vertical tabs", spec, was, one(first + later + "\v````\nx\n\v```\n" + forked + "````\n"), odd("13")},
		{"two shas", spec, was + " " + was, nil, []string{"UNJUDGED J2\tunreadable"}},
		{"two shas and a tab", spec, was + "\t" + was, nil, []string{"UNJUDGED J2\tunreadable"}},
		{"a letter more, in ASCII", spec, was + "a", nil, []string{"UNJUDGED J2\tunreadable"}},
		{"a word", spec, "none", nil, []string{"UNJUDGED J2\tunreadable"}},
		{"a no-break space alone", spec, "\u00a0", nil, []string{"FAIL converge-j2"}},
		{"a control byte after", spec, was + "\x01", nil, []string{"FAIL converge-j2"}},
		{"a no-break space after", spec, was + "\u00a0", nil, []string{"FAIL converge-j2", "\\u00a0"}},
		{"an em space after", spec, was + "\u2003", nil, []string{"FAIL converge-j2", "outside printable ASCII"}},
		{"a no-break space after, unmoved", spec, disk + "\u00a0", nil, []string{"FAIL converge-j2"}},
		{"a vertical tab after, unmoved", spec, disk + "\v", nil, nil},
		{"a letter more", spec, disk + "é", nil, []string{"FAIL converge-j2"}},
		{"no sha", spec, "", nil, []string{"UNJUDGED J2\tunreadable"}},
		{"blanks for a sha", spec, "\t \v", nil, []string{"UNJUDGED J2\tunreadable"}},
		{"another file, no single sha", convTestDoc("prd"), was + "\u00a0", nil, nil},
		{"gone", convHTestDir + "gone.md", was, nil, []string{"UNJUDGED J2\tsubject-moved"}},
		{"gone, of no sprint", convTestDoc("gone"), was, nil, nil},
		{"a file of no sprint", convTestDoc("prd"), was, nil, nil},
		{"a link into the sprint", convTestDoc("link"), was, nil, []string{"FAIL"}},
		{"a directory", "docs/planning-artifacts/s5/", was, nil, nil},
		{"nothing named", "", was, nil, nil},
	} {
		w, _ := basetest.World(t)
		convTestPut(t, w, spec, "two\n")
		convTestPut(t, w, convTestDoc("prd"), "two\n")
		if err := os.Symlink("planning-artifacts/s5/"+convJ2Spec, w.Root+"/"+convTestDoc("link")); err != nil {
			t.Fatal(err)
		}
		for n, text := range c.files {
			convTestPut(t, w, convHTestDir+n, text)
		}
		convJ2TestMet(t, w, c.artifact, c.sha)
		var asked []string
		seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &asked))
		if res != nil || (c.want == nil && seen != "UNJUDGED ") {
			t.Errorf("%s: %+v %s", c.name, res, seen)
		}
		if len(asked) > 0 && asked[0] != convJ2Release {
			t.Errorf("%s: asked %v", c.name, asked)
		}
		convHTestWant(t, c.name, seen, c.want...)
	}
}

func TestConvArmJ2Gates(t *testing.T) {
	basetest.Beside(t)
	const spec = convHTestDir + convJ2Spec
	was := convSha([]byte("one\n"))
	w, _ := basetest.World(t)
	p := convTestPut(t, w, spec, "two\n")
	convJ2TestMet(t, w, spec, was)
	for _, c := range []struct{ stamp, state, want string }{
		{"2026-05-01T00:00:00Z", "ok", "UNJUDGED J2\tlegacy"},
		{"", "no-stamp", "UNJUDGED J2\tno-stamp"},
		{"", "shallow", "UNJUDGED J2\tno-history"},
	} {
		if seen, res := convJ2TestRun(t, w, convHTestReader(c.stamp, c.state, nil)); res != nil || seen != c.want {
			t.Errorf("%s: %+v %s", c.state, res, seen)
		}
	}
	if seen, res := convJ2TestRun(t, w, nil); res == nil || res.Exit != 2 || seen != "UNJUDGED " {
		t.Errorf("no reader: %+v %s", res, seen)
	}
	// A sha no one can read is dated as any finding of the arm.
	convJ2TestMet(t, w, spec, was+"\u00a0")
	if seen, res := convJ2TestRun(t, w, convHTestReader("2026-05-01T00:00:00Z", "ok", nil)); res != nil || seen != "UNJUDGED J2\tlegacy" {
		t.Errorf("no single sha, opened before: %+v %s", res, seen)
	}
	convJ2TestMet(t, w, spec, was)
	// A series that has not met is not judged, and neither is a run with no pass.
	convTestPut(t, w, convHTestDir+"a-adversarial-p2.md", convTestPass("verdict: EXIT_CONDITION_NOT_MET", "findings_critical: 0", "findings_major: 9", "artifact: "+spec, "artifact_sha: "+was))
	if seen, res := convJ2TestRun(t, w, nil); res != nil || seen != "UNJUDGED " {
		t.Errorf("not met: %+v %s", res, seen)
	}
	if res := (&convRun{w: w}).convArmJ2(); res != nil {
		t.Errorf("no pass: %+v", res)
	}
	if os.Getuid() == 0 {
		return
	}
	if err := os.Remove(w.Root + "/" + convHTestDir + "a-adversarial-p2.md"); err != nil {
		t.Fatal(err)
	}
	closed := w.Root + "/" + convHTestDir + "closed"
	if err := os.Mkdir(closed, 0); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Chmod(closed, 0o755) })
	if _, err := convJ2Resolve(w, convHTestDir+"a-adversarial-p1.md", "closed/x.md"); err == nil {
		t.Error("a file nothing may look at reads as absent")
	}
	rec := convTestPut(t, w, convHTestDir+"a-repair-p1.md", "x")
	for _, f := range []string{rec, p} {
		if err := os.Chmod(f, 0); err != nil {
			t.Fatal(err)
		}
		if seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", nil)); res == nil || res.Exit != 2 || seen != "UNJUDGED " {
			t.Errorf("unreadable %s: %+v %s", f, res, seen)
		}
	}
}

func TestConvArmJ2Stories(t *testing.T) {
	basetest.Beside(t)
	const file = convHTestDir + convJ2Strategy
	const head = "| id | story |\n|--|--|\n"
	const old = head + "| ST5-2.3-01 | 2.3 |\n"
	for _, c := range []struct {
		name, was, now, committed, stamp string
		want                             string
	}{
		{"one story split", old, head + "| ST5-2.3-01 | 2.3a |\n", old, convHTestStamp, "FAIL converge-j2"},
		{"one story split, opened before", old, head + "| ST5-2.3-01 | 2.3a |\n", old, "2026-05-01T00:00:00Z", "UNJUDGED J2\tlegacy"},
		{"the same stories", old, old + "more\n", old, convHTestStamp, ""},
		{"never committed", old, head + "| ST5-2.3-01 | 2.3a |\n", "x\n", convHTestStamp, "UNJUDGED J2\tno-history"},
		{"no story on disk", old, "x\n", old, convHTestStamp, "UNJUDGED J2\tunreadable"},
		{"no story notarized", "x\n", old, "x\n", convHTestStamp, "UNJUDGED J2\tunreadable"},
		{"a cell of two stories", old, old + "| ST5-2.4-01 | 2.4, 2.5 |\n", old, convHTestStamp, "UNJUDGED J2\tambiguous"},
	} {
		w, _ := basetest.WorldToChange(t, basetest.OnlyThisTest)
		convTestPut(t, w, file, c.committed)
		convTestGit(t, w, w.Root, "", "add", "-f", file)
		convTestGit(t, w, w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "a")
		convTestPut(t, w, file, "between\n")
		convTestGit(t, w, w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-am", "b")
		convTestPut(t, w, file, c.now)
		was, now := convSha([]byte(c.was)), convSha([]byte(c.now))
		convTestPut(t, w, convHTestDir+"a-repair-p1.md", convJ2TestTriple(file, was, now))
		convJ2TestMet(t, w, file, was)
		var asked []string
		seen, res := convJ2TestRun(t, w, convHTestReader(c.stamp, "ok", &asked))
		if res != nil || (c.want == "" && seen != "UNJUDGED ") {
			t.Errorf("%s: %+v %s", c.name, res, seen)
		}
		if len(asked) > 0 && asked[0] != convJ2StoryRelease {
			t.Errorf("%s: asked %v", c.name, asked)
		}
		convHTestWant(t, c.name, seen, c.want)
		if strings.HasPrefix(c.want, "FAIL") {
			convHTestWant(t, c.name, seen, "(-2.3 +2.3a)")
		}
	}
}

func TestConvArmJ2Subject(t *testing.T) {
	basetest.Beside(t)
	const spec, arch = convHTestDir + convJ2Spec, convHTestDir + "arch.md"
	const manifest = convHTestDir + convJ2Manifest
	old, disk := convSha([]byte("one\n")), convSha([]byte("two\n"))
	list := "SPEC=" + old + " arch=" + disk + " prd=" + old
	good := "file: SPEC " + spec + "\nfile: arch " + arch + "\nfile: prd " + convTestDoc("prd") + "\n"
	lists := convJ2TestTriple(manifest, "SPEC="+old+" arch="+disk, "SPEC="+disk+" arch="+disk)
	type files map[string]string
	for _, c := range []struct {
		name      string
		text      string
		sha       string
		files     files
		want      []string
		notWanted string
	}{
		{"unmoved", good, "SPEC=" + base.UpperASCII(disk) + " arch@" + disk, nil, nil, ""},
		{"unmoved, a blank in its path", good + "file: b " + convHTestDir + "b c.md\n", "SPEC=" + disk + " arch=" + disk + " b=" + disk, nil, nil, ""},
		{"moved, a blank in its path", good + "file: b " + convHTestDir + "b c.md\n", "SPEC=" + disk + " arch=" + disk + " b=" + old, files{"a-repair-p1.md": convJ2TestTriple(manifest, "b="+old, "b="+disk)}, []string{"FAIL", "holds a blank"}, ""},
		{"moved, a wide blank in its path", good + "file: b " + convHTestDir + "b\u00a0c.md\n", "SPEC=" + disk + " arch=" + disk + " b=" + old, files{"a-repair-p1.md": convJ2TestTriple(manifest, "b="+old, "b="+disk)}, []string{"FAIL", "holds a blank"}, ""},
		{"a fork behind a wide blank", good, list, files{"a-repair-p1.md": lists, "b-repair-p1.md": "\u00a0" + convJ2TestTriple(spec, old, convJ2TestSha("c"))}, []string{"FAIL", "line 1 holds a blank", "ahead of `artifact`"}, ""},
		{"one moved", good, list, nil, []string{"FAIL converge-j2", convJ2Manifest, "SPEC (" + spec + "): notarized " + old + ", on disk " + disk, "no chain"}, "arch ("},
		{"carried by the lists", good, list, files{"a-repair-p1.md": lists}, nil, ""},
		{"carried by the file's own entry", good, list, files{"requirements-repair-el.md": convJ2TestTriple("x.md", old, disk) + "artifact: " + spec + "\nartifact_sha_before: " + old + "\nartifact_sha_after: " + disk + "\n"}, nil, ""},
		{"by both", good, list, files{"a-repair-p1.md": lists + convJ2TestTriple(spec, old, disk)}, nil, ""},
		{"a record not structured", good, list, files{"a-repair-p1.md": strings.Replace(lists, "edit", "e", 1)}, []string{"FAIL"}, ""},
		{"a line below the block", "file: arch " + arch + "\nREQUIREMENTS_SUBJECT_END\nfile: SPEC " + spec + "\n", list, nil, []string{"SPEC ("}, ""},
		{"another case of the stem", good, "spec=" + old + " arch=" + disk, nil, []string{"UNJUDGED J2\tunreadable"}, "FAIL"},
		{"no list", good, "zz", nil, []string{"UNJUDGED J2\tunreadable"}, ""},
		{"one sha and a no-break space for a list", good, old + "\u00a0", nil, []string{"FAIL converge-j2", "outside printable ASCII"}, ""},
		{"the first file is gone", "file: x " + convTestDoc("gone") + "\n" + good, list, nil, []string{"UNJUDGED J2\tsubject-moved"}, "FAIL"},
		{"no file listed", "x\n", list, nil, []string{"UNJUDGED J2\tsubject-moved"}, ""},
		{"a later file of no sprint is gone", good + "file: gone " + convTestDoc("gone") + "\n", "SPEC=" + disk + " arch=" + disk, nil, nil, ""},
		{"carried by lists over the subject through a link", good, list, files{"a-repair-p1.md": strings.Replace(lists, manifest, "docs/alias/"+convJ2Manifest, 1)}, nil, ""},
		{"a later file is gone", good + "file: gone " + convHTestDir + "gone.md\n", "SPEC=" + disk + " arch=" + disk, nil, []string{"UNJUDGED J2\tsubject-moved"}, "FAIL"},
	} {
		w, _ := basetest.World(t)
		for _, f := range []string{spec, arch, convTestDoc("prd"), convHTestDir + "b c.md", convHTestDir + "b\u00a0c.md"} {
			convTestPut(t, w, f, "two\n")
		}
		convTestPut(t, w, manifest, c.text)
		if err := os.Symlink("planning-artifacts/s5", w.Root+"/docs/alias"); err != nil {
			t.Fatal(err)
		}
		for n, text := range c.files {
			convTestPut(t, w, convHTestDir+n, text)
		}
		convJ2TestMet(t, w, manifest, c.sha)
		var asked []string
		seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &asked))
		if res != nil || (c.want == nil && seen != "UNJUDGED ") || (c.notWanted != "" && strings.Contains(seen, c.notWanted)) {
			t.Errorf("%s: %+v %s", c.name, res, seen)
		}
		release := convJ2SubjectRelease
		if !strings.Contains(c.sha, "=") {
			release = convJ2Release
		}
		if len(asked) > 0 && asked[0] != release {
			t.Errorf("%s: asked %v", c.name, asked)
		}
		convHTestWant(t, c.name, seen, c.want...)
	}
}

// A subject that is not the one of the sprint the pass stands in is not judged.
func TestConvArmJ2OtherSubject(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	other := "docs/planning-artifacts/s6/" + convJ2Manifest
	convTestPut(t, w, other, "file: SPEC "+convHTestDir+convJ2Spec+"\n")
	convTestPut(t, w, convHTestDir+convJ2Spec, "two\n")
	convJ2TestMet(t, w, other, "SPEC="+convSha([]byte("one\n")))
	if seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", nil)); res != nil || seen != "UNJUDGED J2\tambiguous" {
		t.Errorf("%+v %s", res, seen)
	}
}

// Neither is one in a directory that is no sprint's.
func TestConvArmJ2NoSprint(t *testing.T) {
	basetest.Beside(t)
	for _, d := range []string{"x5", "sx", "s", "S5", "s\u00e95"} {
		w, _ := basetest.World(t)
		at := "docs/planning-artifacts/" + d + "/"
		convTestPut(t, w, at+convJ2Manifest, "file: SPEC "+at+convJ2Spec+"\n")
		convTestPut(t, w, at+convJ2Spec, "two\n")
		convTestPut(t, w, at+"a-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0",
			"artifact: "+convJ2Manifest, "artifact_sha: SPEC="+convSha([]byte("one\n"))))
		r := convTestOpen(t, w, convModeFull, "--series", at+"a-adversarial-")
		if res := r.convArmJ2(); res != nil || convHTestSeen(r) != "UNJUDGED J2\tambiguous" {
			t.Errorf("%s: %+v %s", d, res, convHTestSeen(r))
		}
	}
}

func TestConvJ2Resolve(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.In("a/b"))
	convTestPut(t, w, "x.md", "x")
	convTestPut(t, w, "a/x.md", "x")
	convTestPut(t, w, "a/b/d/y.md", "x")
	for _, c := range []struct{ from, token, want string }{
		{"d/p1.md", "y.md", "/a/b/d/y.md"},
		{"d/p1.md", "x.md", "/a/x.md"},
		{w.Root + "/p1.md", "x.md", "/x.md"},
		{"p1.md", "d/y.md", "/a/b/d/y.md"},
		{"d/p1.md", w.Root + "/x.md", "/x.md"},
		{"d/p1.md", w.Root + "/no.md", ""},
		{"d/p1.md", "X.md\u00a0", ""},
		{"d/p1.md", "d", ""},
		{"d/p1.md", "x.md/", ""},
		{"d/p1.md", "x.md, y.md", ""},
		{"d/p1.md", "", ""},
	} {
		if c.want != "" {
			c.want = w.Root + c.want
		}
		if got, err := convJ2Resolve(w, c.from, c.token); err != nil || got != c.want {
			t.Errorf("%q from %q: %q %v", c.token, c.from, got, err)
		}
	}
}

// A record is read only when a file of the subject moved; a file that cannot be read is no answer.
func TestConvArmJ2SubjectUnreadable(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("root reads every file")
	}
	const spec = convHTestDir + convJ2Spec
	w, _ := basetest.World(t)
	file := convTestPut(t, w, spec, "two\n")
	convTestPut(t, w, convHTestDir+convJ2Manifest, "file: SPEC "+spec+"\n")
	rec := convTestPut(t, w, convHTestDir+"a-repair-p1.md", "x")
	convJ2TestMet(t, w, convHTestDir+convJ2Manifest, "SPEC="+convSha([]byte("two\n")))
	for _, c := range []struct {
		closed string
		fault  bool
	}{{rec, false}, {file, true}} {
		if err := os.Chmod(c.closed, 0); err != nil {
			t.Fatal(err)
		}
		if seen, res := convJ2TestRun(t, w, nil); (res != nil) != c.fault || seen != "UNJUDGED " {
			t.Errorf("%s: %+v %s", c.closed, res, seen)
		}
	}
}

// A sprint's story that stands as a stamp leaves it is held without its block, and only that.
func TestConvArmJ2Stamped(t *testing.T) {
	basetest.Beside(t)
	const story = convHTestDir + "stories/story-1.md"
	const outside = convHTestDir + "notes/story-1.md"
	schema, err := os.ReadFile("../../../../schemas/" + prov.SchemaFile)
	if err != nil {
		t.Fatal(err)
	}
	body := "one\n"
	stamped := body + "\n<!-- " + prov.Marker + "\nverdict: EXIT_CONDITION_MET\n" + prov.MarkerEnd + " -->\n"
	was, mid, other := convSha([]byte(body)), convJ2TestSha("c"), convJ2TestSha("d")
	earlier := convJ2TestSha("e")
	chain := convJ2TestTriple(story, earlier, mid) + convJ2TestTriple(story, mid, was)
	for _, c := range []struct {
		name, artifact, sha, record string
		noSchema, passes            bool
	}{
		{"stamped", story, was, "", false, true},
		{"a chain to the body", story, earlier, chain, false, true},
		{"a fork below a fence left open", story, earlier, chain + "```\n" + convJ2TestTriple(story, mid, other), false, false},
		{"not a story", outside, was, "", false, false},
		{"no schema", story, was, "", true, false},
	} {
		w, control := basetest.World(t)
		if !c.noSchema {
			convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
		}
		convTestPut(t, w, c.artifact, stamped)
		if c.record != "" {
			convTestPut(t, w, convHTestDir+"a-repair-p1.md", c.record)
		}
		convJ2TestMet(t, w, c.artifact, c.sha)
		var asked []string
		seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &asked))
		switch {
		case c.noSchema:
			if said := control.Stdout() + control.Stderr(); res == nil || res.Exit != 2 || !strings.Contains(said, "cannot be held against its provenance block") {
				t.Errorf("%s: %+v %s", c.name, res, said)
			}
		case res != nil || (c.passes && seen != "UNJUDGED "):
			t.Errorf("%s: %+v %s", c.name, res, seen)
		case !c.passes:
			convHTestWant(t, c.name, seen, "FAIL converge-j2", "no chain of repair records")
		}
	}
}

// A pass that lists its stories with their shas holds each of them as one notarized file, whatever it names as
// its artifact.
func TestConvArmJ2List(t *testing.T) {
	basetest.Beside(t)
	const dir = convHTestDir + "stories/"
	const one, two = dir + "story-1.md", dir + "story-2.md"
	schema, err := os.ReadFile("../../../../schemas/" + prov.SchemaFile)
	if err != nil {
		t.Fatal(err)
	}
	first, second := "one\n", "criterion\n"
	stamped := func(body string) string {
		return body + "\n<!-- " + prov.Marker + "\nverdict: EXIT_CONDITION_MET\n" + prov.MarkerEnd + " -->\n"
	}
	sha := func(s string) string { return convSha([]byte(s)) }
	was, edited := sha(second), "criterion, edited\n"
	list := "story-1@" + sha(first) + " story-2=" + was
	chain := convJ2TestTriple(two, was, sha(edited))
	// A repair of both stories as the join of two shard records writes it: each part's own entry, the second story's last.
	part := func(story, before, after string) []byte {
		return []byte("- artifact: " + story + "\n- artifact_sha_before: " + before + "\n- artifact_sha_after: " + after + "\n" + convHTestGood)
	}
	firstEdited := "one, edited\n"
	joined := string(record.JoinRecordRender(record.JoinRecord{Mode: record.JoinRecordFiles, Artifact: "stories", Sprint: "5", Pass: "1",
		Parts: []record.JoinRecordPart{{Name: "1.md", Data: part(one, sha(first), sha(firstEdited))}, {Name: "2.md", Data: part(two, was, sha(edited))}}}))
	old := "2026-05-01T00:00:00Z"
	for _, c := range []struct {
		name, one, two, record, list, stamp string
		want                                []string
	}{
		{"unmoved", first, second, "", list, convHTestStamp, nil},
		{"both stamped", stamped(first), stamped(second), "", list, convHTestStamp, nil},
		{"the second edited", first, edited, "", list, convHTestStamp, []string{"FAIL converge-j2", "story-2.md", "no chain of repair records"}},
		{"the second edited below its block", stamped(first), stamped(edited), "", list, convHTestStamp, []string{"FAIL converge-j2", "story-2.md"}},
		{"a recorded repair", first, edited, chain, list, convHTestStamp, nil},
		{"both repaired, one joined record", firstEdited, edited, joined, list, convHTestStamp, nil},
		{"a recorded repair, then stamped", stamped(first), stamped(edited), chain, list, convHTestStamp, nil},
		{"opened before", first, edited, "", list, old, []string{"UNJUDGED J2\tlegacy"}},
		{"a story that is gone", first, second, "", list + " story-3@" + was, convHTestStamp, []string{"UNJUDGED J2\tsubject-moved"}},
		{"a word that is no pair", first, second, "", list + " story-3", convHTestStamp, []string{"UNJUDGED J2\tunreadable"}},
	} {
		for _, artifact := range []string{dir, one} {
			w, _ := basetest.World(t)
			convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
			rel, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
			convTestPut(t, w, rel, convSceneSchema(t, "sprint-status.json"))
			convTestPut(t, w, one, c.one)
			convTestPut(t, w, two, c.two)
			if c.record != "" {
				convTestPut(t, w, convHTestDir+"a-repair-p1.md", c.record)
			}
			convJ2TestMet(t, w, artifact, c.list)
			var asked []string
			seen, res := convJ2TestRun(t, w, convHTestReader(c.stamp, "ok", &asked))
			if res != nil || (c.want == nil && seen != "UNJUDGED ") {
				t.Errorf("%s, %s: %+v %s", c.name, artifact, res, seen)
			}
			if len(asked) > 0 && asked[0] != "0.1563.0" {
				t.Errorf("%s, %s: asked %v", c.name, artifact, asked)
			}
			convHTestWant(t, c.name+", "+artifact, seen, c.want...)
		}
	}
	// In a project without the schema that declares where stories lie, a list of stories is not judged and not passed.
	w, _ := basetest.World(t)
	convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
	convTestPut(t, w, one, first)
	convTestPut(t, w, two, second)
	convJ2TestMet(t, w, dir, list)
	var asked []string
	if seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", &asked)); res == nil || res.Exit != 2 || res.Values["outcome"] != "could-not-run" {
		t.Errorf("no schema: %+v %s", res, seen)
	}
	// The series spelled another way, or reached through a link, looks in the same stories and fails the same.
	for _, c := range []struct{ name, cwd, series string }{
		{"plain", "", convHTestDir + "a-adversarial-"},
		{"a dot segment", "", convHTestDir + "./a-adversarial-"},
		{"a doubled slash", "", convHTestDir + "/a-adversarial-"},
		{"from inside the sprint", convHTestDir, "./a-adversarial-"},
		{"through a link", "", "docs/planning-artifacts/current/a-adversarial-"},
	} {
		var opts []basetest.Option
		if c.cwd != "" {
			opts = append(opts, basetest.In(strings.TrimSuffix(c.cwd, "/")))
		}
		w, _ := basetest.World(t, opts...)
		convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
		rel, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
		convTestPut(t, w, rel, convSceneSchema(t, "sprint-status.json"))
		convTestPut(t, w, one, first)
		convTestPut(t, w, two, edited)
		convJ2TestMet(t, w, dir, list)
		if err := os.Symlink("s5", w.Root+"/docs/planning-artifacts/current"); err != nil {
			t.Fatal(err)
		}
		r := convTestOpen(t, w, convModeFull, "--series", c.series)
		r.j2.stamp = convHTestReader(convHTestStamp, "ok", nil)
		if res := r.convArmJ2(); res != nil {
			t.Errorf("%s: %+v", c.name, res)
		}
		convHTestWant(t, c.name, convHTestSeen(r), "FAIL converge-j2", "story-2.md", "no chain of repair records")
	}
	// A state directory, a planning directory or a sprint directory that is a link: the story is still found, and a
	// repair recorded under either spelling holds it.
	const sprint = record.OutputName + "/planning-artifacts/s5"
	const at = sprint + "/"
	const stories = at + "stories/"
	fails := []string{"FAIL converge-j2", "story-2.md", "no chain of repair records"}
	for _, c := range []struct {
		name, link, target, repaired string
		want                         []string
	}{
		{"a linked state directory", record.OutputName, "data/out", stories, nil},
		{"a linked state directory, repaired by its target's name", record.OutputName, "data/out", "data/out/planning-artifacts/s5/stories/", nil},
		{"a linked state directory, edited", record.OutputName, "data/out", "", fails},
		{"a linked planning directory", record.OutputName + "/planning-artifacts", "data/plans", "", fails},
		{"a sprint directory linked to another name", sprint, "archive/nine", "", fails},
	} {
		w, _ := basetest.World(t)
		for _, d := range []string{c.target, convDir(c.link)} {
			if err := os.MkdirAll(w.Root+"/"+d, 0o755); err != nil {
				t.Fatal(err)
			}
		}
		if err := os.Symlink(w.Root+"/"+c.target, w.Root+"/"+c.link); err != nil {
			t.Fatal(err)
		}
		convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
		rel, _ := base.InLayout(w.Layout, "core/schemas/sprint-status.json")
		convTestPut(t, w, rel, convSceneSchema(t, "sprint-status.json"))
		convTestPut(t, w, stories+"story-1.md", first)
		convTestPut(t, w, stories+"story-2.md", edited)
		if c.repaired != "" {
			convTestPut(t, w, at+"a-repair-p1.md", convJ2TestTriple(c.repaired+"story-2.md", was, sha(edited)))
		}
		convTestPut(t, w, at+"a-adversarial-p1.md", convTestPass("verdict: EXIT_CONDITION_MET", "findings_critical: 0", "findings_major: 0",
			"artifact: "+stories, "artifact_sha: "+list, "invoked_at: "+convHTestAfter))
		r := convTestOpen(t, w, convModeFull, "--series", at+"a-adversarial-")
		r.j2.stamp = convHTestReader(convHTestStamp, "ok", nil)
		if res := r.convArmJ2(); res != nil {
			t.Errorf("%s: %+v", c.name, res)
		}
		seen := convHTestSeen(r)
		if c.want == nil && seen != "UNJUDGED " {
			t.Errorf("%s: %s", c.name, seen)
		}
		convHTestWant(t, c.name, seen, c.want...)
	}
}

// A stamped story that is stripped, reviewed and stamped again holds; an edit after that does not.
func TestConvArmJ2Stripped(t *testing.T) {
	basetest.Beside(t)
	const story = convHTestDir + "stories/story-1.md"
	const pass = convHTestDir + "terminal-p1.md"
	schema, err := os.ReadFile("../../../../schemas/" + prov.SchemaFile)
	if err != nil {
		t.Fatal(err)
	}
	w, control := basetest.World(t)
	convTestPut(t, w, "core/schemas/"+prov.SchemaFile, string(schema))
	block := func(at string) string {
		return "<!-- " + prov.Marker + "\nskill: ai-dlc-adversary-review\ninvoked_at: " + at + "\ntool_use_id: toolu_strip0123456789\n" +
			"mode: subagent\nlead_role: steps/a-step.md\nfindings_critical: 0\nfindings_major: 0\nfindings_minor: 0\n" +
			"verdict: EXIT_CONDITION_MET\n" + prov.MarkerEnd + " -->\n"
	}
	file := convTestPut(t, w, story, "criterion\n")
	stamp := func(args ...string) {
		t.Helper()
		if res := prov.Stamp(w, append(args, file)); res.Exit != 0 {
			t.Fatalf("%v: %+v %s%s", args, res, control.Stdout(), control.Stderr())
		}
	}
	first := convTestPut(t, w, pass, block(convHTestAfter))
	stamp("--terminal", first)
	stamp("--strip")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != "criterion\n" {
		t.Fatalf("stripped: %q", data)
	}
	// The verify pass notarizes the stripped bytes, and the stories are stamped from it.
	convJ2TestMet(t, w, story, convSha(data))
	convTestPut(t, w, pass, block("2026-04-03T00:00:00Z"))
	stamp("--terminal", first)
	if seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", nil)); res != nil || seen != "UNJUDGED " {
		t.Errorf("stamped again: %+v %s", res, seen)
	}
	stamped, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	convTestPut(t, w, story, strings.Replace(string(stamped), "criterion", "criterion, edited", 1))
	seen, res := convJ2TestRun(t, w, convHTestReader(convHTestStamp, "ok", nil))
	if res != nil {
		t.Errorf("edited: %+v", res)
	}
	convHTestWant(t, "edited", seen, "FAIL converge-j2", "no chain of repair records")
}
