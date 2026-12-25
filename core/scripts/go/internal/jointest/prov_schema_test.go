package jointest

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/prov"
)

// The provenance verbs are tested in their own package on a schema written in the test code, because a
// test is not re-run for a file outside the module. This join runs them on the schema that ships: it is
// loaded through the loader, and for every profile a story is stamped under, a pass is made from the
// schema's own fields and then stamped, checked and scanned. It reads the schema where this tree keeps it,
// in either layout.

// provRealSchema finds the shipped schema above the module, with the directory it sits in from the root.
func provRealSchema(t *testing.T) (data []byte, sub string) {
	t.Helper()
	dist, inst := filepath.Join("core", "schemas"), filepath.Join(".claude", "schemas")
	for d := moduleRoot(t); d != filepath.Dir(d); d = filepath.Dir(d) {
		for _, s := range []string{dist, inst} {
			if b, err := os.ReadFile(filepath.Join(d, s, prov.SchemaFile)); err == nil {
				return b, s
			}
		}
	}
	t.Skipf("SKIP schema-absent: no %s under %s or %s above the module", prov.SchemaFile, dist, inst)
	return nil, ""
}

func provPut(t *testing.T, root, rel, content string) {
	t.Helper()
	p := filepath.Join(root, rel)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// provValue is a value the schema accepts for one field of a block that cites the given skill.
func provValue(t *testing.T, s prov.Schema, f prov.Field, skill string) string {
	t.Helper()
	switch {
	case f.Name == "skill":
		return skill
	case f.Name == "lens":
		return s.LensPins[skill]
	case f.Name == "verdict":
		return "EXIT_CONDITION_MET"
	case f.Name == "mode":
		return "subagent"
	}
	for _, v := range []string{"0", "2030-01-02T03:04:05Z", "toolu_join0123456789", "transcript.jsonl@abcdef1", strings.Repeat("a", 64), "steps/a-step.md"} {
		if f.Pattern == "" || s.Patterns[f.Pattern].MatchString(v) {
			return v
		}
	}
	t.Fatalf("the join has no value for field %s (pattern %s)", f.Name, f.Pattern)
	return ""
}

// provBlock is an envelope with the named fields, in the given order.
func provBlock(t *testing.T, s prov.Schema, names []string, skill string, set map[string]string) string {
	t.Helper()
	lines := []string{s.Open}
	for _, n := range names {
		f, ok := s.Field(n)
		if !ok {
			t.Fatalf("a profile names the field %s, which the schema does not define", n)
		}
		v, given := set[n]
		if !given {
			v = provValue(t, s, f, skill)
		}
		if v != "" {
			lines = append(lines, n+": "+v)
		}
	}
	return strings.Join(append(lines, s.Close), "\n")
}

func TestProvenanceVerbsOnTheShippedSchema(t *testing.T) {
	data, sub := provRealSchema(t)
	var opts []basetest.Option
	if strings.HasPrefix(sub, ".claude") {
		opts = append(opts, basetest.Installed())
	}
	w, c := basetest.World(t, opts...)
	provPut(t, w.Root, filepath.Join(sub, prov.SchemaFile), string(data))
	s, err := prov.LoadSchema(w)
	if err != nil {
		t.Fatalf("the shipped schema does not load: %v", err)
	}
	if got, _ := prov.SchemaPath(w); got != s.Path || !strings.HasSuffix(got, filepath.Join(sub, prov.SchemaFile)) {
		t.Fatalf("the loader read %q, the path question says %q", s.Path, got)
	}
	profiles := s.StampProfiles()
	if len(profiles) == 0 {
		t.Fatal("the shipped schema has no profile a story is stamped under")
	}
	if !prov.AcceptsAtPair(s) {
		t.Error("the shipped schema refuses a list of <stem>@<sha> pairs")
	}
	exit := func(name string, r base.Result, want int) {
		t.Helper()
		if r.Exit != want {
			t.Errorf("%s: exit %d, want %d; findings %v; stderr %s", name, r.Exit, want, r.Findings, c.Stderr())
		}
	}
	const body = "# A story\n\nAs a reader I want the block to hold.\n"

	for i, name := range profiles {
		p := s.Profiles[name]
		dir := filepath.Join("work", name)
		story, pass := filepath.Join(dir, "story.md"), filepath.Join(dir, "pass-p1.md")
		oneShot := true
		for _, f := range p.BatchInvariant {
			oneShot = oneShot && f != "verdict"
		}
		fields := append([]string(nil), p.BatchInvariant...)
		set := map[string]string{}
		if oneShot {
			fields, set["artifact"] = append(fields, "artifact"), story
		}
		provPut(t, w.Root, story, body)
		provPut(t, w.Root, pass, "# Pass\n\n"+provBlock(t, s, fields, p.PinSkill, set)+"\n")
		stamp := []string{"--terminal", pass, "--profile", name, story}

		exit(name+": check before the stamp", prov.Stamp(w, append([]string{"--check"}, stamp...)), 1)
		exit(name+": stamp", prov.Stamp(w, stamp), 0)
		got, err := os.ReadFile(filepath.Join(w.Root, story))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.HasPrefix(string(got), body+"\n"+s.Open+"\n") || !strings.Contains(string(got), "\nartifact_sha: "+prov.BodySha(s, body)+"\n") {
			t.Errorf("%s: the stamped story:\n%s", name, got)
		}
		exit(name+": stamp --check", prov.Stamp(w, append([]string{"--check"}, stamp...)), 0)
		exit(name+": check with the pin", prov.Check(w, []string{story, "--require-skill", p.PinSkill}), 0)
		exit(name+": the pass itself", prov.Check(w, []string{pass, "--require-skill", p.PinSkill}), 0)
		exit(name+": strays", prov.Strays(w, nil), 0)

		// Each verb can say no on this schema: an edited story drifts, a block run solo is refused, and
		// the other stamp profile's pin is not met.
		edited := strings.Replace(string(got), "mode: subagent", "mode: solo", 1)
		if edited == string(got) {
			t.Fatalf("%s: the stamped block has no mode line to edit", name)
		}
		provPut(t, w.Root, story, edited)
		exit(name+": an edited story drifts", prov.Stamp(w, append([]string{"--check"}, stamp...)), 1)
		exit(name+": a solo block is refused", prov.Check(w, []string{story, "--require-skill", p.PinSkill}), 1)
		provPut(t, w.Root, story, string(got))
		if other := s.Profiles[profiles[(i+1)%len(profiles)]].PinSkill; other != p.PinSkill {
			exit(name+": the other profile's pin", prov.Check(w, []string{story, "--require-skill", other}), 1)
		}
	}

	// The stray scan on the shipped homes and party-mode skills.
	if len(s.Stray.Skills) == 0 || len(s.Stray.Homes) == 0 {
		t.Fatal("the shipped schema names no party-mode skill or no home")
	}
	retro, ok := s.Profiles["retro-party-mode"]
	if !ok {
		t.Fatal("the shipped schema has no retro-party-mode profile")
	}
	party := "# Talk\n\n" + provBlock(t, s, retro.Fields, s.Stray.Skills[0], nil) + "\n"
	home := ""
	for _, h := range s.Stray.Homes {
		if dir, tree := strings.CutSuffix(h, "/**"); tree && strings.Contains(dir, "retro") {
			home = dir
		}
	}
	if home == "" {
		t.Fatalf("no retro home among the shipped homes %v", s.Stray.Homes)
	}
	retroDoc := filepath.Join(home, "s1", "retro.md")
	provPut(t, w.Root, retroDoc, party)
	exit("a party-mode block in a home", prov.Strays(w, nil), 0)
	exit("the retro passes the check", prov.Check(w, []string{retroDoc}), 0)
	provPut(t, w.Root, filepath.Join("work", "talk.md"), party)
	r := prov.Strays(w, nil)
	exit("a party-mode block outside every home", r, 1)
	if len(r.Findings) != 1 || r.Findings[0].Rule != prov.RuleStray || r.Findings[0].Path != "work/talk.md" {
		t.Errorf("the stray finding: %+v", r.Findings)
	}
}
