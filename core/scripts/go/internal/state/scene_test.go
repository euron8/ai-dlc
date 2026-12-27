package state

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// scene is a project under test. Every path under the state directory is made from its parts.
type scene struct {
	t *testing.T
	w base.World
	c *basetest.Control
}

var (
	scenePlanning = record.OutputName + "/planning-artifacts"
	sceneImpl     = record.OutputName + "/implementation-artifacts"
)

func sceneNew(t *testing.T, opts ...basetest.Option) *scene {
	t.Helper()
	roots := lookTaskRoots // no test looks through what this machine keeps there
	lookTaskRoots = []string{t.TempDir()}
	t.Cleanup(func() { lookTaskRoots = roots })
	w, c := basetest.World(t, opts...)
	return &scene{t, w, c}
}

func (s *scene) abs(path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return s.w.Root + "/" + path
}

func (s *scene) put(path, text string) string {
	s.t.Helper()
	p := s.abs(path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
	return p
}

func (s *scene) link(to, path string) {
	s.t.Helper()
	p := s.abs(path)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.Symlink(to, p); err != nil {
		s.t.Fatal(err)
	}
}

// at sets when a file was last written, in minutes after the World's start.
func (s *scene) at(path string, minutes int) {
	s.t.Helper()
	when := basetest.Start.Add(time.Duration(minutes) * time.Minute)
	if err := os.Chtimes(s.abs(path), when, when); err != nil {
		s.t.Fatal(err)
	}
}

func (s *scene) git(args ...string) string {
	s.t.Helper()
	argv := append([]string{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "-c", "commit.gpgsign=false"}, args...)
	out := base.Git(s.w, s.w.Root, argv...)
	if out.Err != nil || out.Exit != 0 {
		s.t.Fatalf("git %q: exit %d %v %s", args, out.Exit, out.Err, out.Stderr)
	}
	return strings.TrimSpace(string(out.Stdout))
}

func (s *scene) commit() string {
	s.t.Helper()
	s.git("add", "-A")
	s.git("commit", "-q", "--allow-empty", "-m", "a commit")
	return s.git("rev-parse", "HEAD")
}

// run calls a verb and holds it to its exit. It gives what the call printed.
func (s *scene) run(exit int, verb string, args ...string) (out string, res base.Result) {
	s.t.Helper()
	res = base.Call(s.w, verb, args...)
	if res.Exit != exit {
		s.t.Fatalf("%s %q: exit %d, want %d\n%s%s", verb, args, res.Exit, exit, res.Printed, res.PrintedErr)
	}
	return string(res.Printed), res
}

// has holds an output to whole lines, in order; a line that ends in … need only begin so.
func (s *scene) has(out string, lines ...string) {
	s.t.Helper()
	at, got := 0, strings.Split(out, "\n")
	for _, want := range lines {
		head, open := strings.CutSuffix(want, "…")
		i := slices.IndexFunc(got[at:], func(l string) bool { return l == want || open && strings.HasPrefix(l, head) })
		if i < 0 {
			s.t.Errorf("no line %q after line %d of:\n%s", want, at, out)
			return
		}
		at += i + 1
	}
}

func (s *scene) hasNot(out string, texts ...string) {
	s.t.Helper()
	for _, text := range texts {
		if strings.Contains(out, text) {
			s.t.Errorf("%q stands in:\n%s", text, out)
		}
	}
}

// tree is every file of the project and git's index: its bytes, its mode and when it was written.
func (s *scene) tree() map[string]string {
	s.t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(s.w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		i, err := d.Info()
		if err != nil {
			return err
		}
		if strings.Contains(p, "/.git/") && !strings.HasSuffix(p, "/.git/index") {
			return nil
		}
		text := i.Mode().String()
		if i.Mode().IsRegular() {
			data, err := os.ReadFile(p)
			if err != nil {
				return err
			}
			text += i.ModTime().String() + string(data)
		}
		out[p] = text
		return nil
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return out
}

// quiet runs f and holds it to leaving the project as it was.
func (s *scene) quiet(f func()) {
	s.t.Helper()
	was := s.tree()
	f()
	now := s.tree()
	for p := range now {
		if was[p] != now[p] {
			s.t.Errorf("%s changed", p)
		}
	}
	if len(was) != len(now) {
		s.t.Errorf("%d files, %d before", len(now), len(was))
	}
}

func sceneJSON(t *testing.T, rows []map[string]any) (out string) {
	t.Helper()
	for _, r := range rows {
		line, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		out += string(line) + "\n"
	}
	return out
}

// mergeReady is a project whose sprint 9 has a pass of two stories to merge, with the harness's records of it.
// It gives the shard directory from the root.
func mergeReady(t *testing.T, opts ...basetest.Option) (s *scene, dir string) {
	t.Helper()
	s = sceneNew(t, append([]basetest.Option{basetest.Installed()}, opts...)...)
	schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
	s.put(schema, sceneSchema(t))
	const wrote = "2030-01-02T03:05:00Z"
	dir = scenePlanning + "/s9/shards/stories-p1"
	open, end := "SKILL_INVOCATION_"+"PROVENANCE v1", "SKILL_INVOCATION_"+"PROVENANCE_END"
	var writes, spawns, probes []map[string]any
	for i, key := range []string{"1", "2", "cross"} {
		sha, cited := "-", "1, 2"
		if key != "cross" {
			text := "# Story " + key + "\n\n" + strings.Repeat("a line of story "+key+" that says what it says\n", 40)
			s.put(fmt.Sprintf("%s/s9/stories/S%s.md", scenePlanning, key), text)
			sha, cited = seal.Sha([]byte(text)), key
		}
		text := strings.Join([]string{"# Shard " + key, "<!-- " + open, "skill: bmad-review", "invoked_at: 2030-01-02T03:04:05Z", "mode: sharded",
			"lead_role: lead", "artifact: stories", "artifact_sha: " + sha, "findings_critical: 0", "findings_major: 1",
			"findings_major_underived: 0", "findings_minor: 1", "verdict: EXIT_CONDITION_NOT_MET", end + " -->", "", "## Findings", "",
			"### F-1 \u2014 MAJOR \u2014 a broken promise in " + key, "stories: " + cited, "body of the finding", "",
			"### F-2 \u2014 MINOR \u2014 a small matter", "stories: " + cited, "", "## Notes", "text"}, "\n") + "\n"
		path := dir + "/" + key + ".md"
		s.put(path, text)
		s.at(path, 1)
		agent, id := fmt.Sprintf("a%016d", i+1), fmt.Sprintf("toolu_%024d", i+1)
		row := map[string]any{"ts": wrote, "path": path, "agent_id": agent, "root": s.w.Root, "tool": "Write"}
		write := map[string]any{"kind": record.ArtifactKindWrite, "transcript_path": s.w.Root + "/t/sess.jsonl"}
		sealed := map[string]any{"kind": record.ArtifactKindSeal, "actor": seal.ActorAgent, "sha256": seal.Sha([]byte(text))}
		for k, v := range row {
			write[k], sealed[k] = v, v
		}
		writes = append(writes, write, sealed)
		spawns = append(spawns, map[string]any{"ts": "2030-01-02T03:04:00Z", "role": "adversary", "tool_use_id": id, "invoked_bound": true})
		probes = append(probes, map[string]any{"ts": wrote, "agent_id": agent, "tool_use_id": id})
		s.put("t/sess/subagents/agent-"+agent+".meta.json", `{"toolUseId":"`+id+`","agentType":"adversary"}`)
	}
	s.put(scenePlanning+"/.artifact-writes.jsonl", sceneJSON(t, writes))
	s.put(record.OutputName+"/spawn-ledger.jsonl", sceneJSON(t, spawns))
	s.put(record.OutputName+"/subagent-context.jsonl", sceneJSON(t, probes))
	return s, dir
}

// sceneProgram is the program as a printed command names it.
const sceneProgram = "scripts/ai-dlc/go/" + lookProgram

const scenePart = "### F-1 MAJOR the heading\n- disposition: repaired\n- edit: tree/a.md\n- derivation: none\n\n" +
	"- artifact: tree/a.md\n- advisor: called\n- derivations: replayed 1\n"

// joinReady is a project whose sprint 7 has a repair round of one part to join. It gives the round's directory
// from the root and the join's arguments.
func joinReady(t *testing.T, part string, opts ...basetest.Option) (s *scene, dir string, args []string) {
	t.Helper()
	s = sceneNew(t, opts...)
	dir = scenePlanning + "/s7/shards/stories-repair-p1"
	s.put(dir+"/1.md", part)
	at := s.w.Now().UTC()
	stamp := func(back time.Duration) string { return at.Add(-back).Format("2006-01-02T15:04:05Z") }
	err := record.ArtifactWriteAppend(s.w, record.ArtifactWrite{TS: stamp(30 * time.Minute), Path: scenePlanning + "/s7/tree/a.md", AgentID: "a1", Tool: "Write"})
	if err != nil {
		t.Fatal(err)
	}
	return s, dir, []string{"--sprint", "7", "--artifact", "stories", "--pass", "1", "--artifact-path", scenePlanning + "/s7",
		"--since", stamp(time.Hour), "--until", stamp(time.Minute)}
}

// snapshotWith is a snapshot with these lines under Open Items.
func snapshotWith(items ...string) string {
	return "# Pipeline Snapshot\n\n## Pipeline Position\n\n- **Current step:** x\n\n## Open Items\n\n" + strings.Join(items, "\n") +
		"\n\n## Recent Activity\n\n- 2030-01-01T00:00:00Z something\n"
}
