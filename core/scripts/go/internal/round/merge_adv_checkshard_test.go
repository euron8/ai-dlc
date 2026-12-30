package round

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/seal"
)

const mergeAdvCSTestSprint = mergeAdvDirTestPlan + "/s9"

// mergeAdvCSTestSeal ends a shard in a marker the merge admits.
func mergeAdvCSTestSeal(text string, findings int) string {
	mark := func(sha string) string {
		return fmt.Sprintf("%ss findings=%d sha=%s\n", mergeAdvHdrMarker, findings, sha)
	}
	return text + mark(seal.BodyHash([]byte(text+mark("x")), false))
}

type mergeAdvCSTest struct {
	name  string
	files []string // path, text: put before the shard
	shard string   // under the sprint's shards directory
	text  string
	n     int
	exit  int
	want  string // in what is printed: the first line, or for a skip its text
	warn  string
}

func mergeAdvCSTestRun(t *testing.T, common []string, cases []mergeAdvCSTest) {
	t.Helper()
	for _, c := range cases {
		w, ctl := basetest.World(t)
		for _, files := range [][]string{common, c.files} {
			for i := 0; i < len(files); i += 2 {
				mergeAdvKeysTestPut(t, w, files[i], files[i+1])
			}
		}
		if strings.HasPrefix(c.shard, "stories-") {
			storiesTestSchema(t, w, "")
		}
		path := mergeAdvCSTestSprint + "/shards/" + c.shard
		mergeAdvKeysTestPut(t, w, path, "the bytes on disk are not the ones judged\n")
		r := MergeAdvCheckShard(w, path, []byte(c.text), c.n)
		out := ctl.Stdout()
		skip := strings.HasPrefix(out, "SKIP: ")
		if r.Exit != c.exit || !strings.Contains(out, c.want) || (r.Status == "SKIP") != skip || skip && (r.Reason != "empty" || "SKIP: "+r.Values["skip"]+"\n" != out) {
			t.Errorf("%s: %+v\n%s", c.name, r, out)
		}
		if r.Exit == 1 && "REFUSED: "+strings.ReplaceAll(r.Values["refused"], "\n", "\nREFUSED: ")+"\n" != out {
			t.Errorf("%s: Values and the lines differ: %+v", c.name, r)
		}
		if (c.warn == "") != (ctl.Stderr() == "") || !strings.Contains(ctl.Stderr(), c.warn) {
			t.Errorf("%s: stderr %q", c.name, ctl.Stderr())
		}
	}
}

// Must-not 13: a shard over stories.
func TestMergeAdvCheckShardFiles(t *testing.T) {
	basetest.Beside(t)
	sha := seal.Sha([]byte("two"))
	sound := func(edits ...string) string {
		return mergeAdvHdrTestShard(t, append([]string{"artifact: ART", "artifact: stories", "SHA", sha}, edits...)...)
	}
	path := mergeAdvCSTestSprint + "/shards/stories-p2/2.md"
	stories := []string{mergeAdvCSTestSprint + "/stories/a.md", "one", mergeAdvCSTestSprint + "/stories/b.md", "two"}
	sib := "/shards/stories-p2/1.md"
	other := mergeAdvCSTestSeal(sound("bmad-review", "bmad-other"), 1)
	schema := []string{"core/schemas/provenance-block.json", convSceneSchema(t, "provenance-block.json")}
	const twice = ": `mode` is given twice with different values"
	mergeAdvCSTestRun(t, stories, []mergeAdvCSTest{
		{name: "a mode twice", files: schema, shard: "stories-p2/2.md", text: sound("mode: sharded", "mode: sharded\nmode: subagent"), n: 1, exit: 1, want: "REFUSED: " + path + twice},
		{name: "a mode twice beside another refusal", files: schema, shard: "stories-p2/2.md", text: sound("mode: sharded", "mode: sharded\nmode: subagent"), n: 2, exit: 1, want: "counting the shard's findings\nREFUSED: " + path + twice},
		{name: "the same mode twice", shard: "stories-p2/2.md", text: sound("mode: sharded", "mode: sharded\nmode: sharded # again"), n: 1, want: "SHARD-OK\n"},
		{name: "a mode twice and no schema", shard: "stories-p2/2.md", text: sound("mode: sharded", "mode: sharded\nmode: subagent"), n: 1, exit: 2, warn: "which keys count cannot be told"},
		{name: "sound", shard: "stories-p2/2.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "sound, its own marker", shard: "stories-p2/02.md", text: sound("## Notes\ntext\n", "seat-complete: s findings=1\n"), n: 7, want: "SHARD-OK\n"},
		{name: "count", shard: "stories-p2/2.md", text: sound(), n: 2, exit: 1, want: "REFUSED: " + path + " ends in 'seat-complete: ... findings=2'"},
		{name: "header", shard: "stories-p2/2.md", text: sound("mode: sharded", "x: y"), n: 1, exit: 1, want: "REFUSED: " + path + " declares no mode\n"},
		{name: "every refusal", shard: "stories-p2/2.md", text: sound("mode: sharded", "x: y", "stories: 1\n", ""), n: 3, exit: 1,
			want: "findings=3' but its ## Findings section heads 1 finding(s); the marker is written once, last, counting the shard's findings\nREFUSED: " + path + ":17 finding carries 0 stories: lines"},
		{name: "a block that does not parse stops the rest", shard: "stories-p2/2.md", text: sound(mergeAdvBlockClose, "x", "stories: 1\n", ""), n: 3, exit: 1, want: "closing(s); a shard carries exactly one block\n"},
		{name: "two citation lines", shard: "stories-p2/2.md", text: sound("stories: 1\n", "stories: 1\nstories: 2\n"), n: 1, exit: 1, want: ":17 finding carries 2 stories: lines; each finding carries exactly one"},
		{name: "other bytes", shard: "stories-p2/1.md", text: sound(), n: 1, exit: 1, want: "but a.md is " + seal.Sha([]byte("one")) + " on disk; the shard reviewed other bytes"},
		{name: "no hash", shard: "stories-p2/2.md", text: sound(sha, "abc"), n: 1, exit: 1, want: "artifact_sha 'abc' is not one sha256"},
		{name: "cross", shard: "stories-p2/cross.md", text: sound(sha, "-"), n: 1, want: "SHARD-OK\n"},
		{name: "cross with no artifact", shard: "stories-p2/cross-1.md", text: sound("artifact: stories", "x: y"), n: 1, exit: 1, want: "(cross-story) declares no artifact"},
		{name: "an id written as a heading", shard: "stories-p2/2.md", text: sound("## Notes", "## F-2 — MAJOR"), n: 1, exit: 1, want: "REFUSED: " + path + ":21 opens a finding with `## `; findings are `### ` headings inside `## Findings` (FINDING GRAMMAR in the brief that `round brief adversary` writes), each severity word UPPERCASE\n"},
		{name: "a heading that only mentions an id", shard: "stories-p2/2.md", text: sound("## Notes", "## Notes on F-2"), n: 1, want: "SHARD-OK\n"},
		{name: "ordinal outside", shard: "stories-p2/3.md", text: sound(), n: 1, want: "SKIP: 3.md names ordinal 3, outside 1..2 -- the self-only checks ran and passed (check_header, the marker count, the stories: cite-line check, the skill/mode/lead_role agreement)"},
		{name: "an ordinal too large to hold", shard: "stories-p2/18446744073709551618.md", text: sound(), n: 1, exit: 2, warn: "names ordinal 18446744073709551618, too large to hold"},
		{name: "a story named with a tab", files: []string{mergeAdvCSTestSprint + "/stories/a\tb.md", "x"}, shard: "stories-p2/2.md", text: sound(), n: 1, exit: 2, warn: "has a tab or a line end in its name"},
		{name: "a refusal comes before a skip", shard: "stories-p2/3.md", text: sound("mode: sharded", "x: y"), n: 1, exit: 1, want: "declares no mode"},
		{name: "a sealed neighbour spells another skill", files: []string{mergeAdvCSTestSprint + sib, other}, shard: "stories-p2/2.md", text: sound(), n: 1, exit: 1,
			want: "declares skill 'bmad-review' where the sealed shard " + mergeAdvCSTestSprint + sib + " declares 'bmad-other'; every shard in a pass declares one skill, spelled as the first shard sealed spells it -- write 'bmad-other'"},
		{name: "an unsealed neighbour", files: []string{mergeAdvCSTestSprint + sib, other + "\nmore\n"}, shard: "stories-p2/2.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "a neighbour whose seal is another text's", files: []string{mergeAdvCSTestSprint + sib, "more\n" + other}, shard: "stories-p2/2.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "a neighbour that holds a zero byte", files: []string{mergeAdvCSTestSprint + sib, mergeAdvCSTestSeal(sound("bmad-review", "bmad-other", "## Notes\ntext", "## Notes\nte\x00xt"), 1)}, shard: "stories-p2/2.md", text: sound(), n: 1, exit: 1, want: sib + ":"},
		{name: "a neighbour that holds a zero byte, what it holds", files: []string{mergeAdvCSTestSprint + sib, mergeAdvCSTestSeal(sound("## Notes\ntext", "## Notes\nte\x00xt"), 1)}, shard: "stories-p2/2.md", text: sound(), n: 1, exit: 1, want: " holds a zero byte; "},
		{name: "sealed neighbours that disagree", files: []string{mergeAdvCSTestSprint + sib, other, mergeAdvCSTestSprint + "/shards/stories-p2/cross.md", mergeAdvCSTestSeal(sound(), 1)}, shard: "stories-p2/2.md", text: sound(), n: 1,
			want: "SHARD-OK\n", warn: "WARN: the sealed shards in " + mergeAdvCSTestSprint + "/shards/stories-p2 disagree on skill among themselves; " + path + " is not compared with them\n"},
	})
}

// Must-not 13: a shard over the requirements subject, and an elicitation shard over it.
func TestMergeAdvCheckShardSubject(t *testing.T) {
	basetest.Beside(t)
	name := "requirements-subject" + ".md"
	manifest := []string{mergeAdvCSTestSprint + "/" + name, "<!-- REQUIREMENTS_SUBJECT v1\nfile: spec d/s.md\nfile: prd d/p.md\nREQUIREMENTS_SUBJECT_END -->\n"}
	files := []string{"d/s.md", "S", "d/p.md", "P"}
	pairs := "prd=" + seal.Sha([]byte("P")) + " spec=" + seal.Sha([]byte("S"))
	sound := func(edits ...string) string {
		return mergeAdvHdrTestShard(t, append([]string{"artifact: ART", "artifact: " + mergeAdvCSTestSprint + "/" + name, "SHA", pairs, "stories: 1", "sections: 1"}, edits...)...)
	}
	mergeAdvCSTestRun(t, files, []mergeAdvCSTest{
		{name: "sound", files: manifest, shard: "requirements-p1/1.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "cites stories", files: manifest, shard: "requirements-p1/1.md", text: sound("sections: 1", "stories: 1"), n: 1, exit: 1, want: "finding carries 0 sections: lines"},
		{name: "cites both axes", files: manifest, shard: "requirements-p1/1.md", text: sound("sections: 1\n", "sections: 1\nstories: 1\n"), n: 1, exit: 1, want: ":19 carries a 'stories:' line"},
		{name: "a stem's other bytes", files: append([]string{"d/p.md", "P2"}, manifest...), shard: "requirements-p1/cross.md", text: sound(), n: 1, exit: 1, want: "but that file is " + seal.Sha([]byte("P2")) + " on disk"},
		{name: "another artifact", files: manifest, shard: "requirements-p1/1.md", text: sound("artifact: "+mergeAdvCSTestSprint+"/"+name, "artifact: d/s.md"), n: 1, exit: 1, want: "names artifact 'd/s.md', which resolves to "},
		{name: "no manifest", shard: "requirements-p1/1.md", text: sound(), n: 1, want: "SKIP: no subject manifest at "},
		{name: "a file gone", files: []string{manifest[0], strings.Replace(manifest[1], "d/p.md", "d/q.md", 1)}, shard: "requirements-p1/1.md", text: sound(), n: 1, want: "SKIP: cannot hash d/q.md -- the self-only checks ran"},
		{name: "elicitation", files: manifest, shard: "requirements-elicitation/1.md", text: sound("bmad-review", "bmad-advanced-elicitation", "verdict: EXIT_CONDITION_MET\n", ""), n: 1, want: "SHARD-OK\n"},
		{name: "elicitation with a verdict", files: manifest, shard: "requirements-elicitation/1.md", text: sound("bmad-review", "bmad-advanced-elicitation"), n: 1, exit: 1, want: "declares a verdict"},
	})
}

// Must-not 13: a shard over one document, and a directory nothing is reviewed in.
func TestMergeAdvCheckShardDocument(t *testing.T) {
	basetest.Beside(t)
	doc := "# D\n"
	for i := 0; i < 5; i++ {
		doc += fmt.Sprintf("\n## H%d\n\n%s", i, strings.Repeat("some words here\n", 30))
	}
	files := []string{"d/a.md", doc, "d/one.md", "# D\n\nwords\n"}
	sound := func(edits ...string) string {
		return mergeAdvHdrTestShard(t, append([]string{"artifact: ART", "artifact: d/a.md", "stories: 1", "sections: 1"}, edits...)...)
	}
	none := mergeAdvHdrTestShard(t, "<!-- "+mergeAdvBlockOpen, "", mergeAdvBlockClose+" -->", "")
	sib := mergeAdvCSTestSprint + "/shards/arch-p1/2.md"
	mergeAdvCSTestRun(t, files, []mergeAdvCSTest{
		{name: "sound", shard: "arch-p1/1.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "cites stories", shard: "arch-p1/1.md", text: sound("sections: 1", "stories: 1"), n: 1, exit: 1, want: "finding carries 0 sections: lines"},
		{name: "cites both axes", shard: "arch-p1/1.md", text: sound("sections: 1\n", "sections: 1\nstories: 1\n"), n: 1, exit: 1,
			want: "REFUSED: " + mergeAdvCSTestSprint + "/shards/arch-p1/1.md:19 carries a 'stories:' line; a document merge cites sections only, and a finding citing both axes is never keyed on one of them\n"},
		{name: "a story line outside a finding", shard: "arch-p1/1.md", text: sound("## Notes\n", "## Notes\nstories: 1\n"), n: 1, want: "SHARD-OK\n"},
		{name: "an id written as a heading, no subject", shard: "arch-p1/1.md", text: sound("d/a.md", "d/none.md", "## Notes", "## M1"), n: 1, exit: 1, want: ":21 opens a finding with `## `"},
		{name: "a document of one part", shard: "arch-p1/1.md", text: sound("d/a.md", "d/one.md"), n: 1, want: "holds no entry spelled exactly arch with two or more story files"},
		{name: "no document, and no citation label known", shard: "arch-p1/1.md", text: sound("d/a.md", "d/none.md", "sections: 1\n", ""), n: 1, want: "(check_header, the marker count, the skill/mode/lead_role agreement)"},
		{name: "a directory of the name in another letter case", files: []string{mergeAdvCSTestSprint + "/ARCH/1.md", "x", mergeAdvCSTestSprint + "/ARCH/2.md", "y"}, shard: "arch-p1/1.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "one story is no story set", files: []string{mergeAdvCSTestSprint + "/arch/1.md", "x"}, shard: "arch-p1/1.md", text: sound(), n: 1, want: "SHARD-OK\n"},
		{name: "no block and nothing reviewed", shard: "arch-p1/1.md", text: none, n: 1, want: "SKIP: " + mergeAdvCSTestSprint + "/shards/arch-p1/1.md carries no provenance block and arch-p1 resolves no subject"},
		{name: "half a block", shard: "arch-p1/1.md", text: none + mergeAdvBlockClose + "\n", n: 1, exit: 1, want: "carries 0 provenance block opening(s) and 1 closing(s)"},
		{name: "no block, the document a sealed neighbour names", files: []string{sib, mergeAdvCSTestSeal(sound(), 1)}, shard: "arch-p1/1.md", text: none, n: 1, exit: 1, want: "carries 0 provenance block opening(s) and 0 closing(s)"},
		{name: "no block, neighbours that name two", files: []string{sib, mergeAdvCSTestSeal(sound(), 1), mergeAdvCSTestSprint + "/shards/arch-p1/3.md", mergeAdvCSTestSeal(sound("d/a.md", "d/one.md"), 1)}, shard: "arch-p1/1.md", text: none, n: 1,
			want: "SKIP: ", warn: "disagree on artifact among themselves; 1.md takes no document from them\n"},
	})
}

// Must-not 13: what holds no adversary shard is skipped at once, whatever its bytes.
func TestMergeAdvCheckShardPlace(t *testing.T) {
	basetest.Beside(t)
	alone := mergeAdvHdrTestShard(t, "bmad-review", "bmad-advanced-elicitation", "verdict: EXIT_CONDITION_MET\n", "")
	schema := []string{"core/schemas/provenance-block.json", convSceneSchema(t, "provenance-block.json")}
	mergeAdvCSTestRun(t, nil, []mergeAdvCSTest{
		{name: "draft", shard: "arch-p1/1.md.draft", want: "SKIP: 1.md.draft is a draft; only a shard is checked\n"},
		{name: "stranger", shard: "arch-p1/notes.md", want: "SKIP: notes.md is not a shard name; the shard-set walk is the merge's\n"},
		{name: "cross with no number", shard: "arch-p1/cross-a.md", want: "SKIP: cross-a.md is not a shard name"},
		{name: "no pass", shard: "arch/1.md", want: "SKIP: shard directory name arch is not <artifact>-p<M>"},
		{name: "series", shard: "arch-adversarial-p1/1.md", want: "SKIP: shard directory arch-adversarial-p1 names the series, not the artifact\n"},
		{name: "repair", shard: "arch-repair-p1/1.md", want: "SKIP: arch-repair-p1 is a repair or resolution series, not an adversary shard dir\n"},
		{name: "resolution", shard: "arch-resolution-p1/1.md", want: "is a repair or resolution series"},
		{name: "not under shards", files: []string{mergeAdvCSTestSprint + "/shards/x", ""}, shard: "../arch-p1/1.md", want: "is not under a shards/ directory"},
		{name: "elicitation, sound", shard: "arch-elicitation/1.md", text: alone, want: "SKIP: arch-elicitation is an elicitation shard dir; no merge reads it -- the self-only checks ran and passed (check_header (elicitation axis))"},
		{name: "elicitation, a zero byte", shard: "arch-elicitation/1.md", text: alone + "\x00", exit: 1, want: " holds a zero byte; "},
		{name: "elicitation, a mode twice", files: schema, shard: "arch-elicitation/1.md", text: strings.Replace(alone, "mode: sharded", "mode: sharded\nmode: subagent", 1), exit: 1, want: "`mode` is given twice"},
		{name: "elicitation, refused", shard: "arch-elicitation/1.md", text: mergeAdvHdrTestShard(t), exit: 1, want: "declares a verdict"},
	})
}

// Must-not 13: a fault of the caller is neither a refusal nor a skip.
func TestMergeAdvCheckShardCannot(t *testing.T) {
	w, c := basetest.World(t)
	path := mergeAdvCSTestSprint + "/shards/arch-p1/1.md"
	mergeAdvKeysTestPut(t, w, path, "x")
	for _, r := range []base.Result{
		MergeAdvCheckShard(w, path, []byte("x"), -1), MergeAdvCheckShard(w, path, nil, 0), MergeAdvCheckShard(w, path+"x", []byte("x"), 0),
		MergeAdvCheckShard(w, mergeAdvCSTestSprint, []byte("x"), 0), MergeAdvCheckShard(w, "", []byte("x"), 0),
	} {
		if r.Exit != 2 || r.Status != "" {
			t.Errorf("%+v", r)
		}
	}
	if c.Stdout() != "" {
		t.Errorf("%q", c.Stdout())
	}
}
