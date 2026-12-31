package update

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const (
	retiredSkill = "core/skills/ai-dlc/"
	retiredExt   = ".claude/skills/ai-dlc/extensions/"
	retiredOvr   = ".claude/skills/ai-dlc/overrides/"
)

// retiredManifest is this repository's own list of core files.
func retiredManifest(t testing.TB) string {
	t.Helper()
	text, err := os.ReadFile("../../../../skills/ai-dlc/core-manifest.md")
	must(t, err)
	return string(text)
}

// retiredShell asks for one shell detector's answer on the pair and gives its rows, sorted, and what it said beside them.
func retiredShell(t *testing.T, old classifyOld, locale, script string, args ...string) (rows []string, said string, exit int) {
	t.Helper()
	out := old.ask(t, locale, args[len(args)-1], script, args...) // the project comes last
	for _, row := range strings.Split(string(out.Stdout), "\n") {
		if row != "" {
			rows = append(rows, row)
		}
	}
	slices.Sort(rows)
	return rows, string(out.Stderr), out.Exit
}

// retiredRows is an answer's rows in the shell's form, sorted.
func retiredRows(a ClassifyAnswer[ClassifyFinding]) (rows []string) {
	for _, f := range a.Rows {
		at := f.Path
		if f.Line > 0 {
			at = fmt.Sprintf("%s:%d", f.Path, f.Line)
		}
		rows = append(rows, f.Status+"\t"+at+"\t"+f.Detail)
	}
	slices.Sort(rows)
	return rows
}

// retiredSame compares the two programs' rows. more is the rows only the Go has, less the ones only the shell has.
func retiredSame(t *testing.T, got, shell, more, less []string) {
	t.Helper()
	only := func(a, b []string) (out []string) {
		for _, s := range a {
			if !slices.Contains(b, s) {
				out = append(out, s)
			}
		}
		return out
	}
	slices.Sort(more)
	slices.Sort(less)
	if g := only(got, shell); !slices.Equal(g, more) {
		t.Errorf("only the Go:\n%q\nwant\n%q", g, more)
	}
	if s := only(shell, got); !slices.Equal(s, less) {
		t.Errorf("only the shell:\n%q\nwant\n%q", s, less)
	}
	if len(got) == 0 || len(shell) == 0 {
		t.Errorf("a side has no row: Go %d, shell %d", len(got), len(shell))
	}
}

// The parser gives the list the shell engine reads from its own file, but for the gate tables: they are deleted, and
// that engine's file is left as the installed engine reads it.
func TestClassifyRulebook(t *testing.T) {
	got, err := classifyRulebookParse(retiredManifest(t))
	shell := classifyKeptList(t, "rulebook:")
	want := slices.DeleteFunc(slices.Clone(shell), func(s string) bool { return s == retiredSkill+"gates/*"+".arms" })
	if len(shell)-len(want) != 1 {
		t.Errorf("the gate tables in the shell's list: %d", len(shell)-len(want))
	}
	if err != nil || !slices.Equal(got, want) {
		t.Errorf("%q, %v; the shell's list is %q", got, err, want)
	}
	for _, text := range []string{"", "machinery:\n  - a\n", "rulebook:\nnext:\n  - a\n", "the rulebook: is\n  - a\n"} {
		if got, err := classifyRulebookParse(text); err == nil {
			t.Errorf("%q gave %q", text, got)
		}
	}
	if got, err := classifyRulebookParse("rulebook:\r\n  - steps/*.md\r\nend:\r\n  - x\r\n"); err != nil || !slices.Equal(got, []string{retiredSkill + "steps/*.md"}) {
		t.Errorf("a list with carriage returns: %q, %v", got, err)
	}
}

const retiredMoved = "One line of a file that moves.\nTwo lines of a file that moves.\nThree lines of a file that moves.\nFour lines of a file that moves.\n"

// The layer files of the comparison: each holds one kind of text.
func retiredLayers() classifyFiles {
	line := "1. The **lead** reads the file."
	shape := "- Run: `/old-cmd now`"
	return classifyFiles{
		retiredExt + "plain.md":    "x\n- the lead   reads the file\n" + shape + "\n{gone_token}\n",
		retiredExt + "data.json":   "{\"a\": \"- Run: \\`/old-cmd\", \"b\": \"{gone_token}\", \"c\": \"The lead reads the file\"}\n",
		retiredExt + "other.txt":   shape + "\n" + line + "\n",
		retiredExt + ".dot.md":     shape + "\n" + line,
		retiredExt + "sub/d.md":    "\t" + line + "\t\n\t" + shape + "\n",
		retiredExt + "cr.md":       line + "\r\n" + shape + "\r\n",
		retiredExt + "bom.md":      "\ufeff" + line + "\n\ufeff" + shape + "\n",
		retiredExt + "nbsp.md":     "The\u00a0lead reads the file\nThe lead reads the file\u3000\n-\u00a0Run: `/old-cmd`\n",
		retiredExt + "bytes.md":    "\xe9\n" + line + "\n" + shape + "\xe9\n\xc9t\xc9 of bytes\n",
		retiredExt + "nul.md":      "a\x00b\n" + line + "\n- Run\x00: `/old-cmd`\n",
		retiredExt + "control.md":  "\x01" + line + "\n" + shape + "\x01\n",
		retiredExt + "case.md":     "THE LEAD READS THE FILE\n\u00e9T\u00c9 of letters\n- run: `/old-cmd`\n{GONE_TOKEN}\n",
		retiredExt + "a name.md":   shape + "\n" + line + "\n",
		retiredExt + "near.md":     "The lead reads the files\n- Run: `/old-cmdx`\n- Run: `/new-cmd`\n{gone_token\n",
		retiredExt + "blank.md":    "---\nname: x\n---\n\n# Title went\n| a | went |\n```bash\nbash\n~~~\n",
		retiredExt + "dashes.md":   "-- a line that opens with two dashes\n",
		retiredExt + "deep.md":     "Deep line went.\n- Deep: `/deep`\n",
		retiredExt + "moved.md":    "One line of a file that moves.\nFour lines of a file that moves.\n",
		retiredExt + "empty.md":    "",
		retiredOvr + "path1.md":    "hooks: steps/gone.md\nsee .claude/skills/ai-dlc/steps/gone.md\nGone file line.\n",
		retiredOvr + "path2.md":    "core/team-roles/tea.md\n",
		retiredOvr + "path3.md":    "team-roles/tea.md\n",
		retiredOvr + "path4.md":    "steps/gone\nteam-roles/teas.md\nescalations.md\n",
		retiredOvr + "path5.md":    ".claude/skills/ai-dlc/escalations.md\n",
		retiredOvr + "a\u00e9.md":  shape + "\n",
		".claude/skills/x/none.md": shape + "\n" + line + "\n",
		classifyOut + "s1/old.md":  shape + "\n" + line + "\nsteps/gone.md\n",
	}
}

func retiredPair(t *testing.T) (base.World, *basetest.Control, ClassifyRefs) {
	t.Helper()
	return retiredRelease.pair(t, retiredLayers())
}

// retiredRelease is the release of retiredPair.
var retiredRelease = shareRelease(func() []classifyFiles {
	return []classifyFiles{{
		classifyRulebookManifest: retiredManifest(preparing{}),
		retiredSkill + "steps/a.md": "# Title went\n1. The **lead** reads the file.\n- Run: `/old-cmd now`\nuses {gone_token} and {kept_token}\n" +
			"-- a line that opens with two dashes\n---\n```bash\nx\n```\n| a | went |\n\n\u00c9t\u00c9 of letters\n\xc9t\xc9 of bytes\nkept\n",
		retiredSkill + "steps/deep/n.md":  "Deep line went.\n- Deep: `/deep`\nstays\n",
		retiredSkill + "steps/gone.md":    "Gone file line.\n",
		retiredSkill + "steps/ren.md":     retiredMoved,
		retiredSkill + "escalations.md":   "e\n",
		retiredSkill + "SKILL.md":         "- Keep: `/kept`\n{kept_token}\nKEPT-STATE\n", // a release with no status word is refused
		retiredSkill + "templates/no.md":  "The template line went.\n",
		"core/team-roles/tea.md":          "- Tea: `/tea`\n",
		"core/fixtures/x/run.sh":          "1\n",
		"core/skills/ai-dlc/steps/b.list": "Not a rulebook line.\n",
	}, {
		retiredSkill + "steps/a.md":       "kept\nnew {kept_token}\n",
		retiredSkill + "steps/deep/n.md":  "stays\n",
		retiredSkill + "steps/gone.md":    "-",
		retiredSkill + "steps/ren.md":     "-",
		retiredSkill + "steps/ren2.md":    strings.Replace(retiredMoved, "Four", "Five", 1),
		retiredSkill + "escalations.md":   "-",
		retiredSkill + "templates/no.md":  "-",
		"core/team-roles/tea.md":          "-",
		"core/skills/ai-dlc/steps/b.list": "-",
	}}
})

func TestClassifyRetiredLayersAgainstTheShell(t *testing.T) {
	w, _, r := retiredPair(t)
	contract, passage := ClassifyRetiredContract(w, r), ClassifyRetiredPassage(w, r)
	must(t, contract.Err())
	must(t, passage.Err())
	retiredPlain(t, r, contract)
	retiredPlain(t, r, passage)
	answers := classifyRecorded(t, 4)
	classifyBoth(t, func(t *testing.T, env []string) {
		old := answers.of(t, r.Dist.Dir(), w.Root)
		// The release's manifest is this repository's own, so its commits get new names whenever that is edited.
		old.token("{BASE}", r.Base)
		old.token("{THEIRS}", r.Theirs)
		shell, said, exit := retiredShell(t, old, env[0], "retired-layer-contract.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		if exit != 0 {
			t.Fatalf("exit %d: %s", exit, said)
		}
		retiredSame(t, retiredRows(contract), shell, nil, nil)
		shell, said, exit = retiredShell(t, old, env[0], "retired-layer-passage.sh", r.Dist.Dir(), r.Base, r.Theirs, w.Root)
		if exit != 0 {
			t.Fatalf("exit %d: %s", exit, said)
		}
		// The shell loses a deleted line that opens with two dashes, prints grep's own message for a file with a NUL, and
		// lowers a letter outside ASCII only when every byte it was given is valid text.
		const row = "RETIRED-LAYER-PASSAGE\t" + retiredExt
		more := []string{row + "case.md:2\t\u00e9t\u00e9 of letters", row + "dashes.md:1\t-- a line that opens with two dashes", row + "nul.md:2\tthe lead reads the file"}
		if env[0] != "LC_ALL=C" {
			more = append(more, row+"bytes.md:4\t\xc9t\xc9 of bytes")
		}
		n := len(shell)
		shell = slices.DeleteFunc(shell, func(s string) bool { return strings.HasPrefix(s, row+"nul.md:Binary file ") })
		if n-len(shell) != 1 {
			t.Errorf("the shell's rows for a file with a NUL: %d", n-len(shell))
		}
		retiredSame(t, retiredRows(passage), shell, more, nil)
	})
}

// retiredPlain says that no row tells where the release repository, the project or a scratch file is: the report
// prints a detail as it is, and two reports of one tree are the same bytes.
func retiredPlain(t *testing.T, r ClassifyRefs, a ClassifyAnswer[ClassifyFinding]) {
	t.Helper()
	if len(a.Rows) == 0 {
		t.Error("no row to look at")
	}
	for _, f := range a.Rows {
		for _, at := range []string{r.Dist.Dir(), r.Proj.Root(), os.TempDir(), "\n", "\t"} {
			if strings.Contains(f.Detail, strings.TrimSuffix(at, "/")) {
				t.Errorf("a detail holds %q: %q", at, f.Detail)
			}
		}
	}
}
