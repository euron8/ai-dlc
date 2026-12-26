package record

import "testing"

func joinRecordParts() []JoinRecordPart {
	return []JoinRecordPart{
		{Name: "1.md", Data: []byte("### F-1\n- disposition: repaired\n")},
		{Name: "2.md", Data: []byte("### F-2\n- disposition: escalated")}, // no closing newline
	}
}

func joinRecordBase(mode JoinRecordMode) JoinRecord {
	return JoinRecord{
		Mode: mode, Artifact: "stories", Sprint: "7", Pass: "2",
		Program: "the-join", AssemblerName: "the-assembler",
		ShardDir: "out/planning-artifacts/s7/shards/stories-repair-p2",
		Since:    "2026-01-02T03:04:05Z", Until: "2026-01-02T04:04:05Z",
		APath: "out/planning-artifacts/s7/stories", ShardRel: "out/planning-artifacts/s7/shards",
		RoundsRel: "out/planning-artifacts/s7/rounds",
		Parts:     joinRecordParts(),
	}
}

const joinRecordHead = "# stories repair — sprint 7, pass 2 (joined from 2 shard records)\n\n" +
	"Joined by the-join from out/planning-artifacts/s7/shards/stories-repair-p2; window 2026-01-02T03:04:05Z .. 2026-01-02T04:04:05Z;\n"

const joinRecordTail = "\n<!-- shard: 1.md -->\n### F-1\n- disposition: repaired\n\n" +
	"<!-- shard: 2.md -->\n### F-2\n- disposition: escalated\n"

func TestJoinRecordRender(t *testing.T) {
	doc := func(mode JoinRecordMode, before, after string) JoinRecord {
		r := joinRecordBase(mode)
		r.APath = "out/planning-artifacts/s7/shards/stories-repair-p2/sections"
		r.AssemblerLine = "ASSEMBLED: /r/a.md sha256=" + after
		r.ArtifactPath, r.ShaBefore, r.ShaAfter = "a.md", before, after
		return r
	}
	rerun := joinRecordBase(JoinRecordFiles)
	rerun.RerunLines = "rerun: 1.md from 2026-01-02T03:30:00Z;\n"
	rerun.AliasLines = "alias: a1 = a2;\n"
	rerun.NestLines = "nested: a3 under a1;\n"
	nolane := joinRecordBase(JoinRecordFiles)
	nolane.NoLaneLine = "no lane wrote under the artifact"
	nolaneDoc := doc(JoinRecordDocument, "b", "a")
	nolaneDoc.NoLaneLine = "no lane wrote a section"
	subject := joinRecordBase(JoinRecordSubject)
	subject.AssemblerLine = "ASSEMBLED: prd\nUNCHANGED: SPEC"
	subject.ArtifactPath, subject.ShaBefore, subject.ShaAfter = "out/planning-artifacts/s7/requirements-subject.md", " prd=1 SPEC=2", " prd=3 SPEC=2"
	subjectEmpty := joinRecordBase(JoinRecordSubject)
	subjectEmpty.ArtifactPath = "m.md"
	const sections = "out/planning-artifacts/s7/shards/stories-repair-p2/sections"
	cases := []struct {
		name string
		in   JoinRecord
		want string
	}{
		{"files", joinRecordBase(JoinRecordFiles), joinRecordHead +
			"every file under out/planning-artifacts/s7/stories outside out/planning-artifacts/s7/shards/ and out/planning-artifacts/s7/rounds/ was written by exactly one agent in that window.\n" + joinRecordTail},
		{"files, re-run, alias, nested", rerun, joinRecordHead +
			"rerun: 1.md from 2026-01-02T03:30:00Z;\n" +
			"one owner per file in its window: a re-run part's cited files from its re-run start, every other file in the window above;\n" +
			"earlier writes on re-run files are superseded, and the re-run part accounts for the whole section diff against the split slice;\n" +
			"alias: a1 = a2;\nnested: a3 under a1;\n" +
			"every file under out/planning-artifacts/s7/stories outside out/planning-artifacts/s7/shards/ and out/planning-artifacts/s7/rounds/ was written by exactly one agent in its window.\n" + joinRecordTail},
		{"files, no lane wrote", nolane, joinRecordHead + "no lane wrote under the artifact.\n" + joinRecordTail},
		{"document", doc(JoinRecordDocument, "b", "a"), joinRecordHead +
			"every section under " + sections + " was written by exactly one agent in that window;\n" +
			"the-assembler: ASSEMBLED: /r/a.md sha256=a\n\n- artifact: a.md\n- artifact_sha_before: b\n- artifact_sha_after: a\n" + joinRecordTail},
		{"document, no lane wrote", nolaneDoc, joinRecordHead + "no lane wrote a section;\n" +
			"the-assembler: ASSEMBLED: /r/a.md sha256=a\n\n- artifact: a.md\n- artifact_sha_before: b\n- artifact_sha_after: a\n" + joinRecordTail},
		{"section lane, changed", doc(JoinRecordSectionLane, "b", "a"), joinRecordHead +
			"every section copy written under " + sections + " was written by exactly one agent in that window;\n" +
			"the-assembler: ASSEMBLED: /r/a.md sha256=a\n\n- artifact: a.md\n- artifact_sha_before: b\n- artifact_sha_after: a\n" + joinRecordTail},
		{"section lane, unchanged: no link", doc(JoinRecordSectionLane, "a", "a"), joinRecordHead +
			"every section copy written under " + sections + " was written by exactly one agent in that window;\n" +
			"the-assembler: ASSEMBLED: /r/a.md sha256=a\n" + joinRecordTail},
		{"subject, two assembler lines", subject, joinRecordHead +
			"every subject file and section copy was written by exactly one agent in that window;\n" +
			"the-assembler: ASSEMBLED: prd\nthe-assembler: UNCHANGED: SPEC\n\n" +
			"- artifact: out/planning-artifacts/s7/requirements-subject.md\n- artifact_sha_before: prd=1 SPEC=2\n- artifact_sha_after: prd=3 SPEC=2\n" + joinRecordTail},
		{"subject, the assembler said nothing", subjectEmpty, joinRecordHead +
			"every subject file and section copy was written by exactly one agent in that window;\n" +
			"the-assembler: \n\n- artifact: m.md\n- artifact_sha_before:\n- artifact_sha_after:\n" + joinRecordTail},
	}
	for _, c := range cases {
		if got := string(JoinRecordRender(c.in)); got != c.want {
			t.Errorf("%s:\n got %q\nwant %q", c.name, got, c.want)
		}
	}
}
