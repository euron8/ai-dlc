package update

import (
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// applyEditFS makes an edit once the file at has been read so many times.
type applyEditFS struct {
	base.FS
	at   string
	left *int
	edit func()
}

func (f applyEditFS) ReadFile(at string) ([]byte, error) {
	data, err := f.FS.ReadFile(at)
	if strings.HasSuffix(at, f.at) {
		if *f.left--; *f.left == 0 {
			f.edit()
		}
	}
	return data, err
}

const (
	applyOpenGone = ".claude/skills/ai-dlc/steps/plain.md" // the later release drops it
	applyOpenBoth = ".claude/skills/ai-dlc/steps/both.md"
	applyOpenExt  = ".claude/skills/ai-dlc/extensions/my.md"
)

// applyOpenKit is a kit with a later release, and what the tests here do to it.
type applyOpenKit struct {
	*applyKit
	t           *testing.T
	first, next ApplyRequest
}

func newApplyOpenKit(t *testing.T) applyOpenKit {
	t.Helper()
	k := newApplyKit(t)
	dist := k.r.Dist.Dir()
	put(t, dist, "core/skills/ai-dlc/steps/both.md", "a\nb\nc\nd later\ne\nf\ng 2\n")
	git(t, k.w, dist, "rm", "-q", "core/skills/ai-dlc/steps/plain.md")
	git(t, k.w, dist, "commit", "-qam", "later")
	later, err := ClassifyOpen(k.w, dist, k.r.Base, "HEAD", k.w.Root)
	must(t, err)
	k.lay(t, k.from)
	return applyOpenKit{k, t, ApplyRequest{Dist: k.r.Dist, Base: k.r.Base, Theirs: k.r.Theirs}, ApplyRequest{Dist: later.Dist, Base: later.Base, Theirs: later.Theirs}}
}

func (k applyOpenKit) at(rel string) string { return filepath.Join(k.w.Root, rel) }

func (k applyOpenKit) bring(w base.World, r ApplyRequest) (ApplyReport, error) {
	k.t.Helper()
	a, err := applyOpen(w, r)
	must(k.t, err)
	return a.bring()
}

// finish wants exactly these rows to hold the stamp.
func (k applyOpenKit) finish(when string, r ApplyRequest, want ...string) {
	k.t.Helper()
	rep, err := ApplyFinish(k.w, r)
	must(k.t, err)
	var held []string
	for _, row := range rep.Rows {
		if row.Kind == ApplyWorklist {
			held = append(held, row.Code)
		}
	}
	slices.Sort(held)
	if !slices.Equal(held, want) || (rep.Outcome == ApplyFinished) != (len(want) == 0) {
		k.t.Errorf("%s: %s, held by %q, want %q", when, rep.Outcome, held, want)
	}
}

func (k applyOpenKit) unmark(line string) {
	k.t.Helper()
	text, err := os.ReadFile(k.at(applyMarkerRel))
	must(k.t, err)
	if !strings.Contains(string(text), line+"\n") {
		k.t.Fatalf("the marker has no %q:\n%s", line, text)
	}
	put(k.t, k.w.Root, applyMarkerRel, strings.Replace(string(text), line+"\n", "", 1))
}

// The stamp waits for a dropped file that stayed, until it is kept by a word or deleted.
func TestApplyOpenDeletion(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	// A dropped file that git will not remove, for nobody committed it: kept as the project's own, or deleted.
	if rep, err := k.bring(k.w, k.next); err != nil || rep.Outcome != ApplyWithheld || !slices.Contains(applyRowCodes(rep.Rows), "deletion") {
		t.Fatalf("the apply: %q %v %v", rep.Outcome, applyRowCodes(rep.Rows), err)
	}
	k.finish("a dropped file still there", k.next, "finish-deletion-open")
	deletes := func(when string, want bool) {
		t.Helper()
		rep, err := ApplyFinish(k.w, k.next)
		must(t, err)
		i := slices.IndexFunc(rep.Rows, func(r ApplyRow) bool { return r.Code == "finish-deletion-open" })
		if i < 0 || strings.Contains(rep.Rows[i].Detail, "`rm -- ") != want {
			t.Errorf("%s: %v", when, rep.Rows)
		}
	}
	deletes("in no commit", false)
	whole := k.held(t)
	k.unmark("open: deletion\t" + applyOpenGone)
	k.finish("and kept", k.next)
	if _, err := os.Stat(k.at(applyOpenGone)); err != nil {
		t.Error(err)
	}
	put(t, k.w.Root, applyMarkerRel, whole[applyMarkerRel])
	put(t, k.w.Root, StampRel, whole[StampRel])
	must(t, os.Remove(k.at(applyOpenGone)))
	k.finish("and deleted", k.next)
	put(t, k.w.Root, applyMarkerRel, whole[applyMarkerRel])
	put(t, k.w.Root, StampRel, whole[StampRel])
	put(t, k.w.Root, applyOpenGone, whole[applyOpenGone])
	git(t, k.w, k.w.Root, "add", "-f", "--", applyOpenGone)
	git(t, k.w, k.w.Root, "commit", "-q", "-m", "the dropped file", "--", applyOpenGone)
	deletes("as committed", true)
}

// The stamp waits for a comparison that did not measure.
func TestApplyOpenDerivations(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	// A comparison that did not measure: judged by hand, or measured by a second apply.
	must(t, os.MkdirAll(k.at("_bmad-output"), 0o755))
	put(t, k.w.Root, "unmeasured", "")
	if rep, err := k.bring(k.w, k.first); err != nil || rep.Outcome != ApplyWithheld {
		t.Fatalf("the apply: %q %v", rep.Outcome, err)
	}
	k.finish("not measured", k.first, "finish-derivations-unmeasured")
	whole := k.held(t)
	k.unmark("open: derivations")
	k.finish("and judged by hand", k.first)
	put(t, k.w.Root, applyMarkerRel, whole[applyMarkerRel])
	put(t, k.w.Root, StampRel, whole[StampRel])
	must(t, os.Remove(k.at("unmeasured")))
	if rep, err := k.bring(k.w, k.first); err != nil || rep.Outcome != ApplyApplied {
		t.Errorf("a second apply: %q %v %v", rep.Outcome, applyRowCodes(rep.Rows), err)
	}
	k.finish("and measured", k.first)
}

// The stamp waits for what a stopped apply did not do.
func TestApplyOpenStopped(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	// An apply that stopped at a label.
	put(t, k.w.Root, applyOpenExt, "---\nid: my\nkind: check\nhooks: steps/new.md\n---\n## 7. Mine\n")
	stopped := k.w
	stopped.FS = applyFailFS{k.w.FS, "extensions/my.md"}
	if rep, err := k.bring(stopped, k.first); err == nil || !rep.Wrote {
		t.Errorf("a label that cannot be written: %q %v", rep.Outcome, err)
	}
	if rep, err := ApplyFinish(k.w, k.first); err != nil || rep.Outcome != ApplyWithheld || !slices.Contains(applyRowCodes(rep.Rows), "finish-apply-stopped") || !slices.Contains(applyRowCodes(rep.Rows), "finish-label-owed") {
		t.Errorf("a finish after it: %q %v %v", rep.Outcome, applyRowCodes(rep.Rows), err)
	}
	if _, err := k.bring(k.w, k.first); err != nil {
		t.Error(err)
	}
	k.finish("after a second apply", k.first)
}

// A heading without a label is told and holds nothing (LC-N4), and an entry of a kind that has no numbers is not told.
func TestApplyOpenLabels(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	put(t, k.w.Root, applyOpenExt, "---\nkind: check\nhooks: steps/new.md\n---\n## 7. Mine\n")
	put(t, k.w.Root, ".claude/skills/ai-dlc/extensions/role.md", "---\nid: role\nkind: role\nhooks: steps/new.md\n---\n## 7. Mine\n")
	if _, err := k.bring(k.w, k.first); err != nil {
		t.Fatal(err)
	}
	rep, err := ApplyFinish(k.w, k.first)
	must(t, err)
	var told []string
	for _, r := range rep.Rows {
		if r.Code == "finish-label-owed" {
			told = append(told, r.Kind+" "+r.Subject)
		}
	}
	if rep.Outcome != ApplyFinished || !slices.Equal(told, []string{ApplyNote + " " + applyOpenExt + ":5"}) {
		t.Errorf("%s, told %q", rep.Outcome, told)
	}
}

// An edit made at any time before the last look at a file is never written over. The fifth reading is that look.
func TestApplyOpenEdited(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	for n := 1; n <= 4; n++ {
		k.lay(t, k.from)
		left := n
		w := k.w
		w.FS = applyEditFS{k.w.FS, applyOpenGone, &left, func() { put(t, k.w.Root, applyOpenGone, "an edit\n") }}
		rep, err := k.bring(w, k.first)
		if text, _ := os.ReadFile(k.at(applyOpenGone)); left > 0 || string(text) != "an edit\n" {
			t.Errorf("edited after reading %d (%d to go), it holds %q: %q %v", n, left, text, rep.Outcome, err)
		}
	}
}

// What git reads as a pattern is a file's own name when the pull deletes it.
func TestApplyOpenDeletesByName(t *testing.T) {
	basetest.Beside(t)
	w, _, r := classifyPair(t, classifyFiles{"core/a": "a1\n"}, classifyFiles{"core/a": "a2\n"}, classifyFiles{"d/a*.md": "old\n", "d/abc.md": "mine\n"})
	git(t, w, w.Root, "add", "-A")
	git(t, w, w.Root, "commit", "-qm", "project")
	a := &applyPull{w: w, refs: r}
	was, err := applyProjectSide(r.Proj, "d/a*.md")
	must(t, err)
	must(t, a.write([]applyStep{{Kind: applyStepDelete, Core: "core/a*.md", Project: "d/a*.md", Was: was}}))
	_, gone := os.Lstat(filepath.Join(w.Root, "d/a*.md"))
	text, _ := os.ReadFile(filepath.Join(w.Root, "d/abc.md"))
	if !os.IsNotExist(gone) || string(text) != "mine\n" {
		t.Errorf("the file: %v; the one its name matches: %q", gone, text)
	}
}

// A marker that cannot be written stops the apply before anything else is, and the printed chmod does what it says.
func TestApplyOpenMarkerAndMode(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	before := k.held(t)
	w := k.w
	w.FS = applyFailFS{k.w.FS, applyMarkerRel}
	if rep, err := k.bring(w, k.first); err == nil || rep.Exit != 2 {
		t.Errorf("no marker: exit %d %v", rep.Exit, err)
	}
	if after := k.held(t); !maps.Equal(before, after) {
		t.Error("the apply went on without its marker")
	}
	one := k.at(applyKitProgram)
	for _, want := range []os.FileMode{0o755, 0o644} {
		must(t, os.Chmod(one, want^0o111))
		f := applyFile{Core: "core/scripts/one.sh", Project: applyKitProgram, Theirs: applySide{Mode: "755"}}
		if want == 0o644 {
			f.Theirs.Mode = "644"
		}
		a := &applyPull{w: k.w, refs: k.r}
		for _, row := range []string{applyModeStep(f), a.restore(f)} {
			must(t, os.Chmod(one, want^0o111))
			c := exec.Command("/bin/sh", "-c", strings.Split(row, "`")[1])
			c.Dir, c.Env = k.w.Root, basetest.CleanEnv()
			if out, err := c.CombinedOutput(); err != nil || len(out) > 0 {
				t.Errorf("%s: %v %s", row, err, out)
			}
			if st, err := os.Stat(one); err != nil || st.Mode().Perm() != want {
				t.Errorf("%s: %v %v, want %v", row, st.Mode(), err, want)
			}
		}
	}
}

// An after-write that
// fails leaves nothing open; and the project's list of skills is written only as it was read.
func TestApplyOpenRecords(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	put(t, k.w.Root, "odd", "")
	if _, err := k.bring(k.w, k.first); err == nil {
		t.Error("an after-write whose exit and rows disagree")
	}
	must(t, os.Remove(k.at("odd")))
	k.finish("after it", k.first)

	schema, _ := base.MapToInstalled(applySkillSchema)
	const edit = "{\"known_skills\": [\"old\", \"edit\"]}\n"
	for n := 1; n <= 3; n++ {
		k.lay(t, k.from)
		put(t, k.w.Root, schema, applyKitSkills("core", "mine"))
		put(t, k.w.Root, applySkillsRel, applyKitSkills("old"))
		left := n
		w := k.w
		w.FS = applyEditFS{k.w.FS, applySkillsRel, &left, func() { put(t, k.w.Root, applySkillsRel, edit) }}
		_, err := k.bring(w, k.first)
		if text, _ := os.ReadFile(k.at(applySkillsRel)); err == nil || left > 0 || string(text) != edit {
			t.Errorf("the list, edited after reading %d (%d to go), holds %q: %v", n, left, text, err)
		}
	}
}

// An answer to keep a dropped file, to the ask the engine names, lets the stamp move; no other answer does.
func TestApplyOpenKept(t *testing.T) {
	basetest.Beside(t)
	k := newApplyOpenKit(t)
	_, err := k.bring(k.w, k.next)
	must(t, err)
	asks, err := ApplyDroppedAsks(k.w, k.next)
	must(t, err)
	k.finish("no commit yet", k.next, "finish-deletion-open")
	git(t, k.w, k.w.Root, "commit", "-q", "--allow-empty", "-m", "the first")
	const path = "skills/ai-dlc/steps/plain.md"
	want, err := KeyDigest(k.r.Dist, k.next.Theirs, k.r.Proj, applyOpenGone, "delete-consumer-modified\t"+path)
	must(t, err)
	if len(asks) != 1 || asks[0] != (ApplyDropped{applyOpenGone, ApplyAsk{Family: "delete-consumer-modified", Path: path, Digest: want}}) {
		t.Fatalf("asked: %+v, want the digest %s", asks, want)
	}
	stamp := k.held(t)
	history := strings.TrimPrefix(record.HistoryAnswersPath(k.w), k.w.Root+"/")
	entry := func(digest, answer string) string {
		return answersEntry(answersWhen+applyAnswerHead, "- Question 1: does it go? "+digest, answer)
	}
	for _, c := range []struct {
		name, text string
		kept       bool
	}{
		{"keep", entry(want, "Keep it as ours"), true},
		{"the literal, with its badge", entry(want, "PULL Keep "+want+" (Recommended)"), true},
		{"delete, then keep", entry(want, "Delete") + entry(want, "Keep"), true},
		{"keep, then delete", entry(want, "Keep") + entry(want, "Delete"), false},
		{"delete, and it stands", entry(want, "Delete it"), false},
		{"a word that only begins so", entry(want, "Keeping it is wrong"), false},
		{"keep, then one that is damaged", entry(want, "Keep") + strings.Replace(entry(want, "Delete it"), "Delete it", "Delete it now", 1), false},
		{"one that is damaged, then keep", strings.Replace(entry(want, "Delete it"), "Delete it", "Delete it now", 1) + entry(want, "Keep"), true},
		{"keep, then one with a heading inside it", entry(want, "Keep") + entry(want+"\n## x", "Delete it"), false},
		{"keep, then a blank one", entry(want, "Keep") + entry(want, " "), false},
		{"keep, then one with a NUL", entry(want, "Keep") + entry(want, "Delete\x00it"), false},
		{"keep, then a damaged one to another ask", entry(want, "Keep") + entry(answersDigest+"\n## x", "Delete it"), true},
		{"keep, then a typed message that quotes the ask", entry(want, "Keep") + answersEntry(answersWhen+" -- USER_PAUSE", "- Question 1: "+want, "Delete it"), true},
		{"keep, to another ask", entry(answersDigest, "Keep"), false},
	} {
		put(t, k.w.Root, applyMarkerRel, stamp[applyMarkerRel])
		put(t, k.w.Root, StampRel, stamp[StampRel])
		put(t, k.w.Root, history, c.text)
		if c.kept {
			k.finish(c.name, k.next)
		} else {
			k.finish(c.name, k.next, "finish-deletion-open")
		}
	}
	must(t, os.Remove(k.at(applyOpenGone)))
	if asks, err := ApplyDroppedAsks(k.w, k.next); err != nil || len(asks) != 0 {
		t.Errorf("it is gone, and asked: %+v %v", asks, err)
	}

	cores := []string{".claude/skills/ai-dlc/steps/a.md", "core/fixtures/a/run.sh", "core/skills/ai-dlc/steps/a.md"}
	for rel, want := range map[string]string{
		".claude/skills/ai-dlc/steps/a.md": cores[2],
		"tests/fixtures/a/run.sh":          cores[1],
		".claude/fixtures/a/run.sh":        ".claude/fixtures/a/run.sh", // where an older layout had it: another copy, another ask
		"elsewhere/a.md":                   "elsewhere/a.md",
	} {
		if got := applyDropCore(rel, cores); got != want {
			t.Errorf("%s is the copy of %s, want %s", rel, got, want)
		}
	}
}
