package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

var artifactSeal = ArtifactSeal{TS: spawnTS, Path: "planning/a.md", Actor: "agent", AgentID: "a1", Session: "s1",
	Tool: "Write", ToolUseID: "toolu_1", TranscriptPath: "/t.jsonl", Root: "/r", SHA256: "aa"}

const artifactSealPinned = `{"v":1,"kind":"content-seal","ts":"2030-01-02T03:04:05Z","path":"planning/a.md","actor":"agent","agent_id":"a1","session":"s1","tool":"Write","tool_use_id":"toolu_1","transcript_path":"/t.jsonl","root":"/r","sha256":"aa"}` + "\n"

var artifactWrite = ArtifactWrite{TS: spawnTS, Path: "planning/a.md", AgentID: "a1", Session: "s1", Tool: "Edit",
	ToolUseID: "toolu_1", TranscriptPath: "/t.jsonl", AgentTranscript: true, Root: "/r"}

const artifactWritePinned = `{"v":1,"kind":"artifact-write","ts":"2030-01-02T03:04:05Z","path":"planning/a.md","agent_id":"a1","session":"s1","tool":"Edit","tool_use_id":"toolu_1","transcript_path":"/t.jsonl","agent_transcript":true,"root":"/r"}` + "\n"

func TestArtifactEncode(t *testing.T) {
	if got := string(ArtifactSealEncode(artifactSeal)); got != artifactSealPinned {
		t.Errorf("a seal:\n%s", got)
	}
	body := artifactSeal
	body.BodySHA = "bb"
	if got, want := string(ArtifactSealEncode(body)), strings.Replace(artifactSealPinned, `"sha256":"aa"`, `"sha256":"aa","body_sha":"bb"`, 1); got != want {
		t.Errorf("a review shard's seal:\n%s", got)
	}
	if got := string(ArtifactWriteEncode(artifactWrite)); got != artifactWritePinned {
		t.Errorf("a write:\n%s", got)
	}
}

func TestArtifactWrites(t *testing.T) {
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, _ := basetest.World(t, opts...)
		path := ArtifactLedgerPath(w)
		if path != w.Root+"/_bmad-output/planning-artifacts/.artifact-writes.jsonl" {
			t.Error(path)
		}
		if got := ArtifactWrites(w); got.Answer != ArtifactAbsent || got.Rows != nil || got.Err != nil {
			t.Errorf("no file: %+v", got)
		}
		body := artifactSeal
		body.BodySHA, body.TS = "bb", ""
		if err := ArtifactSealAppend(w, body); err != nil {
			t.Fatal(err)
		}
		if err := ArtifactWriteAppend(w, artifactWrite); err != nil {
			t.Fatal(err)
		}
		got := ArtifactWrites(w)
		body.TS = spawnTS // the test clock's start
		if got.Answer != ArtifactOK || got.Skipped != 0 || len(got.Rows) != 2 ||
			got.Rows[0].Kind != ArtifactKindSeal || got.Rows[0].Seal != body || got.Rows[0].Line != 1 ||
			got.Rows[1].Kind != ArtifactKindWrite || got.Rows[1].Write != artifactWrite || got.Rows[1].Line != 2 {
			t.Fatalf("%+v", got)
		}
		if r := got.Rows[1]; r.Path() != artifactWrite.Path || r.Root() != "/r" || r.TS() != spawnTS || r.AgentID() != "a1" {
			t.Errorf("%+v", r)
		}
		transcriptWrite(t, path, artifactSealPinned+"{torn\n"+artifactWritePinned)
		if got := ArtifactWrites(w); got.Answer != ArtifactUnparseable || got.Skipped != 1 || len(got.Rows) != 2 || got.Rows[1].Line != 3 {
			t.Errorf("a bad line: %+v", got)
		}
		transcriptWrite(t, path, "")
		if got := ArtifactWrites(w); got.Answer != ArtifactOK || got.Rows != nil {
			t.Errorf("an empty file: %+v", got)
		}
		transcriptUnreadable(t, path)
		if got := ArtifactWrites(w); got.Answer != ArtifactUnreadable || got.Err == nil {
			t.Errorf("an unreadable file: %+v", got)
		}
	}
}

func TestArtifactLatest(t *testing.T) {
	seal := func(path, root, sha string) string {
		return string(ArtifactSealEncode(ArtifactSeal{Path: path, Root: root, SHA256: sha}))
	}
	rows, skipped, answer := ArtifactParse([]byte(seal("a", "/r", "1") + seal("b", "/r", "2") + seal("a", "/r", "3") +
		seal("a", "/other", "4") + string(ArtifactWriteEncode(ArtifactWrite{Path: "a", Root: "/r"})) +
		`{"kind":"content-seal","path":"c","sha256":"5"}` + "\n" + `{"kind":"other","path":"a"}` + "\n"))
	if len(rows) != 7 || skipped != 0 || answer != ArtifactOK {
		t.Fatalf("%d rows, %d, %v", len(rows), skipped, answer)
	}
	got := ArtifactLatest(rows, ArtifactKindSeal, "/r")
	if len(got) != 3 || got["a"].Seal.SHA256 != "3" || got["b"].Seal.SHA256 != "2" || got["c"].Seal.SHA256 != "5" {
		t.Errorf("one tree's seals: %+v", got)
	}
	if got := ArtifactLatest(rows, ArtifactKindSeal, ""); got["a"].Seal.SHA256 != "4" {
		t.Errorf("every tree's seals: %+v", got)
	}
	if got := ArtifactLatest(rows, ArtifactKindWrite, "/r"); len(got) != 1 || got["a"].Line != 5 {
		t.Errorf("the writes: %+v", got)
	}
}
