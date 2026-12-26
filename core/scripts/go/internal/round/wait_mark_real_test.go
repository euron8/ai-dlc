package round

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// The mark driven through the checks it calls themselves: no test here puts a stand-in in waitJoin's place.

// tWaitRealWant is what one mark must come to.
type tWaitRealWant struct {
	exit  int
	cause string // Values[WaitValueRefused]
	says  string // held by what the mark prints on its standard error
	warns int    // how many WARN: lines, on an Exit of 0
	notes int    // how many NOTE: lines, on an Exit of 0
}

// tWaitRealMark marks a file and holds the answer, the lines and the tree to want. It returns the file's text.
func tWaitRealMark(t *testing.T, name string, w base.World, c *basetest.Control, token string, args []string, want tWaitRealWant) string {
	t.Helper()
	file := args[0]
	if file == WaitMarkRepairFlag {
		file = args[1]
	}
	if file[0] != '/' {
		file = w.Cwd + "/" + file
	}
	said := len(c.Stderr())
	before := tWaitTree(t, w)
	old := tWaitRead(t, file)
	r := tWaitMarkCall(w, args)
	err := c.Stderr()[said:]
	if r.Exit != want.exit || r.Values[WaitValueRefused] != want.cause || !strings.Contains(err, want.says) {
		t.Errorf("%s: exit %d, cause %q, want %+v; said\n%s", name, r.Exit, r.Values[WaitValueRefused], want, err)
		return tWaitRead(t, file)
	}
	if want.exit != 0 {
		tWaitSameTree(t, name, before, tWaitTree(t, w))
		if tWaitRead(t, file) != old {
			t.Errorf("%s: the file changed", name)
		}
		return old
	}
	if strings.Count("\n"+err, "\nWARN: ") != want.warns || strings.Count("\n"+err, "\nNOTE: ") != want.notes || strings.Contains(err, waitJoinVerdictHead) {
		t.Errorf("%s: want %d warnings and %d notes; said\n%s", name, want.warns, want.notes, err)
	}
	text := tWaitRead(t, file)
	line := tWaitSealed(t, name, text, token)
	if !strings.HasSuffix(text, "\n"+line+"\n") || strings.Count(text, "\n"+line) != 1 {
		t.Errorf("%s: the file does not close with one marker line:\n%s", name, text)
	}
	return text
}

// tWaitRealSame holds a marked file to its body and the head of its marker line.
func tWaitRealSame(t *testing.T, name, text, body, line string) {
	t.Helper()
	if !strings.HasPrefix(text, body+line) {
		t.Errorf("%s: the file is\n%s\nwant it to open with\n%s%s", name, text, body, line)
	}
}

const tWaitRealFence = "```"

// tWaitRealBlock is a derivation block that counts the lines of data.txt holding a word.
func tWaitRealBlock(word, recorded string) string {
	return tWaitRealFence + "derived\n$ grep -c " + word + " data.txt\n" + recorded + "\n" + tWaitRealFence + "\n"
}

const tWaitRealData = "alpha\nbeta\nalpha gamma\n"

// tWaitRealEntry is a remediator's entry with its check fields and one derivation block.
func tWaitRealEntry(id, derivations, block string) string {
	return "### " + id + " MAJOR the heading\n- disposition: repaired\n- edit: tree/a.md\n- derivation: below\n\n" +
		"- artifact: tree/a.md\n- advisor: called\n- derivations: " + derivations + "\n\n" + block
}

// tWaitRealLink makes a link of a name to a file or a directory, under a directory of its own, and returns its path.
func tWaitRealLink(t *testing.T, to, name string) string {
	t.Helper()
	at := t.TempDir() + "/" + name
	if err := os.MkdirAll(filepath.Dir(at), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(to, at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestWaitMarkRealPart(t *testing.T) {
	const dir = "s7/shards/stories-repair-p1"
	wrote := record.OutputName + "/planning-artifacts/s7/tree/"
	args := func(file string) []string { return []string{file, "typed", "words", "9", "findings=1"} }
	line := "seat-complete: stories remediator 05 sha="

	// it passes, and is marked with the words its path gives, however the path is spelled
	for _, spelled := range []string{"", "05.md", "./05.md"} {
		opts := []basetest.Option{}
		if spelled != "" {
			opts = append(opts, basetest.In(tWaitPlanning(dir)))
		}
		w, c := basetest.World(t, opts...)
		file := tWaitPut(t, w, tWaitPlanning(dir+"/05.md"), joinPartTestGood)
		joinPartTestWrote(t, w, "a1", wrote+"a.md")
		tWaitRow(t, w, file)
		if spelled == "" {
			spelled = file
		}
		text := tWaitRealMark(t, "a sound part, "+spelled, w, c, WaitSeatToken, args(spelled), tWaitRealWant{})
		tWaitRealSame(t, spelled, text, joinPartTestGood, line)
		row, ok, err := seal.NewestRow(w, tWaitState(w), file)
		if err != nil || !ok || row.SHA256 != seal.Sha([]byte(text)) {
			t.Errorf("%s: the marked part's row is %+v, %v, %v", spelled, row, ok, err)
		}
	}

	// the check has something to say beside its pass: shown, and no warning of the mark's own
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning(dir+"/05.md"), joinPartTestGood)
	tWaitRealMark(t, "no ledger", w, c, WaitSeatToken, args(file), tWaitRealWant{notes: 1, says: "NOTE: no write ledger at "})

	for _, tc := range []struct{ name, spelled, from, to, says string }{
		{"no disposition", "", "- disposition: repaired\n", "", "REFUSED: 05.md"},
		{"no disposition, a relative path", "05.md", "- disposition: repaired\n", "", "REFUSED: 05.md"},
		{"no advisor line", "", "- advisor: called\n", "", "no advisor: line"},
		{"a cited file nobody wrote", "", "tree/a.md\n- derivation:", "tree/b.md\n- derivation:", "05.md cites tree/b.md"},
		{"a deferral nothing allows", "", "replayed 1", "deferred to the join (section shard)", "deferred in a files-mode part"},
	} {
		w, c := basetest.World(t, basetest.In(tWaitPlanning(dir)))
		text := strings.Replace(joinPartTestGood, tc.from, tc.to, 1)
		if text == joinPartTestGood {
			t.Fatalf("%s: the part is unchanged", tc.name)
		}
		file := tWaitPut(t, w, tWaitPlanning(dir+"/05.md"), text)
		joinPartTestWrote(t, w, "a1", wrote+"a.md")
		if tc.spelled == "" {
			tc.spelled = file
		}
		tWaitRealMark(t, tc.name, w, c, WaitSeatToken, args(tc.spelled), tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: tc.says})
	}

	// the check cannot finish: a part it would pass is not marked, and one it refuses for another reason stays refused
	was := joinRepairField
	t.Cleanup(func() { joinRepairField = was })
	joinRepairField = joinRepairFieldNone
	bad := strings.Replace(joinPartTestGood, "tree/a.md\n- derivation:", "tree/b.md\n- derivation:", 1)
	for _, tc := range []struct {
		name, text string
		want       tWaitRealWant
	}{
		{"a fault", joinPartTestGood, tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "gave no verdict"}},
		{"a fault beside a refusal", bad, tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "did not finish: "}},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, tWaitPlanning(dir+"/05.md"), tc.text)
		joinPartTestWrote(t, w, "a1", wrote+"a.md")
		tWaitRealMark(t, tc.name, w, c, WaitSeatToken, args(file), tc.want)
	}

	// a seat file the part cites cannot be read
	joinRepairField = was
	w, c = basetest.World(t)
	file = tWaitPut(t, w, tWaitPlanning("s7/shards/stories-party-repair-p1/05.md"),
		strings.Replace(joinPartTestGood, "- derivation: none\n", "- derivation: none\n- source: p-tea.md#F-1\n", 1))
	joinPartTestWrote(t, w, "a1", wrote+"a.md")
	seat := tWaitPut(t, w, record.OutputName+"/party-mode/s7/p-tea.md", "## F-1 a finding\n")
	n, real := 0, w.FS
	w.FS = tWaitRealFaultFS{FS: real, path: seat, at: 1, n: &n}
	tWaitRealMark(t, "an unread seat file", w, c, WaitSeatToken, args(file), tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "p-tea.md cannot be read"})
	w.FS = real
	if r := tWaitMarkCall(w, args(file)); r.Exit != 0 {
		t.Errorf("the same part, its seat file read: exit %d, %s", r.Exit, c.Stderr())
	}
}

func TestWaitMarkRealPartReplay(t *testing.T) {
	rel := tWaitPlanning("s7/shards/stories-repair-p1/05.md")
	for _, tc := range []struct {
		name, derivations, recorded string
		want                        tWaitRealWant
		wrote                       string // the value the marked part states
	}{
		{"not replayed, and it reproduces", "not replayed", "2", tWaitRealWant{notes: 1}, "replayed 1"},
		{"not replayed, and it is stale", "not replayed", "5", tWaitRealWant{exit: 1, cause: waitMarkCauseReplay, says: ":11 (stale)"}, ""},
		{"a claimed replay that reproduces", "replayed 1", "2", tWaitRealWant{notes: 1}, "replayed 1"},
		{"a claimed replay that is stale", "replayed 1", "5", tWaitRealWant{exit: 1, cause: waitMarkCauseReplay, says: "in the block this call seals"}, ""},
	} {
		w, c := basetest.World(t)
		tWaitPut(t, w, "data.txt", tWaitRealData)
		file := tWaitPut(t, w, rel, tWaitRealEntry("F-1", tc.derivations, tWaitRealBlock("alpha", tc.recorded)))
		text := tWaitRealMark(t, tc.name, w, c, WaitSeatToken, []string{file, "stories", "remediator", "05", "findings=1"}, tc.want)
		if tc.wrote != "" {
			tWaitRealSame(t, tc.name, text, tWaitRealEntry("F-1", tc.wrote, tWaitRealBlock("alpha", tc.recorded)), "seat-complete: stories remediator 05 sha=")
		}
	}
}

func TestWaitMarkRealRecordReplay(t *testing.T) {
	rel := tWaitPlanning("s7/stories-repair-p1.md")
	for _, tc := range []struct {
		name            string
		first, second   string // what each segment's derivations: line states
		counted, breaks string // the word the second segment counts, and the data once the first one is sealed
		want            tWaitRealWant
		wrote           string
	}{
		{"both reproduce", "replayed 1", "not replayed", "beta", tWaitRealData, tWaitRealWant{}, "replayed 2"},
		{"this call's segment is stale", "replayed 1", "replayed 1", "beta", "alpha\nalpha\n", tWaitRealWant{exit: 1, cause: waitMarkCauseReplay, says: "in the block this call seals (lines 14-"}, ""},
		{"only the earlier segment is stale", "replayed 1", "replayed 1", "beta", "alpha\nbeta\n", tWaitRealWant{}, "replayed 1"},
		{"an earlier segment is stale and this one states no replay", "replayed 1", "not replayed", "beta", "alpha\nbeta\n", tWaitRealWant{exit: 1, cause: waitMarkCauseReplay, says: ":11 (stale)"}, ""},
	} {
		w, c := basetest.World(t)
		tWaitPut(t, w, "data.txt", tWaitRealData)
		one := tWaitRealEntry("F-1", tc.first, tWaitRealBlock("alpha", "2"))
		file := tWaitPut(t, w, rel, one)
		head := tWaitRealMark(t, tc.name+", the first segment", w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tWaitRealWant{})
		tWaitRealSame(t, tc.name, head, one, "repair-complete: serial 1 sha=")
		tWaitPut(t, w, "data.txt", tc.breaks)
		tWaitPut(t, w, rel, head+tWaitRealEntry("F-2", tc.second, tWaitRealBlock(tc.counted, "1")))
		if rep := derive.Run(w, derive.Options{Targets: []string{file}, Deadline: w.Now().Add(waitMarkDeadlineSeconds * 1e9)}); (rep.Outcome == derive.OutcomeStale) != (tc.breaks != tWaitRealData) {
			t.Fatalf("%s: the whole record's replay is %+v", tc.name, rep)
		}
		text := tWaitRealMark(t, tc.name, w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "2"}, tc.want)
		if tc.wrote != "" {
			tWaitRealSame(t, tc.name, text, head+tWaitRealEntry("F-2", tc.wrote, tWaitRealBlock(tc.counted, "1")), "repair-complete: serial 2 sha=")
		}
	}
}

// What the mark takes from the reading of the `derivations:` lines does not turn on whether a deferral is an
// answer; and the reading of a value that is one does.
func TestWaitMarkRealSegmentsDoNotTurnOnADeferral(t *testing.T) {
	deferred := "deferred to the join (section shard)"
	for _, states := range []string{"not replayed", "replayed 3", deferred, deferred + "\n- derivations: not replayed", deferred + "\n- derivations: replayed 2"} {
		for _, repair := range []bool{false, true} {
			data := []byte(tWaitRealEntry("F-1", states, "") + "repair-complete: serial 1 sha=0\n")
			got, err := waitJoinReal{}.Segments(data, repair)
			if err != nil {
				t.Fatal(err)
			}
			var both [2]JoinChecks
			for i, ok := range []bool{false, true} {
				both[i] = JoinChecksField(data, repair, ok)
				if want := (waitSegments{both[i].NotReplayed, both[i].Replayed, both[i].First, both[i].Last}); !reflect.DeepEqual(got, want) {
					t.Errorf("%q, repair %v, a deferral an answer %v: %+v, not %+v", states, repair, ok, got, want)
				}
			}
			if strings.Contains(states, deferred) == reflect.DeepEqual(both[0].Findings, both[1].Findings) {
				t.Errorf("%q, repair %v: the two readings find %+v and %+v", states, repair, both[0].Findings, both[1].Findings)
			}
		}
	}
}

func TestWaitMarkRealPartySources(t *testing.T) {
	const (
		own       = "x-party-repair-p1.md"
		answer    = "x-party-repair-p1-answer-1.md"
		sound     = "## F-1 one\n- disposition: repaired\n- source: p-tea.md#F-1\n"
		noToken   = "## F-2 two\n- disposition: repaired\n- source: the tea seat\n"
		noSource  = "## F-2 two\n- disposition: repaired\n"
		bare      = "- disposition: repaired\n"
		literal   = "## (before any heading)\n- disposition: repaired\n"
		probeName = "## wait-probe-heading\n- disposition: repaired\n"
		ruled     = "## F-2 two\n- disposition: operator-ruling\n"
	)
	refused := func(says string) tWaitRealWant {
		return tWaitRealWant{exit: 1, cause: waitMarkCauseSources, says: "REFUSED: " + own + ": " + says}
	}
	warned := func(says string) tWaitRealWant { return tWaitRealWant{warns: 1, says: says} }
	absent := func(heading string) string {
		return "the entry '" + heading + "' carries a disposition and no 'source:' line"
	}
	for _, tc := range []struct {
		name, file, head, text string
		want                   tWaitRealWant
	}{
		{"every entry sourced", own, sound, strings.Replace(sound, "F-1 one", "F-3 three", 1), tWaitRealWant{}},
		{"an operator's ruling", own, "", ruled, tWaitRealWant{}},
		{"a source with no token", own, "", noToken, refused("'- source: the tea seat' names no <seat-file>")},
		{"the same under a sealed segment", own, sound, noToken, refused("'- source: the tea seat' names no <seat-file>")},
		{"the same in the sealed segment", own, noToken, sound, warned("a line above the segment this call closes")},
		{"no source line", own, "", noSource, refused(absent("F-2 two"))},
		{"no source line in the sealed segment", own, noSource, sound, warned("an entry above the segment this call closes")},
		{"no source line under another name", answer, "", noSource, warned("this name is not a round's own")},
		{"no token under another name", answer, "", noToken, tWaitRealWant{exit: 1, cause: waitMarkCauseSources, says: "names no <seat-file>"}},
		{"above every heading, a sealed segment above", own, sound, bare, warned("so this entry continues the one above the last sealed line")},
		{"above every heading, none above", own, "", bare, refused(absent("(before any heading)"))},
		{"a heading that reads as none, a sealed segment above", own, sound, literal, refused(absent("(before any heading)"))},
		{"a heading that reads as none, none above", own, "", literal, refused(absent("(before any heading)"))},
		{"a heading of the scan's own word, a sealed segment above", own, sound, probeName, refused(absent("wait-probe-heading"))},
		{"above every heading, and one under a heading", own, sound, bare + noSource, refused(absent("F-2 two"))},
		{"a name that is no party record", "x-repair-p1.md", "", noToken, tWaitRealWant{}},
	} {
		w, c := basetest.World(t)
		head, pass := "", "1"
		if tc.head != "" {
			sealed, _ := waitMarkWritten([]byte(tc.head), true, WaitRepairToken, "1", "")
			head, pass = string(sealed), "2"
		}
		file := tWaitPut(t, w, tWaitPlanning("s7/"+tc.file), head+tc.text)
		text := tWaitRealMark(t, tc.name, w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, pass}, tc.want)
		if tc.want.exit == 0 {
			tWaitRealSame(t, tc.name, text, head+tc.text, "repair-complete: serial "+pass+" sha=")
		}
	}
}

func TestWaitMarkRealReviewShard(t *testing.T) {
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	f.marked = false
	finding := mergeReviewMainFinding("Critical", "1", "")
	f.files["1.md"] = f.text("1", "NEEDS_REWORK", finding)
	f.put()
	one := f.dir + "/1.md"
	args := func(file, key, n string) []string { return []string{file, "s1", "code-reviewer", key, "findings=" + n} }

	no := tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "heads 1 finding(s)"}
	for _, n := range []string{"0", "2"} {
		tWaitRealMark(t, "a count of "+n, f.w, f.c, WaitSeatToken, args(one, "1", n), no)
	}

	// the check cannot run: the role file it reads its rules from is not there
	role := f.w.Root + "/" + mergeReviewPlaces(mergeReviewRoleDir + "code-reviewer.md")[0]
	kept := tWaitRead(t, role)
	if err := os.Remove(role); err != nil {
		t.Fatal(err)
	}
	tWaitRealMark(t, "a check that cannot run", f.w, f.c, WaitSeatToken, args(one, "1", "1"),
		tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "could not run, so the shard is not marked"})
	mergeRecordPut(t, role, kept)

	// bytes no row records: the shard's seal, which the merge's check leaves to the mark
	sound := tWaitRead(t, one)
	mergeRecordPut(t, one, sound+"\nmore\n")
	tWaitRealMark(t, "bytes no row records", f.w, f.c, WaitSeatToken, args(one, "1", "1"),
		tWaitRealWant{exit: 1, cause: waitMarkCauseSeal, says: "changed after its last sealed write"})
	mergeRecordPut(t, one, sound)

	// every shard of the round marked, one of them by a relative path: the merge takes the round
	for name := range f.files {
		key, n := strings.TrimSuffix(name, ".md"), "0"
		w, file := f.w, f.dir+"/"+name
		if key == "1" {
			n, file, w.Cwd = "1", name, f.dir
			w.FS = base.OSFS(f.dir)
		}
		body := tWaitRead(t, f.dir+"/"+name)
		text := tWaitRealMark(t, "shard "+key, w, f.c, WaitSeatToken, args(file, key, n), tWaitRealWant{})
		tWaitRealSame(t, "shard "+key, text, strings.TrimRight(body, "\n")+"\n", "seat-complete: s1 code-reviewer "+key+" key="+key+" sha=")
		if ans, err := seal.ReviewShard(f.w, f.dir+"/"+name, false); err != nil || ans.Status != seal.ReviewSound || ans.Row.SHA256 != seal.Sha([]byte(text)) {
			t.Errorf("shard %s: after the mark its seal is %+v, %v", key, ans, err)
		}
	}
	if r, out := f.merge(); r.Exit != 0 {
		t.Errorf("the merge of the marked shards: exit %d\n%s", r.Exit, out)
	}
}

// tWaitRealFaultFS fails one read of one file: the at-th.
type tWaitRealFaultFS struct {
	base.FS
	path string
	at   int
	n    *int
}

func (f tWaitRealFaultFS) ReadFile(path string) ([]byte, error) {
	if path == f.path {
		if *f.n++; *f.n == f.at {
			return nil, errors.New("a read that failed")
		}
	}
	return f.FS.ReadFile(path)
}

func TestWaitMarkRealAdversaryShard(t *testing.T) {
	dir := tWaitPlanning("s9/shards/stories-p2")
	sound := mergeAdvHdrTestShard(t, "artifact: ART", "artifact: stories", "SHA", seal.Sha([]byte("two")))
	world := func(opts ...basetest.Option) (base.World, *basetest.Control) {
		w, c := basetest.World(t, opts...)
		tWaitPut(t, w, tWaitPlanning("s9/stories/a.md"), "one")
		tWaitPut(t, w, tWaitPlanning("s9/stories/b.md"), "two")
		return w, c
	}
	args := func(file, key, n string) []string {
		return []string{file, "stories", "adversary", key, "findings=" + n}
	}
	line := func(key string) string { return "seat-complete: stories adversary " + key + " sha=" }
	noMode := strings.Replace(sound, "mode: sharded", "x: y", 1)
	for _, tc := range []struct {
		name, file, spelled, text, n string
		want                         tWaitRealWant
	}{
		{"sound", "2.md", "", sound, "1", tWaitRealWant{}},
		{"sound, a relative path", "2.md", "2.md", sound, "1", tWaitRealWant{}},
		{"another count", "2.md", "", sound, "2", tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "heads 1 finding(s)"}},
		{"no mode", "2.md", "", noMode, "1", tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "declares no mode"}},
		{"no mode, a relative path", "2.md", "2.md", noMode, "1", tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "declares no mode"}},
		{"other bytes", "1.md", "", sound, "1", tWaitRealWant{exit: 1, cause: waitMarkCauseCheck, says: "the shard reviewed other bytes"}},
		{"no subject", "3.md", "", sound, "1", tWaitRealWant{notes: 1, says: "3.md names ordinal 3, outside 1..2"}},
	} {
		w, c := world(basetest.In(dir))
		file := tWaitPut(t, w, dir+"/"+tc.file, tc.text)
		if tc.spelled == "" {
			tc.spelled = file
		}
		key := strings.TrimSuffix(tc.file, ".md")
		text := tWaitRealMark(t, tc.name, w, c, WaitSeatToken, args(tc.spelled, key, tc.n), tc.want)
		if tc.want.exit == 0 {
			tWaitRealSame(t, tc.name, text, tc.text, line(key))
		}
	}

	// a fault: the check's own read of the shard fails, after the mark has read it
	w, c := world()
	file := tWaitPut(t, w, dir+"/2.md", noMode)
	n := 0
	w.FS = tWaitRealFaultFS{FS: w.FS, path: file, at: 2, n: &n}
	tWaitRealMark(t, "a fault", w, c, WaitSeatToken, args(file, "2", "1"), tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "gave no verdict (usage: " + file + " is not a readable file"})

	// a story the check compares the shard with cannot be read
	w, c = world()
	file = tWaitPut(t, w, dir+"/2.md", sound)
	n = 0
	w.FS = tWaitRealFaultFS{FS: w.FS, path: w.Root + "/" + tWaitPlanning("s9/stories/b.md"), at: 1, n: &n}
	tWaitRealMark(t, "an unread story", w, c, WaitSeatToken, args(file, "2", "1"), tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "gave no verdict"})
	if n == 0 {
		t.Error("the story was not read")
	}
}

// tWaitRealLostFS says of no path whether a link stands there.
type tWaitRealLostFS struct{ base.FS }

func (tWaitRealLostFS) Lstat(string) (base.Info, error) { return base.Info{}, errors.New("no answer") }

// A file reached through a link from outside its tree would be marked with no check of it and no row.
func TestWaitMarkRealThroughALink(t *testing.T) {
	for _, tc := range []struct{ name, dir, file, link string }{
		{"an adversary's shard", tWaitPlanning("s9/shards/stories-p2"), "2.md", "link"},
		{"an adversary's shard, as a sprint's own file", tWaitPlanning("s9/shards/stories-p2"), "2.md", tWaitPlanning("s9")},
		{"a remediator's part", tWaitPlanning("s9/shards/stories-repair-p2"), "2.md", "link"},
		{"a remediator's part, as an adversary's shard", tWaitPlanning("s9/shards/stories-repair-p2"), "2.md", tWaitPlanning("s9/shards/stories-p2")},
		{"a record", tWaitPlanning("s9"), "stories-repair-p2.md", "link"},
		{"a record, under another state directory", tWaitPlanning("s9"), "stories-repair-p2.md", tWaitPlanning("s9")},
		{"a review shard", "docs" + "/reviews/s9/shards/1-code-review-0123456789ab", "1.md", "link"},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, tc.dir+"/"+tc.file, "## F-1\nbody\n")
		link := tWaitRealLink(t, filepath.Dir(file), tc.link)
		tWaitRealMark(t, tc.name, w, c, WaitSeatToken, []string{link + "/" + tc.file, "s9", "seat", "2", "findings=0"},
			tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "name the file by that path"})
	}
	// so would a link that stands for the file alone
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s9/shards/stories-p2/2.md"), "## F-1\nbody\n")
	tWaitRealMark(t, "a link to a shard", w, c, WaitSeatToken, []string{tWaitRealLink(t, file, "x.md"), "s9", "seat", "2", "findings=0"},
		tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "name the file by that path"})

	// a file whose real place cannot be read is not marked
	w, c = basetest.World(t)
	file = tWaitPut(t, w, "notes/x.md", "body\n")
	w.FS = tWaitRealLostFS{w.FS}
	tWaitRealMark(t, "no place", w, c, WaitSeatToken, []string{file, "s9", "seat", "2", "findings=0"},
		tWaitRealWant{exit: 2, cause: waitMarkCauseFile, says: "cannot be placed"})

	// a link to a directory of no tree hides nothing
	w, c = basetest.World(t)
	tWaitPut(t, w, "notes/x.md", "body\n")
	link := tWaitRealLink(t, w.Root+"/notes", "link")
	tWaitRealMark(t, "a plain file", w, c, WaitSeatToken, []string{link + "/x.md", "s9", "seat", "2", "findings=0"}, tWaitRealWant{})
}

// A review shard and an adversary's shard are closed by a seat's mark alone: a repair's mark would run no check
// of them, and would leave a review shard's row behind its bytes.
func TestWaitMarkRealRepairOfAShard(t *testing.T) {
	review := "docs" + "/reviews/s9/shards/1-code-review-0123456789ab"
	adversary := tWaitPlanning("s9/shards/stories-p2")
	repair := func(file string) []string { return []string{WaitMarkRepairFlag, file, "1"} }
	refused := func(file, key string) tWaitRealWant {
		return tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "run: " + WaitCommand(WaitMarkVerb, file, "<step>", "<seat>", key, "findings=<n>") + "."}
	}
	const text = "## F-1\nbody\n"
	for _, tc := range []struct{ name, dir, file string }{
		{"a review shard", review, "1.md"},
		{"a cross review shard", review, "cross.md"},
		{"a qa shard of a later pass", "docs" + "/reviews/s9/shards/1-qa-validation-0123456789ab-p2", "02.md"},
		{"an adversary's shard", adversary, "2.md"},
		{"an adversary's cross shard", adversary, "cross-1.md"},
	} {
		w, c := basetest.World(t, basetest.In(tc.dir))
		file := tWaitPut(t, w, tc.dir+"/"+tc.file, text)
		tWaitPut(t, w, tWaitPlanning("s9/keep.md"), text)
		if !strings.HasPrefix(tc.dir, "docs") {
			tWaitRow(t, w, file)
		}
		key := strings.TrimSuffix(tc.file, ".md")
		for _, spelled := range []string{file, tc.file} {
			tWaitRealMark(t, tc.name+", "+spelled, w, c, WaitRepairToken, repair(spelled), refused(spelled, key))
		}
		// a link to it: the command names the real place
		tWaitRealMark(t, tc.name+", through a link", w, c, WaitRepairToken, repair(tWaitRealLink(t, file, "x.md")), refused(file, key))
	}
	// a link spelled as a review shard is one to the plain mark, whatever it leads to
	w, c := basetest.World(t)
	tWaitPut(t, w, "notes/1.md", text)
	spelled := tWaitRealLink(t, w.Root+"/notes", "1-code-review-0123456789ab") + "/1.md"
	tWaitRealMark(t, "spelled as a review shard", w, c, WaitRepairToken, repair(spelled), refused(spelled, "1"))

	// a repair record beside shards, in their directory or above it, is closed as ever
	for _, file := range []string{review + "/x-repair-p1.md", adversary + "/x-repair-p1.md", adversary + "/x-repair.md",
		tWaitPlanning("s9/shards/x-repair-p1.md"), tWaitPlanning("s9/x-repair-p1.md"), "docs" + "/reviews/s9/1-code-review-repair-p1.md"} {
		w, c := basetest.World(t)
		path := tWaitPut(t, w, file, text)
		got := tWaitRealMark(t, file, w, c, WaitRepairToken, repair(path), tWaitRealWant{})
		tWaitRealSame(t, file, got, text, "repair-complete: serial 1 sha=")
	}
}

func TestWaitMarkRealInASecondWorktree(t *testing.T) {
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	w, c, tree := f.w, f.c, f.tree
	there := w // the World of the second worktree, to read its ledger with
	there.Root = tree
	mainLedger, treeLedger := record.ArtifactLedgerPath(w), record.ArtifactLedgerPath(there)
	read := func(path string) string {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		return string(data)
	}

	// a part: its citations, its derivations' root and its row are all the second worktree's
	mergeRecordPut(t, tree+"/data.txt", tWaitRealData)
	part := tree + "/" + tWaitPlanning("s7/shards/stories-repair-p1/05.md")
	mergeRecordPut(t, part, tWaitRealEntry("F-1", "not replayed", tWaitRealBlock("alpha", "2")))
	joinPartTestWrote(t, there, "a1", record.OutputName+"/planning-artifacts/s7/tree/a.md")
	tWaitRow(t, there, part)
	before := read(mainLedger)
	text := tWaitRealMark(t, "a part", w, c, WaitSeatToken, []string{part, "stories", "remediator", "05", "findings=1"}, tWaitRealWant{})
	if row, ok, err := seal.NewestRow(there, tree+"/"+record.OutputName, part); err != nil || !ok || row.SHA256 != seal.Sha([]byte(text)) {
		t.Errorf("the part's row in its own ledger: %+v, %v, %v", row, ok, err)
	}
	if got := read(mainLedger); got != before {
		t.Errorf("the first worktree's ledger changed:\n%s", got)
	}

	// a review shard: git places it, and its row is in the MAIN checkout's ledger with its own worktree as root
	shard := tree + strings.TrimPrefix(f.dir, w.Root) + "/1.md"
	mergeRecordPut(t, record.PartDiffManifestPath(filepath.Dir(shard)), tWaitRead(t, record.PartDiffManifestPath(f.dir)))
	mergeRecordPut(t, shard, f.text("1", f.best(), ""))
	f.seal(shard)
	before = read(treeLedger)
	text = tWaitRealMark(t, "a review shard", w, c, WaitSeatToken, []string{shard, "s1", "code-reviewer", "1", "findings=0"}, tWaitRealWant{})
	ans, err := seal.ReviewShard(w, shard, false)
	if err != nil || ans.Status != seal.ReviewSound || ans.Row.SHA256 != seal.Sha([]byte(text)) || ans.Place.Top != tree || !strings.Contains(read(mainLedger), seal.Sha([]byte(text))) {
		t.Errorf("the shard's row: %+v, %v", ans, err)
	}
	if got := read(treeLedger); got != before {
		t.Errorf("the second worktree's ledger changed:\n%s", got)
	}
}

// A file's row is looked for under its name as it was asked for: a mark by another case of that name would find none,
// and would leave the new bytes behind the old row.
func TestWaitMarkByAnotherCaseOfTheName(t *testing.T) {
	for _, tc := range []struct{ stored, asked string }{
		{tWaitPlanning("s7/x-a.md"), tWaitPlanning("s7/x-A.md")},
		{tWaitPlanning("s7/x-a.md"), tWaitPlanning("S7/x-a.md")},
		{tWaitPlanning("s7/shards/stories-p1/1.md"), tWaitPlanning("s7/shards/Stories-p1/1.md")},
		{tWaitPlanning("s7/shards/stories-p1/1.md"), tWaitPlanning("s7/Shards/stories-p1/1.md")},
		{"docs" + "/reviews/s9/shards/1-qa-validation-0123456789ab/1.md", "docs" + "/reviews/s9/shards/1-QA-validation-0123456789ab/1.md"},
	} {
		w, c := basetest.World(t)
		file := tWaitPut(t, w, tc.stored, "## F-1\ntext\n")
		asked := w.Root + "/" + tc.asked
		if _, err := os.Stat(asked); err != nil {
			t.Skip("this disk tells the two names apart")
		}
		if strings.Contains(file, "planning") {
			tWaitRow(t, w, file)
		}
		for _, args := range [][]string{{asked, "stories", "tea", "1", "findings=1"}, {WaitMarkRepairFlag, asked, "1"}} {
			tWaitRealMark(t, tc.asked, w, c, "", args, tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "is stored as "})
		}
	}
	// a file no mark checks or gives a row is marked under any spelling
	w, c := basetest.World(t)
	tWaitPut(t, w, "notes/x.md", "body\n")
	if _, err := os.Stat(w.Root + "/notes/X.md"); err == nil {
		tWaitRealMark(t, "a plain file", w, c, WaitSeatToken, []string{w.Root + "/notes/X.md", "s9", "seat", "2", "findings=0"}, tWaitRealWant{})
	}
}

// A file name is printed so that a terminal acts on none of its bytes, and a command can be pasted.
func TestWaitPrintsNoRawName(t *testing.T) {
	const odd = "a \x1b[2Jb.md"
	sealed := tWaitPlanning("s7/shards/stories-p1/1.md")
	for _, tc := range []struct {
		name string
		put  string
		run  func(w base.World) base.Result
	}{
		{"mark, a missing file", "", func(w base.World) base.Result { return base.Call(w, WaitMarkVerb, odd, "s", "t", "1", "findings=0") }},
		{"mark", odd, func(w base.World) base.Result { return base.Call(w, WaitMarkVerb, odd, "s", "t", "1", "findings=0") }},
		{"mark as a repair", odd, func(w base.World) base.Result { return base.Call(w, WaitMarkVerb, WaitMarkRepairFlag, odd, "1") }},
		{"status, no file", "", func(w base.World) base.Result { return base.Call(w, WaitStatusVerb, WaitCompleteFlag, odd) }},
		{"status, unfinished", odd, func(w base.World) base.Result { return base.Call(w, WaitStatusVerb, WaitCompleteFlag, odd) }},
		{"status, a repair", odd, func(w base.World) base.Result { return base.Call(w, WaitStatusVerb, WaitCompleteRepairFlag, odd) }},
		{"status, an unknown option", "", func(w base.World) base.Result { return base.Call(w, WaitStatusVerb, "--"+odd) }},
		{"wait, a path given twice", odd, func(w base.World) base.Result { return base.Call(w, WaitVerb, WaitCompleteFlag, odd, odd) }},
	} {
		w, _ := basetest.World(t)
		tWaitPut(t, w, sealed, "x\n")
		if tc.put != "" {
			tWaitPut(t, w, tc.put, "body\n")
		}
		r := tc.run(w)
		said := string(r.Printed) + string(r.PrintedErr)
		if strings.Contains(said, "\x1b") || !strings.Contains(said, `\x1b[2J`) {
			t.Errorf("%s: exit %d, %q", tc.name, r.Exit, said)
		}
	}
}

// Whether a round keeps its lanes' copies has no answer when the place cannot be looked at.
func TestWaitLaneCopiesUnread(t *testing.T) {
	s := joinDocTestNew(t)
	s.keep()
	if kept, err := waitJoin.LaneCopiesKept(s.w, s.lane); !kept || err != nil {
		t.Errorf("kept: %v, %v", kept, err)
	}
	f := &joinUnlookedFS{FS: s.w.FS, spell: func(p string) string { return p }}
	s.w.FS = f
	if _, err := waitJoin.LaneCopiesKept(s.w, s.lane); err != nil || len(f.asked) == 0 {
		t.Fatalf("asked %q: %v", f.asked, err)
	}
	f.fail = f.asked[0]
	if kept, err := waitJoin.LaneCopiesKept(s.w, s.lane); kept || err == nil {
		t.Errorf("%s cannot be looked at: %v, %v", f.fail, kept, err)
	}
}

// A row the mark does not find, and the file's readers do, refuses the marked file: such a file is not marked.
func TestWaitMarkRowOnlyItsReadersFind(t *testing.T) {
	const text = "### F-1\ntext\n"
	want := tWaitRealWant{exit: 2, cause: waitMarkCauseSeal, says: "once it is marked: "}

	// the row names the file by another case of its name
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s7/x-repair.md"), text)
	other := w.Root + "/" + tWaitPlanning("s7/X-repair.md")
	if _, err := os.Stat(other); err == nil {
		tWaitRow(t, w, other)
		tWaitRealMark(t, "another case", w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, want)
		// written again under its stored name, it is marked, and its readers take it
		tWaitRow(t, w, file)
		tWaitRealMark(t, "written again", w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tWaitRealWant{})
		if why := waitDeliverMarkerRefusal(w, file); why != "" {
			t.Errorf("written again and marked: %s", why)
		}
	}

	// the file is a second worktree's, and the session that wrote it keeps its rows in the main checkout's ledger
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	file = f.tree + "/" + tWaitPlanning("s7/x-repair.md")
	mergeRecordPut(t, file, text)
	row := record.ArtifactSealEncode(record.ArtifactSeal{TS: "2026-01-01T00:00:00Z", Path: tWaitPlanning("s7/x-repair.md"),
		Root: f.tree, Actor: seal.ActorAgent, SHA256: seal.Sha([]byte(text))})
	ledger := record.ArtifactLedgerPath(f.w)
	old, _ := os.ReadFile(ledger)
	mergeRecordPut(t, ledger, string(old)+string(row))
	tWaitRealMark(t, "a second worktree", f.w, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, want)

	// the same, by a session that works in the second worktree: only the main checkout's readers find that row
	in := f.w
	in.Root, in.Cwd, in.FS = f.tree, f.tree, base.OSFS(f.tree)
	tWaitRealMark(t, "in the second worktree", in, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, want)
	tWaitRealMark(t, "in the second worktree, by a relative path", in, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, tWaitPlanning("s7/x-repair.md"), "1"}, want)

	// with a row in its own ledger too, the main checkout's still refuses the marked bytes, whoever marks
	tWaitRow(t, in, file)
	own := tWaitRead(t, record.ArtifactLedgerPath(in))
	for name, w := range map[string]base.World{"both, from the main checkout": f.w, "both, from the worktree": in} {
		tWaitRealMark(t, name, w, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, want)
	}
	if got := tWaitRead(t, file); got != text || tWaitRead(t, record.ArtifactLedgerPath(in)) != own || tWaitRead(t, ledger) != string(old)+string(row) {
		t.Errorf("a refused mark changed the file or a ledger:\n%s", got)
	}
}

// The main checkout's row of its own file at the same place says nothing about the second worktree's file.
func TestWaitMarkWorktreeFileOfAMainNamesake(t *testing.T) {
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	rel := tWaitPlanning("s7/x-repair.md")
	in := f.w
	in.Root, in.Cwd, in.FS = f.tree, f.tree, base.OSFS(f.tree)
	mergeRecordPut(t, f.w.Root+"/"+rel, "### F-9\nanother file\n")
	tWaitRow(t, f.w, f.w.Root+"/"+rel)
	file := f.tree + "/" + rel
	for name, w := range map[string]base.World{"from the main checkout": f.w, "from the worktree": in} {
		mergeRecordPut(t, file, "### F-1\ntext\n")
		tWaitRow(t, in, file)
		tWaitRealMark(t, name, w, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tWaitRealWant{})
		for _, r := range []base.World{f.w, in} {
			if why := waitDeliverMarkerRefusal(r, file); why != "" {
				t.Errorf("%s, asked in %s: %s", name, r.Root, why)
			}
		}
	}

	// git cannot say where the main checkout is
	mergeRecordPut(t, file, "### F-1\ntext\n")
	tWaitRow(t, in, file)
	in.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	tWaitRealMark(t, "git fails", in, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "the main checkout whose ledger"})
}

// Whatever holds a file's row at the time of the mark, a marked file that its readers refuse is never called marked.
func TestWaitMarkAsksTheReadersAfterItsRow(t *testing.T) {
	w, c := basetest.World(t)
	file := tWaitPut(t, w, tWaitPlanning("s7/x-repair.md"), "### F-1\ntext\n")
	tWaitRow(t, w, file)
	w.FS = tWaitRealLateFS{FS: w.FS, ledger: record.ArtifactLedgerPath(w), then: func(append func([]byte) error) error {
		return append(record.ArtifactSealEncode(record.ArtifactSeal{TS: "2030-01-01T00:00:00Z", Path: tWaitPlanning("s7/x-repair.md"),
			Root: w.Root, Actor: seal.ActorAgent, SHA256: seal.Sha([]byte("other bytes"))}))
	}}
	r := tWaitMarkCall(w, []string{WaitMarkRepairFlag, file, "1"})
	if r.Exit != 2 || r.Values[WaitValueRefused] != waitMarkCauseNoRow || c.Stdout() != "" || !strings.Contains(c.Stderr(), "but a wait would not take it: ") {
		t.Errorf("another writer's row after the mark's: exit %d, %q, %q", r.Exit, c.Stdout(), c.Stderr())
	}
}

// tWaitRealLateFS lets another writer's row follow the first one appended to a ledger.
type tWaitRealLateFS struct {
	base.FS
	ledger string
	then   func(func([]byte) error) error
}

func (f tWaitRealLateFS) Append(path string, data []byte, mode uint32) error {
	if err := f.FS.Append(path, data, mode); err != nil || path != f.ledger {
		return err
	}
	return f.then(func(row []byte) error { return f.FS.Append(path, row, mode) })
}

// The names inside another package's reasons, and the place a link leads to, are printed as names.
func TestWaitPrintsNoRawPlace(t *testing.T) {
	const dir = "p\x1b[2Jq"
	w, c := basetest.World(t)
	file := tWaitPut(t, w, dir+"/"+tWaitPlanning("s7/shards/stories-p1/1.md"), "x\nseat-complete: a b 1 sha=0 findings=0\n")
	link := tWaitRealLink(t, filepath.Dir(file), "link")
	tWaitMarkCall(w, []string{link + "/1.md", "s", "t", "1", "findings=0"})
	for _, args := range [][]string{{WaitCompleteFlag, WaitSinceFlag, "1", file}, {WaitCompleteFlag, WaitShardHeaderFlag, "convergence", WaitSinceFlag, "1", file}} {
		r := base.Call(w, WaitStatusVerb, args...)
		_, _ = w.Stderr.Write(append(r.Printed, r.PrintedErr...))
		if !strings.Contains(string(r.Printed), WaitWordUnfinished) {
			t.Errorf("%q was not judged: %q", args, r.Printed)
		}
	}
	if said := c.Stdout() + c.Stderr(); strings.Contains(said, "\x1b") || strings.Count(said, `\x1b[2J`) < 3 {
		t.Errorf("printed: %q", said)
	}
}

// A stale replay names what the join would take instead, or that it could not be told whether it takes it.
func TestWaitMarkStaleReplayHint(t *testing.T) {
	const offer, unknown = "write 'derivations: deferred to the join", "Whether the join takes a deferral here could not be told: "
	for _, tc := range []struct {
		name, subject string
		lost          bool
		says, never   string
	}{
		{"no manifest", "", false, "(stale)", "deferral"},
		{"a subject", "x\n", false, offer, unknown},
		{"a subject that cannot be looked at", "x\n", true, unknown, offer},
	} {
		w, c := basetest.World(t)
		tWaitPut(t, w, "data.txt", tWaitRealData)
		file := tWaitPut(t, w, tWaitPlanning("s7/shards/stories-repair-p1/05.md"), tWaitRealEntry("F-1", "replayed 1", tWaitRealBlock("alpha", "5")))
		subject := filepath.Dir(file) + "/.subject"
		if tc.subject != "" {
			tWaitPut(t, w, tWaitPlanning("s7/shards/stories-repair-p1/.subject"), tc.subject)
		}
		if tc.lost {
			w.FS = tWaitRealNoStatFS{FS: w.FS, path: subject}
		}
		r := tWaitMarkCall(w, []string{file, "stories", "remediator", "05", "findings=1"})
		if said := c.Stderr(); r.Exit != 1 || !strings.Contains(said, tc.says) || strings.Contains(said, tc.never) {
			t.Errorf("%s: exit %d, %s", tc.name, r.Exit, said)
		}
	}
}

// tWaitRealNoStatFS cannot look at one path.
type tWaitRealNoStatFS struct {
	base.FS
	path string
}

func (f tWaitRealNoStatFS) Stat(path string) (base.Info, error) {
	if path == f.path {
		return base.Info{}, errors.New("no answer")
	}
	return f.FS.Stat(path)
}

// A session may work in a project by another letter case of its path; its rows then stand under that spelling.
func TestWaitMarkInAProjectByAnotherCase(t *testing.T) {
	const rel, text = "planning-artifacts" + "/s7/x-repair.md", "### F-1\ntext\n"
	scene := func(rowed bool) (base.World, *basetest.Control, string, string) {
		w, c := basetest.World(t)
		stored := w.Root + "/proj"
		file := tWaitPut(t, w, "proj/"+record.OutputName+"/"+rel, text)
		w.Root += "/PROJ"
		if _, err := os.Stat(w.Root); err != nil {
			t.Skip("this disk tells the two names apart")
		}
		w.Cwd, w.FS = w.Root, base.OSFS(w.Root)
		asked := w.Root + "/" + record.OutputName + "/" + rel
		if rowed {
			tWaitRow(t, w, asked)
		} else {
			s := w
			s.Root, s.Cwd, s.FS = stored, stored, base.OSFS(stored)
			tWaitRow(t, s, file)
		}
		return w, c, file, asked
	}
	mark := func(file string) []string { return []string{WaitMarkRepairFlag, file, "1"} }
	other := func(w base.World) base.World {
		w.Root = filepath.Dir(w.Root) + "/proj"
		w.Cwd, w.FS = w.Root, base.OSFS(w.Root)
		return w
	}

	// by its own spelling, whole or from the working directory: marked, and taken by every name
	for _, whole := range []bool{true, false} {
		w, c, file, asked := scene(true)
		given := record.OutputName + "/" + rel
		if whole {
			given = asked
		}
		tWaitRealMark(t, "the session's spelling", w, c, WaitRepairToken, mark(given), tWaitRealWant{})
		for _, in := range []base.World{w, other(w)} {
			for _, name := range []string{asked, file, record.OutputName + "/" + rel} {
				if why := waitDeliverMarkerRefusal(in, name); why != "" {
					t.Errorf("marked as %s, asked in %s as %s: %s", given, in.Root, name, why)
				}
			}
		}
	}

	// by the stored path: the row under the session's spelling still refuses that one, and the mark says so
	w, c, file, asked := scene(true)
	tWaitRealMark(t, "the stored path", w, c, WaitRepairToken, mark(file), tWaitRealWant{warns: 1, says: "by '" + asked + "' its marker is refused"})
	if why := waitDeliverMarkerRefusal(w, file); why != "" {
		t.Errorf("the stored path: %s", why)
	}

	// its row is under the stored path: marked by the session's spelling, that path would be refused
	w, c, _, asked = scene(false)
	tWaitRealMark(t, "a row under the stored path", w, c, WaitRepairToken, mark(asked), tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "is stored as "})

	// rows under both, the session's spelling the newer: marked, and the stored path, still refused, is named
	w, c, file, asked = scene(false)
	tWaitRow(t, w, asked)
	tWaitRealMark(t, "rows under both", w, c, WaitRepairToken, mark(asked), tWaitRealWant{warns: 1, says: "by '" + file + "' its marker is refused"})

	// whether it has a row under the session's spelling cannot be told
	w, c, _, asked = scene(true)
	tWaitPut(t, w, strings.TrimPrefix(record.ArtifactLedgerPath(w), w.Root+"/"), "no row\n")
	tWaitRealMark(t, "a ledger that cannot be read", w, c, WaitRepairToken, mark(asked), tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "as it was given could not be told: "})

	// a name below the state directory by another case is refused, whatever row it has
	w, c, _, asked = scene(true)
	cased := strings.Replace(asked, "x-repair", "X-repair", 1)
	tWaitRow(t, w, cased)
	tWaitRealMark(t, "the file's own name", w, c, WaitRepairToken, mark(cased), tWaitRealWant{exit: 2, cause: waitMarkCauseUsage, says: "is stored as "})
}

func TestWaitMarkLedgerThatCannotBeRead(t *testing.T) {
	w, c := basetest.World(t)
	file := tWaitPut(t, w, "notes/x.md", "body\n")
	tWaitPut(t, w, strings.TrimPrefix(record.ArtifactLedgerPath(w), w.Root+"/"), "no row\n")
	tWaitRealMark(t, "a ledger with a line that is no row", w, c, WaitSeatToken, []string{file, "s", "t", "1", "findings=0"},
		tWaitRealWant{exit: 2, cause: waitMarkCauseEnv, says: "could not be told: "})
}

// A directory above the project that cannot be listed says nothing about the project's files: they are marked.
func TestWaitMarkBelowADirectoryThatCannotBeListed(t *testing.T) {
	if os.Getuid() == 0 {
		t.Skip("the superuser lists every directory")
	}
	for _, rowed := range []bool{true, false} {
		w, c := basetest.World(t)
		above := w.Root + "/up"
		file := tWaitPut(t, w, "up/proj/"+tWaitPlanning("s7/x-repair.md"), "### F-1\ntext\n")
		w.Root = above + "/proj"
		t.Setenv("AI_DLC_PROJECT_ROOT", w.Root)
		w.Cwd, w.FS = w.Root, base.RealWorld().FS
		if rowed {
			tWaitRow(t, w, file)
		}
		if err := os.Chmod(above, 0o311); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = os.Chmod(above, 0o755) })
		tWaitRealMark(t, "below a closed listing", w, c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tWaitRealWant{})
	}
}

// The main checkout is found for a project that is a directory of its repository; a repository without one is said.
func TestWaitMarkMainCheckoutOfAProjectBelowTheTop(t *testing.T) {
	const text = "### F-1\ntext\n"
	f := newMergeReviewMainFx(t, "code-review", 2, mergeReviewMainInstall(), nil)
	dirs := map[string]string{}
	for _, git := range []string{"repo.git", ".bare", ".git", ""} {
		dir, _ := filepath.EvalSymlinks(t.TempDir())
		dirs[git] = dir
		if git == "" {
			continue // a directory in no repository
		}
		mergeRecordGit(t, f.w, f.w.Root, "clone", "-q", "--bare", f.w.Root, dir+"/"+git)
		for _, tree := range []string{"lead", "dev"} {
			mergeRecordGit(t, f.w, dir+"/"+git, "worktree", "add", "-q", "--detach", dir+"/"+tree)
		}
	}
	bare, dot, in, none := dirs["repo.git"], dirs[".bare"], dirs[".git"], dirs[""]
	mergeRecordPut(t, dot+"/.git", "gitdir: ./.bare\n")
	at := func(root string) base.World {
		w := f.w
		w.Root, w.Cwd, w.FS = root, root, base.OSFS(root)
		return w
	}
	rel := tWaitPlanning("s7/x-repair.md")
	for _, tc := range []struct {
		name, lead, own string
		rows            bool // the row is in the lead's ledger
		want            tWaitRealWant
	}{
		{"below the top, the lead's row", f.w.Root + "/sub", f.tree + "/sub", true, tWaitRealWant{exit: 2, cause: waitMarkCauseSeal, says: "from the main checkout " + f.w.Root + "/sub"}},
		{"below the top, no state directory in main", f.w.Root + "/sub2", f.tree + "/sub2", false, tWaitRealWant{warns: 1, says: "there is no state directory " + f.w.Root + "/sub2/"}},
		{"a bare repository", bare + "/lead", bare + "/dev", true, tWaitRealWant{warns: 1, says: "its main checkout could not be found"}},
		{"a bare repository named by a .git file", dot + "/lead", dot + "/dev", true, tWaitRealWant{warns: 1, says: "there is no state directory " + dot + "/"}},
		{"a bare repository that is .git", in + "/lead", in + "/dev", true, tWaitRealWant{warns: 1, says: "there is no state directory " + in + "/"}},
		{"no repository", none, none, true, tWaitRealWant{}},
	} {
		file := tc.own + "/" + rel
		mergeRecordPut(t, file, text)
		holder := tc.own
		if tc.rows {
			holder = tc.lead
		}
		row := record.ArtifactSealEncode(record.ArtifactSeal{TS: "2026-01-01T00:00:00Z", Path: rel, Root: tc.own, Actor: seal.ActorAgent, SHA256: seal.Sha([]byte(text))})
		mergeRecordPut(t, record.ArtifactLedgerPath(at(holder)), string(row))
		w := at(tc.own)
		tWaitRealMark(t, tc.name, w, f.c, WaitRepairToken, []string{WaitMarkRepairFlag, file, "1"}, tc.want)
	}
}
