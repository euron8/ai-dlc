package round

import (
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// convScene is one series on disk: passes named x-adversarial-p<N>, their records, a transcript directory.
type convScene struct {
	t    *testing.T
	w    base.World
	c    *basetest.Control
	dir  string // the sprint directory
	talk string // the transcript directory; made by says
}

const convSceneWords = "go with the second option please"

// convSceneSha is a made-up sha256: one hex digit repeated.
func convSceneSha(d string) string { return strings.Repeat(d, 64) }

func convSceneNew(t *testing.T, opts ...basetest.Option) *convScene {
	t.Helper()
	w, c := basetest.World(t, opts...)
	return convSceneOver(t, w, c)
}

// convSceneNewToChange is convSceneNew for a test that then commits to the project.
func convSceneNewToChange(t *testing.T, why basetest.WhyChange, opts ...basetest.Option) *convScene {
	t.Helper()
	w, c := basetest.WorldToChange(t, why, opts...)
	return convSceneOver(t, w, c)
}

// convSceneOver is the scene in a project that is there.
func convSceneOver(t *testing.T, w base.World, c *basetest.Control) *convScene {
	t.Helper()
	s := &convScene{t: t, w: w, c: c, dir: w.Root + "/" + record.OutputName + "/planning-artifacts/s7", talk: t.TempDir()}
	c.SetEnv("TZ", "UTC")
	c.SetEnv("HOME", t.TempDir())
	at, err := record.StatefileOriginPath(w)
	if err != nil {
		t.Fatal(err)
	}
	s.put(at, convSceneDeclaration(t))
	return s
}

// convSceneDeclaration is the harness-origin declaration this tree ships.
func convSceneDeclaration(t *testing.T) string { return convSceneSchema(t, "harness-origin.json") }

// convSceneSchema is a file of core/schemas as this tree ships it.
func convSceneSchema(t *testing.T, name string) string {
	t.Helper()
	d, err := os.Getwd()
	for ; err == nil; d = filepath.Dir(d) {
		for _, rel := range []string{"core/schemas", ".claude" + "/schemas"} {
			if b, e := os.ReadFile(filepath.Join(d, rel, name)); e == nil {
				return string(b)
			}
		}
		if filepath.Dir(d) == d {
			break
		}
	}
	t.Fatal("no " + name + " above the test")
	return ""
}

func (s *convScene) put(path, text string) {
	s.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		s.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *convScene) passAt(n int) string { return fmt.Sprintf("%s/x-adversarial-p%d.md", s.dir, n) }
func (s *convScene) recAt(n int) string  { return fmt.Sprintf("%s/x-resolution-p%d.md", s.dir, n) }

// pass writes pass n, invoked at hour n; sha is one hex digit, "" for a pass that names none.
func (s *convScene) pass(n int, verdict string, crit, major int, sha string, more ...string) {
	s.t.Helper()
	lines := []string{"verdict: " + verdict, fmt.Sprintf("findings_critical: %d", crit), fmt.Sprintf("findings_major: %d", major),
		fmt.Sprintf("invoked_at: 2026-05-01T%02d:00:00Z", n)}
	if sha != "" {
		lines = append(lines, "artifact_sha: "+convSceneSha(sha))
	}
	s.put(s.passAt(n), string(convCoreBlock(append(lines, more...)...)))
}

// convSceneRecord is a sound record of a kind for pass n, from one sha to another; a line in more replaces the
// field it names.
func convSceneRecord(kind string, n int, from, to string, more ...string) string {
	fields := []string{
		fmt.Sprintf("resolves: x-adversarial-p%d.md", n), "resolution: " + kind,
		"artifact_sha_before: " + convSceneSha(from), "artifact_sha_after: " + convSceneSha(to),
		"artifact_bytes_before: 900", "artifact_bytes_after: 800", "scope_delta: the export path is gone",
		fmt.Sprintf("operator_authorization: 2026-05-01T%02d:30:00Z | \"%s\"", n, convSceneWords),
		"options_presented: 3", "recommended_option: B",
	}
	for _, m := range more {
		key := m[:strings.Index(m, ":")+1]
		found := false
		for i, f := range fields {
			if strings.HasPrefix(f, key) {
				fields[i], found = m, true
			}
		}
		if !found {
			fields = append(fields, m)
		}
	}
	return "<!-- " + convRecordOpen + "\n" + strings.Join(fields, "\n") + "\n" + convRecordClose + " -->\n"
}

func (s *convScene) rec(kind string, n int, from, to string, more ...string) {
	s.t.Helper()
	s.put(s.recAt(n), convSceneRecord(kind, n, from, to, more...))
}

// cut writes a cut for pass n, reviewed at one made-up sha, that was made: the record names the artifact as it is on disk.
func (s *convScene) cut(n int, from string, more ...string) {
	s.t.Helper()
	const left = "what is left of the plan\n"
	s.put(s.w.Root+"/docs/plan.md", left)
	s.rec("CUT_SCOPE", n, from, "", append([]string{"artifact: docs/plan.md", "artifact_sha_after: " + convSha([]byte(left))}, more...)...)
}

type convSceneJSON map[string]any

// typed is an operator message at a time.
func convSceneTyped(at, text string) convSceneJSON {
	return convSceneJSON{"type": "user", "timestamp": at, "message": convSceneJSON{"role": "user", "content": text}}
}

// says writes the transcript directory's one member.
func (s *convScene) says(lines ...convSceneJSON) {
	s.t.Helper()
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	for _, l := range lines {
		if err := enc.Encode(l); err != nil {
			s.t.Fatal(err)
		}
	}
	s.put(s.talk+"/one.jsonl", b.String())
}

// approves is a transcript in which the operator answered pass n half an hour after it.
func (s *convScene) approves(ns ...int) {
	s.t.Helper()
	var lines []convSceneJSON
	for _, n := range ns {
		lines = append(lines, convSceneTyped(fmt.Sprintf("2026-05-01T%02d:30:10Z", n), "OK, "+convSceneWords+"."))
	}
	s.says(lines...)
}

func (s *convScene) args() []string {
	return []string{"--series", s.dir + "/x-adversarial-", "--transcript-dir", s.talk}
}

func (s *convScene) state() base.Result { return ConvergeState(s.w, s.args()) }

// want runs the state verb and holds its answer to a state, "" for no state.
func (s *convScene) want(name, state string) base.Result {
	s.t.Helper()
	r := s.state()
	exit := 0
	if state == "" || ConvStateIsStop(state) {
		exit = 1
	}
	if r.Values[ConvValueState] != state || r.Exit != exit {
		s.t.Errorf("%s: state %q exit %d, want %q exit %d\n%+v\n%s", name, r.Values[ConvValueState], r.Exit, state, exit, r, s.c.Stderr())
	}
	return r
}

// gate judges the series as the gate's verb does, up to its own arms.
func (s *convScene) gate() *convRun {
	s.t.Helper()
	r := convTestOpen(s.t, s.w, convModeFull, s.args()...)
	if res := r.convJudgeSeries(); res != nil {
		s.t.Fatalf("the gate ended early: %+v\n%s", *res, s.c.Stderr())
	}
	return r
}

// arms lists the arms of a run's findings, in order.
func convSceneArms(fs []base.Finding) string {
	var out []string
	for _, f := range fs {
		out = append(out, strings.TrimPrefix(f.Rule, "converge-"))
	}
	return strings.Join(out, " ")
}

// tree is every file below the World's root with its bytes and its time.
func (s *convScene) tree() string {
	s.t.Helper()
	var b strings.Builder
	err := filepath.WalkDir(s.w.Root, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		st, err := d.Info()
		if err != nil {
			return err
		}
		data, err := os.ReadFile(p)
		fmt.Fprintf(&b, "%s %s %s\n", p, st.ModTime(), convSha(data))
		return err
	})
	if err != nil {
		s.t.Fatal(err)
	}
	return b.String()
}

// rulebook commits the installed rulebook with the cap's sentence at a time.
func (s *convScene) rulebook(at string) {
	s.t.Helper()
	convTestWrite(s.t, s.w, s.w.Root+"/"+convEraRulebook, "rule: "+ConvEraToken+" caps.\n")
	convTestGit(s.t, s.w, s.w.Root, at, "add", "-f", convEraRulebook)
	convTestGit(s.t, s.w, s.w.Root, at, "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "the rule")
}
