package update

import (
	"fmt"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// planText is a plan in short: a line for each step, then one for each row.
func planText(t *testing.T, p applyPlan) string {
	t.Helper()
	kinds := map[applyStepKind]string{applyStepPlace: "place", applyStepText: "text", applyStepMode: "mode", applyStepDelete: "delete",
		applyStepScaffold: "scaffold", applyStepRefile: "refile", applyStepRelabel: "relabel"}
	var out []string
	for _, s := range p.Steps {
		line := kinds[s.Kind] + " " + s.Core
		if s.Decision != nil {
			if _, err := ApplyDecisionLine(*s.Decision); err != nil {
				t.Errorf("%s: its decision: %v", line, err)
			}
			line += " +" + s.Decision.Kind
		}
		if s.Row != (ApplyRow{}) {
			if _, err := ApplyRowLine(s.Row); err != nil {
				t.Errorf("%s: its row: %v", line, err)
			}
			line += " " + s.Row.Code
		}
		out = append(out, line)
	}
	for _, r := range p.Rows {
		if _, err := ApplyRowLine(r); err != nil {
			t.Errorf("%+v: %v", r, err)
		}
		out = append(out, r.Kind+" "+r.Code+" "+r.Subject)
	}
	return strings.Join(out, "\n")
}

func TestApplyPlan(t *testing.T) {
	basetest.Beside(t)
	blob := func(c string) applySide { return applySide{Blob: strings.Repeat(c, 40), Mode: "644"} }
	refs := applyForms{Base: "B", Theirs: "T"}
	file := func(core, bucket string, change ...func(*applyFile)) applyFile {
		f := applyFile{Core: core, Project: "in/" + core, Bucket: bucket, Ours: blob("1"), Base: blob("1"), Theirs: blob("2")}
		for _, c := range change {
			c(&f)
		}
		return f
	}
	both := func(change ...func(*applyFile)) applyFile {
		return file("core/a.md", ClassifyBothChanged, append([]func(*applyFile){func(f *applyFile) { f.Ours = blob("3") }}, change...)...)
	}
	schema := func(bucket string) applyFile { return file(applySkillSchema, bucket) }
	hit := ClassifyHit{Entry: "e.md", Line: 3, Heading: "### 25. T", Relabelled: "### 25. [ext:e] T"}
	files := func(m applyMarkerSet) string { return fmt.Sprint(m.State, m.Files) }
	for _, c := range []struct {
		name  string
		facts applyFacts
		want  string
	}{
		{"nothing", applyFacts{}, ""},
		{"tests after deletions, deletions after files", applyFacts{Files: []applyFile{
			file("core/fixtures/x/run", ClassifyUpstreamOnly), file("core/fixtures/y/run", ClassifyUpstreamDeleted), file("core/old", ClassifyUpstreamDeleted), file("core/z", ClassifyUpstreamOnly)}},
			"place core/z pure-apply\ndelete core/old +pristine-delete pristine-delete\nplace core/fixtures/x/run pure-apply\ndelete core/fixtures/y/run +pristine-delete pristine-delete"},
		{"a new file with tokens", applyFacts{Files: []applyFile{file("core/a", ClassifyUpstreamAddTokens)}}, "place core/a token-substitute"},
		{"a file of the Go tree is no step of its own", applyFacts{Files: []applyFile{file(applyGoTreeCore+"x", ClassifyUpstreamOnly)}}, ""},
		{"both changed it", applyFacts{Files: []applyFile{both()}}, "WORKLIST semantic-merge core/a.md"},
		{"only filled values differ", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Site = applySiteSame })}}, "mode core/a.md +setup-site-merge setup-site-merge"},
		{"theirs merges outside the filled values", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Site, f.Merged = applySiteWrite, []byte("m") })}}, "text core/a.md +setup-site-merge setup-site-merge"},
		{"but it uses a retired name", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Site, f.Retired = applySiteSame, []string{"line 3, X"} })}}, "WORKLIST semantic-merge core/a.md"},
		{"an old place of a file still shipped, and it uses a retired name", applyFacts{Files: []applyFile{file("core/git-hooks/pre-push", ClassifyOrphanedMine,
			func(f *applyFile) { f.Project, f.Retired = ".claude/git-hooks/pre-push", []string{"line 3, X"} })}}, "WORKLIST kept-copy core/git-hooks/pre-push"},
		{"dropped, changed by the project, and it uses a retired name", applyFacts{Files: []applyFile{file("core/a", ClassifyUpstreamDeletedMine,
			func(f *applyFile) { f.Theirs, f.Retired = applySide{}, []string{"line 3, X"} })}}, "WORKLIST kept-copy core/a"},
		{"an old place of a file still shipped, and the project changed it", applyFacts{Files: []applyFile{file("core/git-hooks/pre-push", ClassifyOrphanedMine,
			func(f *applyFile) { f.Project = ".claude/git-hooks/pre-push" })}}, "WORKLIST kept-copy core/git-hooks/pre-push"},
		{"dropped, and the project changed it", applyFacts{Files: []applyFile{file("core/a", ClassifyUpstreamDeletedMine,
			func(f *applyFile) { f.Theirs = applySide{} })}}, "WORKLIST kept-copy core/a"},
		{"dropped, and the bytes are not the engine's", applyFacts{Files: []applyFile{file("core/a", ClassifyUpstreamDeleted, func(f *applyFile) { f.Ours = blob("3") })}}, "DECISION deletion core/a"},
		{"dropped, and no plain file", applyFacts{Files: []applyFile{file("core/a", ClassifyUpstreamDeleted, func(f *applyFile) { f.Ours = applySide{Blob: "-"} })}}, "DECISION deletion core/a"},
		{"moved, and the old copy is theirs", applyFacts{Files: []applyFile{file("core/a", ClassifyOrphanedRelocated, func(f *applyFile) { f.Ours = blob("2") })}}, "delete core/a +pristine-delete pristine-delete"},
		{"no place for it", applyFacts{Files: []applyFile{file("core/a", ClassifyNotPlaced)}}, "DECISION unmapped-path core/a"},
		{"a word that is not known", applyFacts{Files: []applyFile{file("core/a", "UPSTREAM-DELETED-NOT")}}, "DECISION unhandled-bucket core/a"},
		{"no word at all", applyFacts{Files: []applyFile{file("core/a", "")}}, "DECISION unhandled-bucket core/a"},
		{"changed in place", applyFacts{Drifted: []string{"core/a"}}, "DECISION drift core/a"},
		{"skills added in place", applyFacts{Drifted: []string{applySkillSchema}, Files: []applyFile{schema(ClassifyBothChanged)}, Refile: &applyRefileOut{Names: []string{"s"}, Extension: []byte("{}")}},
			"refile " + applySkillSchema + " drift-refile"},
		{"more than skills", applyFacts{Drifted: []string{applySkillSchema}, Files: []applyFile{schema(ClassifyBothChanged)}, Refile: &applyRefileOut{Reason: "why"}},
			"WORKLIST semantic-merge " + applySkillSchema + "\nDECISION drift " + applySkillSchema},
		{"that file was never judged", applyFacts{Drifted: []string{applySkillSchema}}, "error"},
		{"and its copies were not read", applyFacts{Drifted: []string{applySkillSchema}, Refile: &applyRefileOut{}}, "error"},
		{"a program the project lacks", applyFacts{Scripts: []applyFile{file("core/scripts/x", ClassifyUpstreamAdd)}}, "place core/scripts/x relocate"},
		{"a heading with a label to give and one without", applyFacts{Hits: []ClassifyHit{hit, {Entry: "f.md", Line: 1, Heading: "## 2. U"}, {Entry: "g.md", Line: 1, Labelled: true}}},
			"relabel \nWORKLIST relabel f.md:1"},
		{"prose and settings from a template", applyFacts{Prose: []applyMarkerFile{{Blob: strings.Repeat("1", 40), Mode: "644", Path: "CLAUDE"}}, Settings: &applyMarkerFile{Blob: strings.Repeat("1", 40), Mode: "644", Path: settingsPath}},
			"WORKLIST template-prose-merge CLAUDE\nWORKLIST template-json-merge " + settingsPath},
		{"retired text", applyFacts{Passages: []ClassifyFinding{{Path: "a.md"}, {Path: "a.md"}, {Path: "b.md"}}}, "WORKLIST retired-layer-passage " + applyLayersRel},
		{"no contract, no scaffolds", applyFacts{Scaffolds: []applyScaffold{{Word: "x", Rel: "x"}}}, ""},
		{"scaffolds", applyFacts{Contract: true, Scaffolds: []applyScaffold{{Word: "pr_class", Rel: "docs/p", Template: "core/t/p", Shipped: true}, {Word: "x", Rel: "docs/x", There: true}, {Word: "y", Rel: "docs/y", Template: "core/t/y"}}},
			"scaffold core/t/p pr-class-scaffold\nDECISION crosswalk-undeclared " + applyContractCore + "\nDECISION y-template-missing core/t/y"},
	} {
		c.facts.Refs = refs
		p, err := applyPlanOf(c.facts)
		got := planText(t, p)
		if err != nil {
			got = "error"
		}
		if got != c.want {
			t.Errorf("%s:\n%s\nwant:\n%s", c.name, got, c.want)
		}
		if err == nil {
			// A row that holds a file for what it still uses says what clears it; no other row does.
			rows, holds := append([]ApplyRow(nil), p.Rows...), false
			for _, s := range p.Steps {
				rows = append(rows, s.Row)
			}
			for _, row := range rows {
				held := strings.Contains(row.Detail, "a release retired")
				holds = holds || held
				if held != strings.Contains(row.Detail, "change the file so that it names none of these") {
					t.Errorf("%s: the way on: %q", c.name, row.Detail)
				}
			}
			// A file that stays has nothing to merge and is not recorded: its row names what it uses and no way of clearing it.
			if c.name == "dropped, changed by the project, and it uses a retired name" && !slices.ContainsFunc(p.Rows, func(r ApplyRow) bool {
				return r.Code == applyKeptCode && strings.HasSuffix(r.Detail, "nothing is to be done, though it still uses line 3, X") &&
					!strings.Contains(r.Detail, applyRetiredWay) && !strings.Contains(r.Detail, "merge the release's change")
			}) {
				t.Errorf("%s: %+v", c.name, p.Rows)
			}
			// A copy at an old place of a file the release still ships is recorded, so the finish holds it: its row is the
			// one of any file to merge.
			old := c.name == "an old place of a file still shipped, and it uses a retired name"
			if old && (!slices.ContainsFunc(p.Rows, func(r ApplyRow) bool {
				return r.Code == applyKeptCode && r.Detail == "the merged file must also stop using what a release retired: line 3, X. "+applyRetiredWay
			}) || !strings.Contains(files(p.Marker.Classify), ".claude/git-hooks/pre-push")) {
				t.Errorf("%s: %+v, recorded %s", c.name, p.Rows, files(p.Marker.Classify))
			}
			// A recorded copy is asked after by the finish: its row says how to clear it. One that is not recorded has nothing to do.
			if c.name == "an old place of a file still shipped, and the project changed it" && (!slices.ContainsFunc(p.Rows, func(r ApplyRow) bool {
				return r.Code == applyKeptCode && r.Detail == "the release has it here no more and the project changed it: it stays, and the finish asks after it: "+
					"merge the release's change into it, its mode too. To keep the file as it is, take its `classify:` line out of "+applyMarkerRel+
					" and lower the number on the `classify-hashes:` line by one. Then run "+refs.next(applyNextFinish)
			}) || !strings.Contains(files(p.Marker.Classify), ".claude/git-hooks/pre-push")) {
				t.Errorf("%s: %+v, recorded %s", c.name, p.Rows, files(p.Marker.Classify))
			}
			if c.name == "dropped, and the project changed it" && !slices.ContainsFunc(p.Rows, func(r ApplyRow) bool {
				return r.Code == applyKeptCode && strings.HasSuffix(r.Detail, "nothing is to be done")
			}) {
				t.Errorf("%s: %+v", c.name, p.Rows)
			}
			if holds != (old || c.name == "but it uses a retired name") {
				t.Errorf("%s: a row that holds: %v", c.name, holds)
			}
			if _, err := applyMarkerPrint(p.Marker); err != nil {
				t.Errorf("%s: its marker: %v", c.name, err)
			}
		}
	}

	// The marker: what it records of a merge, and what a second run keeps.
	was := applyMarkerFile{Blob: strings.Repeat("9", 40), Mode: "644", Path: "in/core/a.md"}
	is := applyMarkerFile{Blob: strings.Repeat("3", 40), Mode: "644", Path: "in/core/a.md"}
	recorded := func(f ...applyMarkerFile) applyMarkerSet { return applyMarkerSet{applyMarkerRecorded, f} }
	for _, c := range []struct {
		name  string
		facts applyFacts
		want  applyMarkerSet
	}{
		{"a merge", applyFacts{Files: []applyFile{both()}}, recorded(is)},
		{"one with filled values", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Sited = true })}}, recorded()},
		{"one the project does not have", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Ours = applySide{} })}}, recorded()},
		{"one theirs dropped", applyFacts{Files: []applyFile{both(func(f *applyFile) { f.Theirs = applySide{} })}}, recorded()},
		{"a second run of the same pull", applyFacts{Files: []applyFile{both()}, Same: true, Kept: applyMarker{Classify: recorded(was)}}, recorded(was)},
		{"the merge is done and the second run finds none", applyFacts{Same: true, Kept: applyMarker{Classify: recorded(was)}}, recorded(was)},
		{"a run from another release", applyFacts{Files: []applyFile{both()}, Kept: applyMarker{Classify: recorded(was)}}, recorded(is)},
		{"an older engine's marker", applyFacts{Files: []applyFile{both()}, Same: true}, applyMarkerSet{}},
		{"an older engine's marker of another release", applyFacts{Files: []applyFile{both()}}, recorded(is)},
	} {
		c.facts.Refs = refs
		p, err := applyPlanOf(c.facts)
		if err != nil || files(p.Marker.Classify) != files(c.want) || p.Marker.Base != "B" || p.Marker.Theirs != "T" {
			t.Errorf("%s: %v, %v; want %v", c.name, p.Marker, err, c.want)
		}
	}
	filled := []applyFile{both(func(f *applyFile) { f.Sited = true })}
	for name, c := range map[string]struct{ kept, want applyMarkerSet }{
		"filled values, an older engine's marker": {applyMarkerSet{}, recorded(is)}, "filled values, a second run": {recorded(was), recorded(was)},
	} {
		p, err := applyPlanOf(applyFacts{Refs: refs, Same: true, Files: filled, Kept: applyMarker{Filled: c.kept}})
		if err != nil || files(p.Marker.Filled) != files(c.want) || files(p.Marker.Classify) != files(applyMarkerSet{}) {
			t.Errorf("%s: %v, %v", name, p.Marker, err)
		}
	}
	p, err := applyPlanOf(applyFacts{Refs: refs, Same: true, Kept: applyMarker{Classify: recorded(), Template: applyMarkerSet{State: applyMarkerRefused}}, Prose: []applyMarkerFile{is}})
	if err != nil || files(p.Marker.Template) != files(recorded(is)) {
		t.Errorf("a scan that was refused then and is made now: %v, %v", p.Marker.Template, err)
	}
}

func TestApplyNewTokens(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, text string
		from, n    int
		want       bool
	}{
		{"a token", "a\nuse {name} here\n", 2, 1, true},
		{"one that was there", "a\nuse {name} here\n", 1, 1, false},
		{"a shell variable", "use ${name}\n", 1, 1, false},
		{"a token after one", "use ${name} {other}\n", 1, 1, true},
		{"in a comment", "x <!-- {name} --> y\n", 1, 1, false},
		{"after a comment", "x <!-- a --> {name}\n", 1, 1, true},
		{"in a comment of several lines", "<!--\n{name}\n-->\n", 2, 1, false},
		{"after one", "<!--\n-->{name}\n", 2, 1, true},
		{"no word in the braces", "{a b} {}\n", 1, 1, false},
	} {
		b := ClassifyBlock{BFirst: c.from}
		b.B = append(b.B, strings.Split(c.text, "\n")[c.from-1:c.from-1+c.n]...)
		if got := applyNewTokens([]byte(c.text), []ClassifyBlock{b}); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

// The apply's own row on a file changed in place offers the release's file too: for a file that setup fills it says what goes with it.
func TestApplyDriftSaysWhatItCosts(t *testing.T) {
	basetest.Beside(t)
	cores := []string{"core/skills/ai-dlc/steps/route.md", "core/team-roles/dev.md"}
	p, err := applyPlanOf(applyFacts{Refs: applyForms{Base: "B", Theirs: "T"}, Drifted: cores})
	must(t, err)
	if len(p.Rows) != 2 {
		t.Fatalf("%+v", p.Rows)
	}
	for i, r := range p.Rows {
		if r.Subject != cores[i] || !strings.Contains(r.Detail, "or take the release's file") || strings.Contains(r.Detail, "VALUES THAT SETUP FILLED IN") != (i == 1) {
			t.Errorf("%+v", r)
		}
	}
}
