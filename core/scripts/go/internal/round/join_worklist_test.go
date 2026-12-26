package round

import (
	"errors"
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

const (
	joinWlTestSpecOld = "# SPEC\n\ncap-1: THE system SHALL review its whole subject at once.\n"
	joinWlTestSpecNew = "# SPEC\n\ncap-1: THE system SHALL review the four subject files as one.\n"
)

func joinWlTestPut(t *testing.T, w base.World, name, text string) {
	t.Helper()
	at := w.Root + "/" + name
	if err := w.FS.Mkdir(at[:strings.LastIndex(at, "/")], 0o755); err != nil {
		t.Fatal(err)
	}
	if err := w.FS.WriteFile(at, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

func joinWlTestThere(w base.World, name string) bool {
	_, err := os.Lstat(w.Root + "/" + name)
	return err == nil
}

// joinWlTestDocument splits a document, repairs two of its sections and puts it back together, in <root>/r.
func joinWlTestDocument(t *testing.T, w base.World) {
	t.Helper()
	joinWlTestPut(t, w, "d.md", joinWlTestOld)
	if _, err := shard.PartSplit(w, w.Root+"/d.md", w.Root+"/r", "", ""); err != nil {
		t.Fatal(err)
	}
	copy1, err := w.FS.ReadFile(w.Root + "/r/sections/1.md")
	if err != nil {
		t.Fatal(err)
	}
	joinWlTestPut(t, w, "r/sections/1.md", strings.Replace(string(copy1), joinWlTestFloor, "The floor is an operator setting read from config.\nIt is compared in USD.", 1))
	if _, err := shard.PartAssemble(w, w.Root+"/r", false); err != nil {
		t.Fatal(err)
	}
	joinWlTestPut(t, w, "rec.md", "<!-- shard: 1.md -->\n### F-1 — MAJOR\n- edit: r/sections/1.md:7-8\n### F-9 — MINOR\n- edit: r/sections/1.md:1-2\n")
}

const joinWlTestSub = "slot/shards/requirements-repair-p1"

// joinWlTestSubject lays down a subject split: a SPEC repaired whole, and a prd in one section part.
func joinWlTestSubject(t *testing.T, w base.World, more ...record.PartSubjectPart) {
	t.Helper()
	row := func(ord, file string, last int, stem string) record.PartSubjectRow {
		return record.PartSubjectRow{Ordinal: ord, File: file, First: 1, Last: last, Stem: stem, Heading: "h"}
	}
	s := record.PartSubjectSplit{Sprint: "9", Base: "b", Manifest: "m", Parts: append([]record.PartSubjectPart{
		{PartSubjectRow: row("1", "spec/SPEC.md", 3, "SPEC"), Section: "-"},
		{PartSubjectRow: row("2", "plan/prd.md", 2, "prd"), Section: joinWlTestSub + "/prd/sections/1.md"}}, more...)}
	joinWlTestPut(t, w, joinWlTestSub+"/.subject", string(record.PartSubjectSplitEncode(s)))
	joinWlTestPut(t, w, joinWlTestSub+"/.before/SPEC", joinWlTestSpecOld)
	joinWlTestPut(t, w, joinWlTestSub+"/prd/sections/.before", "one\ntwo\n")
	joinWlTestPut(t, w, "spec/SPEC.md", joinWlTestSpecNew)
	joinWlTestPut(t, w, "plan/prd.md", "one\ntwo\n")
}

func joinWlTestRun(w base.World, args ...string) base.Result {
	return base.Call(w, JoinWorklistVerb, args...)
}

// Must-not 41, 42, 44, 48: a document round, from a subdirectory with a repair directory of the same name in it,
// in both layouts: kept with --keep, taken away by the run that prints, and not assessable after that.
func TestJoinWorklistDocument(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.In("sub")}, {basetest.In("sub"), basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		joinWlTestDocument(t, w)
		joinWlTestPut(t, w, "sub/r/keep", "")
		joinWlTestPut(t, w, "sub/rec.md", "")
		want := "REPLACED d.md:7-7 -> 7-8  entries: 1.md#F-1 — MAJOR\n  text: " + joinWlTestFloor + "\n    HIT d.md:47\n" +
			"SUMMARY files 1 replaced 1 hits 1 moved-cites 0 unassessable 0\n"
		for i, args := range [][]string{{"r", "--record", "rec.md", "--keep"}, {"--keep", "--record", w.Root + "/rec.md", w.Root + "/r//"}, {"r/", "--record", "rec.md"}} {
			res := joinWlTestRun(w, args...)
			if res.Exit != 0 || string(res.Printed) != want || len(res.PrintedErr) != 0 || res.Values["replaced"] != "1" || res.Values["hits"] != "1" ||
				res.Values["files"] != "1" || res.Values["moved"] != "0" || res.Values["unassessable"] != "0" {
				t.Fatalf("%v: %d %v\n%s%s", args, res.Exit, res.Values, res.Printed, res.PrintedErr)
			}
			if there := joinWlTestThere(w, "r/sections/.before"); there != (i < 2) {
				t.Fatalf("%v: copy there: %v", args, there)
			}
		}
		if !joinWlTestThere(w, "r/sections/.manifest") || !joinWlTestThere(w, "d.md") || !joinWlTestThere(w, "sub/r/keep") {
			t.Error("only the copy goes")
		}
		res := joinWlTestRun(w, "r")
		if res.Exit != 1 || res.Values["unassessable"] != "1" || string(res.Printed) != "UNASSESSABLE d.md: no pre-repair copy at "+w.Root+
			"/r/sections/.before (split before the copy was kept, or removed)\nSUMMARY files 0 replaced 0 hits 0 moved-cites 0 unassessable 1\n" {
			t.Errorf("a second run: %d %s", res.Exit, res.Printed)
		}
	}
}

// Must-not 42: a subject round takes away every copy it resolved and the directory they leave empty.
func TestJoinWorklistSubject(t *testing.T) {
	w, _ := basetest.World(t)
	joinWlTestSubject(t, w)
	res, err := JoinWorklist(w, joinWlTestSub, "", true)
	if err != nil || strings.Join(res.Lines, "\n") != "REPLACED spec/SPEC.md:3-3 -> 3-3\n  text: THE system SHALL review its whole subject at once.\nSUMMARY files 2 replaced 1 hits 0 moved-cites 0 unassessable 0" {
		t.Fatalf("%v %q", err, res.Lines)
	}
	if !joinWlTestThere(w, joinWlTestSub+"/.before/SPEC") || !joinWlTestThere(w, joinWlTestSub+"/prd/sections/.before") {
		t.Fatal("keep leaves the copies")
	}
	if _, err := JoinWorklist(w, joinWlTestSub, "", false); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]bool{"/.before": false, "/prd/sections/.before": false, "/prd/sections": true, "/.subject": true} {
		if joinWlTestThere(w, joinWlTestSub+name) != want {
			t.Errorf("%s: there is not %v", name, want)
		}
	}
	// A file the run did not resolve keeps its directory.
	joinWlTestSubject(t, w)
	joinWlTestPut(t, w, joinWlTestSub+"/.before/other", "x")
	if _, err := JoinWorklist(w, joinWlTestSub, "", false); err != nil || joinWlTestThere(w, joinWlTestSub+"/.before/SPEC") || !joinWlTestThere(w, joinWlTestSub+"/.before/other") {
		t.Errorf("%v", err)
	}
}

// Must-not 41, 42: a file that is gone is named, the others are still assessed, and the run's copies go.
func TestJoinWorklistPartial(t *testing.T) {
	w, _ := basetest.World(t)
	joinWlTestSubject(t, w)
	if err := os.Remove(w.Root + "/plan/prd.md"); err != nil {
		t.Fatal(err)
	}
	res := joinWlTestRun(w, joinWlTestSub)
	if res.Exit != 1 || res.Values["replaced"] != "1" || !strings.HasSuffix(string(res.Printed), "UNASSESSABLE plan/prd.md: the repaired file is gone\nSUMMARY files 1 replaced 1 hits 0 moved-cites 0 unassessable 1\n") {
		t.Errorf("%d %s", res.Exit, res.Printed)
	}
	if joinWlTestThere(w, joinWlTestSub+"/.before") {
		t.Error("a run that prints takes the copies away")
	}
}

// Must-not 41: a repair directory with no split in it is not an empty list.
func TestJoinWorklistFilesMode(t *testing.T) {
	w, _ := basetest.World(t)
	joinWlTestPut(t, w, "f/.before/x", "x")
	res := joinWlTestRun(w, "f")
	if res.Exit != 1 || string(res.Printed) != "UNASSESSABLE "+w.Root+"/f: no `.subject` and no `sections/.manifest` -- a files-mode repair keeps no "+
		"pre-repair copy, so its replaced text and moved cites cannot be derived here\nSUMMARY files 0 replaced 0 hits 0 moved-cites 0 unassessable 1\n" {
		t.Errorf("%d %s", res.Exit, res.Printed)
	}
	if !joinWlTestThere(w, "f/.before/x") {
		t.Error("a copy no split names stays")
	}
}

// Must-not 42: no copy is taken away through a link or from outside the repair directory; a repair directory
// that is itself reached through a link is one like any other.
func TestJoinWorklistOutside(t *testing.T) {
	w, _ := basetest.World(t)
	part := func(ord, stem, section string) record.PartSubjectPart {
		return record.PartSubjectPart{PartSubjectRow: record.PartSubjectRow{Ordinal: ord, File: "spec/SPEC.md", First: 1, Last: 3, Stem: stem, Heading: "h"}, Section: section}
	}
	joinWlTestSubject(t, w, part("3", "linked", "-"), part("4", "away", "x"), part("5", "..", "x"), part("6", "../../up", "-"), part("7", "dir", "-"))
	if err := w.FS.Mkdir(w.Root+"/"+joinWlTestSub+"/.before/dir", 0o755); err != nil {
		t.Fatal(err)
	}
	joinWlTestPut(t, w, "far/sections/.before", "x")
	joinWlTestPut(t, w, "slot/shards/sections/.before", "x")
	joinWlTestPut(t, w, "slot/shards/up", "x")
	for name, to := range map[string]string{joinWlTestSub + "/.before/linked": w.Root + "/far/sections/.before", joinWlTestSub + "/away": w.Root + "/far", "way": joinWlTestSub} {
		if err := os.Symlink(to, w.Root+"/"+name); err != nil {
			t.Fatal(err)
		}
	}
	if res := joinWlTestRun(w, "way"); res.Exit != 0 {
		t.Fatalf("%d %s%s", res.Exit, res.Printed, res.PrintedErr)
	}
	for _, name := range []string{"far/sections/.before", "slot/shards/sections/.before", "slot/shards/up", joinWlTestSub + "/.before/linked", joinWlTestSub + "/.before/dir", joinWlTestSub + "/away"} {
		if !joinWlTestThere(w, name) {
			t.Errorf("%s was taken away", name)
		}
	}
	if joinWlTestThere(w, joinWlTestSub+"/.before/SPEC") || joinWlTestThere(w, joinWlTestSub+"/prd/sections/.before") {
		t.Error("the round's own copies go")
	}
}

type joinWlTestShut struct{}

func (joinWlTestShut) Write([]byte) (int, error) { return 0, errors.New("shut") }

// Must-not 42: a run that prints no worklist is Exit 2 and takes nothing away.
func TestJoinWorklistNotMade(t *testing.T) {
	w, _ := basetest.World(t)
	joinWlTestDocument(t, w)
	joinWlTestPut(t, w, "none/.subject", "sprint\t9\n")
	joinWlTestPut(t, w, "bad/.subject", "part\t1\n")
	joinWlTestPut(t, w, "nodoc/sections/.manifest", "part\t1\t1\t2\th\n")
	joinWlTestPut(t, w, "nodoc/sections/.before", "x")
	for _, c := range []struct {
		args []string
		text string
	}{
		{nil, "usage: " + JoinWorklistVerb},
		{[]string{"r", "r"}, "usage: "},
		{[]string{""}, "usage: "},
		{[]string{"-h"}, "usage: "},
		{[]string{"r", "--record"}, "usage: "},
		{[]string{"r", "--bogus"}, "ERROR: unknown option --bogus\nusage: "},
		{[]string{"r", "--also", "d.md"}, "ERROR: unknown option --also\nusage: "},
		{[]string{"nowhere"}, "ERROR: no repair dir at " + w.Root + "/nowhere\n"},
		{[]string{"d.md"}, "ERROR: no repair dir at " + w.Root + "/d.md\n"},
		{[]string{"/"}, "ERROR: the repair dir resolved to an empty path\n"},
		{[]string{"r", "--record", "r"}, "ERROR: no record at " + w.Root + "/r\n"},
		{[]string{"none"}, "ERROR: " + w.Root + "/none/.subject names no part\n"},
		{[]string{"bad"}, "ERROR: " + w.Root + "/bad/.subject: line 1 is not a part row"},
		{[]string{"nodoc"}, "ERROR: " + w.Root + "/nodoc/sections/.manifest names no document\n"},
	} {
		if res := joinWlTestRun(w, c.args...); res.Exit != 2 || len(res.Printed) != 0 || !strings.HasPrefix(string(res.PrintedErr), c.text) {
			t.Errorf("%q: %d %s%s", c.args, res.Exit, res.Printed, res.PrintedErr)
		}
	}
	shut := w
	shut.Stdout = joinWlTestShut{}
	if res := joinWlVerb(shut, []string{"r"}); res.Exit != 2 {
		t.Errorf("a worklist that could not be written: %d", res.Exit)
	}
	if !joinWlTestThere(w, "r/sections/.before") || !joinWlTestThere(w, "nodoc/sections/.before") {
		t.Error("a copy was taken away")
	}
	if _, err := JoinWorklist(w, "", "", true); err == nil {
		t.Error("no directory named is no answer")
	}
}
