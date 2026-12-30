package update

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestApplyRun(t *testing.T) {
	basetest.Beside(t)
	k := newApplyKitCopy(t)
	const (
		both  = ".claude/skills/ai-dlc/steps/both.md"
		plain = ".claude/skills/ai-dlc/steps/plain.md"
		fresh = ".claude/skills/ai-dlc/steps/new.md"
	)
	schema, _ := base.MapToInstalled(applySkillSchema)
	at := func(rel string) string { return filepath.Join(k.w.Root, rel) }
	request := ApplyRequest{Dist: k.r.Dist, Base: k.r.Base, Theirs: k.r.Theirs}
	mine := "a mine\nb\nc\nd\ne\nf\ng\n"
	ext := func(target, text string) string {
		return "---\nid: my\nkind: check\nhooks: steps/" + target + "\n---\n" + text
	}
	const own, second, linked = ".claude/skills/ai-dlc/extensions/my.md", ".claude/skills/ai-dlc/extensions/second.md", ".claude/skills/ai-dlc/extensions/linked.md"

	for _, c := range []struct {
		name    string
		change  func(t *testing.T) // of a project at base
		outcome string             // "error" for exit 2
		codes   []string           // of the rows that hold the stamp
		holds   map[string]string  // beside theirs, or in its place
	}{
		{name: "a skill added to core's list", change: func(t *testing.T) { put(t, k.w.Root, schema, applyKitSkills("core", "mine")) }, outcome: ApplyApplied, holds: map[string]string{applySkillsRel: applyKitSkills("mine")}},
		{name: "and more than that, and a file that may be run", change: func(t *testing.T) {
			put(t, k.w.Root, schema, applyKitSkills("core", "mine")+" ")
			must(t, os.Chmod(at(".claude/hooks/ai-dlc-h.sh"), 0o755))
		}, outcome: ApplyWithheld, codes: []string{"drift", "extra-executable"}, holds: map[string]string{schema: applyKitSkills("core", "mine") + " "}},
		// Each of these raises its own row, about its own file.
		{name: "all that hands something back", change: func(t *testing.T) {
			put(t, k.w.Root, both, mine)
			must(t, os.Remove(at(".claude/hooks/ai-dlc-h.sh")))
			put(t, k.w.Root, own, ext("new.md", "## 7. Mine\n"))
			put(t, k.w.Root, second, ext("plain.md", "more\n"))
			put(t, k.w.Root, "scripts/mine.md", ext("new.md", "## 7. Mine\n"))
			must(t, os.Symlink("../../../../scripts/mine.md", at(linked)))
		}, outcome: ApplyWithheld, codes: []string{"semantic-merge", "drift", "relabel", "extension-reread", "extension-reread", "extension-reread", "declared-missing"}, holds: map[string]string{
			both: mine, ".claude/hooks/ai-dlc-h.sh": "", own: ext("new.md", "## 7. [ext:my] Mine\n"), second: ext("plain.md", "more\n"),
			linked: "-> ../../../../scripts/mine.md", "scripts/mine.md": ext("new.md", "## 7. Mine\n")}},
		{name: "a Go file changed here", change: func(t *testing.T) { put(t, k.w.Root, "scripts/ai-dlc/go/a.go", "package mine\n") }, outcome: ApplyGoTreeConflict, codes: []string{"go-tree-conflict"}},
		{name: "such a heading in a file that may not be written", change: func(t *testing.T) {
			put(t, k.w.Root, own, ext("new.md", "## 7. Mine\n"))
			must(t, os.Chmod(at(own), 0o444))
		}, outcome: "error"},
		{name: "a directory where a file goes", change: func(t *testing.T) { must(t, os.MkdirAll(at(fresh), 0o755)) }, outcome: "error"},
		{name: "a directory that leads out", change: func(t *testing.T) {
			out := t.TempDir()
			must(t, os.Rename(at(".claude/skills/ai-dlc/steps"), out+"/steps"))
			must(t, os.Symlink(out+"/steps", at(".claude/skills/ai-dlc/steps")))
		}, outcome: "error"},
		{name: "no stamp", change: func(t *testing.T) { must(t, os.Remove(at(StampRel))) }, outcome: "error"},
		{name: "a marker that cannot be read", change: func(t *testing.T) { put(t, k.w.Root, applyMarkerRel, "nothing\n") }, outcome: "error"},
	} {
		k.lay(t, k.from)
		if c.change != nil {
			c.change(t)
		}
		before := k.held(t)
		a, err := applyOpen(k.w, request)
		must(t, err)
		rep, err := a.bring()
		after := k.held(t)
		got := rep.Outcome
		if err != nil {
			got = "error"
		}
		exit := map[string]int{"error": 2, ApplyGoTreeConflict: 1}[got]
		var codes []string
		for _, r := range rep.Rows {
			if !r.Advisory && (r.Kind == ApplyWorklist || r.Kind == ApplyDecide) {
				codes = append(codes, r.Code)
			}
		}
		if got != c.outcome || rep.Exit != exit || !slices.Equal(codes, c.codes) {
			t.Errorf("%s: %q exit %d, rows %v, %v; want %q exit %d, rows %v", c.name, got, rep.Exit, codes, err, c.outcome, exit, c.codes)
		}
		if after[StampRel] != before[StampRel] {
			t.Errorf("%s: the stamp moved", c.name)
		}
		if exit != 0 {
			if rep.Wrote {
				t.Errorf("%s: it says that it wrote", c.name)
			}
			for name := range after {
				if before[name] != after[name] {
					t.Errorf("%s: it changed %s", c.name, name)
				}
			}
			continue
		}
		if m, there, err := applyMarkerRead(k.w); err != nil || !there || m.Theirs != k.r.Theirs {
			t.Errorf("%s: the marker: %+v, %v, %v", c.name, m, there, err)
		}
		k.lay(t, k.now)
		want := k.held(t)
		for name, text := range c.holds {
			if text == "" {
				delete(want, name)
				continue
			}
			want[name] = text
		}
		delete(after, applyMarkerRel)
		for name := range want {
			if after[name] != want[name] {
				t.Errorf("%s: %s holds %q, want %q", c.name, name, after[name], want[name])
			}
		}
		for name := range after {
			if _, is := want[name]; !is {
				t.Errorf("%s: it left %s", c.name, name)
			}
		}
	}

	// A write that fails stops the pull with the marker standing; the same command then ends it, and so does the finish.
	k.lay(t, k.from)
	put(t, k.w.Root, both, mine)
	for i, stop := range []string{applyKitProgram, plain, both} {
		w := k.w
		w.FS = applyFailFS{k.w.FS, stop}
		a, err := applyOpen(w, request)
		must(t, err)
		rep, err := a.bring()
		if i < 2 && (err == nil || !rep.Wrote || rep.Exit != 2) || i == 2 && (err != nil || rep.Outcome != ApplyWithheld) {
			t.Errorf("stopped at %s: %q, wrote %v, exit %d, %v", stop, rep.Outcome, rep.Wrote, rep.Exit, err)
		}
		if m, there, err := applyMarkerRead(k.w); err != nil || !there || m.Theirs != k.r.Theirs {
			t.Errorf("stopped at %s: the marker: %+v, %v, %v", stop, m, there, err)
		}
		if left, err := ApplyFinish(k.w, request); err != nil || left.Outcome != ApplyWithheld || i < 2 && !slices.Contains(applyRowCodes(left.Rows), "finish-unapplied") {
			t.Errorf("a finish after the stop at %s: %q %v %v", stop, left.Outcome, applyRowCodes(left.Rows), err)
		}
	}
	put(t, k.w.Root, both, "a mine\nb\nc\nd\ne\nf\ng 2\n")
	if rep, err := ApplyFinish(k.w, request); err != nil || rep.Outcome != ApplyFinished {
		t.Errorf("the finish after the merge: %q %v %v", rep.Outcome, applyRowCodes(rep.Rows), err)
	}

	// What the release says of the written project is believed only when its rows and its exit agree.
	k.lay(t, k.from)
	put(t, k.w.Root, "odd", "")
	a, err := applyOpen(k.w, request)
	must(t, err)
	if rep, err := a.bring(); err == nil || rep.Exit != 2 || !rep.Wrote || !strings.Contains(err.Error(), "its rows say 0") {
		t.Errorf("an exit and rows that disagree: exit %d, wrote %v, %v", rep.Exit, rep.Wrote, err)
	}
	must(t, os.Remove(at("odd")))

	// The whole way: a report that was approved, and one that was edited by hand.
	k.lay(t, k.from)
	region, err := ReportRender(k.w, ReportRefs{Dist: k.r.Dist.Dir(), Base: k.r.Base, Theirs: k.r.Theirs})
	must(t, err)
	put(t, k.w.Root, ReportRel, "# Report\n\n"+strings.Replace(region.Text, "1.1.0", "1.1.1", 1))
	if rep, err := ApplyRun(k.w, request); err != nil || rep.Outcome != ApplyReportMismatch || rep.Exit != 1 || rep.Wrote {
		t.Errorf("a report edited by hand: %q exit %d, wrote %v, %v", rep.Outcome, rep.Exit, rep.Wrote, err)
	}
	put(t, k.w.Root, ReportRel, "# Report\n\n"+region.Text)
	if rep, err := ApplyRun(k.w, request); err != nil || rep.Outcome != ApplyApplied || rep.Exit != 0 {
		t.Errorf("a report as it was rendered: %q %q exit %d, %v", rep.Outcome, rep.Cause, rep.Exit, err)
	}
	if rep, err := ApplyFinish(k.w, request); err != nil || rep.Outcome != ApplyFinished {
		t.Errorf("and its finish: %q %v %v", rep.Outcome, applyRowCodes(rep.Rows), err)
	}

	// The merges that need nobody: here one file that is not of the kind that carries setup values.
	k.lay(t, k.from)
	put(t, k.w.Root, both, mine)
	before := k.held(t)
	rep, err := ApplyClassifyCheck(k.w, request)
	if err != nil || rep.Exit != 0 || rep.Outcome != ApplyClear || len(rep.Checks) != 1 || rep.Checks[0].Project != both || rep.Checks[0].Clean || rep.Checks[0].Why == "" {
		t.Errorf("the classify check: %+v, %v", rep, err)
	}
	after := k.held(t)
	for name := range after {
		if before[name] != after[name] {
			t.Errorf("the classify check changed %s", name)
		}
	}
}
