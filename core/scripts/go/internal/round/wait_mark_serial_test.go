package round

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// The mark of a serial review or validation, driven through the serial check itself.

// tWaitSerialSays opens the line a refused validation closes with when its mark carried none of the check's words.
const tWaitSerialSays = "These words go on the mark too, before the file. "

// tWaitSerialMark marks file with the words before it, and holds the answer and every text of says. A refusal leaves
// the file's bytes; a mark closes them with the line it answers with.
func tWaitSerialMark(t *testing.T, name string, w base.World, words []string, file string, exit int, cause string, says ...string) string {
	t.Helper()
	old := tWaitRead(t, file)
	args := append(append([]string{}, words...), file)
	if len(words) > 0 && words[0] == WaitMarkRepairFlag {
		args = append(args, "1")
	} else {
		args = append(args, "implementation", "qa", "1/1", "1-1", WaitFindingsField+"0")
	}
	r := base.Call(w, WaitMarkVerb, args...)
	said, now := string(r.PrintedErr), tWaitRead(t, file)
	if r.Exit != exit || r.Values[WaitValueRefused] != cause {
		t.Errorf("%s: exit %d, cause %q, want %d, %q; said\n%s", name, r.Exit, r.Values[WaitValueRefused], exit, cause, said)
		return said
	}
	for _, s := range says {
		if !strings.Contains(said, s) {
			t.Errorf("%s: no %q in\n%s", name, s, said)
		}
	}
	line := r.Values[WaitValueLine]
	switch {
	case exit != 0 && now != old:
		t.Errorf("%s: refused, and the file changed to\n%s", name, now)
	case exit == 0 && (line == "" || now != strings.TrimRight(old, "\n")+"\n"+line+"\n" || !strings.Contains(string(r.Printed), WaitWordMarked+" ")):
		t.Errorf("%s: marked with %q, the file is\n%s\nprinted %s", name, line, now, r.Printed)
	}
	return said
}

func TestWaitMarkSerialFileName(t *testing.T) {
	const in = "/w/docs" + "/reviews/s12/"
	for _, c := range []struct{ path, gate string }{
		{in + "7-code-review.md", WaitGateCodeReview},
		{in + "7-qa-validation.md", WaitGateQA},
		{in + "7-1b-qa-validation-p2.md", WaitGateQA},
		{in + "7-code-review-p3.md", WaitGateCodeReview},
		{in + "7-qa-validation-px.md", WaitGateQA}, // a pass that is no number is the check's to judge
		{in + "7-qa-validation-p.md", WaitGateQA},
		{"/w/" + tWaitPlanning("wt") + "/docs" + "/reviews/s1/7-qa-validation.md", WaitGateQA},
		{in + "-qa-validation.md", ""},
		{in + "qa-validation.md", ""},
		{in + "-code-review-p2.md", ""},
		{in + "7-QA-validation.md", ""},
		{in + "7-qa-validation", ""},
		{in + "7-qa-validation.md.draft", ""},
		{in + "7-qa-validation2.md", ""},
		{in + "7-code-review-repair-p1.md", ""},
		{in + "notes.md", ""},
		{in + "shards/7-qa-validation.md", ""},
		{"/w/docs" + "/reviews/s/7-qa-validation.md", ""},
		{"/w/docs" + "/reviews/s1x/7-qa-validation.md", ""},
		{"/w/docs" + "/reviews/7-qa-validation.md", ""},
		{"/w/mydocs" + "/reviews/s1/7-qa-validation.md", ""},
		{"/w/reviews/s1/7-qa-validation.md", ""},
		{"docs" + "/reviews/s1/7-qa-validation.md", ""}, // the caller gives an absolute path
	} {
		if gate, ok := waitMarkSerialFile(c.path); gate != c.gate || ok != (c.gate != "") {
			t.Errorf("%s: %q, %v, want %q", c.path, gate, ok, c.gate)
		}
	}
}

func TestWaitMarkParseTakesTheChecksWordsBeforeTheFile(t *testing.T) {
	tail := []string{"f.md", "s1", "qa", "1/1", "7", "findings=0"}
	for _, c := range []struct {
		words []string
		want  string // what the refusal says; "" for a mark that is taken
	}{
		{[]string{"--story", "a.md"}, ""},
		{[]string{"--range", "b", "s"}, ""},
		{[]string{"--story", "a.md", "--range", "b", "s"}, ""},
		{[]string{"--lead-range", "-", "s", "--story", "a.md"}, ""},
		{[]string{"--range", "b", "s", "--lead-range", "b", "s"}, "a second range"},
		{[]string{"--story", ""}, "an empty value"},
		{[]string{"--story", "--range", "b", "s"}, "'--range' is a flag"},
		{[]string{WaitMarkRepairFlag, "--story", "a.md"}, "not with " + WaitMarkRepairFlag},
	} {
		m, why := waitMarkParse(append(append([]string{}, c.words...), tail...))
		if c.want != "" {
			if !strings.Contains(why, c.want) {
				t.Errorf("%q: %q, want %q", c.words, why, c.want)
			}
			continue
		}
		want := waitMarkWords{Check: c.words, File: "f.md", Fields: "s1 qa 1/1 7", Tail: "findings=0", Token: WaitSeatToken}
		if why != "" || !reflect.DeepEqual(m, want) {
			t.Errorf("%q: %+v, %q", c.words, m, why)
		}
	}
	for _, flag := range []string{"--story", "--range", "--lead-range"} {
		if _, why := waitMarkParse([]string{"f.md", flag, "a", "b", "s1", "qa", "1", "findings=0"}); !strings.Contains(why, flag+" goes before the file") {
			t.Errorf("%s after the file: %q", flag, why)
		}
		if _, why := waitMarkParse([]string{flag}); !strings.Contains(why, flag+" needs ") {
			t.Errorf("%s with too few words: %q", flag, why)
		}
	}
}

// A file the check refuses is not marked, under either gate, and the same file mended is.
func TestWaitMarkSerialRefusesWhatTheCheckRefuses(t *testing.T) {
	basetest.Beside(t)
	for _, gate := range []string{"code-review", "qa"} {
		f, leadRecord, run := mergeReviewSerialFx(t, gate, mergeReviewMainInstall(), nil)
		// With no range the run is looked for at the commit the file's own repository stands on.
		mergeRecordPut(t, leadRecord, strings.Replace(run, f.sha, f.base, 1))
		sound := mergeReviewSerialText(f)
		bad := strings.Replace(sound, "\n"+f.best()+"\n", "\nFINE\n", 1)

		mergeRecordPut(t, f.out, bad)
		said := tWaitSerialMark(t, gate+", no verdict of its gate", f.w, nil, f.out, 1, waitMarkCauseCheck, "Check 1 reads 'FINE'", "do what the lines below ask")
		if got := strings.Contains(said, tWaitSerialSays); got != (gate == "qa") {
			t.Errorf("%s: the words named: %v\n%s", gate, got, said)
		}
		// a repair's mark checks nothing here, as before
		tWaitSerialMark(t, gate+", closed as a repair", f.w, []string{WaitMarkRepairFlag}, f.out, 0, "")

		mergeRecordPut(t, f.out, sound)
		tWaitSerialMark(t, gate+", mended", f.w, nil, f.out, 0, "")

		if gate == "code-review" {
			for _, words := range [][]string{{"--story", "a.md"}, {"--range", f.base, f.sha}, {"--lead-range", "-", f.sha}} {
				tWaitSerialMark(t, "a review with "+words[0], f.w, words, f.out, 2, waitMarkCauseUsage, words[0]+" is read only for a serial validation")
			}
		} else {
			// the pass suffix is the check's to judge
			odd := filepath.Dir(f.out) + "/1-1-qa-validation-px.md"
			mergeRecordPut(t, odd, sound)
			tWaitSerialMark(t, "a pass that is no number", f.w, nil, odd, 1, waitMarkCauseCheck, "a pass suffix must be digits")
			// the lead's words are handed on as the seat's are
			mergeRecordPut(t, leadRecord, run+"dispatch: "+f.base+"\n")
			mergeRecordPut(t, f.out, sound)
			if said := tWaitSerialMark(t, "the lead's range", f.w, []string{"--lead-range", f.base, f.sha}, f.out, 0, ""); strings.Contains(said, "LEGACY") {
				t.Errorf("a recorded dispatch: %s", said)
			}
			// a rule the check did not hold the file to is named by the mark too
			mergeRecordPut(t, leadRecord, run)
			mergeRecordPut(t, f.out, sound)
			tWaitSerialMark(t, "the lead's range, no dispatch recorded", f.w, []string{"--lead-range", f.base, f.sha}, f.out, 0, "", "LEGACY-UNRECORDED: s1-1-1 has no dispatch record")
			mergeRecordPut(t, leadRecord, run+"dispatch: "+f.base+"\n")
			mergeRecordPut(t, f.out, sound)
			tWaitSerialMark(t, "a go-signal sha there is none of", f.w, []string{"--lead-range", "-", "nowhere"}, f.out, 1, waitMarkCauseCheck, "go-signal sha 'nowhere' is not a commit")
		}

		// a check that cannot run is no answer
		role := f.w.Root + "/" + mergeReviewPlaces(mergeReviewRoleDir + map[string]string{"code-review": "code-reviewer.md", "qa": "qa.md"}[gate])[0]
		if err := os.Remove(role); err != nil {
			t.Fatal(err)
		}
		mergeRecordPut(t, f.out, sound)
		tWaitSerialMark(t, gate+", no role file", f.w, nil, f.out, 2, waitMarkCauseEnv, "gave no verdict")
	}
}

// A validation that passes only over a range is marked with the words its check was given, and a mark without them
// says which words those are.
func TestWaitMarkSerialNamesTheWords(t *testing.T) {
	basetest.Beside(t)
	schema, _ := base.InLayout(base.Installed, "core/schemas/sprint-status.json")
	install := mergeReviewMainInstall()
	install[schema] = mergeReviewBindTestSchema(t)
	at := base.World{Root: t.TempDir(), Layout: base.Installed, FS: base.OSFS("/")}
	mergeRecordPut(t, at.Root+"/"+schema, install[schema])
	stories, err := record.SprintStoriesDir(at, 1)
	if err != nil {
		t.Fatal(err)
	}
	const own, text = "story-1-1-one.md", "---\nstatus: ready-for-dev\n---\n# Story\n"
	story := stories + "/" + own
	install[story], install[stories+"/story-9-x.md"] = text, text
	install[mergeReviewBindTestStories+"sprint-status.yaml"] = mergeReviewBindTestView("story-1-1-1", own, "story-1-9", "story-9-x.md")
	f, leadRecord, run := mergeReviewSerialFx(t, "qa", install, nil, basetest.OnlyThisTest)

	// The story's file alone changes after the sha the run was recorded at.
	mergeRecordPut(t, f.tree+"/"+story, text+"\nA note.\n")
	mergeRecordGit(t, f.w, f.tree, "commit", "-q", "-m", "three", "--", story)
	frozen := mergeRecordGit(t, f.w, f.tree, "rev-parse", "HEAD")
	mergeRecordPut(t, leadRecord, run+"dispatch: "+f.base+"\n")
	file := f.tree + "/" + mergePathReviews + "s1/" + filepath.Base(f.out)
	sound := strings.Replace(mergeReviewSerialText(f), "reviewed-sha: "+f.sha, "reviewed-sha: "+frozen, 1)

	words := []string{"--story", story, "--range", f.sha, frozen}
	command := "\n  " + tByEngine(tBriefEngine(f.w), WaitMarkVerb, "--story", "<story file>", "--range", "<base>", "<go-signal sha>",
		file, "implementation", "qa", "1/1", "1-1", "findings=0") + "\n"
	for _, c := range []struct{ name, text, want string }{
		{"no run owed", strings.Replace(sound, mergeReviewMainRun, "Canonical run: none, only records changed\n", 1), "no --story and --range were given"},
		{"an earlier sha's run", sound, "pass --story <story file>"},
	} {
		mergeRecordPut(t, file, c.text)
		tWaitSerialMark(t, c.name+", no words", f.w, nil, file, 1, waitMarkCauseCheck, c.want, tWaitSerialSays, command, "gate-plan: file")
		// words that are wrong are judged too, and are not asked for again
		if said := tWaitSerialMark(t, c.name+", a story there is none of", f.w, []string{"--story", stories + "/story-9-x.md", "--range", f.sha, frozen}, file, 1, waitMarkCauseCheck,
			"is not story-1-1.md or story-1-1-*.md"); strings.Contains(said, tWaitSerialSays) {
			t.Errorf("%s: words that were given are asked for:\n%s", c.name, said)
		}
		tWaitSerialMark(t, c.name+", its check's words", f.w, words, file, 0, "")
	}
}

// The text that the serial check refuses marks every file that is no serial one.
func TestWaitMarkSerialLeavesOtherFilesAlone(t *testing.T) {
	const text = "# Notes\n\n## Verdict\nFINE\n"
	for _, rel := range []string{
		"docs" + "/reviews/s9/notes.md",
		"docs" + "/reviews/s9/1-ops-repair.md",
		"docs" + "/reviews/9/1-qa-validation.md",
		tWaitPlanning("s9/epics-part-1.md"),
		"notes/1-qa-validation.md",
	} {
		w, _ := basetest.World(t)
		file := tWaitPut(t, w, rel, text)
		tWaitSerialMark(t, rel+", with a word of the check", w, []string{"--range", "b", "s"}, file, 2, waitMarkCauseUsage, "--range is read only for a serial validation")
		tWaitSerialMark(t, rel, w, nil, file, 0, "")
	}
}

// A spelling that hides a serial file is refused; one that shows it is checked, whatever the directories above say.
func TestWaitMarkSerialByAnotherName(t *testing.T) {
	basetest.Beside(t)
	f, _, _ := mergeReviewSerialFx(t, "code-review", mergeReviewMainInstall(), nil)
	sound := mergeReviewSerialText(f)
	bad := strings.Replace(sound, "\n"+f.best()+"\n", "\nFINE\n", 1)
	const hidden = "name the file by that path"

	tWaitSerialMark(t, "a link to the file", f.w, nil, tWaitRealLink(t, f.out, "x.md"), 2, waitMarkCauseUsage, hidden)
	tWaitSerialMark(t, "a link to its directory", f.w, nil, tWaitRealLink(t, filepath.Dir(f.out), "link")+"/"+filepath.Base(f.out), 2, waitMarkCauseUsage, hidden)
	// a validation by the name of a review would be held to the other gate
	other := filepath.Dir(f.out) + "/2-qa-validation.md"
	mergeRecordPut(t, other, sound)
	tWaitSerialMark(t, "a link named for the other gate", f.w, nil, tWaitRealLink(t, other, "docs"+"/reviews/s1/2-code-review.md"), 2, waitMarkCauseUsage, hidden)

	through := tWaitRealLink(t, f.w.Root, "wt") + strings.TrimPrefix(f.out, f.w.Root)
	mergeRecordPut(t, f.out, bad)
	tWaitSerialMark(t, "a link above the worktree, a bad file", f.w, nil, through, 1, waitMarkCauseCheck, "Check 1 reads 'FINE'")
	mergeRecordPut(t, f.out, sound)
	tWaitSerialMark(t, "a link above the worktree", f.w, nil, through, 0, "")

	below := f.w.Root + "/Sub/" + mergePathReviews + "s1/1-1-code-review.md"
	above := strings.Replace(below, "/Sub/", "/sub/", 1)
	name := strings.Replace(below, "-code-review", "-Code-review", 1)
	mergeRecordPut(t, below, sound)
	if _, err := os.Stat(above); err != nil {
		t.Skip("this disk tells the two names apart")
	}
	tWaitSerialMark(t, "the file's own name in another case", f.w, nil, name, 2, waitMarkCauseUsage, hidden)
	docs := strings.Replace(below, "/docs"+"/", "/Docs/", 1)
	tWaitSerialMark(t, "docs in another case", f.w, nil, docs, 2, waitMarkCauseUsage, "is stored as, or leads through a link to, ", "/Sub/docs"+"/reviews/s1/1-1-code-review.md", hidden)
	tWaitSerialMark(t, "a directory above it in another case", f.w, nil, above, 0, "")
}
