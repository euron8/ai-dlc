package round

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

func mergeReviewBindTestAsk() mergeReviewCanonAsk {
	return mergeReviewCanonAsk{File: "r.md", Owner: "serial", Suffix: "qa-validation", Base: "B", Frozen: "Z", Index: "4", Sprint: "3", Story: "st/story-4-one.md"}
}

func mergeReviewBindTestOf(t *testing.T, story string) *mergeReviewBind {
	t.Helper()
	b, bad := mergeReviewBindOpen(mergeReviewBindTestAsk())
	if bad == nil {
		bad = b.inside(shard.PartRo{Answer: shard.PartRoYes, Text: story})
	}
	mergeReviewTestRefused(t, "opening", bad, "")
	return b
}

// Must-not 25: a review whose own place names no story index or no sprint binds nothing.
func TestMergeReviewBindOpen(t *testing.T) {
	a := mergeReviewBindTestAsk()
	a.Index = "4.1"
	_, bad := mergeReviewBindOpen(a)
	mergeReviewTestRefused(t, "an index with a dot", bad, "its name carries no story index")
	for _, s := range []string{"", "x", strings.Repeat("9", 30)} {
		a = mergeReviewBindTestAsk()
		a.Sprint = s
		_, bad = mergeReviewBindOpen(a)
		mergeReviewTestRefused(t, "sprint "+s, bad, "its path carries no sprint")
	}
	b := mergeReviewBindTestOf(t, "x")
	mergeReviewTestRefused(t, "outside", b.inside(shard.PartRo{Answer: shard.PartRoUnevaluable, Text: "why"}), "is not a path inside the repository (why)")
}

// Must-not 25: by the literal name, by the stem of the row's key, by the declared row; anything else is refused.
func TestMergeReviewBindIndex(t *testing.T) {
	at := func(status, key string) record.SprintStoryAt {
		return record.SprintStoryAt{RowStatus: status, RowKey: key}
	}
	for _, c := range []struct {
		name, story string
		at          record.SprintStoryAt
		err         error
		declared    bool
		want        string
	}{
		{"the literal name", "st/story-4-one.md", at("", ""), nil, false, ""},
		{"no slug", "st/story-4.md", at("", ""), nil, false, ""},
		{"the row's key", "st/story-9-one.md", at("ready", "story-3-4"), nil, false, ""},
		{"a key of another sprint", "st/story-9-one.md", at("ready", "story-2-4"), nil, false, "is not story-4.md or story-4-*.md"},
		{"a key of a longer index", "st/story-9-one.md", at("ready", "story-3-4-1"), nil, false, "is not story-4.md"},
		{"a row with no status", "st/story-9-one.md", at("", "story-3-4"), nil, false, "is not story-4.md"},
		{"the view cannot be read", "st/story-9-one.md", at("ready", "story-3-4"), errors.New("x"), false, "is not story-4.md"},
		{"a slug that opens with a digit", "st/story-4-1b.md", at("ready", "story-3-x"), nil, true, ""},
		{"such a slug and no row", "st/story-4-1b.md", at("", "story-3-x"), nil, false, "the view's row <none> names it, and no single row"},
		{"such a slug under another index", "st/story-5-1b.md", at("ready", "story-3-x"), nil, false, "is not story-4.md"},
		{"such a slug and no .md", "st/story-4-1b.txt", at("ready", "story-3-x"), nil, false, "is not story-4.md"},
	} {
		b := mergeReviewBindTestOf(t, c.story)
		declared, bad := b.index(c.at, c.err)
		mergeReviewTestRefused(t, c.name, bad, c.want)
		if declared != c.declared {
			t.Errorf("%s: declared %v", c.name, declared)
		}
	}
	b := mergeReviewBindTestOf(t, "st/story-4-1b.md")
	b.ask.Base = ""
	_, bad := b.index(at("ready", "story-3-x"), nil)
	mergeReviewTestRefused(t, "no base", bad, "no --base was given")
}

// Must-not 25: the four conditions of a row that declares a digit-led slug.
func TestMergeReviewBindDeclared(t *testing.T) {
	story := "st/story-4-1-903b-w.md"
	row := func(key, file, resolved string) record.SprintStory {
		return record.SprintStory{Key: key, Status: "ready", File: file, Resolved: resolved}
	}
	for _, c := range []struct {
		name string
		row  record.SprintStory
		want string
	}{
		{"it declares the story", row("story-3-903", "story-4-1-903b-w.md", story), ""},
		{"by a path", row("story-3-903", "../st/story-4-1-903b-w.md", story), ""},
		{"no file", row("story-3-903", "", story), "does not declare it by 'file:' (declared -)"},
		{"another file", row("story-3-903", "x.md", story), "(declared x.md)"},
		{"resolved elsewhere", row("story-3-903", "story-4-1-903b-w.md", "o/story-4-1-903b-w.md"), "does not declare it"},
		{"the key reads 4-1", row("story-3-4-1", "story-4-1-903b-w.md", story), "its key reads another index of story-4-1-903b-w.md"},
		{"the key reads 4-1-903b", row("story-3-4-1-903b", "story-4-1-903b-w.md", story), "its key reads another index"},
		{"no sprint slot", row("story-903", "story-4-1-903b-w.md", story), "carries no sprint-3 slot"},
		{"another sprint's slot", row("story-2-903", "story-4-1-903b-w.md", story), "carries no sprint-3 slot"},
		{"nothing after the slot", row("story-3-", "story-4-1-903b-w.md", story), "carries no sprint-3 slot"},
	} {
		b := mergeReviewBindTestOf(t, story)
		b.Row = c.row.Key
		mergeReviewTestRefused(t, c.name, b.declaredRow([]record.SprintStory{row("other", "y.md", ""), c.row}, nil), c.want)
	}
	b := mergeReviewBindTestOf(t, story)
	b.Row = "story-3-903"
	mergeReviewTestRefused(t, "unread", b.declaredRow(nil, errors.New("a\nlast")), "gives no answer at Z (last)")
	mergeReviewTestRefused(t, "unread at the base", b.declaredAlone(nil, errors.New("a\nlast"), nil), "gives no answer at B (last)")
	own := row("story-3-903", "story-4-1-903b-w.md", story)
	for _, c := range []struct {
		name         string
		from, frozen []record.SprintStory
		want         string
	}{
		{"alone", nil, []record.SprintStory{own}, ""},
		{"a story of another index", []record.SprintStory{row("story-3-5", "story-5-x.md", "")}, []record.SprintStory{own}, ""},
		{"another digit-led slug at the base", []record.SprintStory{row("story-3-8", "story-4-2x.md", "")}, []record.SprintStory{own}, "names another file under index 4 at B"},
		{"by its resolved file at the end", nil, []record.SprintStory{own, row("story-3-8", "", "st/story-4.md")}, "names another file under index 4 at Z"},
		{"by its key alone", []record.SprintStory{row("story-3-4", "", "")}, []record.SprintStory{own}, "entry story-3-4 is keyed under index 4"},
	} {
		b := mergeReviewBindTestOf(t, story)
		b.Row = own.Key
		mergeReviewTestRefused(t, c.name, b.declaredAlone(c.from, nil, c.frozen), c.want)
		if b.Declared != (c.want == "") {
			t.Errorf("%s: declared %v", c.name, b.Declared)
		}
	}
}

// Must-not 25: one row with a status, and no other story under the index at either end.
func TestMergeReviewBindAlone(t *testing.T) {
	b := mergeReviewBindTestOf(t, "st/story-4-one.md")
	mergeReviewTestRefused(t, "listed", b.listed(record.SprintStoryAt{RowStatus: "ready"}, nil), "")
	mergeReviewTestRefused(t, "not listed", b.listed(record.SprintStoryAt{RowWhy: "no entry"}, nil), "is not a story the implementation view lists at Z (no entry)")
	mergeReviewTestRefused(t, "unread", b.listed(record.SprintStoryAt{RowStatus: "ready"}, errors.New("a\nwhy")), "lists at Z (why)")
	mergeReviewTestRefused(t, "no view", b.alone("B", nil, errors.New("a\nwhy")), "gives no answer at B (why)")
	for _, c := range []struct {
		name string
		row  record.SprintStory
		want string
	}{
		{"the story itself", record.SprintStory{Key: "story-3-4", File: "story-4-one.md", Resolved: "st/story-4-one.md"}, ""},
		{"another index", record.SprintStory{Key: "story-3-5", File: "story-5-x.md", Resolved: "st/story-5-x.md"}, ""},
		{"a longer index", record.SprintStory{Key: "story-3-4-1", File: "story-4-1-x.md"}, ""},
		{"a key alone, no file", record.SprintStory{Key: "story-3-4"}, ""},
		{"another file declared", record.SprintStory{Key: "x", File: "story-4-two.md"}, "the implementation view's entry x (status -, file story-4-two.md) names another story"},
		{"another file resolved", record.SprintStory{Key: "x", Status: "done", Resolved: "st/story-4-two.md"}, "(status done, file -)"},
		{"another file under the key", record.SprintStory{Key: "story-3-4", File: "y.md"}, "is not the only story under that index"},
	} {
		mergeReviewTestRefused(t, c.name, b.alone("Z", []record.SprintStory{c.row}, nil), c.want)
	}
}

// Must-not 25: what the view named since the sprint's first story, and how the range keyed the story's own file.
func TestMergeReviewBindHistory(t *testing.T) {
	pair := func(k, f string) []record.SprintPair { return []record.SprintPair{{Key: k, File: f}} }
	since := strings.Repeat("a", 40)
	for _, c := range []struct {
		name, story, row string
		declared         bool
		pairs, window    []record.SprintPair
		want             string
	}{
		{"nothing else", "st/story-4-one.md", "", false, pair("story-3-4", "story-4-one.md"), pair("story-3-4", "story-4-one.md"), ""},
		{"another story of the index", "st/story-4-one.md", "", false, pair("x", "story-4-two.md"), nil, "named story-4-two.md under that index between aaaaaaaaaaaa (where st was created) and Z"},
		{"by its key", "st/story-4-one.md", "", false, pair("story-3-4", "y.md"), nil, "named y.md under that index"},
		{"in another sprint's directory", "st/story-4-one.md", "", false, pair("x", "../s2/story-4-two.md"), nil, ""},
		{"in the story's own directory", "a/st/story-4-one.md", "", false, pair("x", "../st/story-4-two.md"), nil, "named ../st/story-4-two.md"},
		{"only in the window", "st/story-4-one.md", "", false, nil, pair("x", "story-4-two.md"), ""},
		{"a literal name under any key", "st/story-4-one.md", "", false, nil, pair("story-3-9", "story-4-one.md"), ""},
		{"bound by its row, keyed so throughout", "st/one.md", "story-3-4", false, nil, pair("story-3-4", "one.md"), ""},
		{"bound by its row, keyed elsewhere before", "st/one.md", "story-3-4", false, nil, pair("story-3-9", "one.md"), "keyed --story's file one.md under row story-3-9"},
		{"bound by its row, once without a key", "st/one.md", "story-3-4", false, nil, pair("", "one.md"), "under row <none>"},
		{"declared, its own row", "st/story-4-1b.md", "story-3-x", true, nil, pair("story-3-x", "story-4-1b.md"), ""},
		{"declared, another key of the sprint", "st/story-4-1b.md", "story-3-x", true, nil, pair("story-3-y", "story-4-1b.md"), ""},
		{"declared, a key of another sprint", "st/story-4-1b.md", "story-3-x", true, nil, pair("story-2-y", "story-4-1b.md"), "under row story-2-y"},
		{"declared, a key of its other index", "st/story-4-1b.md", "story-3-x", true, nil, pair("story-3-4-1b", "story-4-1b.md"), "under row story-3-4-1b"},
		{"declared, another digit-led slug", "st/story-4-1b.md", "story-3-x", true, pair("z", "story-4-2.md"), nil, "named story-4-2.md under that index"},
	} {
		b := mergeReviewBindTestOf(t, c.story)
		b.Row, b.Declared = c.row, c.declared
		mergeReviewTestRefused(t, c.name, b.history(record.SprintHistory{Since: since, Pairs: c.pairs, Window: c.window}, nil), c.want)
	}
	b := mergeReviewBindTestOf(t, "st/story-4-one.md")
	mergeReviewTestRefused(t, "unread", b.history(record.SprintHistory{Since: since}, errors.New("a\nwhy")), "history up to Z is unknown (why)")
	mergeReviewTestRefused(t, "no creating commit", b.history(record.SprintHistory{}, nil), "is unknown ()")
}

// Must-not 24: this pass's own run first, then the first of any pass at the same sha.
func TestMergeReviewBindOwn(t *testing.T) {
	runs := mergeReviewBindRuns([]byte("dispatch: x\nrun.a.sha: 1\nrun.b.sha: 2\nrun.c.sha: 2\nrun.sha: 2\nxrun.d.sha: 2\n"))
	if len(runs) < 3 || runs[0] != (mergeReviewBindRecorded{"a", "1"}) || runs[2] != (mergeReviewBindRecorded{"c", "2"}) {
		t.Fatalf("%+v", runs)
	}
	for _, c := range []struct{ key, sha, want string }{{"run.c", "2", "c"}, {"run.a", "2", "b"}, {"run.a", "3", ""}, {"run.a", "1", "a"}} {
		if got, ok := mergeReviewBindOwn(mergeReviewBindRun{Key: c.key, Sha: c.sha}, runs); got != c.want || ok != (c.want != "") {
			t.Errorf("%s at %s: %q %v", c.key, c.sha, got, ok)
		}
	}
}

const mergeReviewBindTestStories = record.OutputName + "/implementation-artifacts/"

// mergeReviewBindTestSchema is the sprint schema of the tree this test is built from.
func mergeReviewBindTestSchema(t *testing.T) string {
	t.Helper()
	for _, dir := range []string{"../../../../schemas/", "../../../../../.claude/schemas/"} {
		if data, err := os.ReadFile(dir + "sprint-status.json"); err == nil {
			return string(data)
		}
	}
	t.Fatal("no sprint schema beside this source")
	return ""
}

func mergeReviewBindTestView(entries ...string) string {
	text := "sprint: 1\nstatus: in_progress\nstories:\n"
	for i := 0; i+1 < len(entries); i += 2 {
		text += "  " + entries[i] + ":\n    status: ready\n    file: " + entries[i+1] + "\n"
	}
	return text
}

// Must-not 24, 25, 32: a claim that no canonical run was owed, over a real history.
func TestMergeReviewBindExemption(t *testing.T) {
	basetest.Beside(t)
	w := base.World{Root: t.TempDir(), Layout: base.Installed, FS: base.OSFS("/")}
	schema, _ := base.InLayout(base.Installed, "core/schemas/sprint-status.json")
	mergeRecordPut(t, w.Root+"/"+schema, mergeReviewBindTestSchema(t))
	stories, err := record.SprintStoriesDir(w, 1)
	if err != nil {
		t.Fatal(err)
	}
	const view = mergeReviewBindTestStories + "sprint-status.yaml"
	own, waiver := "story-1-1-one.md", "---\nstatus: ready-for-dev\n---\n## Canonical-run waivers\n- **AC-1** waives the canonical run: docs only\n"
	plain := "---\nstatus: ready-for-dev\n---\n# Story\n"
	claim := "Canonical run: none, AC-1 waives it\n"
	// A digit-led slug is bound by no name and by no key: only its row's `file:`, which the base read holds too.
	led := "story-1-1-2b.md"
	ledView := mergeReviewBindTestView("story-1-7", led, "story-1-9", "story-9-x.md")
	shared := map[string]*mergeReviewMainFx{} // rows of one history take turns in it
	for _, c := range []struct {
		name, story      string
		from, to         string // the view at both ends
		run, given, want string
		record           bool
	}{
		{"a waiver at a base the lead wrote", waiver, "", "", claim, own, "", true},
		{"at a base it did not", waiver, "", "", claim, own, "the base BASE it is read at was not written by the lead", false},
		{"no waiver, and code changed", plain, "", "", claim, own, "is not record-only for", true},
		{"no story given", waiver, "", "", claim, "", "no --story and --range were given", true},
		{"no reason", waiver, "", "", "Canonical run: none\n", own, "gives no reason", true},
		{"no line", waiver, "", "", "", own, "carries no 'Canonical run:' line", true},
		{"another index's story", waiver, "", "", claim, "story-9-x.md", "is not story-1-1.md or story-1-1-*.md", true},
		{"a story no row names", waiver, mergeReviewBindTestView("story-1-9", "story-9-x.md"), "same", claim, own, "is not a story the implementation view lists", true},
		{"a second story under the index", waiver, "", mergeReviewBindTestView("story-1-1-1", own, "x", "story-1-1-two.md"), claim, own, "is not the only story under that index", true},
		{"no view at the base", waiver, "none", mergeReviewBindTestView("story-1-1-1", own), claim, own, "gives no answer at BASE", true},
		{"a NUL at the base, mended since", waiver, mergeReviewBindTestView("story-1-1-1", own, "story-1-9", "story-9-x.md") + "x: \x00\n", mergeReviewBindTestView("story-1-1-1", own, "story-1-9", "story-9-x.md"), claim, own, "", true},
		{"a NUL at the frozen sha", waiver, "", mergeReviewBindTestView("story-1-1-1", own, "story-1-9", "story-9-x.md") + "x: \x00\n", claim, own, "it holds a NUL byte at line 10; mend the file, commit it, and run again at the new commit", true},
		{"a declared row, a NUL at the base, mended since", waiver, ledView + "x: \x00\n", ledView, claim, led, "", true},
		{"a declared row, a NUL at the frozen sha", waiver, ledView, ledView + "x: \x00\n", claim, led, "sprint-status.yaml at FROZEN: it holds a NUL byte at line 10; mend the file, commit it, and run again at the new commit", true},
		{"a run, with another story's file", waiver, "", "", mergeReviewMainRun, "story-9-x.md", "is not story-1-1.md or story-1-1-*.md", true},
	} {
		install, change := mergeReviewMainInstall(), map[string]string{}
		install[schema] = mergeReviewBindTestSchema(t)
		name := own
		if c.given == led {
			name = led
		}
		install[stories+"/"+name], install[stories+"/story-9-x.md"] = c.story, plain
		sound := mergeReviewBindTestView("story-1-1-1", own, "story-1-9", "story-9-x.md")
		if c.from != "none" {
			install[view] = mergePathOr(c.from, sound)
		}
		if c.to != "" && c.to != "same" {
			change[view] = c.to
		}
		history := c.story + c.from + "/" + c.to
		if shared[history] == nil {
			shared[history] = newMergeReviewMainFx(t, "qa", 2, install, change)
		}
		f := shared[history]
		f.reset()
		if err := os.RemoveAll(filepath.Join(f.w.Root, ".git", "ai-dlc")); err != nil {
			t.Fatal(err)
		}
		if c.record {
			if res, out := f.run(MergeRecordPartition, f.dir); res.Exit != 0 {
				t.Fatalf("%s: %s", c.name, out)
			}
		}
		f.files["cross.md"] = strings.Replace(f.files["cross.md"], mergeReviewMainRun, c.run, 1)
		f.put()
		var more []string
		if c.given != "" {
			more = []string{"--story", stories + "/" + c.given}
		}
		res, out := f.merge(more...)
		want := strings.ReplaceAll(c.want, "BASE", f.base)
		want = strings.ReplaceAll(want, "FROZEN", f.sha[:12])
		if (res.Exit == 0) != (want == "") || !strings.Contains(out, want) || want != "" && !strings.HasSuffix(out, " [owner: cross]\n") {
			t.Errorf("%s: exit %d %q, want %q", c.name, res.Exit, out, want)
		}
		if _, err := os.Stat(f.out); (err == nil) != (want == "") {
			t.Errorf("%s: the review file: %v", c.name, err)
		}
	}
	// a run of an earlier pass: code changed since; its commit is not there
	f := shared[waiver+"/"]
	for _, c := range []struct { // the missing one first: judging the other empties the fixture's kept reads of git
		sha  string
		exit int
	}{{strings.Repeat("9", 40), 2}, {f.base, 1}} {
		f.reset()
		f.put()
		k := "run.other."
		mergeRecordPut(t, filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1"), k+"sha: "+c.sha+"\n"+k+"invocation: python3 -m pytest\n"+k+"result: 812 passed, 3 skipped\n")
		res, out := f.merge("--story", stories+"/"+own)
		if res.Exit != c.exit || !strings.Contains(out, "no earlier pass's run is reusable") {
			t.Errorf("a run at %s: exit %d %q", c.sha, res.Exit, out)
		}
	}
}

// Must-not 24, 26: a passing review and the lead's record of its run.
func TestMergeReviewBindRecord(t *testing.T) {
	basetest.Beside(t)
	f := newMergeReviewMainFx(t, "qa", 2, mergeReviewMainInstall(), nil)
	f.put()
	path := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	line := func(pass, sha, invocation, result string) string {
		k := "run." + pass + "."
		return k + "sha: " + sha + "\n" + k + "invocation: " + invocation + "\n" + k + "result: " + result + "\n"
	}
	key, cmd, sum := filepath.Base(f.dir), "python3 -m pytest", "812 passed, 3 skipped"
	for _, c := range []struct{ name, text, want string }{
		{"this pass's run", line(key, f.sha, cmd, sum), ""},
		{"blanks and rules apart", line(key, f.sha, cmd, "== "+strings.Replace(sum, " ", "  ", 1)+" =="), ""},
		{"an earlier pass at the same sha", line("other", f.sha, cmd, sum), ""},
		{"this pass's before an earlier one's", line("other", f.sha, cmd, "1 passed") + line(key, f.sha, cmd, sum), ""},
		{"no record", "", "holds none"},
		{"a run at another sha", line(key, f.base, cmd, sum), "no canonical run is recorded at the frozen sha " + f.sha + " (recorded at: " + f.base + ")"},
		{"another result", line(key, f.sha, cmd, "811 passed"), "is not the recorded run's result '811 passed'"},
		{"another command", line(key, f.sha, cmd+" -q", sum), "is not the recorded run's invocation"},
		{"a narrowed command", line(key, f.sha, cmd+" -k one", sum), "and the recorded run (run." + key + ") invoked"},
		{"no result", line(key, f.sha, cmd, ""), "is not the recorded run's result ''"},
	} {
		mergeRecordPut(t, path, c.text)
		_ = os.Remove(f.out)
		res, out := f.merge()
		if (res.Exit == 0) != (c.want == "") || !strings.Contains(out, c.want) {
			t.Errorf("%s: exit %d %q, want %q", c.name, res.Exit, out, c.want)
		}
	}
}

// mergeReviewRanScript is a script whose name the grammar takes for no test run, and mergeReviewRanSum its summary
// line.
const (
	mergeReviewRanScript = "ci-local." + "sh"
	mergeReviewRanSum    = "812 passed, 3 skipped"
)

// mergeReviewRanLines is a lead record's three lines of one pass's run.
func mergeReviewRanLines(pass, sha, invocation string) string {
	k := "run." + pass + "."
	return k + "sha: " + sha + "\n" + k + "invocation: " + invocation + "\n" + k + "result: " + mergeReviewRanSum + "\n"
}

// mergeReviewRanText is a serial review that reports the value as its canonical run.
func mergeReviewRanText(f *mergeReviewMainFx, value string) string {
	return strings.Replace(mergeReviewSerialText(f), mergeReviewMainRun, "Canonical run: "+value+"\nCanonical result: "+mergeReviewRanSum+"\n", 1)
}

// The recorder runs a script of any name, and the check takes what it recorded; a command the recorder refuses is
// neither recorded nor taken.
func TestMergeReviewCanonRecordRun(t *testing.T) {
	basetest.Beside(t)
	f, record, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	mergeRecordPut(t, record, "dispatch: "+f.base+"\n")
	lead := []string{"--lead-range", "-", f.sha}
	// The review file is the frozen worktree's: the recorder runs in the file's repository, and the check reads the
	// conventions there.
	file := f.tree + "/" + mergePathReviews + "s1/" + filepath.Base(f.out)
	mergeRecordPut(t, file, "")
	mergeRecordPut(t, f.tree+"/"+mergeReviewRanScript, "echo "+mergeReviewRanSum+"\n")
	res, out := f.run(MergeRecordRun, file, "--frozen", f.sha, "--", "sh", mergeReviewRanScript)
	if res.Exit != 0 || res.Values["invocation"] != "sh "+mergeReviewRanScript || res.Values["summary"] != mergeReviewRanSum || strings.Contains(out, "would refuse") {
		t.Fatalf("record-run: %+v %q", res, out)
	}
	mergeRecordPut(t, file, mergeReviewRanText(f, "`"+res.Values["invocation"]+"`"))
	f.check("what record-run wrote", file, "ok ", lead...)

	// A declared wrapper, run outside its declaration.
	mergeRecordPut(t, f.tree+"/"+mergeReviewCanonConv, "- run form: `./tools/run-all --fast -- <pytest args>`\n")
	mergeRecordPut(t, f.tree+"/tools/run-all", "#!/bin/sh\necho ran >> ran\necho 1 passed\n")
	mergeRecordPut(t, record, "dispatch: "+f.base+"\n")
	res, out = f.run(MergeRecordRun, file, "--frozen", f.sha, "--", "./tools/run-all", "--slow")
	if have, err := os.ReadFile(record); err != nil || string(have) != "dispatch: "+f.base+"\n" || res.Exit != 1 || !strings.Contains(out, "the check half would refuse this record") {
		t.Errorf("a command outside its declaration: %+v %q %q %v", res, out, have, err)
	}
	if _, err := os.Stat(f.tree + "/ran"); err == nil {
		t.Error("the refused command was run")
	}
	mergeRecordPut(t, file, mergeReviewRanText(f, "`./tools/run-all --slow`"))
	f.check("never recorded", file, "records no run", lead...)
	mergeRecordPut(t, record, mergeReviewRanLines(filepath.Base(file), f.sha, "./tools/run-all --slow")+"dispatch: "+f.base+"\n")
	f.check("recorded by hand, and filtered", file, "the canonical run is the full collection the project's conventions declare", lead...)
}

// A recorded invocation makes a line a run, of this story's record alone; a none form and a collect-only invocation
// stay claims, and a record that cannot be read is exit 2.
func TestMergeReviewCanonRecorded(t *testing.T) {
	basetest.Beside(t)
	f, record, _ := mergeReviewSerialFx(t, "qa", mergeReviewMainInstall(), nil)
	lead := []string{"--lead-range", "-", f.sha}
	ran, key := "sh "+mergeReviewRanScript, filepath.Base(f.out)
	other := filepath.Join(filepath.Dir(record), "s1-1-2")
	for _, c := range []struct{ name, own, theirs, value, want string }{
		{"recorded", ran, "", "`" + ran + "`", "ok "},
		{"recorded, and no backticks", ran, "", ran, "ok "},
		{"another script", ran, "", "`sh other." + "sh`", "records no run"},
		{"recorded in another story's record alone", "", ran, "`" + ran + "`", "records no run"},
		{"a none form that names it", ran, "", "none, `" + ran + "` needs a database", "records no run"},
		{"a collect-only run, recorded", ran + " --co", "", "`" + ran + " --co`", "records no run"},
	} {
		own, theirs := "dispatch: "+f.base+"\n", ""
		if c.own != "" {
			own += mergeReviewRanLines(key, f.sha, c.own)
		}
		if c.theirs != "" {
			theirs = mergeReviewRanLines(key, f.sha, c.theirs)
		}
		mergeRecordPut(t, record, own)
		mergeRecordPut(t, other, theirs)
		mergeRecordPut(t, f.out, mergeReviewRanText(f, c.value))
		f.check(c.name, f.out, c.want, lead...)
	}
	// Over --range the verb has not asked git where the record lies when the gate begins. A run taken from the record
	// asks as often as a run the grammar takes, so the record is read once.
	asks, run := 0, f.w.Run
	f.w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "--git-common-dir") {
			asks++
		}
		return run(c)
	}
	var counts []int
	for _, invocation := range []string{"python3 -m pytest", ran} {
		mergeRecordPut(t, record, mergeReviewRanLines(key, f.sha, invocation))
		mergeRecordPut(t, f.out, mergeReviewRanText(f, "`"+invocation+"`"))
		asks = 0
		f.check("asked of git: "+invocation, f.out, "ok ", "--range", f.base, f.sha)
		counts = append(counts, asks)
	}
	f.w.Run = run
	if counts[0] == 0 || counts[1] != counts[0] {
		t.Errorf("asks for the common directory, a run the grammar takes and a recorded one: %v", counts)
	}

	// The way out there was before stays: a conventions line declares the script.
	mergeRecordPut(t, f.w.Root+"/"+mergeReviewCanonConv, "- canonical: `./"+mergeReviewRanScript+" all`\n")
	mergeRecordPut(t, record, mergeReviewRanLines(key, f.sha, "./"+mergeReviewRanScript+" all")+"dispatch: "+f.base+"\n")
	mergeRecordPut(t, f.out, mergeReviewRanText(f, "`./"+mergeReviewRanScript+" all`"))
	f.check("a declared script", f.out, "ok ", lead...)

	// A record that cannot be read, through the verb and then through the gate: the verb reads the record for the
	// dispatch before the gate does, so the gate's own reading is asked for by itself.
	if err := os.Remove(f.w.Root + "/" + mergeReviewCanonConv); err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, f.out, mergeReviewRanText(f, "`"+ran+"`"))
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record, 0o755); err != nil {
		t.Fatal(err)
	}
	if res, out := f.run(MergeCheckSerial, append([]string{f.out, "--gate", "qa"}, lead...)...); res.Exit != 2 || !strings.Contains(out, "cannot be read") || !strings.Contains(out, record) {
		t.Errorf("the check over a record that cannot be read: %+v %q", res, out)
	}
	a := mergeReviewCanonAsk{File: "r.md", Owner: mergeReviewSerialOwner, Data: []byte("Canonical run: `" + ran + "`\nCanonical result: " + mergeReviewRanSum + "\n"),
		Verdict: "PASS", Repo: f.w.Root, Frozen: f.sha,
		Run: mergeReviewBindRun{Era: mergeEraHeld, Repo: f.w.Root, Name: "s1-1-1", Key: mergeRecordRunKey(key), Sha: f.sha, Worktree: f.w.Root}}
	if bad := mergeReviewCanonGate(f.w, nil, a); bad == nil || bad.Exit != 2 || !strings.Contains(bad.Reason, "("+record+") cannot be read: ") {
		t.Errorf("a record that cannot be read: %+v", bad)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, record, mergeReviewRanLines(key, f.sha, ran)+"dispatch: "+f.base+"\n")
	f.check("the record readable again", f.out, "ok ", lead...)
	if bad := mergeReviewCanonGate(f.w, nil, a); bad != nil {
		t.Errorf("the record readable again: %+v", bad)
	}
	// What records the missing run is printed with the program's own place and the review's sprint.
	mergeRecordPut(t, record, mergeReviewRanLines(key, f.base, ran))
	for sprint, want := range map[string]string{"1": "--sprint 1 -- /", "": "--sprint <N> -- /"} {
		a.Sprint = sprint
		if bad := mergeReviewCanonGate(f.w, nil, a); bad == nil || !strings.Contains(bad.Reason, ", or run /") || !strings.Contains(bad.Reason, "/go/ai-dlc session admit "+want) ||
			strings.Contains(bad.Reason, "where <N> is") != (sprint == "") {
			t.Errorf("no run at the frozen sha, sprint %q: %+v", sprint, bad)
		}
	}
	// Where the program's own place cannot be read, a refusal that prints the command says so, and prints no command.
	unread := f.w
	unread.FS = mergeReviewBindTestUnread{f.w.FS}
	if bad := mergeReviewCanonGate(unread, nil, a); bad == nil || bad.Exit != 2 || !strings.Contains(bad.Reason, "the place of this program cannot be told: no look here") || strings.Contains(bad.Reason, "session admit") {
		t.Errorf("a place that cannot be read: %+v", bad)
	}
	// One that prints none does not ask: the recorded run is at the frozen sha, and the review reports another result.
	mergeRecordPut(t, record, mergeReviewRanLines(key, f.sha, ran))
	a.Data = []byte(strings.Replace(string(a.Data), mergeReviewRanSum, "9 failed", 1))
	if bad := mergeReviewCanonGate(unread, nil, a); bad == nil || bad.Exit != 1 || !strings.Contains(bad.Reason, "copy the RECORDED-RESULT line verbatim") {
		t.Errorf("another result, with a place that cannot be read: %+v", bad)
	}
}

// Over a change of record paths alone: a claim is still a claim beside a recorded run, and an earlier sha's recorded
// script run is reused; over changed code it is not.
func TestMergeReviewCanonRecordedRange(t *testing.T) {
	basetest.Beside(t)
	w := base.World{Root: t.TempDir(), Layout: base.Installed, FS: base.OSFS("/")}
	schema, _ := base.InLayout(base.Installed, "core/schemas/sprint-status.json")
	mergeRecordPut(t, w.Root+"/"+schema, mergeReviewBindTestSchema(t))
	stories, err := record.SprintStoriesDir(w, 1)
	if err != nil {
		t.Fatal(err)
	}
	own := "story-1-1-one.md"
	install := mergeReviewMainInstall()
	install[schema] = mergeReviewBindTestSchema(t)
	install[stories+"/"+own] = "---\nstatus: ready-for-dev\n---\n# Story\n"
	install[mergeReviewBindTestStories+"sprint-status.yaml"] = mergeReviewBindTestView("story-1-1-1", own)
	f := newMergeReviewMainFx(t, "qa", 2, install, nil, basetest.OnlyThisTest)
	note := mergePathReviews + "s1/note.md"
	mergeRecordPut(t, f.tree+"/"+note, "n\n")
	mergeRecordGit(t, f.w, f.tree, "add", note)
	mergeRecordGit(t, f.w, f.tree, "commit", "-q", "-m", "record paths")
	code := f.sha // the last commit that changes code
	f.sha = mergeRecordGit(t, f.w, f.tree, "rev-parse", "HEAD")
	record := filepath.Join(f.w.Root, ".git", "ai-dlc", "stories", "s1-1-1")
	ran, story := "sh "+mergeReviewRanScript, []string{"--story", stories + "/" + own}
	for _, c := range []struct{ name, at, from, value, want string }{
		{"a claim in prose over record paths", code, code, "records only changed, nothing to run", "ok "},
		{"an earlier run over record paths", code, f.base, "`" + ran + "`", "ok "},
		{"an earlier run over changed code", f.base, f.base, "`" + ran + "`", "no canonical run is recorded at the frozen sha " + f.sha},
	} {
		mergeRecordPut(t, record, mergeReviewRanLines("earlier", c.at, ran))
		mergeRecordPut(t, f.out, mergeReviewRanText(f, c.value))
		f.check(c.name, f.out, c.want, append([]string{"--range", c.from, f.sha}, story...)...)
	}
	// A claim over record paths whose story record cannot be read. Over --range the verb reads no dispatch, so the
	// read is the gate's own, and its text holds the path in brackets.
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(record, 0o755); err != nil {
		t.Fatal(err)
	}
	claim := append([]string{"--range", code, f.sha}, story...)
	mergeRecordPut(t, f.out, mergeReviewRanText(f, "records only changed, nothing to run"))
	if res, out := f.run(MergeCheckSerial, append([]string{f.out, "--gate", "qa"}, claim...)...); res.Exit != 2 || !strings.Contains(out, "("+record+") cannot be read: ") {
		t.Errorf("a claim over a record that cannot be read: %+v %q", res, out)
	}
	if err := os.Remove(record); err != nil {
		t.Fatal(err)
	}
	mergeRecordPut(t, record, mergeReviewRanLines("earlier", code, ran))
	f.check("the claim, the record readable again", f.out, "ok ", claim...)
}

// Which lines ask the record: the ones the grammar takes for no run, a none form and a collect-only run left out, in
// an era that reads a record.
func TestMergeReviewCanonUnshaped(t *testing.T) {
	ran := "sh " + mergeReviewRanScript
	for _, c := range []struct{ name, value, era, want string }{
		{"a script", "`" + ran + "`", mergeEraHeld, ran},
		{"a pointer that quotes it", "see `" + ran + "`", mergeEraHeld, ran},
		{"no record is read", "`" + ran + "`", mergeEraLegacy, ""},
		{"a none form", "none, `" + ran + "` needs a database", mergeEraHeld, ""},
		{"collect only", "`" + ran + " --co`", mergeEraHeld, ""},
		{"a runner", "`pytest`", mergeEraHeld, ""},
		{"no value", "", mergeEraHeld, ""},
	} {
		a := mergeReviewCanonAsk{Data: []byte("Canonical run: " + c.value + "\n"), Run: mergeReviewBindRun{Era: c.era}}
		if span, ask := mergeReviewCanonUnshaped(a); span != c.want || ask != (c.want != "") {
			t.Errorf("%s: %q %v", c.name, span, ask)
		}
	}
	// The refusal of a line that records no run says that a recorded invocation is one, where the record can decide
	// the line.
	for _, c := range []struct {
		value, era, sprint, which string
		say                       bool
	}{{ran, mergeEraHeld, "7", "", true}, {ran, mergeEraHeld, "", ", where <N> is the sprint's number", true}, {ran, mergeEraLegacy, "7", "", false}, {ran + " --co", mergeEraHeld, "7", "", false}} {
		a := mergeReviewCanonAsk{File: "r.md", Data: []byte("Canonical run: `" + c.value + "`\n"), Run: mergeReviewBindRun{Era: c.era, Arg: "r.md", Engine: "/lead/scripts/ai-dlc", Sprint: c.sprint}}
		if c.sprint == "" {
			c.sprint = "<N>"
		}
		_, _, bad := mergeReviewCanonClaim(a, false)
		said := "An invocation recorded for this story is a run too: record it with /lead/scripts/ai-dlc/go/ai-dlc session admit --sprint " + c.sprint + " -- /lead/scripts/ai-dlc/go/ai-dlc round merge record-run r.md [--dir <subdir>] -- <the canonical invocation>" +
			c.which + ", run from the lead checkout, "
		if bad == nil || !strings.Contains(bad.Reason, "records no run") || strings.Contains(bad.Reason, said) != c.say {
			t.Errorf("%s, era %s: %+v", c.value, c.era, bad)
		}
	}
	// A script a conventions line declares is a run by the grammar, so it does not ask; the same line without it does.
	declared := "./" + mergeReviewRanScript + " all"
	for _, conv := range []shard.PartRoConventions{{}, {Readable: true, Text: []byte("- canonical: `" + declared + "`\n")}} {
		a := mergeReviewCanonAsk{Data: []byte("Canonical run: `" + declared + "`\n"), Conv: conv, Run: mergeReviewBindRun{Era: mergeEraHeld}}
		if _, ask := mergeReviewCanonUnshaped(a); ask == conv.Readable {
			t.Errorf("declared %v: ask %v", conv.Readable, ask)
		}
	}
	data := []byte(mergeReviewRanLines("a", "1", ran+" all") + mergeReviewRanLines("b", "2", ran+" =x"))
	for span, want := range map[string]bool{ran + " all": true, ran + " =x": true, ran: false, ran + " x": false} {
		if got := mergeReviewCanonRecorded(data, span); got != want {
			t.Errorf("%q: %v", span, got)
		}
	}
}

// An answer git or the file system could not give is exit 2; one they gave is exit 1.
func TestMergeReviewUndecided(t *testing.T) {
	for exit, ans := range map[int]shard.PartRo{1: {Answer: shard.PartRoNo, Text: "why"}, 2: {Answer: shard.PartRoUnevaluable, Text: "why"}} {
		a := mergeReviewBindTestAsk()
		_, waiver := mergeReviewCanonWaived(a, "x", ans)
		if exit == 1 && waiver != nil || exit == 2 && (waiver == nil || waiver.Exit != 2) {
			t.Errorf("waiver, exit %d: %+v", exit, waiver)
		}
		for name, bad := range map[string]*mergeReviewRefusal{"the story": mergeReviewBindTestOf(t, "x").inside(ans), "gate 1's base": mergeReviewCanonGateOne(a, ans),
			"the range": mergeReviewCanonRecordOnly(a, "x", ans), "an earlier run": mergeReviewBindNoReuse(a, ans, "")} {
			if bad == nil || bad.Exit != exit {
				t.Errorf("%s, exit %d: %+v", name, exit, bad)
			}
		}
	}
}

// mergeReviewBindTestUnread is a disk on which nobody can tell where the program is installed.
type mergeReviewBindTestUnread struct{ base.FS }

func (f mergeReviewBindTestUnread) Stat(path string) (base.Info, error) {
	if strings.Contains(path, "/skills/ai-dlc") {
		return base.Info{}, errors.New("no look here")
	}
	return f.FS.Stat(path)
}
