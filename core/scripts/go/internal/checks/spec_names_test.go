package checks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// specOdd is a file name whose own text could pass for a line of a check's output. A check prints it quoted.
const specOdd = "s\nPASS: forged\x1b[2J"

const specOddShown = `s\nPASS: forged\x1b[2J`

func TestSpecNamesAreShownQuoted(t *testing.T) {
	const bound = "- **AC1 (x).** every row\n"
	cases := []struct {
		name string
		run  func(t *testing.T) (w base.World, verb func(base.World, []string) base.Result, args []string)
		exit int
	}{
		{"locked-anchor, a story that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			return w, Anchor, []string{specOdd}
		}, 2},
		{"locked-anchor, a story that passes", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			text := anchorStory("full_text_source: "+anchorRecord()+":LR-1", "- The system shall keep every byte.")
			anchorTree(t, w, text)
			mutatePut(t, filepath.Join(w.Root, "plan", "stories", specOdd), text, 0o644)
			return w, Anchor, []string{"plan/stories/" + specOdd}
		}, 0},
		{"locked-anchor, a story with a finding", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			mutatePut(t, filepath.Join(w.Root, specOdd), anchorStory("- a bullet that cites nothing"), 0o644)
			return w, Anchor, []string{specOdd}
		}, 1},
		{"locked-anchor, a story that is not text", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			mutatePut(t, filepath.Join(w.Root, specOdd), "\xff", 0o644)
			return w, Anchor, []string{specOdd}
		}, 2},
		{"locked-anchor, a `..` behind a link", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			mutatePut(t, filepath.Join(w.Root, "a", "b", "x"), "x", 0o644)
			mutatePut(t, filepath.Join(w.Root, "a", specOdd), "x\n", 0o644)
			if err := os.Symlink("a/b", filepath.Join(w.Root, "l")); err != nil {
				t.Fatal(err)
			}
			return w, Anchor, []string{"l/../" + specOdd}
		}, 2},
		{"ac-falsifiability, a story that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := falsifyWorld(t)
			return w, Falsify, []string{specOdd}
		}, 2},
		{"ac-falsifiability, a story that passes", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := falsifyWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), falsifyStory("- **AC1 (x).** ok"), 0o644)
			return w, Falsify, []string{specOdd}
		}, 0},
		{"ac-falsifiability, a cited file that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := falsifyWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), falsifyStory("- **AC1 (x).** ok", "  prior_evidence: none/here.md"), 0o644)
			return w, Falsify, []string{specOdd}
		}, 1},
		{"ac-falsifiability, a list of what is deferred", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := falsifyWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), falsifyStory("- **AC1 (x).** ok", "  defers_to: CO-S7-LATER"), 0o644)
			return w, Falsify, []string{"--list-defers", specOdd}
		}, 0},
		{"ac-falsifiability, a directory that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := falsifyWorld(t)
			return w, Falsify, []string{"--stories-dir", specOdd}
		}, 2},
		{"mutation-red, a target that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _, _ := mutateWorld(t)
			return w, Mutate, append([]string{specOdd, "1", "x"}, keeps...)
		}, 2},
		{"mutation-red, a test that stays green", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _, _ := mutateWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), "one\ntwo\n", 0o644)
			return w, Mutate, append([]string{specOdd, "1", "x"}, keeps...)
		}, 1},
		{"spec-shape, a file that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			return w, SpecShapeFile, []string{specOdd}
		}, 2},
		{"spec-shape, a file that passes", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), specShapeGood, 0o644)
			return w, SpecShapeFile, []string{specOdd}
		}, 0},
		{"spec-shape, a file with no capabilities", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), "# Spec\n", 0o644)
			return w, SpecShapeFile, []string{specOdd}
		}, 2},
		{"intake-coverage, a brief that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			c := coverageNew(t, coverageAsk("2026-01-01T00:00:00Z", "do CAP-1"))
			return c.w, Coverage, []string{"--requests", c.requests, "--brief", specOdd, "--sprint", "7"}
		}, 2},
		{"intake-coverage, a brief with no block", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			c := coverageNew(t, coverageAsk("2026-01-01T00:00:00Z", "do CAP-1"))
			mutatePut(t, filepath.Join(c.w.Cwd, specOdd), "# Brief\n", 0o644)
			return c.w, Coverage, []string{"--requests", c.requests, "--brief", specOdd, "--sprint", "7"}
		}, 2},
		{"scope-confirmation, answers that are not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			x := scopeNew(t)
			return x.w, Scope, []string{"--answers", specOdd}
		}, 1},
		{"scope-confirmation, a snapshot that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			x := scopeNew(t)
			return x.w, Scope, []string{"--snapshot", specOdd}
		}, 2},
		{"scope-confirmation, a backlog and escalations by name", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			x := scopeNew(t)
			return x.w, Scope, []string{"--backlog", specOdd, "--escalations", specOdd, "--requests", specOdd}
		}, 0},
		{"spec-join, a specification that is not there", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := specJoinWorld(t)
			return w, SpecJoin, []string{"--spec", specOdd, "--prd", "prd"}
		}, 2},
		{"spec-join, a story that names no capability", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := specJoinWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), "---\nfrs: [FR-1]\n---\n", 0o644)
			return w, SpecJoin, []string{"--spec", "spec", "--prd", "prd", "--story", specOdd}
		}, 1},
		{"spec-join, a plan that names no requirement", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := specJoinWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, specOdd), "nothing\n", 0o644)
			return w, SpecJoin, []string{"--spec", "spec", "--prd", specOdd}
		}, 2},
		{"draft-stamps, a layer file", func(t *testing.T) (base.World, func(base.World, []string) base.Result, []string) {
			w, _ := basetest.World(t)
			draftsPut(t, w, draftsLayerDirs()[0]+"/"+specOdd, "write "+DraftsUnstamped("research-notes")+"\n")
			return w, Drafts, nil
		}, 1},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			w, verb, args := c.run(t)
			var out, errOut strings.Builder
			w.Stdout, w.Stderr = &out, &errOut
			res := verb(w, args)
			said := out.String() + errOut.String()
			if res.Exit != c.exit {
				t.Errorf("exit %d, want %d: %q", res.Exit, c.exit, said)
			}
			if strings.Contains(said, "\nPASS: forged") || strings.Contains(said, "\x1b") {
				t.Errorf("the name is printed as it is: %q", said)
			}
			if !strings.Contains(said, specOddShown) {
				t.Errorf("the name is not shown quoted: %q", said)
			}
		})
	}
}

// Every path a check is given, in each state its file can have, and every flag and number that is refused.
func TestSpecNamesInEveryState(t *testing.T) {
	specJoinWire(t)
	type arg struct {
		name  string
		world func(t *testing.T) (w base.World, verb func(base.World, []string) base.Result)
		args  []string // specOdd stands where the path goes
		good  string
		dir   bool // the argument names a directory
		quiet bool // a run that refuses need not name this file
	}
	plain := func(verb func(base.World, []string) base.Result) func(*testing.T) (base.World, func(base.World, []string) base.Result) {
		return func(t *testing.T) (base.World, func(base.World, []string) base.Result) {
			w, _ := basetest.World(t)
			return w, verb
		}
	}
	falsify := func(t *testing.T) (base.World, func(base.World, []string) base.Result) {
		w, _ := falsifyWorld(t)
		return w, Falsify
	}
	mutate := func(t *testing.T) (base.World, func(base.World, []string) base.Result) {
		w, _, _ := mutateWorld(t)
		return w, Mutate
	}
	cover := func(t *testing.T) (base.World, func(base.World, []string) base.Result) {
		c := coverageNew(t, coverageAsk("2026-01-01T00:00:00Z", "do CAP-1"))
		mutatePut(t, filepath.Join(c.w.Cwd, "req"), mutateRead(t, c.requests), 0o644)
		mutatePut(t, filepath.Join(c.w.Cwd, "brief"), "# Brief\n", 0o644)
		return c.w, Coverage
	}
	scope := func(t *testing.T) (base.World, func(base.World, []string) base.Result) { return scopeNew(t).w, Scope }
	join := func(t *testing.T) (base.World, func(base.World, []string) base.Result) {
		w, _ := specJoinWorld(t)
		return w, SpecJoin
	}
	joined := func(flag string) []string {
		args := append([]string(nil), specJoinAll...)
		for i := range args {
			if args[i] == flag {
				args[i+1] = specOdd
			}
		}
		return args
	}
	list := []arg{
		{name: "locked-anchor story", world: plain(Anchor), args: []string{specOdd}, good: "x\n"},
		{name: "locked-anchor --sor", world: plain(Anchor), args: []string{"story", "--sor", specOdd}, good: "x\n", quiet: true},
		{name: "locked-anchor flag", world: plain(Anchor), args: []string{"--" + specOdd}, quiet: true},
		{name: "ac-falsifiability story", world: falsify, args: []string{specOdd}, good: "x\n"},
		{name: "ac-falsifiability --list-defers", world: falsify, args: []string{"--list-defers", specOdd}, good: "x\n"},
		{name: "ac-falsifiability --stories-dir", world: falsify, args: []string{"--stories-dir", specOdd}, dir: true},
		{name: "mutation-red target", world: mutate, args: append([]string{specOdd, "1", "x"}, keeps...), good: "one\ntwo\n"},
		{name: "mutation-red flag", world: mutate, args: []string{"--" + specOdd, "t", "1", "x", "true"}},
		{name: "mutation-red line", world: mutate, args: []string{"t", specOdd, "x", "true"}},
		{name: "mutation-red --syntax-check", world: mutate, args: append([]string{"--syntax-check", "false #" + specOdd, "t.py", "1", "x"}, keeps...), quiet: true},
		{name: "spec-shape file", world: plain(SpecShapeFile), args: []string{specOdd}, good: specShapeGood},
		{name: "spec-shape sprint", world: plain(SpecShapeSprint), args: []string{specOdd, "discovery.md"}},
		{name: "spec-shape step", world: plain(SpecShapeSprint), args: []string{"7", specOdd}},
		{name: "spec-adoption verdict", world: plain(AdoptVerdictRun), args: []string{specOdd}},
		{name: "spec-adoption declare", world: plain(AdoptDeclare), args: []string{specOdd}},
		{name: "spec-adoption current", world: plain(AdoptDeclare), args: []string{"7", "current", specOdd}},
		{name: "request-coverage --brief", world: cover, args: []string{"--requests", "req", "--sprint", "7", "--brief", specOdd}, good: "# Brief\n"},
		{name: "request-coverage --requests", world: cover, args: []string{"--requests", specOdd, "--sprint", "7", "--brief", "brief"}, good: "# None\n"},
		{name: "request-coverage --snapshot", world: cover, args: []string{"--requests", "req", "--sprint", "7", "--brief", "brief", "--snapshot", specOdd}, good: "x\n", quiet: true},
		{name: "request-coverage --session", world: cover, args: []string{"--requests", "req", "--sprint", "7", "--brief", "brief", "--session", specOdd}, quiet: true},
		{name: "request-coverage --cite-sha", world: cover, args: []string{"--requests", "req", "--sprint", "7", "--brief", "brief", "--cite-sha", specOdd}},
		{name: "request-coverage --sprint", world: cover, args: []string{"--requests", "req", "--brief", "brief", "--sprint", specOdd}},
		{name: "scope-confirmation --snapshot", world: scope, args: []string{"--snapshot", specOdd}, good: "x\n", quiet: true},
		{name: "scope-confirmation --answers", world: scope, args: []string{"--answers", specOdd}, good: "# Answers\n"},
		{name: "scope-confirmation --backlog", world: scope, args: []string{"--backlog", specOdd}, good: "x\n", quiet: true},
		{name: "scope-confirmation --requests", world: scope, args: []string{"--requests", specOdd}, good: "x\n"},
		{name: "scope-confirmation --escalations", world: scope, args: []string{"--escalations", specOdd}, good: "x\n"},
		{name: "spec-join --spec", world: join, args: joined("--spec"), dir: true},
		{name: "spec-join flag", world: join, args: []string{"--" + specOdd}},
	}
	for _, flag := range []string{"--prd", "--story", "--spine", "--spine-lint", "--trace-verdict", "--baseline", "--locked-requirements"} {
		name := map[string]string{"--prd": "prd", "--story": "story", "--spine": "spine", "--spine-lint": "lint", "--trace-verdict": "trace", "--baseline": "base", "--locked-requirements": "locked"}[flag]
		list = append(list, arg{name: "spec-join " + flag, world: join, args: joined(flag), good: specJoinWorldFiles[name]})
	}
	for _, a := range list {
		states := map[string]func(t *testing.T, path string){
			"absent":      func(*testing.T, string) {},
			"a directory": func(t *testing.T, path string) { os.Mkdir(path, 0o755) },
			"with a NUL":  func(t *testing.T, path string) { mutatePut(t, path, a.good+"\x00\n", 0o644) },
			"not UTF-8":   func(t *testing.T, path string) { mutatePut(t, path, a.good+"\xff\n", 0o644) },
			"no access":   func(t *testing.T, path string) { mutatePut(t, path, a.good, 0) },
			"good":        func(t *testing.T, path string) { mutatePut(t, path, a.good, 0o644) },
		}
		w0, verb := a.world(t) // one project for every state: only the file changes
		for state, make := range states {
			if a.good == "" && !a.dir && state != "absent" {
				continue
			}
			w := w0
			if err := os.RemoveAll(filepath.Join(w.Cwd, specOdd)); err != nil {
				t.Fatal(err)
			}
			mutatePut(t, filepath.Join(w.Cwd, "story"), specJoinWorldFiles["story"], 0o644)
			mutatePut(t, filepath.Join(w.Cwd, "t.py"), "one\n", 0o644)
			make(t, filepath.Join(w.Cwd, specOdd))
			var out strings.Builder
			w.Stdout, w.Stderr = &out, &out
			res := verb(w, a.args)
			said := out.String()
			if strings.Contains(said, "\nPASS: forged") || strings.Contains(said, "\x1b") {
				t.Errorf("%s, %s: printed as it is: %q", a.name, state, said)
			}
			if res.Exit != 0 && !a.quiet && !strings.Contains(said, specOddShown) {
				t.Errorf("%s, %s: exit %d and the name is not shown: %q", a.name, state, res.Exit, said)
			}
		}
	}
}

// A baseline names a finding by the file's own name, not by the name a check prints.
func TestSpecJoinBaselineHoldsRawNames(t *testing.T) {
	specJoinWire(t)
	const odd, shown = "s\x1bx", `s\x1bx`
	for _, r := range []struct{ flag, key, text string }{
		{"--story", "story:", "---\nfrs: [FR-1]\n---\n"},
		{"--spine", "no-ad-form:", "- **Binds:** CAP-1, CAP-2\n- **No-AD:** CAP-1\n"},
	} {
		for key, exit := range map[string]int{r.key + odd: 0, r.key + shown: 1} {
			w, _ := specJoinWorld(t)
			mutatePut(t, filepath.Join(w.Cwd, odd), r.text, 0o644)
			mutatePut(t, filepath.Join(w.Cwd, "base"), key+"\n", 0o644)
			args := append([]string(nil), specJoinAll...)
			for i := range args {
				if args[i] == r.flag {
					args[i+1] = odd
				}
			}
			var out strings.Builder
			w.Stdout, w.Stderr = &out, &out
			if res := SpecJoin(w, args); res.Exit != exit || strings.Contains(out.String(), "\x1b") {
				t.Errorf("%q in the baseline: exit %d, want %d: %q", key, res.Exit, exit, out.String())
			}
		}
	}
}

// A note on a story that owes nothing names the story quoted.
func TestSpecJoinStoryNotesAreShownQuoted(t *testing.T) {
	specJoinWire(t)
	for _, r := range []struct{ name, text, says string }{
		{"no frs", "---\ncapabilities: [CAP-1]\n---\n", "is not checked"},
		{"a rationale", "---\ncapabilities: []\ncapabilities_rationale: tooling only\n---\n", "with a rationale"},
	} {
		w, _ := specJoinWorld(t)
		mutatePut(t, filepath.Join(w.Cwd, specOdd), r.text, 0o644)
		var out strings.Builder
		w.Stdout, w.Stderr = &out, &out
		res := SpecJoin(w, []string{"--spec", "spec", "--prd", "prd", "--story", specOdd})
		if said := out.String(); res.Exit != 0 || !strings.Contains(said, r.says) || strings.Contains(said, "\nPASS: forged") || !strings.Contains(said, specOddShown) {
			t.Errorf("%s: exit %d %q", r.name, res.Exit, said)
		}
	}
}
