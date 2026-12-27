package update

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func classifyTokenVerdicts(t *testing.T, old classifyOld, locale string, pairs [][2]string) (piped, files []string) {
	t.Helper()
	var texts []string
	for _, p := range pairs {
		texts = append(texts, p[0], p[1])
	}
	out := old.ask(t, locale, "", "register-drift.sh substitution_only", texts...)
	one, two, _ := strings.Cut(string(out.Stdout), "\n")
	piped, files = strings.Fields(one), strings.Fields(two)
	if out.Exit != 0 || len(piped) != len(pairs) || len(files) != len(pairs) {
		t.Fatalf("the shell: exit %d, %d and %d answers for %d pairs: %s", out.Exit, len(piped), len(files), len(pairs), out.Stderr)
	}
	return piped, files
}

// The rule and its stricter sister on changed places, given as "core lines|project lines", places parted by "||".
func TestClassifyToken(t *testing.T) {
	for _, c := range []struct {
		name, blocks   string
		exempt, strict bool
	}{
		{"a value filled", "run {test_cmd} first.|run pytest first.", true, true},
		{"its neighbour edited", "run {test_cmd} first./then merge.|run pytest first./then merge after REVIEW.", false, false},
		{"two tokens in one line", "a {b} c {d_1}|a x c y", true, true},
		{"two lines with tokens", "{a} x/{b} y|1 x/2 y", true, true},
		{"a line added beside it", "run {test_cmd} first.|run pytest first./mine", true, false},
		{"the words around it edited", "run {test_cmd} first.|walk pytest first.", true, false},
		{"the token's line gone", "run {test_cmd} first.|", true, false},
		{"a line alone filled with three", "{paths}|a/b/c", true, false},
		{"a line alone and a line after it", "{paths}/x {y}|a/b/x 1", true, false},
		{"a line alone, the line after it edited", "{paths}/x {y}|a/b/z 1", true, false},
		{"a line alone filled with nothing", "{paths}|", true, false},
		{"no token of core's", "x|{x}", false, false},
		{"only lines added", "|x", false, false},
		{"a token with a capital", "{Test}|x", false, false},
		{"a token that opens with a digit", "{1a}|x", false, false},
		{"one place filled, one edited", "{a} x|1 x||y|z", false, false},
		{"two places filled", "{a} x|1 x||y {b}|y 2", true, true},
		{"no place", "", false, false},
	} {
		var blocks []ClassifyBlock
		for _, b := range strings.Split(c.blocks, "||") {
			if a, p, is := strings.Cut(b, "|"); is {
				var one ClassifyBlock
				if a != "" {
					one.A = strings.Split(a, "/")
				}
				if p != "" {
					one.B = strings.Split(p, "/")
				}
				blocks = append(blocks, one)
			}
		}
		if got := classifyTokenExempt(blocks); got != c.exempt {
			t.Errorf("%s: exempt %v", c.name, got)
		}
		if got := classifyTokenStrict(blocks); got != c.strict {
			t.Errorf("%s: strict %v", c.name, got)
		}
	}
	if open := []ClassifyBlock{{A: []string{"{a}"}, B: []string{"x"}, BOpen: true}}; !classifyTokenExempt(open) || !classifyTokenStrict(open) {
		t.Error("a value filled and the final newline gone")
	}
}

// Whole texts, beside the shell's rule on Apple diff's changed places: read from a pipe, and from two files. git cuts
// some texts elsewhere; the rows where the Go exempts what the shell does not are known by name.
func TestClassifyTokenAgainstTheShell(t *testing.T) {
	rows := []struct {
		name, core, project string
		exempt              bool
		softer              string // the readings of the shell that say no where the Go says yes
	}{
		{"a value filled", "a\n{t}\nb\n", "a\nv\nb\n", true, ""},
		{"its neighbour edited", "a\n{t}\nb\n", "a\nv\nB\n", false, ""},
		{"a line added beside it", "a\n{t}\nb\n", "a\nv\nmine\nb\n", true, ""},
		{"a line added before it", "a\n{t}\nb\n", "a\nmine\nv\nb\n", true, ""},
		{"a line added away from it", "a\n{t}\nb\nc\n", "a\nv\nb\nmine\nc\n", false, ""},
		{"two tokens, a line between", "{t}\nb\n{u}\n", "v\nb\nw\n", true, ""},
		{"the final newline gone", "a\n{t}\n", "a\nv", true, ""},
		{"a carriage return at the token", "a\n{t}\n", "a\n{t}\r\n", true, ""},
		{"a carriage return elsewhere", "a\n{t}\n", "a\r\n{t}\n", false, ""},
		{"a no-break space filled in", "a\n{t}\n", "a\n\u00a0\n", true, ""},
		{"a wide space elsewhere", "a\n{t}\n", "a\u3000\n{t}\n", false, ""},
		{"a letter that is not ASCII in the token", "a\n{t\u00e9}\n", "a\nv\n", false, ""},
		{"a capital in the token", "a\n{Tt}\n", "a\nv\n", false, ""},
		{"the line after it doubled", "{t}\nx\n", "v\nx\nx\n", true, "files"},
		{"an empty line after it doubled", "x\n{t}\n\n", "x\nv\n\n\n", true, "files"},
		{"the line after a middle one doubled", "y\nx\n{t}\nx\n\n", "y\nx\nv\nx\nx\n\n", true, "files"},
		{"the token's line gone from equal ones", "{t}\n\nx\nx\n", "\n\nx\nx\n", true, "files"},
		{"one token of three filled", "x\n{t}\n{t}\n{t}\n", "x\nv\nv\nx\n{t}\n", true, "files"},
		{"lines doubled between tokens", "{t}\ny\n{t}\ny\ny\ny\n", "v\ny\nv\ny\ny\ny\ny\n", true, "files"},
		{"a line put between two tokens", "y\n{t}\n{t}\nx\n{t}\n", "y\nv\ny\n{t}\nx\nv\n", true, "pipe files"},
	}
	w, _ := basetest.World(t)
	var pairs [][2]string
	for _, c := range rows {
		pairs = append(pairs, [2]string{c.core, c.project})
		blocks, err := ClassifyBlocks(w, []byte(c.core), []byte(c.project))
		must(t, err)
		if got := classifyTokenExempt(blocks); got != c.exempt {
			t.Errorf("%s: exempt %v by %+v", c.name, got, blocks)
		}
	}
	answers := classifyRecorded(t, 2)
	classifyBoth(t, func(t *testing.T, env []string) {
		piped, files := classifyTokenVerdicts(t, answers.of(t, "{none}", "{none too}"), env[0], pairs)
		for i, c := range rows {
			for how, says := range map[string]string{"pipe": piped[i], "files": files[i]} {
				want := c.exempt && !strings.Contains(c.softer, how)
				if (says == "yes") != want {
					t.Errorf("%s: the shell says %s by %s, the Go exempts: %v", c.name, says, how, c.exempt)
				}
			}
		}
	})
}

// What the exempt places hold beyond setup's values is said, and changes no row: the two texts git cuts more softly
// than Apple diff are among them.
func TestClassifyUnexplained(t *testing.T) {
	w, _ := basetest.World(t)
	for _, c := range []struct{ name, core, project, lines string }{
		{"a value filled", "a\nrun {t}\nb\n", "a\nrun v\nb\n", ""},
		{"two values filled", "{t}\nb\n{u}\n", "v\nb\nw\n", ""},
		{"the final newline gone", "a\n{t}\n", "a\nv", ""},
		{"the token's line gone", "a\n{t}\nb\n", "a\nb\n", "from its line 2, and"},
		{"a line added beside it", "a\nrun {t}\nb\n", "a\nrun v\nmine\nb\n", "at line 2-3, and"},
		{"the words around it edited", "a\nrun {t}\nb\n", "a\nwalk v\nb\n", "at line 2, and"},
		{"a line put between two tokens", "y\n{t}\n{t}\nx\n{t}\n", "y\nv\ny\n{t}\nx\nv\n", "at line 2-3, and"},
		{"the line after it doubled", "{t}\nx\n", "v\nx\nx\n", "at line 1-2, and"},
		{"two places", "{t}\nb\n{u}\n", "v\nmine\nb\nw\nmine\n", "at line 1-2, 4-5, and"},
	} {
		blocks, err := ClassifyBlocks(w, []byte(c.core), []byte(c.project))
		must(t, err)
		if !classifyOnlySetup(blocks, nil) {
			t.Errorf("%s: no setup place any more", c.name)
		}
		if got := classifyUnexplained(blocks, nil); (got == "") != (c.lines == "") || !strings.Contains(got, c.lines) {
			t.Errorf("%s: %q", c.name, got)
		}
		if got := classifyUnexplained(blocks, [][2]int{{1, 9}}); got != "" {
			t.Errorf("%s, in a setup site: %q", c.name, got)
		}
	}
}
