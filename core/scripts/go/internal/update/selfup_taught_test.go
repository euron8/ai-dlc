package update

import (
	"maps"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/state"
)

const (
	taughtStep = "core/skills/ai-dlc/steps/retro.md"
	taughtRole = "core/team-roles/judge.md"
	taughtGone = "core/team-roles/gone.md"
	taughtTool = "core/skills/ai-dlc-setup/tool.md"
	taughtOwn  = "core/skills/ai-dlc-setup/own.md"
	taughtDef  = applyAgentsAt + "judge.md"
	taughtMine = ".claude/skills/ai-dlc/extensions/mine.md"
)

func taughtFiles(doc, example string) map[string]string {
	return map[string]string{
		state.TaughtSchemas[0]: `{"region_slug":"block","envelope":{"open":"<!-- B","close":"-->","marker":"B v1"},"fields":[{"name":"a","placeholder":"<a>","doc":"` + doc + `"}],"profiles":{"one":{"fields":"*"}}}` + "\n",
		state.TaughtSchemas[1]: `{"envelope":{"marker":"V v1"},"taught_example":{"k":"` + example + `"}}` + "\n",
	}
}

// taughtText is a text with one example of each schema.
func taughtText(prose, doc, example string) string {
	return prose + "\n<!-- BEGIN GENERATED: block/one — source: .claude/schemas/provenance-block.json; do not edit by hand -->\n" +
		"```\n<!-- B\na: <a>" + strings.Repeat(" ", 38) + "# " + doc + "\n-->\n```\n<!-- END GENERATED: block -->\nbetween\n" +
		"<!-- BEGIN GENERATED: gate-adjudication-verdict/example — source: .claude/schemas/gate-adjudication-verdict.json; do not edit by hand -->\n" +
		"```json\n{\n  \"k\": \"" + example + "\"\n}\n```\n<!-- END GENERATED: gate-adjudication-verdict -->\nafter\n"
}

// taughtWorld is a project at a release whose texts show both examples, and a next release that changes both examples
// and the texts' prose, and drops one text. The project edited the step's prose and one of the two texts that are
// the update's machinery, and keeps a text of its own.
func taughtWorld(t *testing.T) *selfupPushWorld {
	x := selfupPushWorldMake(t)
	x.ask.machinery, x.ask.buckets = ClassifyMachinery, ClassifyBuckets
	files := taughtFiles("old", "was")
	files[taughtStep], files[taughtRole] = taughtText("step", "old", "was"), taughtText("role", "old", "was")
	files[taughtGone], files[taughtTool], files[taughtOwn] = taughtText("gone", "old", "was"), taughtText("tool", "old", "was"), taughtText("own", "old", "was")
	files["core/skills/ai-dlc/core-manifest.md"] = "# m\n\nrulebook:\n  - steps/*.md\n  - escalations.md\n" // what the apply reads of the project's layer needs it
	from := x.release("1.3.0", files)
	for core, body := range files {
		x.put(x.place(core), body)
	}
	x.put(x.place(taughtStep), taughtText("my step", "old", "was"))
	x.put(x.place(taughtOwn), taughtText("my own", "old", "was"))
	x.put(taughtDef, "head\n"+taughtText("role", "old", "was"))
	x.put(taughtMine, taughtText("mine", "old", "was"))
	x.put(StampRel, "version: 1.3.0\ncommit: "+from+"\ninstalled_at: 2026-01-01T00:00:00Z\nupstream: here\n")
	x.git("add", "-A")
	x.git("commit", "-qm", "at 1.3.0")
	x.head = x.git("rev-parse", "HEAD")
	files = taughtFiles("new", "is")
	files[taughtStep], files[taughtRole] = taughtText("their step", "new", "is"), taughtText("their role", "new", "is")
	files[taughtTool], files[taughtOwn] = taughtText("their tool", "new", "is"), taughtText("their own", "new", "is")
	if err := os.Remove(filepath.Join(x.dist.w.Root, taughtGone)); err != nil {
		t.Fatal(err)
	}
	x.release("1.4.0", files)
	x.v = x.v[len(x.v)-2:]
	return x
}

// taughtClassified asks what the rest of the pull says of a text the self-update rendered: it is the release's while it is
// that very text, and the project's with one byte more, wherever that stands.
func taughtClassified(x *selfupPushWorld) {
	x.t.Helper()
	place := x.place(taughtRole)
	made := x.read(place)
	releases := DistOpen(x.w, x.dist.w.Root) // no row changes them
	for _, k := range []struct{ name, text, bucket, status string }{
		{"as rendered", made, ClassifyUpstreamOnly, ClassifyCoreAtSelf},
		{"a byte before the examples", "x" + made, ClassifyBothChanged, ClassifyCoreDrifted},
		{"a byte between them", strings.Replace(made, "between", "betweenx", 1), ClassifyBothChanged, ClassifyCoreDrifted},
		{"a byte after them", made + "x", ClassifyBothChanged, ClassifyCoreDrifted},
		{"a byte in the first", strings.Replace(made, "# new", "# newx", 1), ClassifyBothChanged, ClassifyCoreDrifted},
		{"a byte in the second", strings.Replace(made, `"is"`, `"isx"`, 1), ClassifyBothChanged, ClassifyCoreDrifted},
	} {
		x.put(place, k.text)
		refs := ClassifyRefs{Dist: releases, Base: x.v[0], Theirs: x.v[1]}
		var err error
		if refs.Proj, err = ProjOpen(x.w, x.w.Root); err != nil {
			x.t.Fatal(err)
		}
		files := ClassifyBuckets(x.w, refs)
		drift := ClassifyCoreDrift(x.w, refs, &files)
		if files.Err() != nil || drift.Err() != nil {
			x.t.Fatalf("%s: %v, %v", k.name, files.Err(), drift.Err())
		}
		bucket, status, hard := "", "", false
		for _, f := range files.Rows {
			if f.Core == taughtRole {
				bucket = f.Bucket
			}
		}
		for _, d := range drift.Rows {
			if d.Core == taughtRole {
				status, hard = d.Status, d.Hard
			}
		}
		if bucket != k.bucket || status != k.status || hard != (k.status == ClassifyCoreDrifted) {
			x.t.Errorf("%s: %s, %s, hard %v", k.name, bucket, status, hard)
		}
	}
	x.put(place, made)
}

// taughtDropped: the apply was put off, and a later release has the text no more. What the self-update rendered goes
// with it, and what the project changed stays.
func taughtDropped(x *selfupPushWorld) {
	x.t.Helper()
	place := x.place(taughtRole)
	made := x.read(place)
	if err := os.Remove(filepath.Join(x.dist.w.Root, taughtRole)); err != nil {
		x.t.Fatal(err)
	}
	theirs := x.release("1.5.0", nil)
	x.v = x.v[:2]
	releases := DistOpen(x.w, x.dist.w.Root) // no row changes them
	for _, k := range []struct {
		name, text, bucket string
		goes               bool
	}{
		{"dropped", made, ClassifyUpstreamDeleted, true},
		{"dropped, a byte more", made + "x", ClassifyUpstreamDeletedMine, false},
	} {
		x.put(place, k.text)
		refs := ClassifyRefs{Dist: releases, Base: x.v[0], Theirs: theirs}
		var err error
		if refs.Proj, err = ProjOpen(x.w, x.w.Root); err != nil {
			x.t.Fatal(err)
		}
		a := &applyPull{w: x.w, refs: refs}
		now, err := applyRelease(refs.Dist, theirs)
		if err != nil {
			x.t.Fatal(err)
		}
		facts, err := a.facts(now)
		if err != nil {
			x.t.Fatalf("%s: %v", k.name, err)
		}
		f, _ := applyFind(facts.Files, taughtRole)
		if goes := applyMayDelete(f.Bucket, f.Ours.Blob, f.Base.Blob, f.Theirs.Blob); f.Bucket != k.bucket || goes != k.goes {
			x.t.Errorf("%s: %s, may delete %v", k.name, f.Bucket, goes)
		}
	}
	x.put(place, made)
}

func TestSelfupRendersTheExamples(t *testing.T) {
	basetest.Beside(t)
	x := taughtWorld(t)
	fresh := x.save()
	x.ready()
	again := x.save()

	landed := func(name string, r base.Result, out string) {
		t.Helper()
		if r.Exit != 0 || !strings.HasPrefix(out, "PUSHED\n") {
			t.Fatalf("%s: %+v\n%s\n%s", name, r, out, x.c.Stderr())
		}
		wants, blobs := map[string]string{
			x.place(taughtStep):             taughtText("my step", "new", "is"),
			x.place(taughtRole):             taughtText("role", "new", "is"),
			x.place(taughtGone):             taughtText("gone", "old", "was"),
			x.place(taughtTool):             taughtText("their tool", "new", "is"),
			x.place(taughtOwn):              taughtText("my own", "old", "was"),
			taughtDef:                       "head\n" + taughtText("role", "new", "is"),
			taughtMine:                      taughtText("mine", "old", "was"),
			x.place(state.TaughtSchemas[0]): taughtFiles("new", "is")[state.TaughtSchemas[0]],
		}, map[string]string{}
		ask := []string{"ls-tree", "--full-tree", r.Values["sha"], "--"}
		for place, want := range wants {
			if got := x.read(place); got != want {
				t.Errorf("%s: %s holds\n%s", name, place, got)
			}
			blobs[place] = "100644 blob " + projBlobID([]byte(want))
			ask = append(ask, place)
		}
		committed := map[string]string{}
		for _, l := range strings.Split(x.git(ask...), "\n") {
			entry, place, _ := strings.Cut(l, "\t")
			committed[place] = entry
		}
		if !maps.Equal(committed, blobs) {
			t.Errorf("%s: the commit holds\n%v\nwant\n%v", name, committed, blobs)
		}
	}
	// A kill while the pre-push file runs leaves the project on the commit.
	var killed func()
	whole := x.w
	x.w.Run = func(c base.Cmd) base.Out {
		if filepath.Base(c.Argv[0]) == "pre-push" && killed == nil {
			killed = x.save()
		}
		return whole.Run(c)
	}
	r, out := x.push()
	x.w = whole
	landed("in one go", r, out)
	taughtClassified(x)
	taughtDropped(x)

	kill := func() {
		killed()
		os.RemoveAll(filepath.Join(x.w.Root, ".git/ai-dlc-pull", selfupLockName))
	}
	kill()
	r, out = x.push()
	landed("gone on with", r, out)

	kill()
	note := ".git/ai-dlc-pull/" + selfupNoteName
	was := x.git("rev-parse", "HEAD")
	x.put(x.place(taughtRole), taughtText("another role", "new", "is"))
	x.git("-c", "core.hooksPath=/dev/null", "commit", "-qa", "--amend", "--no-edit")
	x.put(note, strings.ReplaceAll(x.read(note), was, x.git("rev-parse", "HEAD")))
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, selfupRowDefer) || !strings.Contains(out, x.place(taughtRole)+", which is not what this release brings") {
		t.Errorf("a commit with other prose: %+v\n%s", r, out)
	}

	again()
	x.put(x.place(taughtRole), taughtText("unsaved", "old", "was"))
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "PATH-UNCOMMITTED 1\n") || !strings.Contains(out, "\npath: "+x.place(taughtRole)+"\n") {
		t.Errorf("uncommitted: %+v\n%s", r, out)
	}

	// A text that changed after the gate looked at it.
	again()
	x.put(x.place(taughtRole), taughtText("since", "old", "was"))
	x.git("commit", "-qam", "since")
	x.head = x.git("rev-parse", "HEAD")
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "GATE-RECORD-REFUSED INPUT-MOVED "+x.place(taughtRole)) {
		t.Errorf("edited since the gate: %+v\n%s", r, out)
	}

	again()
	x.put(taughtDef, "another head\n"+taughtText("role", "old", "was"))
	x.git("commit", "-qam", "since")
	x.head = x.git("rev-parse", "HEAD")
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "GATE-RECORD-REFUSED INPUT-MOVED "+taughtDef) {
		t.Errorf("a definition edited since the gate: %+v\n%s", r, out)
	}

	// A text the gate had no reason to look at.
	fresh()
	x.put(x.place(taughtRole), taughtText("role", "new", "is"))
	x.git("commit", "-qam", "rendered")
	x.ready()
	x.put(x.place(taughtRole), taughtText("role", "old", "was"))
	x.git("commit", "-qam", "and back")
	x.head = x.git("rev-parse", "HEAD")
	if r, out := x.push(); r.Exit != 1 || !strings.HasPrefix(out, "GATE-RECORD-REFUSED INPUT-MISSING ") || !strings.Contains(out, x.place(taughtRole)) {
		t.Errorf("stale since the gate: %+v\n%s", r, out)
	}

	// The project would hold one schema as the release has it and one of its own.
	fresh()
	x.put(x.place(state.TaughtSchemas[1]), taughtFiles("old", "mine")[state.TaughtSchemas[1]])
	x.git("commit", "-qam", "my schema")
	x.head = x.git("rev-parse", "HEAD")
	x.ready()
	if r, out := x.push(); r.Exit != 0 || x.read(x.place(taughtRole)) != taughtText("role", "old", "was") {
		t.Errorf("a schema of the project's own: %+v\n%s", r, out)
	}

	// A definition git does not keep is left alone, and stops nothing.
	fresh()
	x.git("rm", "-q", "--cached", taughtDef)
	x.put(".git/info/exclude", taughtDef+"\n")
	x.git("commit", "-qm", "not kept")
	x.head = x.git("rev-parse", "HEAD")
	x.ready()
	if r, out := x.push(); r.Exit != 0 || x.read(taughtDef) != "head\n"+taughtText("role", "old", "was") || x.read(x.place(taughtRole)) != taughtText("role", "new", "is") {
		t.Errorf("a definition git does not keep: %+v\n%s", r, out)
	}
}
