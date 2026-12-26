package checks

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

func TestCloseCIDeclared(t *testing.T) {
	for _, c := range []struct{ text, want string }{
		{"A new CI gate `lint-x`.", "lint-x"},
		{"ci GATE `a` and CI gate `b`", "a|b"},
		{"CI gate `a b`\t", "a b"},
		{"CI gate `é\u00a0x`", "é\u00a0x"},
		{"CI gate `\u3000`", "\u3000"},
		{"CI gate `a<b`", "a<b"},
		{"CI gate `a>b<c`", "a>b<c"},
		{"CI gate `<NAME>`", ""},
		{"CI gate `s<N>-x`", ""},
		{"CI gate ` \t`", ""},
		{"CI gate ``", ""},
		{"CI gates `a`", ""},
		{"CI gate: `a`", ""},
		{"CI gate  `a`", ""},
		{"CI\u00a0gate `a`", ""},
		{"CI gate\u3000`a`", ""},
		{"CI gate\t`a`", ""},
		{"CI gate\r`a`", ""},
		{"CI gate `a\nb`", ""},
		{"the gate `a`", ""},
	} {
		var got []string
		for _, g := range closeCIDeclared("f", c.text) {
			got = append(got, g.Name)
		}
		if g := strings.Join(got, "|"); g != c.want {
			t.Errorf("%q: %q, want %q", c.text, g, c.want)
		}
	}
	u := closeCIUnique(closeCIDeclared("f", "CI gate `b`\nCI gate `a`\nCI gate `b` CI gate `a`"))
	if len(u) != 2 || u[0] != (closeCIGate{"a", "f", 2}) || u[1] != (closeCIGate{"b", "f", 1}) {
		t.Errorf("unique: %v", u)
	}
}

func TestCloseCINamed(t *testing.T) {
	for _, c := range []struct {
		text string
		want bool
	}{
		{"  - name: lint", true},
		{"run: scripts/lint.py", true},
		{"lint", true},
		{"éa lint\u3000x", true},
		{"\"lint\"", true},
		{"eslint lint", true},
		// A comment.
		{"# lint", false},
		{" \t# lint", false},
		{"\u00a0#lint", false},
		{"\u3000# lint", false},
		{"\r# lint", false},
		{"run: x # lint", false},
		{"run: x\t# lint", false},
		{"run: x\u00a0# lint", false},
		{"run: \"a # b\" # lint", false},
		{"it's x # lint isn't", false},
		{"run: x \" # lint", false},
		{`run: x \" # lint "`, false},
		{"run: x#lint", true},
		{"run: \"x # lint\"", true},
		{"run: 'x # lint'", true},
		{"lint # x", true},
		// A longer name.
		{"eslint", false},
		{"lint-old", false},
		{"lint_old", false},
		{"pre-lint", false},
		{"lint2", false},
		{"élint", false},
		{"linté", false},
		{"Lint", false},
		{"", false},
	} {
		if got := closeCINamed(closeCILines(c.text), "lint"); got != c.want {
			t.Errorf("%q: %v, want %v", c.text, got, c.want)
		}
	}
	if !closeCINamed([]string{"x(a)y"}, "(a)") {
		t.Error("a name that ends in marks is bounded by them")
	}
}

func TestCloseCIAliases(t *testing.T) {
	rows, unended := closeCIAliases("# g|e|f|x\n\ng|e|f|x\ng|e|f|x|\ng|e|f|x|y\ng|e|f|x||\ng|e|f|\ng|e|f\n|e|f|x\ng||f|x\ng|e||x\n g|e|f|x\r\ng|e|f|last")
	want := []closeCIAlias{{"g", "e", "f", "x"}, {"g", "e", "f", "x"}, {"g", "e", "f", "x|y"}, {"g", "e", "f", "x||"}, {" g", "e", "f", "x\r"}}
	if !unended || len(rows) != len(want) {
		t.Fatalf("rows %q unended %v", rows, unended)
	}
	for i := range want {
		if rows[i] != want[i] {
			t.Errorf("row %d: %q, want %q", i, rows[i], want[i])
		}
	}
	if rows, unended := closeCIAliases("g|e|f|x\n"); unended || len(rows) != 1 {
		t.Errorf("an ended table: %q %v", rows, unended)
	}
}

func TestCloseCIHolds(t *testing.T) {
	row := closeCIAlias{Gate: "g", Enforcer: "step", File: "f", Anchor: "aa"}
	for text, want := range map[string]bool{
		"step\naa\n":             true,
		"step aa":                true,
		"step\naa\n# aa\n":       true,
		"step\n":                 false, // no anchor
		"aa\n":                   false, // no enforcer
		"# step\naa\n":           false,
		"x # step\naa\n":         false,
		"step-old\naa\n":         false,
		"step\n# aa\n":           false,
		"step\nx # aa\n":         false,
		"step\naa\naa\n":         false,
		"step\naa aa\n":          false,
		"step\naa\n\u00a0# aa\n": false,
		"step\naa\n\v\f\r# aa\n": true,
		"step\naaa\n":            false,
		"step\naa # aa\n":        false,
		"step\naa\nx # aa\n":     false,
		"step\n\u3000# aa\n":     false,
		"step\u00e9\naa\n":       false,
		"step\u00a0\n\taa\r\n":   true,
	} {
		if got := closeCIHolds(row, text); got != want {
			t.Errorf("%q: %v, want %v", text, got, want)
		}
	}
}

func TestCloseCIJudge(t *testing.T) {
	gates := []closeCIGate{{"a", "r", 1}, {"b", "r", 2}, {"c", "r", 3}, {"d", "r", 4}}
	rows := []closeCIAlias{{"c", "none", "f", "x"}, {"c", "step", "f", "x"}, {"d", "step", "gone", "x"}, {"other", "step", "f", "x"}}
	got := closeCIJudge(gates, []string{"# b\n", "run: a\n"}, rows, map[string]string{"f": "step x\n"}, "S")
	if len(got) != 2 || !strings.Contains(got[0].Text, "gate 'b'") || !strings.Contains(got[1].Text, "gate 'd'") ||
		got[0].Line != 2 || !strings.HasPrefix(got[0].Text, "DORMANT") {
		t.Errorf("findings: %v", got)
	}
}

func closeCIRetro(root string) string { return root + "/docs" + "/retro/s1/retro" + ".md" }

func TestCloseCIGatesSkip(t *testing.T) {
	basetest.Beside(t)
	for _, opts := range [][]basetest.Option{nil, {basetest.Installed()}} {
		w, ctl := basetest.World(t, opts...)
		skip := func() {
			t.Helper()
			if res := CloseCIGates(w, nil); res.Exit != 0 || res.Status != "SKIP" || res.Reason != "empty" || len(res.Findings) != 0 {
				t.Fatalf("%+v", res)
			}
		}
		skip()
		closeBmadPut(t, w, closeCIRetro(w.Root), "")
		skip()
		closeBmadPut(t, w, closeCIRetro(w.Root), "name it CI gate `<NAME>`\n")
		closeBmadPut(t, w, w.Root+"/docs/retro/note.txt", "CI gate `a`\n")
		skip()
		if !strings.Contains(ctl.Stdout(), "Scanned 1 retros, 0 gates declared") {
			t.Errorf("stdout: %s", ctl.Stdout())
		}
		if res := CloseCIGates(w, []string{"x"}); res.Exit != 2 {
			t.Errorf("an argument: %+v", res)
		}
	}
}

func TestCloseCIGatesUnjudged(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.Installed())
	closeBmadPut(t, w, closeCIRetro(w.Root), "CI gate `b`\nCI gate `a`\n")
	res := CloseCIGates(w, nil)
	closeBmadWant(t, res, 1, "gate 'a' is declared and nothing exists", "gate 'b' is declared and nothing exists")
	if res.Values["outcome"] != "unjudged" || !strings.Contains(ctl.Stderr(), "EXAMINED NOTHING") {
		t.Errorf("%+v %s", res.Values, ctl.Stderr())
	}
	ctl.SetEnv(closeCIAliasEnv, "none.txt")
	if res := CloseCIGates(w, nil); res.Exit != 1 || res.Values["outcome"] != "unjudged" {
		t.Errorf("a table that is not there: %+v", res)
	}
	closeBmadPut(t, w, w.Root+"/.github/workflows/ci.yml", "# a b\n")
	res = CloseCIGates(w, nil)
	closeBmadWant(t, res, 1, "DORMANT: gate 'a'", "DORMANT: gate 'b'")
	if res.Values["outcome"] != "" || res.Findings[0].Path != closeCIRetro("")[1:] || res.Findings[0].Line != 2 {
		t.Errorf("%+v", res)
	}
	closeBmadPut(t, w, w.Root+"/.github/workflows/sub/more", "a: x\n")
	closeBmadWant(t, CloseCIGates(w, nil), 1, "DORMANT: gate 'b'")
	closeBmadPut(t, w, w.Root+"/.github/workflows/b.yml", "run: b\n")
	closeBmadWant(t, CloseCIGates(w, nil), 0)
}

// The three env values are read where the caller stands; a decoy at the root would answer otherwise.
func TestCloseCIGatesRelativeEnv(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t, basetest.In("sub"))
	closeBmadPut(t, w, w.Root+"/r/a.md", "CI gate `decoy`\n")
	closeBmadPut(t, w, w.Cwd+"/r/a.md", "CI gate `own`\nCI gate `aliased`\n")
	closeBmadPut(t, w, w.Root+"/ci/x", "aliased\n")
	closeBmadPut(t, w, w.Cwd+"/ci/x", "own\n")
	closeBmadPut(t, w, w.Root+"/t.txt", "aliased|gone|run.txt|x\n")
	closeBmadPut(t, w, w.Cwd+"/t.txt", "aliased|step|run.txt|anchor\n")
	closeBmadPut(t, w, w.Root+"/run.txt", "step anchor\n")
	ctl.SetEnv(closeCIRetroEnv, "r")
	ctl.SetEnv(closeCISurfaceEnv, "ci")
	closeBmadWant(t, CloseCIGates(w, nil), 1, "gate 'aliased'")
	ctl.SetEnv(closeCIAliasEnv, "t.txt")
	closeBmadWant(t, CloseCIGates(w, nil), 0)
	// An alias table alone is something to judge by.
	ctl.SetEnv(closeCISurfaceEnv, "none")
	closeBmadWant(t, CloseCIGates(w, nil), 1, "DORMANT: gate 'own'")
	// A row is not held up by the table's own text, and an unended row is not taken.
	closeBmadPut(t, w, w.Cwd+"/t.txt", "own|own|sub/t.txt|zz\naliased|step|run.txt|anchor")
	closeBmadWant(t, CloseCIGates(w, nil), 1, "gate 'aliased'", "gate 'own'")
}

func TestCloseCIGatesUnreadable(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/docs/retro", "a file")
	closeBmadWant(t, CloseCIGates(w, nil), 2)
	if os.Getuid() == 0 {
		t.Skip("this user may read every file")
	}
	w, ctl := basetest.World(t)
	retro, ci, table, run := closeCIRetro(w.Root), w.Root+"/.github/workflows/ci.yml", w.Root+"/t.txt", w.Root+"/run.txt"
	closeBmadPut(t, w, retro, "CI gate `a`\nCI gate `b`\n")
	closeBmadPut(t, w, ci, "a\n")
	closeBmadPut(t, w, table, "b|step|run.txt|x\n")
	closeBmadPut(t, w, run, "step x\n")
	ctl.SetEnv(closeCIAliasEnv, table)
	closeBmadWant(t, CloseCIGates(w, nil), 0)
	dir := func(p string) string { return p[:strings.LastIndex(p, "/")] }
	for _, p := range []string{retro, dir(retro), ci, dir(ci), table, run} {
		if err := os.Chmod(p, 0); err != nil {
			t.Fatal(err)
		}
		res := CloseCIGates(w, nil)
		if err := os.Chmod(p, 0o755); err != nil {
			t.Fatal(err)
		}
		closeBmadWant(t, res, 2)
	}
}

// A file that is no text is refused by name; the same file as text, a letter outside ASCII included, is not.
func TestCloseCIGatesNotText(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	retro, ci, table, run := closeCIRetro(w.Root), w.Root+"/.github/workflows/ci.yml", w.Root+"/t.txt", w.Root+"/run.txt"
	good := map[string]string{retro: "CI gate `a`\nCI gate `b`\n", ci: "a\n", table: "b|step|run.txt|x\n", run: "step x\n"}
	for p, text := range good {
		closeBmadPut(t, w, p, text)
	}
	ctl.SetEnv(closeCIAliasEnv, table)
	for p, text := range good {
		for add, exit := range map[string]int{"é\u00a0\n": 0, "\x00\n": 2, "\xe9\n": 2, "\xc3\n": 2} {
			closeBmadPut(t, w, p, text+add)
			before := len(ctl.Stderr())
			closeBmadWant(t, CloseCIGates(w, nil), exit)
			if e := ctl.Stderr()[before:]; exit == 2 && !strings.Contains(e, p+" is not UTF-8 text") {
				t.Errorf("%s with %q: %s", p, add, e)
			}
		}
		closeBmadPut(t, w, p, text)
	}
}

func TestCloseCIGatesLinks(t *testing.T) {
	basetest.Beside(t)
	w, ctl := basetest.World(t)
	closeBmadPut(t, w, w.Root+"/real/a.md", "CI gate `a`\n")
	closeBmadPut(t, w, w.Root+"/ci/x", "a\n")
	link := func(to, at string) {
		t.Helper()
		if err := os.Symlink(to, at); err != nil {
			t.Fatal(err)
		}
	}
	link("real", w.Root+"/retros")
	link("ci", w.Root+"/linked")
	ctl.SetEnv(closeCIRetroEnv, "retros")
	ctl.SetEnv(closeCISurfaceEnv, "linked")
	closeBmadWant(t, CloseCIGates(w, nil), 1, "gate 'a'")
	ctl.SetEnv(closeCISurfaceEnv, "ci")
	closeBmadWant(t, CloseCIGates(w, nil), 0)
}

// Neither verb writes: the project is the same before and after.
func TestCloseBmadAndCIWriteNothing(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	closeBmadPut(t, w, w.Root+"/.claude/skills/ai-dlc/a.md", "/bmad-x\n")
	closeBmadPut(t, w, closeCIRetro(w.Root), "CI gate `a`\n")
	inner := w.FS
	w.FS = closeCINoWrite{FS: inner, t: t}
	if CloseBmadInvocations(w, nil).Exit != 1 || CloseCIGates(w, nil).Exit != 1 {
		t.Error("both verbs have a finding here")
	}
}

type closeCINoWrite struct {
	base.FS
	t *testing.T
}

func (f closeCINoWrite) WriteFile(p string, _ []byte, _ uint32) error {
	f.t.Error("write", p)
	return nil
}
func (f closeCINoWrite) Append(p string, _ []byte, _ uint32) error {
	f.t.Error("append", p)
	return nil
}
func (f closeCINoWrite) Mkdir(p string, _ uint32) error { f.t.Error("mkdir", p); return nil }
func (f closeCINoWrite) Remove(p string) error          { f.t.Error("remove", p); return nil }
func (f closeCINoWrite) Rename(p, _ string) error       { f.t.Error("rename", p); return nil }
