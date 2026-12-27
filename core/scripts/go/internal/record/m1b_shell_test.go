package record

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// The tests of this file hold the Go to what the shell programs' own text, or a named part of it, answered on the
// same input, once under the C locale and once under a UTF-8 one. Those that call m1bKept or basetest.Kept compare
// with recorded answers; the others run a shell program that is still there.

const m1bUTF8 = "en_US.UTF-8"

// m1bWide are the characters a library separator set takes; the plain controls stand first.
var m1bWide = []string{" ", "\t", "x", "\r", "\v", "\f", "\u0085", "\u00a0", "\u2003"}

// m1bShellPath finds a shell program by walking up from the test's directory.
func m1bShellPath(t *testing.T, dir, name string) string {
	t.Helper()
	d, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for ; ; d = filepath.Dir(d) {
		p := filepath.Join(d, "core", dir, name+"."+"sh")
		if _, err := os.Stat(p); err == nil {
			return p
		}
		if filepath.Dir(d) == d {
			t.Skipf("no core/%s/%s above the test: nothing to compare with", dir, name)
		}
	}
}

// m1bPart is the text of a shell program from the line that opens with from (blanks aside) to the first line
// after it, or that line itself, that ends with to.
func m1bPart(t *testing.T, path, from, to string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, l := range strings.Split(string(data), "\n") {
		if len(out) == 0 && !strings.HasPrefix(strings.TrimLeft(l, " \t"), from) {
			continue
		}
		out = append(out, l)
		if strings.HasSuffix(l, to) {
			return strings.Join(out, "\n") + "\n"
		}
	}
	t.Fatalf("%s holds no part from %q to %q", filepath.Base(path), from, to)
	return ""
}

// m1bRun runs a bash script under a locale and returns its lines. It skips where the locale is not installed.
func m1bRun(t *testing.T, w base.World, locale, script string, args ...string) []string {
	t.Helper()
	probe := w.Run(base.Cmd{Argv: []string{"bash", "-c", `x="$(printf '\303\251')"; printf %s "${#x}"`}, Env: []string{"LC_ALL=" + locale}})
	if want := map[string]string{"C": "2", m1bUTF8: "1"}[locale]; string(probe.Stdout) != want {
		t.Skipf("the box has no working locale %s", locale)
	}
	out := w.Run(base.Cmd{Argv: append([]string{"bash", "-c", script, "x"}, args...), Env: []string{"LC_ALL=" + locale}})
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("%s: %v exit %d: %s", locale, out.Err, out.Exit, out.Stderr)
	}
	return strings.Split(strings.TrimSuffix(string(out.Stdout), "\n"), "\n")
}

// m1bBoth runs a script that prints one line for each argument under both locales.
func m1bBoth(t *testing.T, script string, args []string, check func(t *testing.T, i int, got string)) {
	t.Helper()
	for _, locale := range []string{"C", m1bUTF8} {
		t.Run(locale, func(t *testing.T) {
			w, _ := basetest.World(t)
			got := m1bRun(t, w, locale, script, args...)
			if len(got) != len(args) {
				t.Fatalf("%d answers to %d rows: %q", len(got), len(args), got)
			}
			for i := range args {
				check(t, i, got[i])
			}
		})
	}
}

// m1bKept gives the recorded answer of the shell to each row, one line for a row, under both locales. count is
// the number of recorded answers; tokens are as for Calls.
func m1bKept(t *testing.T, count int, rows []string, check func(t *testing.T, i int, got string), tokens ...string) {
	t.Helper()
	kept := basetest.Kept(t, count)
	for _, locale := range []string{"C", m1bUTF8} {
		t.Run(locale, func(t *testing.T) {
			calls := kept.Calls(t, tokens...)
			for i, row := range rows {
				check(t, i, calls.Answer(locale, row).Out)
			}
		})
	}
}

func TestM1bPendingAsTheShell(t *testing.T) {
	pid := strconv.Itoa(os.Getpid())
	var rows []string
	for _, c := range m1bWide {
		rows = append(rows, pid+c+"1000", pid+" 1000"+c, pid+" 1000"+c+"7", c+pid+" 1000")
	}
	live := 0
	m1bKept(t, 72, rows, func(t *testing.T, i int, got string) {
		_, epoch, ok := pendingParse([]byte(rows[i] + "\n"))
		if (ok && epoch == 1000) != (got == "live") {
			t.Errorf("%q: the shell says %s, the Go %v %d", rows[i], got, ok, epoch)
		}
		if ok {
			live++
		}
	}, "{PID}", pid)
	if live == 0 {
		t.Error("no row was live")
	}
}

// The script was asked each row after a first line "t 77".
func TestM1bProvenanceAsTheShell(t *testing.T) {
	var rows []string
	for _, c := range m1bWide {
		rows = append(rows, "t ab12"+c, "t"+c+"ab12", "t ab"+c+"12", c+"ab12")
	}
	m1bKept(t, 72, rows, func(t *testing.T, i int, got string) {
		if have := provenanceNewest([]byte("t 77\n" + rows[i] + "\n")); have != got {
			t.Errorf("%q: the shell reads %q, the Go %q", rows[i], got, have)
		}
	})
}

// The set library's two match functions were asked, one pattern and one path at a time. Where the two
// locales disagree, the Go gives the answer that protects.
func TestM1bProtectedAsTheShell(t *testing.T) {
	patterns := []string{"a?.md", "a??.md", "a[!x].md", "a[0-9].md", "a[é].md", "a*.md", "aé.md", `a\é.md`, "*?.md"}
	for _, name := range slices.Sorted(maps.Keys(protectedClasses)) {
		patterns = append(patterns, "a[[:"+name+":]].md")
	}
	var rows [][2]string
	for _, p := range patterns {
		for _, c := range append([]string{"é", "É", "_", "G", "-", "\x01", "\x7f", "\xff", "\u2028"}, m1bWide...) {
			rows = append(rows, [2]string{p, "a" + c + ".md"})
		}
	}
	any, all := make([]bool, len(rows)), make([]bool, len(rows))
	calls := basetest.Kept(t, 828).Calls(t)
	for n, locale := range []string{"C", m1bUTF8} {
		for i, r := range rows {
			g := calls.Answer(locale, r[0], r[1]).Out
			if g != "11" && g != "00" {
				t.Fatalf("%q: %s", r, g)
			}
			hit := g == "11"
			any[i], all[i] = any[i] || hit, hit && (n == 0 || all[i])
		}
	}
	hits := 0
	for i, r := range rows {
		s := ProtectedSet{Patterns: []string{r[0]}}
		x := ProtectedSet{Excludes: []string{r[0]}}
		if any[i] {
			hits++
		}
		if any[i] && !s.Protected(r[1]) {
			t.Errorf("%q against %q: the shell protects, the Go does not", r[0], r[1])
		}
		if !all[i] && x.Excluded(r[1]) {
			t.Errorf("%q against %q: the Go excludes, the shell does not", r[0], r[1])
		}
		if plain := strings.IndexFunc(r[0]+r[1], func(c rune) bool { return c >= 0x80 }) < 0; plain && any[i] == all[i] &&
			(s.Protected(r[1]) != any[i] || x.Excluded(r[1]) != any[i]) {
			t.Errorf("%q against %q: the shell says %v", r[0], r[1], any[i])
		}
	}
	if hits < 40 {
		t.Errorf("only %d rows matched", hits)
	}
}

func TestM1bWholeReadAsTheShell(t *testing.T) {
	var rows []string
	for _, e := range []string{"gif", "GIF", "gİf", "gıf", "ipynb", "İpynb", "Png", "pdf", "pdſ", "md"} {
		rows = append(rows, ".claude/rules/x."+e)
	}
	m1bKept(t, 20, rows, func(t *testing.T, i int, got string) {
		if have := strconv.FormatBool(protectedCore("").WholeRead(rows[i])); have != got {
			t.Errorf("%q: the shell says %s, the Go %s", rows[i], got, have)
		}
	})
}

// The whole program was run; an unknown last argument ended every call before it touched a file.
func TestM1bArgsAsTheShell(t *testing.T) {
	spaces := append([]string{"é", "\u200b", "\u1680", "\u2000", "\u200a", "\u2028", "\u2029", "\u202f", "\u205f", "\u3000", "\xff", "\xa0"}, m1bWide...)
	var calls [][]string
	for _, c := range spaces {
		calls = append(calls,
			[]string{"--init", "a" + c + "b", "3", "--zz"},
			[]string{"--activity", c + "# b", "--zz"})
	}
	for _, c := range []string{"\u00a0", "\u2003", "x"} {
		calls = append(calls, []string{"--gate-passed", "g", "n", "2030-01-02T03:04:05Z", "a" + c + "b", "--zz"},
			[]string{"--activity", " " + c + "\r# b", "--zz"})
	}
	refused := func(s string) bool {
		return strings.Contains(s, "carries whitespace") || strings.Contains(s, "begins with '#'")
	}
	shell := make([]bool, len(calls))
	asked := basetest.Kept(t, 96).Calls(t)
	for _, locale := range []string{"C", m1bUTF8} {
		for i, call := range calls {
			out := asked.Answer(append([]string{locale}, call...)...)
			if out.Exit == 0 || !refused(out.Err) && !strings.Contains(out.Err, "unknown argument '--zz'") {
				t.Fatalf("%s %q: exit %d %s", locale, call, out.Exit, out.Err)
			}
			shell[i] = shell[i] || refused(out.Err)
		}
	}
	for i, call := range calls {
		_, bad := snapshotParseArgs(call, func() string { return "" })
		if bad == nil {
			t.Fatalf("%q: no refusal", call)
		}
		if refused(bad.Msg) != shell[i] {
			t.Errorf("%q: the shell refuses it for a space or a '#': %v, the Go says %s", call, shell[i], bad.Msg)
		}
	}
}

var m1bPositionLines = func() []string {
	rows := []string{"- current_step_file: a.md", "- prior current_step: a.md", "- CURRENT STEP: a.md", "* current_step: a.md",
		"- prİor current_step: a.md", "- superseded current_phase: a.md", "- current_ſtep: a.md", "- fİle current_step: a.md",
		"- current_step_fİle: a.md", "- branch: x", "- fİnalized_branch: x", "- gİt_branch: x", "- GIT_BRANCH: x", "- finalized_branch : x"}
	for _, c := range m1bWide {
		rows = append(rows, c+"- current_step_file: a.md", "- current_step_file: a.md"+c+"z", "- current"+c+"step: a.md", c+"- branch: x")
	}
	return rows
}()

// The functions the update's own awk program asked about a line; it ran them under C.
func TestM1bPositionLinesAsTheUpdate(t *testing.T) {
	bit := map[bool]string{true: "1", false: "0"}
	m1bKept(t, 100, m1bPositionLines, func(t *testing.T, i int, got string) {
		l := m1bPositionLines[i]
		have := bit[snapshotReadsAsPos(l)] + bit[snapshotCountedPos(l, base.Blanks)] + bit[snapshotNamesPos(base.LowerASCII(l))] + bit[SnapshotBranchLine(l)]
		if have != got {
			t.Errorf("%q: the shell says %s, the Go %s", l, got, have)
		}
	})
}

// The recover hook's grammar and its two reading functions: whether it counted a line, and the file name it read.
func TestM1bPositionAsTheHook(t *testing.T) {
	rows := m1bLedPlain()
	m1bKept(t, 92, rows, func(t *testing.T, i int, got string) {
		r := SnapshotPosition(SnapshotParse([]byte("## Pipeline Position\n" + rows[i] + "\n")))
		if have := strings.Join(r.Names, " "); have != got {
			t.Errorf("%q: the shell reads %q, the Go %q", rows[i], got, have)
		}
	})
}

func m1bLedPlain() []string {
	var rows []string
	for _, l := range m1bPositionLines {
		if !strings.HasPrefix(l, "\u00a0") && !strings.HasPrefix(l, "\u2003") {
			rows = append(rows, l)
		}
	}
	return rows
}

// The preflight's two readings of a line, its step file and its branch.
func TestM1bPreflightAsTheShell(t *testing.T) {
	rows := append(m1bLedPlain(), "- current_step_file: a.md\r", "- current_step_file: `a.md`\r", "- current_step_file: a.md \r", "- branch: x\r")
	m1bKept(t, 100, rows, func(t *testing.T, i int, got string) {
		r := SnapshotStepFile(SnapshotParse([]byte("## Pipeline Position\n" + rows[i] + "\n")))
		if have := r.Name + "|" + SnapshotBranchValue(rows[i]); have != got {
			t.Errorf("%q: the shell reads %q, the Go %q", rows[i], got, have)
		}
	})
}

// The count of lost lines, by the update's own command.
func TestM1bLostLinesAsTheShell(t *testing.T) {
	long := strings.Repeat("k", SnapshotConservationMinBytes)
	var rows []string
	for _, c := range m1bWide {
		rows = append(rows, long+c, c+long)
	}
	m1bKept(t, 36, rows, func(t *testing.T, i int, got string) {
		if have := strconv.Itoa(snapshotLostLines([]string{long}, []string{rows[i]})); have != got {
			t.Errorf("%q: the shell counts %s, the Go %s", rows[i], got, have)
		}
	})
}

// The agent word of a row, by the update's own trim and split statements.
func TestM1bAgentWordAsTheUpdate(t *testing.T) {
	var rows []string
	for _, c := range m1bWide {
		rows = append(rows, "a1"+c+"dev")
	}
	m1bKept(t, 18, rows, func(t *testing.T, i int, got string) {
		lines := []string{"## In-Flight Teammates", InflightHeader, rows[i] + " | dev | o | t | in-flight"}
		res, bad := snapshotApply(lines, snapshotOp{Name: "row-delete", A: "a1"}, "2030-01-02T03:04:05Z", nil)
		if hit := bad == nil && len(res.Lines) == 2; hit != (got == "1") {
			t.Errorf("%q: the shell finds the row %s, the Go %v (%+v)", rows[i], got, hit, bad)
		}
	})
}

// The record's own reading, by the command that takes it. The Go refuses what either locale refuses.
func TestM1bOwedAsTheShell(t *testing.T) {
	prog := m1bShellPath(t, "scripts", "check-owed-derivations")
	part := m1bPart(t, prog, `awk -F'\t' -v rf="$TMP/rows"`, `"$TMP/awk.err"`)
	const row = "OWED\ta.md:1\tc\t3\t4\tr\tl"
	rows := []string{row, "OWED\ta", "OWED\té.md:1\tc\t3\t4\tr\tl", "OWED\t\xff.md:1\tc\t3\t4\tr\tl", "OWED\ta.md:1\tc\t3\xff\t4\tr\tl"}
	for _, c := range m1bWide {
		rows = append(rows, c, c+row, "OWED\ta.md:1"+c+"\tc\t3\t4\tr\tl")
	}
	script := `TMP="$(mktemp -d)"; for l; do printf '%s\n' "$l" > "$TMP/rec"; ` + part + `echo "$?"; done; rm -f "$TMP"/*; rmdir "$TMP"`
	refused := make([]bool, len(rows))
	w, _ := basetest.World(t)
	for _, locale := range []string{"C", m1bUTF8} {
		got := m1bRun(t, w, locale, script, rows...)
		if len(got) != len(rows) {
			t.Fatalf("%d answers to %d rows", len(got), len(rows))
		}
		for i, g := range got {
			refused[i] = refused[i] || g != "0"
		}
	}
	for i, r := range rows {
		if _, err := OwedParse(r + "\n"); (err != nil) != refused[i] {
			t.Errorf("%q: the shell refuses %v, the Go says %v", r, refused[i], err)
		}
	}
}

// The subject manifest's file lines, by the function that prints them and the read that takes them.
func TestM1bManifestAsTheShell(t *testing.T) {
	prog := m1bShellPath(t, "scripts", "partition-subject")
	var rows []string
	for _, c := range append([]string{"  ", "\t ", " \t"}, m1bWide...) {
		rows = append(rows, "prd"+c+"notes/p.md", "prd notes/p"+c+"q.md", "prd notes/p.md"+c)
	}
	block := func(l string) string {
		return "<!-- REQUIREMENTS_SUBJECT v1\nfile: " + l + "\nREQUIREMENTS_SUBJECT_END -->\n"
	}
	script := `export LC_ALL=C; f="$(mktemp)"; ` + m1bPart(t, prog, "manifest_files()", `"$1"`) + "}\n" +
		`for l; do printf '<!-- REQUIREMENTS_SUBJECT v1\nfile: %s\nREQUIREMENTS_SUBJECT_END -->\n' "$l" > "$f"; read -r st rel <<< "$(manifest_files "$f")"; printf '%s|%s\n' "$st" "$rel"; done; rm -f "$f"`
	m1bBoth(t, script, rows, func(t *testing.T, i int, got string) {
		m := PartSubjectManifestParse([]byte(block(rows[i])))
		if len(m.Files) != 1 || m.Files[0].Stem+"|"+m.Files[0].Path != got {
			t.Errorf("%q: the shell reads %q, the Go %+v", rows[i], got, m.Files)
		}
	})
}

// The table operations, by the update's whole edit command on the same lines: the same lines come out, or both
// refuse with the same code.
func TestM1bTableAsTheUpdate(t *testing.T) {
	const head, row, other = "| agent | role | deliverable | dispatched-at | status |", "| a1 | dev | o | t | in-flight |", "| a2 | dev | p | t | stopped |"
	type call struct {
		text string
		op   snapshotOp
	}
	del := snapshotOp{Name: "row-delete", A: "a1"}
	set := snapshotOp{Name: "row-set", A: "a1", B: "deliverable", C: "q"}
	add := snapshotOp{Name: "row-add", A: "| a3 | dev | r | t | in-flight |"}
	var calls []call
	doc := func(lines ...string) string { return strings.Join(lines, "\n") + "\n" }
	for _, c := range m1bWide {
		calls = append(calls,
			call{doc("##"+c+"In-Flight Teammates", head, row, other), del},
			call{doc("## "+c+"In-Flight Teammates", head, row, other), del},
			call{doc("## In-Flight Teammates", head, other, "##"+c+"Open Items", row), del},
			call{doc("## In-Flight Teammates", head, row), snapshotOp{Name: "row-add", A: add.A + c}},
			call{doc("## In-Flight Teammates", head, row), snapshotOp{Name: "row-replace", A: "a1", B: add.A + c}})
		if c == "\r" {
			continue
		}
		calls = append(calls,
			call{doc("## In-Flight Teammates", head, row+c, other), set},
			call{doc("## In-Flight Teammates", head, c+row, other), set},
			call{doc("## In-Flight Teammates", head+c, row, other), set},
			call{doc("## In-Flight Teammates", head+c, row, other), add},
			call{doc("## In-Flight Teammates", head, "|---|---|---|---|---|"+c, other), add})
	}
	for _, word := range []string{"status", "\u017ftatus"} {
		h := strings.Replace(head, "status", word, 1)
		calls = append(calls,
			call{doc("## In-Flight Teammates", h, row), snapshotOp{Name: "row-add", A: "| a3 | dev | r | t | gone |"}},
			call{doc("## In-Flight Teammates", h, row), snapshotOp{Name: "row-status", A: "a1", B: "stopped"}},
			call{doc("## In-Flight Teammates", h), snapshotOp{Name: "line-add", A: "In-Flight Teammates", B: "| a3 | dev | r | t | gone |", C: "0"}})
	}
	asked := basetest.Kept(t, 182).Calls(t)
	for _, locale := range []string{"C", m1bUTF8} {
		done := 0
		for _, c := range calls {
			got := asked.Answer(locale, c.text, c.op.Name, c.op.A, c.op.B, c.op.C).Out
			res, bad := snapshotApply(splitLines([]byte(c.text)), c.op, "n", nil)
			have := "0 " + strings.Join(res.Lines, "~") + "~"
			if bad != nil {
				have = strconv.Itoa(bad.Code)
			} else {
				done++
			}
			if have != got {
				t.Errorf("%s: %q %q:\nthe shell %q\nthe Go    %q", locale, c.text, c.op, got, have)
			}
		}
		if done < 20 || done == len(calls) {
			t.Errorf("%d of %d calls were done", done, len(calls))
		}
	}
}

// Two step files and a recorded branch are read with the spaces and letters of either locale.
func TestM1bPreflightOfEitherLocale(t *testing.T) {
	const first = "- current_step_file: route.md\n"
	steps := map[string]int{ // 1 must be two files, -1 must be one
		first + "- current_step_file: plan.md":       1,
		first + "- current_step_file: route.md":      -1,
		first + "- prior current_step_file: plan.md": -1,
		first + "- note: plan.md":                    -1,
	}
	branches := map[string]int{"- branch: other": 1, "- note: other": -1, "- branch:": -1}
	for _, c := range append([]string{"\u2013", "\u00e9"}, m1bWide...) {
		for _, second := range []string{c + "- current_step_file: plan.md", c + "- CURRENT_STEP_FILE: plan.md", "- current" + c + "step" + c + "file: plan.md", "- current_step_file:" + c + "plan.md", "-" + c + "current_step_file: plan.md"} {
			steps[first+second] = 0
		}
		for _, l := range []string{c + "- branch: other", "- branch:" + c + "other", "- branch" + c + ": other", "-" + c + "branch: other", "- branch: other" + c + "x"} {
			branches[l] = 0
		}
	}
	var rows []string
	for _, s := range slices.Sorted(maps.Keys(steps)) {
		rows = append(rows, s)
	}
	nsteps := len(rows)
	for _, b := range slices.Sorted(maps.Keys(branches)) {
		rows = append(rows, b)
	}
	two, recorded := 0, 0
	m1bKept(t, 226, rows, func(t *testing.T, i int, got string) {
		said, rec, _ := strings.Cut(got, "|")
		d := SnapshotParse([]byte("## Pipeline Position\n" + rows[i] + "\n"))
		if i < nsteps {
			r := SnapshotStepFile(d)
			shell := said != "one"
			if shell {
				two++
			}
			if must := steps[rows[i]]; (shell && !r.Ambiguous) || (must == 1 && !(shell && r.Ambiguous)) || (must == -1 && (shell || r.Ambiguous || r.Name != "route.md")) {
				t.Errorf("%q: the shell says %q, the Go %+v", rows[i], said, r)
			}
			return
		}
		have, ok := SnapshotBranch(d)
		conflict := SnapshotBranchConflict(d)
		if rec != "" {
			recorded++
		}
		if must := branches[rows[i]]; (rec != "" && !conflict && !(ok && have == rec)) || (must == 1 && (conflict || have != "other" || rec != "other")) || (must == -1 && (conflict || ok || rec != "")) {
			t.Errorf("%q: the shell reads %q, the Go %q %v, conflict %v", rows[i], rec, have, ok, conflict)
		}
	})
	if two < 6 || recorded < 12 {
		t.Errorf("the shell found two files %d times and a branch %d times: the cases do not tell", two, recorded)
	}
}

// Two position bullets that name different files are read with the spaces and letters of either locale.
func TestM1bPositionOfEitherLocale(t *testing.T) {
	const first = "- current_step_file: route.md\n"
	rows := []string{"- current_step_file: plan.md", "- current_step_file: route.md", "- prior current_step_file: plan.md", "- note: plan.md"}
	for _, c := range append([]string{"\u2013", "\u00e9"}, m1bWide...) {
		rows = append(rows, c+"- current_step_file: plan.md", "- current_step_file:"+c+"plan.md", "-"+c+"current_step_file: plan.md", "- current_step:"+c+"plan.md", c+"- current_phase: plan.md")
	}
	two := 0
	m1bKept(t, 118, rows, func(t *testing.T, i int, got string) {
		r := SnapshotPosition(SnapshotParse([]byte("## Pipeline Position\n" + first + rows[i] + "\n")))
		shell := got != "" && got != "route.md"
		if shell {
			two++
		}
		if (shell && !r.Ambiguous) || (i == 0 && !(shell && r.Ambiguous)) || (i > 0 && i < 4 && (shell || r.Ambiguous || r.StepFile != "route.md")) {
			t.Errorf("%q: the shell reads %q, the Go %+v", rows[i], got, r)
		}
	})
	if two < 6 {
		t.Errorf("the shell read a second file %d times: the cases do not tell", two)
	}
}

// A snapshot the preflight, which sets no locale, reads no step file from under C or under a UTF-8 locale
// gives the Go no step file name.
func TestM1bStepFileNotText(t *testing.T) {
	const head = "## Pipeline Position\n"
	rows := []string{
		head + "- current_step_file: plan.md\n",
		head + "- current\xc3step_file: plan.md\n",
		head + "- current_step_file: plan.md \xc3\n",
		head + "- current_step_file: pl\xffan.md\n",
		head + "- current_step_file: plan.md\n- note: \xff\n",
		"prose \xff\n" + head + "- current_step_file: plan.md\n",
		head + "- current_step_file: plan.md\n## Next\nprose \xff\n",
	}
	none := 0
	m1bKept(t, 14, rows, func(t *testing.T, i int, got string) {
		r := SnapshotStepFile(SnapshotParse([]byte(rows[i])))
		if got == "name=" {
			none++
			if r.Name != "" {
				t.Errorf("%q: the shell reads no name, the Go %q", rows[i], r.Name)
			}
		}
	})
	if none == 0 {
		t.Error("the shell read a name from every row: the cases do not tell")
	}
}
