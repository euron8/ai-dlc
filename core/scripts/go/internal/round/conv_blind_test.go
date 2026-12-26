package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// A file beside a stopped series that cannot be looked at or read hides no stop: the state verb and the hooks answer
// it, and say what was not read. Where no stop stands without the file, the rule could not run.
func TestConvBlindStop(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("every file can be read")
	}
	link := func(to string) func(string) error { return func(at string) error { return os.Symlink(to, at) } }
	shut := func(at string) error { return os.WriteFile(at, []byte("x\n"), 0) }
	for name, c := range map[string]struct {
		at         func(s *convScene) string
		put        func(at string) error
		there      bool // it is read as a file that is there, or may be
		stop, open string
	}{
		"a pass, a link to itself":               {func(s *convScene) string { return s.passAt(9) }, link("x-adversarial-p9.md"), false, ConvStateDivergent, ConvStateContinue},
		"a pass, a link into a shut directory":   {func(s *convScene) string { return s.passAt(9) }, link("shut/x"), true, ConvStateDivergent, ""},
		"a pass that cannot be read":             {func(s *convScene) string { return s.passAt(9) }, shut, true, "", ""},
		"a record, a link to itself":             {func(s *convScene) string { return s.dir + "/x-resolution-p2.md" }, link("x-resolution-p2.md"), false, ConvStateDivergent, ConvStateContinue},
		"a record, a link into a shut directory": {func(s *convScene) string { return s.dir + "/x-resolution-p2.md" }, link("shut/x"), true, ConvStateDivergent, ""},
		"a record that cannot be read":           {func(s *convScene) string { return s.dir + "/x-resolution-p7.md" }, shut, true, ConvStateDivergent, ""},
		"a ledger, a link to itself":             {func(s *convScene) string { return convLedger(s.w.Root + "/" + record.OutputName) }, link(".artifact-writes.jsonl"), false, ConvStateDivergent, ConvStateContinue},
		"a ledger that cannot be read":           {func(s *convScene) string { return convLedger(s.w.Root + "/" + record.OutputName) }, shut, true, ConvStateDivergent, ""},
		"a ledger with a damaged line":           {func(s *convScene) string { return convLedger(s.w.Root + "/" + record.OutputName) }, func(at string) error { return os.WriteFile(at, []byte("{/x-adversarial-p2.md\n"), 0o644) }, true, ConvStateDivergent, ""},
	} {
		for verdict, want := range map[string]string{convVerdictDivergent: c.stop, convVerdictNotMet: c.open} {
			s := convSceneNew(t)
			s.pass(1, convVerdictNotMet, 1, 0, "a")
			s.pass(2, verdict, 1, 0, "b")
			if err := os.Mkdir(s.dir+"/shut", 0o600); err != nil {
				t.Fatal(err)
			}
			at := c.at(s)
			if err := c.put(at); err != nil {
				t.Fatal(err)
			}
			for verb, run := range map[string]func(base.World, []string) base.Result{"state": ConvergeState, "hook": ConvHookState} {
				said := len(s.c.Stdout())
				r := run(s.w, s.args())
				out := s.c.Stdout()[said:]
				if r.Values[ConvValueState] != want || (r.Exit == 2) != (want == "") || strings.Count(out, "\n") != map[bool]int{true: 0, false: 1}[want == ""] {
					t.Errorf("%s, %s, %s: %+v %q, want %q", name, verdict, verb, r, out, want)
				}
				if named := strings.Contains(r.Values[ConvValueUnjudged], "READ\t"+convWhyUnreadable); named != (c.there && want != "") {
					t.Errorf("%s, %s, %s: named %v: %+v", name, verdict, verb, named, r)
				}
			}
			if g := s.full(); c.there && g.Exit != 2 || g.Exit == 0 {
				t.Errorf("%s, %s, gate: %+v", name, verdict, g)
			}
		}
	}
}

// A git that fails, and a release ceiling that is no number, hide no stop that stands without them.
func TestConvBlindNoFile(t *testing.T) {
	basetest.Beside(t)
	for verdict, want := range map[string]string{convVerdictDivergent: ConvStateDivergent, convVerdictNotMet: ""} {
		capped := convOr(want, ConvStateCapped)
		s := convSceneNew(t)
		for n := 1; n <= 3; n++ {
			s.pass(n, convVerdictNotMet, 1, 0, "a")
		}
		s.pass(4, verdict, 1, 0, "b")
		s.rulebook("2026-05-01T00:30:00Z")
		w := s.w
		w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
		if r := ConvergeState(w, s.args()); r.Values[ConvValueState] != capped || r.Exit != 1 {
			t.Errorf("git, %s: %+v", verdict, r)
		}
		few := convSceneNew(t)
		few.pass(1, convVerdictNotMet, 1, 0, "a")
		few.pass(2, verdict, 1, 0, "b")
		env := few.w.Env
		w = few.w
		w.Env = func(k string) string {
			if k == ConvReleaseCeilingEnv {
				return "many"
			}
			return env(k)
		}
		if r := ConvergeState(w, few.args()); r.Values[ConvValueState] != want || (r.Exit == 2) != (want == "") {
			t.Errorf("ceiling, %s: %+v", verdict, r)
		}
	}
}

// A git that fails gives a merged pass whose ledger row records other bytes none of its discounts back.
func TestConvBlindDiffers(t *testing.T) {
	basetest.Beside(t)
	s := convLedgerScene(t, 3, false)
	s.want("git answers", ConvStateStalled)
	w := s.w
	w.Run = func(base.Cmd) base.Out { return base.Out{Exit: 128} }
	convTestWrite(t, s.w, s.w.Root+"/.git/HEAD", "")
	if r := ConvergeState(w, s.args()); r.Values[ConvValueState] != ConvStateStalled || !strings.Contains(r.Values[ConvValueUnjudged], "READ\t"+convWhyUnreadable) {
		t.Errorf("%+v", r)
	}
}

// Each look the state verb makes at a stopped series, and its git, is refused for good, one at a time. The stop
// stands, but where a pass or the list of them cannot be read.
func TestConvBlindEach(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.approves(1)
	span := "the export path writes a second copy of every row it reads"
	old, art := "# plan\n"+span+"\n", s.w.Root+"/docs/plan.md"
	s.put(art, old)
	s.pass(1, convVerdictDivergent, 1, 0, "", "artifact: docs/plan.md", "artifact_sha: "+convSha([]byte(old)))
	for _, f := range []string{art, s.passAt(1)} {
		convTestGit(t, s.w, s.w.Root, "", "add", "-f", f)
	}
	convTestGit(t, s.w, s.w.Root, "", "-c", "maintenance.auto=false", "-c", "gc.auto=0", "commit", "-q", "-m", "old")
	wrote, _ := os.ReadFile(s.passAt(1))
	if _, err := seal.Record(s.w, s.w.Root+"/"+record.OutputName, mergeAdvOutProgram, seal.Sha(wrote), s.passAt(1)); err != nil {
		t.Fatal(err)
	}
	s.put(s.passAt(1), string(wrote)+"more\n")
	s.put(art, "# plan\n")
	now := "artifact_sha: " + convSha([]byte("# plan\n"))
	s.rec("CUT_SCOPE", 1, "a", "b", "artifact: docs/plan.md", "artifact_sha_before: "+convSha([]byte(old)), "artifact_sha_after: "+convSha([]byte("# plan\n")), "artifact_bytes_before: 10", "artifact_bytes_after: 20",
		"scope_delta: cut \""+span+"\"")
	s.pass(2, convVerdictNotMet, 1, 0, "", now, "resolves_divergence: x-resolution-p1.md")
	s.want("the cut shown by history", ConvStateContinue)
	s.pass(3, convVerdictNotMet, 1, 0, "", now)
	s.pass(4, convVerdictDivergent, 1, 0, "", now)
	s.rulebook("2026-05-01T00:30:00Z")
	s.want("stopped", ConvStateDivergent)

	disk, run := s.w.FS, convMemoRun(s.w.Run)
	ask := func(refuse, git string) (base.Result, map[string]bool, map[string]bool) {
		w, gits := s.w, map[string]bool{}
		files := convUnreadFS{disk, refuse, map[string]bool{}}
		w.FS = files
		w.Run = func(c base.Cmd) base.Out {
			line := strings.Join(c.Argv, " ")
			if gits[line] = true; line == git {
				return base.Out{Exit: 128}
			}
			return run(c)
		}
		return ConvergeState(w, s.args()), files.seen, gits
	}
	_, looks, gits := ask("", "")
	if len(looks) < 20 || len(gits) < 5 {
		t.Fatalf("%d looks, %d git commands", len(looks), len(gits))
	}
	passes := map[string]bool{"readdir " + s.dir + "/": true}
	for n := 1; n <= 4; n++ {
		passes["read "+s.passAt(n)] = true
	}
	for look := range looks {
		r, _, _ := ask(look, "")
		if look == "stat "+s.passAt(4) && r.Values[ConvValueState] == ConvStateCapped {
			continue // as when that pass is gone
		}
		if lost := r.Values[ConvValueState] != ConvStateDivergent; lost != passes[look] || lost && r.Exit != 2 {
			t.Errorf("%s: %s, exit %d", look, r.Values[ConvValueState], r.Exit)
		}
	}
	for git := range gits {
		if r, _, _ := ask("", git); r.Values[ConvValueState] != ConvStateDivergent {
			t.Errorf("%s: %s, exit %d", git, r.Values[ConvValueState], r.Exit)
		}
	}
}

// An opening token below a shards directory that may be entered and not listed takes the discounts of the passes after it.
func TestConvBlindOpening(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	for n, said := range []string{"3", "0", "3"} { // pass 2 holds the token and says nothing that asks for it
		s.pass(n+1, convVerdictNotMet, 0, 5, convItoa(n+1), "shard_tool_use_ids: 01=toolu_x", "findings_major_underived: "+said)
	}
	shards := s.dir + "/shards"
	s.want("no token", ConvStateContinue)
	s.put(shards+"/x-p1/other", "")
	s.put(shards+"/x-p2/.era", "ai-dlc-era: e4-forward-1\n")
	s.want("a token at pass 2", ConvStateStalled)
	if err := os.Chmod(shards, 0o111); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.Chmod(shards, 0o755) })
	s.want("not listed", ConvStateStalled)
}

// A directory that cannot be listed holds what was found in it, each name once, and is not there with nothing found.
func TestConvBlindNames(t *testing.T) {
	basetest.Beside(t)
	s := convSceneNew(t)
	s.put(s.dir+"/b", "")
	s.put(s.dir+"/a", "")
	f := convBlindFS{convUnreadFS{s.w.FS, "readdir " + s.dir, map[string]bool{}}, map[string][]string{}}
	if names, err := f.ReadDir(s.dir); len(names) != 0 || !base.NothingThere(err) {
		t.Errorf("nothing found: %q %v", names, err)
	}
	for _, n := range []string{"b", "a", "b", "gone"} {
		_, _ = f.Stat(s.dir + "/" + n)
		_, _ = f.Lstat(s.dir + "/" + n)
	}
	if names, err := f.ReadDir(s.dir); strings.Join(names, " ") != "a b" || err != nil {
		t.Errorf("two found: %q %v", names, err)
	}
}

// A shards directory that cannot be entered, asked about by a merged pass with no ledger row, hides no stop.
func TestConvBlindShards(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("every directory can be listed")
	}
	for verdict, want := range map[string]string{convVerdictDivergent: ConvStateDivergent, convVerdictNotMet: ""} {
		s := convSceneNew(t)
		for n, v := range []string{convVerdictNotMet, verdict} {
			s.pass(n+1, v, 0, 5, convItoa(n+1), "shard_tool_use_ids: 01=toolu_x", "findings_major_underived: 3")
		}
		shards := s.dir + "/shards"
		if err := os.Mkdir(shards, 0); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(shards, 0o755) })
		if r := s.state(); r.Values[ConvValueState] != want || (r.Exit == 2) != (want == "") {
			t.Errorf("%s: %s, exit %d", verdict, r.Values[ConvValueState], r.Exit)
		}
	}
}

// Passes given as files in a sprint directory that may be entered and not listed: a stop stands, and a record a pass
// cites by name is read, but none is counted as a release, so no stop comes of it.
func TestConvBlindUnlisted(t *testing.T) {
	basetest.Beside(t)
	if os.Getuid() == 0 {
		t.Skip("every directory can be listed")
	}
	cited := func(s *convScene, crit int) {
		s.approves(1)
		s.pass(1, convVerdictDivergent, 1, 0, "a")
		s.rec("CHANGE_APPROACH", 1, "a", "b")
		s.pass(2, convVerdictNotMet, crit, 0, "b", "resolves_divergence: x-resolution-p1.md")
	}
	for name, c := range map[string]struct {
		make   func(s *convScene)
		listed string // the state once the directory can be listed
		state  string
	}{
		"diverging": {func(s *convScene) {
			s.pass(1, convVerdictNotMet, 1, 0, "a")
			s.pass(2, convVerdictDivergent, 2, 0, "b")
		}, ConvStateDivergent, ConvStateDivergent},
		"stalled": {func(s *convScene) {
			for n := 1; n <= 3; n++ {
				s.pass(n, convVerdictNotMet, 0, 5, convItoa(n))
			}
		}, ConvStateStalled, ConvStateStalled},
		"open": {func(s *convScene) { s.pass(1, convVerdictNotMet, 1, 0, "a") }, ConvStateContinue, ""},
		"open past a cited record, no release allowed": {func(s *convScene) { cited(s, 1); s.c.SetEnv(ConvReleaseCeilingEnv, "0") }, ConvStateCeiling, ""},
	} {
		s := convSceneNew(t)
		c.make(s)
		var args []string
		for n := 1; ; n++ {
			if _, err := os.Stat(s.passAt(n)); err != nil {
				break
			}
			args = append(args, s.passAt(n))
		}
		args = append(args, "--transcript-dir", s.talk)
		if r := ConvergeState(s.w, args); r.Values[ConvValueState] != c.listed {
			t.Errorf("%s, listed: %+v", name, r)
		}
		if err := os.Chmod(s.dir, 0o111); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { os.Chmod(s.dir, 0o755) })
		for verb, run := range map[string]func(base.World, []string) base.Result{"state": ConvergeState, "hook": ConvHookState} {
			r := run(s.w, args)
			if r.Values[ConvValueState] != c.state || r.Exit != map[bool]int{true: 2, false: 1}[c.state == ""] || strings.Contains(r.Values[ConvValueUnjudged], "READ\t"+convWhyUnreadable) != (c.state != "") {
				t.Errorf("%s, %s: %+v", name, verb, r)
			}
		}
	}
}
