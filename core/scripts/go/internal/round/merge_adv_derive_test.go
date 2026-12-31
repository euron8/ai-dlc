package round

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func mergeAdvDeriveTestSha(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// mergeAdvDeriveTestList is a part_sha value over the contents, numbered from 1.
func mergeAdvDeriveTestList(contents ...string) string {
	var out []string
	for i, c := range contents {
		out = append(out, fmt.Sprintf("%02d=%s", i+1, mergeAdvDeriveTestSha(c)))
	}
	return strings.Join(out, " ")
}

// mergeAdvDeriveTestPass is a merged pass: its header lines, its map rows and its findings.
func mergeAdvDeriveTestPass(fields []string, rows []string, findings ...string) string {
	s := convTestBlock(fields...)
	if rows != nil {
		s += "\n## Shard ordinal map\n\n```\n" + strings.Join(rows, "\n") + "\n```\n"
	}
	return s + "\n## Findings\n\n" + strings.Join(findings, "\n") + "\n"
}

var mergeAdvDeriveTestMap = []string{"1\t1-9", "2\t10-19", "3\t20-29", "4\t30-39"}

func mergeAdvDeriveTestFields(critical, major int, partSha, partRun string) []string {
	return []string{
		fmt.Sprintf("findings_critical: %d", critical), fmt.Sprintf("findings_major: %d", major),
		"part_sha: " + partSha, "part_run: " + partRun,
	}
}

// Must-not 7, 14: the owed set of a document pass, and every record that widens it to the full map.
func TestMergeAdvDeriveJoinDocument(t *testing.T) {
	const name = "x-adversarial-p1.md"
	list := mergeAdvDeriveTestList
	major := "### F-1 MAJOR broken\nsections: 2"
	in := func(partSha, partRun string) mergeAdvDeriveIn {
		return mergeAdvDeriveIn{Mode: mergeAdvDeriveDocument, Map: mergeAdvDeriveTestMap, PartSha: partSha, PartRun: partRun}
	}
	sound := in(list("a", "b", "c", "d"), "-")
	pred := func(f []string, findings ...string) string {
		return mergeAdvDeriveTestPass(f, mergeAdvDeriveTestMap, findings...)
	}
	fields := func(c, m int) []string { return mergeAdvDeriveTestFields(c, m, list("a", "b", "c", "d"), "-") }
	for _, c := range []struct {
		name string
		in   mergeAdvDeriveIn
		pred string
		owed string
		full string
	}{
		{"nothing changed, nothing open", sound, pred(fields(0, 0)), "", ""},
		{"an open finding's part", sound, pred(fields(0, 1), major), "2", ""},
		{"a minor finding owes nothing", sound, pred(fields(0, 0), "### F-1 MINOR small\nsections: 2"), "", ""},
		{"a changed part", in(list("a", "b", "C", "d"), "-"), pred(fields(0, 0)), "3", ""},
		{"parts that moved are the same parts", in(list("b", "a", "c", "d"), "-"), pred(fields(0, 1), major), "1", ""},
		{"both copies of a doubled part", in(list("a", "a", "c", "d"), "-"), pred(fields(0, 0)), "1 2", ""},
		{"a run is owed whole", in(list("a", "b", "C", "d"), "3,4"), pred(fields(0, 0)), "3 4", ""},
		{"a run with nothing owed in it", in(list("A", "b", "c", "d"), "3,4"), pred(fields(0, 0)), "1", ""},
		{"a paired CRITICAL is headed twice", sound,
			pred(append(fields(1, 0), "findings_critical_paired: 1"), "### F-1 CRITICAL x\nsections: 2", "### F-2 CRITICAL x\nsections: 2,3"), "2 3", ""},

		{"no map", sound, mergeAdvDeriveTestPass(fields(0, 0), nil), "", name + " carries no shard ordinal map"},
		{"counts that are not the headings", sound, pred(fields(0, 2), major), "",
			name + " declares 0 CRITICAL / 2 MAJOR but heads 1 such findings, so its open findings cannot be read"},
		{"no counts", sound, pred([]string{"part_sha: x"}, major), "",
			name + " declares ? CRITICAL / ? MAJOR but heads 1 such findings, so its open findings cannot be read"},
		{"no citation line", sound, pred(fields(0, 1), "### F-1 MAJOR broken"), "",
			"a CRITICAL or MAJOR finding of the predecessor carries 0 citation lines"},
		{"two citation lines", sound, pred(fields(0, 1), major+"\nsections: 3"), "",
			"a CRITICAL or MAJOR finding of the predecessor carries 2 citation lines"},
		{"an empty citation", sound, pred(fields(0, 1), "### F-1 MAJOR broken\nsections:"), "",
			"the predecessor cites ordinal -, outside its own ordinal map"},
		{"a citation outside the map", sound, pred(fields(0, 1), "### F-1 MAJOR broken\nsections: 2, 9"), "",
			"the predecessor cites ordinal 9, outside its own ordinal map"},
		{"no part shas before", sound, pred([]string{"findings_critical: 0", "findings_major: 0"}), "",
			name + " carries no part_sha list (merged by an engine before document-mode narrowing)"},
		{"no part runs before", sound, pred(mergeAdvDeriveTestFields(0, 0, list("a", "b", "c", "d"), "")), "",
			name + " carries no part_run list (merged by an engine before cut-table runs were notarized)"},
		{"too few part shas before", sound, pred(mergeAdvDeriveTestFields(0, 0, list("a", "b"), "-")), "",
			"the part_sha of " + name + " lists 2 parts but its shard ordinal map has 4 rows"},
		{"a run before outside the map", sound, pred(mergeAdvDeriveTestFields(0, 0, list("a", "b", "c", "d"), "4,5")), "",
			"the part_run of " + name + " names ordinal 5, outside its shard ordinal map"},
		{"no part shas now", in("", "-"), pred(fields(0, 0)), "",
			"the current partition carries no part_sha list of its own, so the set it owed cannot be recomputed"},
		{"no part runs now", in(list("a", "b", "c", "d"), ""), pred(fields(0, 0)), "",
			"the current partition carries no part_run list of its own, so the set it owed cannot be recomputed"},
	} {
		owed, full, err := mergeAdvDeriveJoin(c.in, name, []byte(c.pred))
		if err != nil || strings.Join(owed, " ") != c.owed || full != c.full {
			t.Errorf("%s:\n got %v %q %v\nwant [%s] %q", c.name, owed, full, err, c.owed, c.full)
		}
	}
	if _, _, err := mergeAdvDeriveJoin(sound, name, []byte(pred([]string{"findings_critical: 0", "findings_major: 08"}, major))); err == nil {
		t.Error("counts that cannot be summed derived a set")
	}
}

// Must-not 7: a subject's part is its file and its content together.
func TestMergeAdvDeriveJoinSubject(t *testing.T) {
	list := mergeAdvDeriveTestList("a", "b")
	before := mergeAdvDeriveTestPass(mergeAdvDeriveTestFields(0, 0, list, "-"), []string{"1\tone.md", "2\ttwo.md"})
	for _, c := range []struct{ second, owed string }{{"two.md", ""}, {"three.md", "2"}} {
		in := mergeAdvDeriveIn{Mode: mergeAdvDeriveSubject, Map: []string{"1\tone.md", "2\t" + c.second}, PartSha: list, PartRun: "-"}
		owed, full, err := mergeAdvDeriveJoin(in, "p", []byte(before))
		if strings.Join(owed, " ") != c.owed || full != "" || err != nil {
			t.Errorf("%s: %v %q %v", c.second, owed, full, err)
		}
	}
}

func TestMergeAdvDerivePartShas(t *testing.T) {
	sha := mergeAdvDeriveTestSha("a")
	rows := []string{"1\tx", "2\ty"}
	for value, want := range map[string]string{
		"1=" + sha + " 02=" + sha:                     "",
		"1=" + sha:                                    "the part_sha of L lists 1 parts but its shard ordinal map has 2 rows",
		"1=" + sha + " 2=" + sha + " 3=" + sha:        "the part_sha of L lists 3 parts but its shard ordinal map has 2 rows",
		"2=" + sha + " 1=" + sha:                      "the part_sha of L lists ordinal 2 at position 1, where its shard ordinal map has 1",
		"1@" + sha + " 2=" + sha:                      "the part_sha of L is malformed: token 1@" + sha + " is not <ordinal>=<sha256>",
		"1=" + mergeASCIIUpperTest(sha) + " 2=" + sha: "the part_sha of L is malformed: token 1=" + mergeASCIIUpperTest(sha) + " is not <ordinal>=<sha256>",
		"1=" + sha[1:] + " 2=" + sha:                  "the part_sha of L is malformed: token 1=" + sha[1:] + " is not <ordinal>=<sha256>",
		"x=" + sha + " 2=" + sha:                      "the part_sha of L is malformed: token x=" + sha + " is not <ordinal>=<sha256>",
	} {
		if _, why := mergeAdvDerivePartShas("L", value, rows); why != want {
			t.Errorf("%s:\n got %q\nwant %q", value, why, want)
		}
	}
}

func TestMergeAdvDerivePartRuns(t *testing.T) {
	rows := []string{"1\tx", "2\ty", "3\tz", "4\tz"}
	for value, want := range map[string]string{
		"-":        "",
		"1,02;3,4": "",
		"1":        "the part_run of L is malformed: run 1 is not <ordinal>,<ordinal>[,...]",
		"1,2;":     "the part_run of L is malformed: run  is not <ordinal>,<ordinal>[,...]",
		"1,2;2,3":  "the part_run of L names ordinal 2 twice",
		"4,5":      "the part_run of L names ordinal 5, outside its shard ordinal map",
	} {
		if _, why := mergeAdvDerivePartRuns("L", value, rows); why != want {
			t.Errorf("%s: %q, want %q", value, why, want)
		}
	}
}

func TestMergeAdvDeriveSeries(t *testing.T) {
	names := []string{"x-adversarial-p1.md", "x-adversarial-p12.md", "x-adversarial-p3-repair-a.md", "x-adversarial-p3.md", "x-adversarial-p4.md.draft", "y-adversarial-p2.md"}
	s := mergeAdvDeriveSeries(names, "x")
	if got := mergeAdvDeriveFirst(s); got != "x-adversarial-p1.md" {
		t.Errorf("first %q", got)
	}
	for m, want := range map[int64]string{1: "", 2: "x-adversarial-p1.md", 5: "x-adversarial-p3.md", 13: "x-adversarial-p12.md"} {
		if got := mergeAdvDerivePredecessor(s, m); got != want {
			t.Errorf("before pass %d: %q, want %q", m, got, want)
		}
	}
	for name, want := range map[string]string{"x-adversarial-p04.md": "x 4 true", "a-adversarial-pb-adversarial-p2.md": "a-adversarial-pb 2 true", "x-adversarial-p.md": "x 0 false", "notes.md": "notes.md 0 false"} {
		a, m, ok := mergeAdvDeriveNameParts(name)
		if got := fmt.Sprint(a, " ", m, " ", ok); got != want {
			t.Errorf("%s: %q, want %q", name, got, want)
		}
	}
}

// Must-not 7, 14, on real files: the era and the confirming pass, and what the caller reads.
func TestMergeAdvDerivedSet(t *testing.T) {
	basetest.Beside(t)
	for _, layout := range []struct {
		name string
		opts []basetest.Option
	}{{"distribution", nil}, {"installed", []basetest.Option{basetest.Installed()}}} {
		t.Run(layout.name, func(t *testing.T) {
			w, _ := basetest.WorldToChange(t, basetest.BetweenRuns, layout.opts...)
			dir := w.Root + "/st/s1"
			pass := func(k int) string { return fmt.Sprintf("%s/doc-adversarial-p%d.md", dir, k) }
			list := mergeAdvDeriveTestList
			fields := func(partSha string, extra ...string) []string {
				return append(append(mergeAdvDeriveTestFields(0, 0, partSha, "-"), "invoked_at: 2029-01-01T00:00:00Z",
					"artifact_sha: "+mergeAdvDeriveTestSha("doc")), extra...)
			}
			put := func(k int, partSha string, extra ...string) {
				convTestWrite(t, w, pass(k), mergeAdvDeriveTestPass(fields(partSha, extra...), mergeAdvDeriveTestMap))
			}
			check := func(name, file string, exit int, from, full, ordinals string) {
				t.Helper()
				d, r := MergeAdvDerivedSet(w, file)
				want := map[string]string{"from": from, "full": full, "ordinals": ordinals}
				if r.Exit != exit || exit == 0 && !reflect.DeepEqual(r.Values, want) || (exit != 0) != (d.Refused != "") {
					t.Errorf("%s: %+v %+v", name, d, r)
				}
			}
			put(1, list("a", "b", "c", "d"))
			put(3, list("a", "b", "C", "d"))
			const all = "1\n2\n3\n4"

			check("a first pass", pass(1), 0, "none", "", "")
			check("no rulebook", pass(3), 0, pass(1), "the installed rulebook carries no 'narrows by part content' sentence, so document mode is not narrowed", all)
			convTestWrite(t, w, w.Root+"/"+convEraRulebook, ConvEraToken+"\n"+ConvNarrowEraToken+"\n")
			check("a rule not committed", pass(3), 0, pass(1),
				"document mode narrows only a series opened after the installed rulebook's 'narrows by part content' sentence was committed; this series is LEGACY", all)
			convTestGit(t, w, w.Root, "2028-01-01T00:00:00Z", "add", "-f", convEraRulebook)
			convTestGit(t, w, w.Root, "2028-01-01T00:00:00Z", "commit", "-q", "-m", "rule")
			check("narrowed", pass(3), 0, pass(1), "", "3")
			if bound, err := mergeAdvDeriveBound(w, dir, dir, "doc", new(convEraRepo)); !bound || err != nil {
				t.Errorf("the series is not bound: %v", err)
			}
			if bound, err := mergeAdvDeriveBound(w, dir, dir, "other", new(convEraRepo)); bound || err != nil {
				t.Errorf("a series with no pass is bound: %v", err)
			}

			// The era is found for the series as the caller names it. Named from outside through a link that leads
			// in, no rulebook stands above the name: the full map. A series that lies elsewhere and is named
			// through a link below the rulebook is narrowed.
			away, far := t.TempDir(), t.TempDir()
			if err := os.Symlink(w.Root+"/st", away+"/in"); err != nil {
				t.Fatal(err)
			}
			if d, r := MergeAdvDerivedSet(w, away+"/in/s1/doc-adversarial-p3.md"); r.Exit != 0 || !strings.Contains(d.Full, "carries no") || r.Values["ordinals"] != all {
				t.Errorf("named from outside: %+v %+v", d, r)
			}
			if bound, err := mergeAdvDeriveBound(w, dir, away+"/in/s1", "doc", new(convEraRepo)); bound || err != nil {
				t.Errorf("named from outside, the series is bound: %v", err)
			}
			for _, k := range []int{1, 3} {
				text, err := os.ReadFile(pass(k))
				if err != nil {
					t.Fatal(err)
				}
				convTestWrite(t, w, fmt.Sprintf("%s/s1/doc-adversarial-p%d.md", far, k), string(text))
			}
			if err := os.Symlink(far, w.Root+"/linked"); err != nil {
				t.Fatal(err)
			}
			w3 := w
			w3.Cwd = w.Root
			for _, named := range []string{w.Root + "/linked/s1/doc-adversarial-p3.md", "linked/s1/doc-adversarial-p3.md"} {
				if d, r := MergeAdvDerivedSet(w3, named); r.Exit != 0 || d.Full != "" || r.Values["ordinals"] != "3" {
					t.Errorf("named through a link below the rulebook, %s: %+v %+v", named, d, r)
				}
			}
			if d, r := MergeAdvDerivedSet(w, far+"/s1/doc-adversarial-p3.md"); r.Exit != 0 || !strings.Contains(d.Full, "carries no") {
				t.Errorf("the place the link leads to: %+v %+v", d, r)
			}
			// A pass file named with a step to a parent directory is refused, below the rulebook and from outside.
			for _, named := range []string{dir + "/../s1/doc-adversarial-p3.md", away + "/in/s1/../s1/doc-adversarial-p3.md"} {
				d, r := MergeAdvDerivedSet(w, named)
				if r.Exit != 1 || len(d.Ordinals) != 0 || r.Values["ordinals"] != "" || d.Refused != r.Values["why"] || !strings.Contains(d.Refused, "a step to a parent directory") {
					t.Errorf("named with a step to a parent directory, %s: %+v %+v", named, d, r)
				}
			}

			w2 := w
			w2.Cwd = dir
			if d, r := MergeAdvDerivedSet(w2, "doc-adversarial-p3.md"); r.Exit != 0 || d.From != pass(1) || d.Full != "" {
				t.Errorf("a relative path: %+v %+v", d, r)
			}

			// A predecessor inside the ceiling only through its discount: this pass is the confirming one.
			convTestWrite(t, w, pass(1), mergeAdvDeriveTestPass(append([]string{
				"findings_critical: 0", "findings_major: 4", "findings_major_underived: 0", "findings_major_repair_introduced: 1",
				"repair_share_measure: words", "verdict: EXIT_CONDITION_NOT_MET", "shard_tool_use_ids: 1=x",
			}, fields(list("a", "b", "c", "d"))[2:]...), mergeAdvDeriveTestMap))
			check("the confirming pass", pass(3), 0, pass(1),
				"doc-adversarial-p1.md is inside the exit ceiling only through repair-introduced MAJORs, so the pass after it is the confirming pass and reviews the full map", all)

			check("no file", dir+"/doc-adversarial-p9.md", 1, "", "", "")
			convTestWrite(t, w, dir+"/doc-adversarial-px.md", "x\n")
			check("no pass number", dir+"/doc-adversarial-px.md", 1, "", "", "")
			convTestWrite(t, w, dir+"/new-adversarial-p2.md", "x\n")
			check("no map", dir+"/new-adversarial-p2.md", 1, "", "", "")
		})
	}
}

// Must-not 7: a stories pass that dispatched its whole map owed it; an older one owes what changed.
func TestMergeAdvDerivedSetStories(t *testing.T) {
	w, _ := basetest.World(t)
	dir := w.Root + "/st/s1"
	rows := []string{"1\tS1.md", "2\tS2.md", "3\tS3.md"}
	put := func(k int, ids string, major int, contents ...string) string {
		list := ""
		for i, c := range contents {
			list += fmt.Sprintf(" S%d@%s", i+1, mergeAdvDeriveTestSha(c))
		}
		findings := []string{"### F-1 MAJOR x\nstories: 1"}[:major]
		p := fmt.Sprintf("%s/stories-adversarial-p%d.md", dir, k)
		convTestWrite(t, w, p, mergeAdvDeriveTestPass([]string{"findings_critical: 0", fmt.Sprintf("findings_major: %d", major),
			"artifact_sha:" + list, "shard_tool_use_ids: " + ids}, rows, findings...))
		return p
	}
	put(1, "1=x 2=x 3=x", 1, "a", "b", "c")
	for _, c := range []struct{ ids, full, ordinals string }{
		{"1=x 3=x cross=x", "", "1\n3"},
		{"1=x 02@x 3=x cross=x", mergeAdvDeriveFilesFull, "1\n2\n3"},
		{"1=x 2= 3=x", "", "1\n3"},
	} {
		p := put(2, c.ids, 0, "a", "b", "C")
		if d, r := MergeAdvDerivedSet(w, p); r.Exit != 0 || d.Full != c.full || r.Values["ordinals"] != c.ordinals {
			t.Errorf("%s: %+v %+v", c.ids, d, r)
		}
	}
}

// A file that cannot be read is no answer about it.
func TestMergeAdvDerivedSetUnreadable(t *testing.T) {
	w, _ := basetest.World(t)
	p := w.Root + "/st/doc-adversarial-p1.md"
	convTestWrite(t, w, p, "x\n")
	w.FS = mergeAdvDeriveTestFS{w.FS, p}
	if d, r := MergeAdvDerivedSet(w, p); r.Exit != 2 || d.Refused == "" {
		t.Errorf("%+v %+v", d, r)
	}
}

// mergeAdvDeriveTestFS refuses to read one file.
type mergeAdvDeriveTestFS struct {
	base.FS
	bad string
}

func (f mergeAdvDeriveTestFS) ReadFile(p string) ([]byte, error) {
	if p == f.bad {
		return nil, fmt.Errorf("read %s: refused", p)
	}
	return f.FS.ReadFile(p)
}

// testMapRows is the ordinal map of a merged pass.
func testMapRows(text string) []string {
	rows, _ := mergeAdvDeriveMap([]byte(text))
	return rows
}
