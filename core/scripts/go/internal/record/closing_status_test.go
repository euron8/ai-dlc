package record

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

const (
	closingDefiner = ".claude/skills/ai-dlc/extensions/steps-domain/parking.md"
	closingOne     = `{"closing_statuses": {"parked-until-tuesday": "` + closingDefiner + `"}}`
)

// closingTree seeds sprint 3 with a done story and one in the given status, in both views and its file.
func closingTree(t *testing.T, status string, more ...string) *tw {
	x := newWorld(t)
	v := viewText(3, "in_progress",
		entry("story-3-1", "done", "story-3-1-a.md", "deferred_acs: []"),
		entry("story-3-2", status, "story-3-2-b.md", more...))
	x.put(implView, v)
	x.put(planView, v)
	x.put(x.storyRel(3, "story-3-1-a.md"), storyText("done"))
	x.put(x.storyRel(3, "story-3-2-b.md"), storyText(status))
	x.put(closingDefiner, "A story is `parked-until-tuesday` once its check is booked.\n")
	return x
}

func TestClosingStatusDeclared(t *testing.T) {
	const line = "ACCEPTED [story-3-2] status `parked-until-tuesday` counts as closed: " + sprintClosingFile + " declares it, and " + closingDefiner + " defines it"
	x := closingTree(t, "parked-until-tuesday", "deferred_acs: [AC4]")

	// Undeclared, it is refused, and the refusal offers only `done`.
	r, out, _ := x.run(SprintCheckVerb, "--require-done")
	if r.Exit != 1 || len(r.Findings) != 2 || !strings.Contains(r.Findings[0].Text, "wants `done`. Only a closed story deploys") || strings.Contains(out, "ACCEPTED") {
		t.Fatalf("undeclared: exit %d %v\n%s", r.Exit, r.Findings, out)
	}

	x.put(sprintClosingFile, closingOne)
	r, out, errOut := x.run(SprintCheckVerb, "--require-done")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, line)
	wantHas(t, "stdout", out, "PASS: 4 comparison(s) over 4 entries, 0 finding(s)")
	wantHas(t, "stdout", out, "DEFERRED [story-3-2] status `parked-until-tuesday`, 1 AC(s) still owed")
	if n := strings.Count(out, "ACCEPTED"); n != 1 {
		t.Fatalf("%d ACCEPTED lines for one story in two views:\n%s", n, out)
	}

	// A story file that says another status is still a mismatch.
	x.put(x.storyRel(3, "story-3-2-b.md"), storyText("review"))
	if r, _, _ = x.run(SprintCheckVerb, "--require-done"); r.Exit != 1 || !strings.Contains(r.Findings[0].Text, "STATUS MISMATCH") {
		t.Fatalf("a mismatch under a declared status: exit %d %v", r.Exit, r.Findings)
	}
}

// A refusal of another status names what is declared and where each is defined; review keeps its remedy.
func TestClosingStatusRefusalNamesTheDefiner(t *testing.T) {
	for status, remedy := range map[string]string{
		"review":               "dispatch its closing writer",
		"parked":               "prescribes no remedy for `parked`",
		"Parked-until-tuesday": "prescribes no remedy for `Parked-until-tuesday`",
	} {
		x := closingTree(t, status)
		x.put(sprintClosingFile, closingOne)
		r, out, _ := x.run(SprintCheckVerb, "--require-done")
		if r.Exit != 1 || len(r.Findings) != 2 {
			t.Fatalf("%s: exit %d %v", status, r.Exit, r.Findings)
		}
		wantHas(t, "the finding", r.Findings[0].Text, "wants `done` or a closing status that "+sprintClosingFile+" declares: `parked-until-tuesday` (defined in "+closingDefiner+")")
		wantHas(t, "the finding", r.Findings[0].Text, remedy)
		if strings.Contains(out, "ACCEPTED") {
			t.Errorf("%s was accepted:\n%s", status, out)
		}
	}
}

// The reports about deferred ACs reach a story closed by a declared status as they reach a done one.
func TestClosingStatusOwesTheDeferralReport(t *testing.T) {
	x := closingTree(t, "parked-until-tuesday")
	x.put(sprintClosingFile, closingOne)
	x.put(x.storyRel(3, "story-3-2-b.md"), storyText("parked-until-tuesday", "layered_ac_count:", "  live_ops: 2", "  manual_operator: 1"))
	r, out, errOut := x.run(SprintCheckVerb, "--require-done")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "REPORT [story-3-2] `parked-until-tuesday` with 3 live_ops/manual_operator AC(s)")
}

// Only --require-done reads the declaration: a broken one stops that call and no other.
func TestClosingStatusReadOnlyForRequireDone(t *testing.T) {
	x := closingTree(t, "parked-until-tuesday")
	x.put(sprintClosingFile, "{")
	r, out, errOut := x.run(SprintCheckVerb)
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "PASS: 4 comparison(s)")
	r, out, errOut = x.run(SprintCheckVerb, "--require-done")
	if r.Exit != 2 || strings.Contains(out, "PASS") || !strings.Contains(errOut, sprintClosingFile+" is malformed: ") {
		t.Fatalf("a broken declaration: exit %d\n%s%s", r.Exit, out, errOut)
	}
}

// The declaration of the tree that is checked counts, not the one of the project the program runs in.
func TestClosingStatusOfTheCheckedTree(t *testing.T) {
	x := closingTree(t, "parked-until-tuesday")
	x.put(sprintClosingFile, closingOne)
	other := closingTree(t, "parked-until-tuesday")
	if r, out, _ := x.run(SprintCheckVerb, "--require-done", "--root", other.w.Root); r.Exit != 1 || strings.Contains(out, "ACCEPTED") {
		t.Fatalf("the other tree declares nothing: exit %d\n%s", r.Exit, out)
	}
	r, out, errOut := other.run(SprintCheckVerb, "--require-done", "--root", x.w.Root)
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "ACCEPTED [story-3-2]")
}

// --story takes the declaration as the whole check does, and one view alone in a declared status is no agreement.
func TestClosingStatusOfOneStoryAndOneView(t *testing.T) {
	x := closingTree(t, "parked-until-tuesday")
	x.put(sprintClosingFile, closingOne)
	r, out, errOut := x.run(SprintCheckVerb, "--require-done", "--story", "3-2")
	wantExit(t, r, 0, out, errOut)
	wantHas(t, "stdout", out, "ACCEPTED [story-3-2]")
	r, out, errOut = x.run(SprintCheckVerb, "--require-done", "--story", "3-1")
	wantExit(t, r, 0, out, errOut)
	if strings.Contains(out, "ACCEPTED") {
		t.Fatalf("a sibling was printed:\n%s", out)
	}
	x.put(planView, viewText(3, "in_progress", entry("story-3-1", "done", "story-3-1-a.md", "deferred_acs: []"), entry("story-3-2", "done", "story-3-2-b.md")))
	r, out, _ = x.run(SprintCheckVerb, "--require-done")
	if r.Exit != 1 || !strings.Contains(r.Findings[len(r.Findings)-1].Text, "the two views disagree") {
		t.Fatalf("two views: exit %d %v\n%s", r.Exit, r.Findings, out)
	}
}

func TestClosingStatusFiles(t *testing.T) {
	for name, tc := range map[string]struct {
		break_ func(x *tw)
		why    string
	}{
		"no defining file": {func(x *tw) { x.put(sprintClosingFile, strings.Replace(closingOne, "parking", "gone", 1)) }, "`parked-until-tuesday` is not a file that can be read"},
		"a directory defines it": {func(x *tw) {
			x.put(sprintClosingFile, strings.Replace(closingOne, "parking", "dir", 1))
			x.put(strings.Replace(closingDefiner, "parking", "dir", 1)+"/a", "parked-until-tuesday")
		}, "`parked-until-tuesday` is not a file that can be read"},
		"a definer with a NUL":      {func(x *tw) { x.put(closingDefiner, "`parked-until-tuesday`\x00") }, "is no text that holds that status"},
		"a definer that is no text": {func(x *tw) { x.put(closingDefiner, "`parked-until-tuesday` \xff") }, "is no text that holds that status"},
		"another letter beside it":  {func(x *tw) { x.put(closingDefiner, "\u00e9parked-until-tuesday parked-until-tuesday\u00e9\n") }, "is no text that holds that status"},
		"a link to nothing": {func(x *tw) {
			if err := os.Remove(x.abs(sprintClosingFile)); err != nil {
				x.t.Fatal(err)
			}
			if err := os.Symlink("gone.json", x.abs(sprintClosingFile)); err != nil {
				x.t.Fatal(err)
			}
		}, "is not a file that can be read"},
		"the file has another word": {func(x *tw) { x.put(closingDefiner, "`parked-until-tuesday-week` and `xparked-until-tuesday`\n") },
			"is no text that holds that status"},
		"a directory in its place": {func(x *tw) {
			if err := os.Remove(x.abs(sprintClosingFile)); err != nil {
				x.t.Fatal(err)
			}
			x.put(sprintClosingFile+"/a", "")
		}, "is not a file that can be read"},
	} {
		x := closingTree(t, "parked-until-tuesday")
		x.put(sprintClosingFile, closingOne)
		tc.break_(x)
		if r, _, errOut := x.run(SprintCheckVerb, "--require-done"); r.Exit != 2 || !strings.Contains(errOut, tc.why) {
			t.Errorf("%s: exit %d, want 2 with %q: %s", name, r.Exit, tc.why, errOut)
		}
	}
}

func TestClosingStatusText(t *testing.T) {
	const u = sprintClosingUnder
	one := func(status, by string) string { return `{"closing_statuses": {"` + status + `": "` + by + `"}}` }
	for _, tc := range []struct{ name, text, why string }{
		{"one", one("parked", u+"steps/b.md"), ""},
		{"two", `{"closing_statuses": {"parked": "` + u + `a.md", "shelved_2": "` + u + `b.md"}}` + "\r\n", ""},
		{"none declared", `{"closing_statuses": {}}`, ""},
		{"empty", "", "not valid JSON"},
		{"cut off", `{"closing_statuses": {"parked": "` + u + `a.md"}`, "not valid JSON"},
		{"text after it", one("parked", u+"a.md") + " {}", "something follows"},
		{"a list", `["parked"]`, "it is not an object"},
		{"null", "null", "it is not an object"},
		{"a list of statuses", `{"closing_statuses": ["parked"]}`, "is not an object"},
		{"no key", "{}", "it holds no"},
		{"another key", `{"closing_status": {"parked": "a.md"}}`, `holds the key "closing_status"`},
		{"the key twice", `{"closing_statuses": {}, "closing_statuses": {"parked": "a.md"}}`, "twice"},
		{"a status twice", `{"closing_statuses": {"parked": "` + u + `a.md", "parked": "` + u + `b.md"}}`, "declares `parked` twice"},
		{"no file", `{"closing_statuses": {"parked": null}}`, "names no file"},
		{"an object for a file", `{"closing_statuses": {"parked": {"by": "a.md"}}}`, "names no file"},
		{"an empty file", one("parked", ""), "not a path from the project root"},
		{"an absolute file", one("parked", "/a.md"), "not a path from the project root"},
		{"a file above", one("parked", "../a.md"), "not a path from the project root"},
		{"the declaration itself", one("parked", sprintClosingFile), "no step or extension file"},
		{"a story file", one("parked", "_bmad-output/planning-artifacts/s3/stories/a.md"), "no step or extension file"},
		{"a NUL in the file", one("parked", `a\u0000.md`), "not a path from the project root"},
		{"an empty status", one("", "a.md"), "is no status"},
		{"a blank in it", one("parked now", "a.md"), "is no status"},
		{"a tab in it", one(`parked\t`, "a.md"), "is no status"},
		{"a line end in it", one(`parked\n`, "a.md"), "is no status"},
		{"a no-break space in it", one("parked\u00a0", "a.md"), "is no status"},
		{"another letter in it", one("park\u00e9", "a.md"), "is no status"},
		{"bytes that are no text", one("parked", "a\xff.md"), "not UTF-8"},
		{"done", one("done", "a.md"), "core's own closing status"},
		{"DONE", one("DONE", "a.md"), "core's own closing status"},
		{"near done", one("done-ish", u+"a.md"), ""},
		{"near review", one("review-booked", u+"a.md"), ""},
		{"Review", one("Review", "a.md"), "cannot be declared as closing"},
		{"the other line", one("ready_for_dev", "a.md"), "cannot be declared as closing"},
	} {
		list, err := sprintClosingOf([]byte(tc.text))
		switch {
		case tc.why == "" && err != nil:
			t.Errorf("%s: %v", tc.name, err)
		case tc.why != "" && (err == nil || !strings.Contains(err.Error(), tc.why) || list != nil):
			t.Errorf("%s: %v %v, want an error with %q", tc.name, list, err, tc.why)
		}
	}
	list, err := sprintClosingOf([]byte(`{"closing_statuses": {"parked": "` + u + `a.md", "shelved_2": "` + u + `b.md"}}`))
	if err != nil || !slices.Equal(list, []sprintClosing{{"parked", u + "a.md"}, {"shelved_2", u + "b.md"}}) {
		t.Fatalf("the list: %v %v", list, err)
	}
	for _, s := range sprintOpenStatuses {
		if _, err := sprintClosingOf([]byte(one(s, "a.md"))); err == nil || !strings.Contains(err.Error(), "cannot be declared as closing") {
			t.Errorf("%s: %v", s, err)
		}
	}
}

// closingOtherStatuses are the words core writes as the status of something that is no story.
var closingOtherStatuses = []string{
	"delivered-reachable", "stopped", // a teammate's row in the snapshot
	"failed", "running", // a background task
}

var (
	closingQuoted = regexp.MustCompile("`(?:\\*\\*)?[Ss]tatus:(?:\\*\\*)? ?([a-z][a-z0-9_-]*)")
	// "status to" is left out: core says that a pipe hands the exit status to a program.
	closingListed = regexp.MustCompile("(?:[Ss]tatus(?:es)?|[Ss]tatus(?:es)? (?:is|are|of)|still) ((?:`[a-z][a-z0-9_-]*`(?:, or |, | or )?)+)")
	closingWord   = regexp.MustCompile("`([a-z][a-z0-9_-]*)`")
	closingInGo   = regexp.MustCompile(`(?:\.Status|\b[a-z]*status) *[!=]= *"([a-z][a-z0-9_-]*)"|\b(?:held(?:Ready|Draft)|storyDispatch(?:From|To)) *= "([a-z0-9_-]+)"`)
)

// closingWordsOf lists the status words a text of core names.
func closingWordsOf(text string) (out []string) {
	text = strings.Join(strings.Fields(text), " ")
	for _, m := range closingQuoted.FindAllStringSubmatch(text, -1) {
		out = append(out, m[1])
	}
	for _, m := range closingListed.FindAllStringSubmatch(text, -1) {
		for _, w := range closingWord.FindAllStringSubmatch(m[1], -1) {
			out = append(out, w[1])
		}
	}
	return out
}

// closingPlace is this test's directory, and where the tree it lives in keeps a file of core.
func closingPlace(t *testing.T) (cwd string, place func(dist string) string) {
	t.Helper()
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	has := func(p string) (bool, bool) {
		st, err := os.Stat(p)
		return err == nil, err == nil && st.IsDir()
	}
	root := base.ResolveRoot(base.RootInputs{Cwd: cwd, Has: has})
	layout := base.LayoutOf(root, has)
	return cwd, func(dist string) string {
		at, ok := base.InLayout(layout, dist)
		if !ok {
			t.Fatalf("%s has no place in this layout", dist)
		}
		return filepath.Join(root, at)
	}
}

// The texts that tell the lead and the closing writer which statuses close a story name the file that the check
// reads, each time, so they cannot send a reader to another list, and the three that instruct the closing writer say
// that such a status stays. It does not judge what else they say.
func TestClosingTextsNameTheDeclaration(t *testing.T) {
	_, place := closingPlace(t)
	for dist, keeps := range map[string]string{
		"core/team-roles/appendix/code-reviewer-closing-writer.md": "keeps that status: the closing writer does not write `done`",
		"core/team-roles/code-reviewer.md":                         "the closing writer leaves that status as it is",
		"core/skills/ai-dlc/steps/implementation.md":               "the closing writer leaves the status as it is",
		"core/skills/ai-dlc/steps/deploy-validate.md":              "",
		"core/skills/ai-dlc/steps/retro.md":                        "",
	} {
		data, err := os.ReadFile(place(dist))
		if err != nil {
			t.Fatal(err)
		}
		text := string(data)
		if !strings.Contains(strings.Join(strings.Fields(text), " "), keeps) {
			t.Errorf("%s does not say %q", dist, keeps)
		}
		if whole, any := strings.Count(text, "`"+sprintClosingFile+"`"), strings.Count(text, "closing-statuses"); whole == 0 || whole != any {
			t.Errorf("%s names %s %d time(s), and a closing-statuses file %d time(s)", dist, sprintClosingFile, whole, any)
		}
	}
	readme, err := os.ReadFile(place("core/skills/ai-dlc/extensions/README.md"))
	if err != nil {
		t.Fatal(err)
	}
	if name := filepath.Base(sprintClosingFile); !strings.Contains(string(readme), "**`"+name+"`**") || !strings.Contains(string(readme), `{ "`+sprintClosingKey+`": {`) {
		t.Errorf("the README of the extensions does not show %s with its key %q", name, sprintClosingKey)
	}
}

// TestOpenStatusesAreTheTreesOwn holds sprintOpenStatuses to the words that core's steps, roles, schemas and
// programs give a status: each is open, `done`, or the status of something else, and each open one is found. It does
// not see a word written without quotes or `status:`, nor a Go constant under a name not listed in closingInGo.
func TestOpenStatusesAreTheTreesOwn(t *testing.T) {
	cwd, place := closingPlace(t)
	found, read := map[string]string{}, 0
	note := func(words []string, at string) {
		for _, w := range words {
			if found[w] == "" {
				found[w] = at
			}
		}
	}
	walk := func(dir, ends string, words func(string) []string) {
		before := read
		err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() && (d.Name() == "extensions" || d.Name() == "overrides" || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			if d.IsDir() || !strings.HasSuffix(p, ends) || strings.HasSuffix(p, "_test.go") {
				return nil
			}
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			read++
			note(words(string(data)), p)
			return nil
		})
		if err != nil || read == before {
			t.Fatalf("%s: %d files read, %v", dir, read-before, err)
		}
	}
	for _, of := range [][2]string{{"core/skills/ai-dlc", ".md"}, {"core/skills/ai-dlc", ".yaml"}, {"core/team-roles", ".md"}, {"core/schemas", ".json"}} {
		walk(place(of[0]), of[1], closingWordsOf)
	}
	walk(filepath.Dir(cwd), ".go", func(text string) (out []string) {
		for _, m := range closingInGo.FindAllStringSubmatch(text, -1) {
			out = append(out, m[1]+m[2])
		}
		return out
	})
	for w, at := range found {
		if w != "done" && !slices.Contains(sprintOpenStatuses, w) && !slices.Contains(closingOtherStatuses, w) {
			t.Errorf("%s names the status `%s`: put it in sprintOpenStatuses when it is a story's, else in closingOtherStatuses", at, w)
		}
	}
	for _, w := range append(append([]string{"done"}, sprintOpenStatuses...), closingOtherStatuses...) {
		if found[w] == "" {
			t.Errorf("no text or program of core names the status `%s`", w)
		}
	}
}

func TestClosingWordsOf(t *testing.T) {
	got := closingWordsOf("status is `a-one`, or\n`b_two` while; stories with status `c`, `d`, or `e` that; `**Status:** f`; `status: g`; the status line `h`")
	if want := []string{"f", "g", "a-one", "b_two", "c", "d", "e"}; !slices.Equal(got, want) {
		t.Fatalf("%v, want %v", got, want)
	}
}
