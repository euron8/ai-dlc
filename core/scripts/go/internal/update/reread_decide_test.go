package update

import (
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	_ "ai-dlc/internal/checks"
	_ "ai-dlc/internal/gate"
	_ "ai-dlc/internal/round"
	_ "ai-dlc/internal/shard"
)

// The old names of the rows below and the program, written so that no file of ours holds an old name or a wrong command.
var rereadOldNames = strings.NewReplacer("PROGRAM", "scripts/ai-dlc/go/"+"ai-dlc", "PART", "partition-document"+".sh", "VERDICT", "verdict"+".sh", "DRIFT", "layer-drift"+".sh",
	"SPEC", "validate-spec-adoption"+".sh", "ANCHOR", "validate-locked-anchor"+".sh", "BUDGET", "validate-artifact-budget"+".sh", "WAIT", "wait-for-deliverable"+".sh", "RULES", "audit-rule-files"+".sh", "SPRINT", "sprint-status"+".sh")

func rereadTestNames() rereadNames { return rereadNamesOf(base.ReplacedAll(), base.ShippedTestNames()) }

// Each row is a core text before and after. A renamed one says how many old names it had; -1 is a change that is to be asked.
func TestRereadProven(t *testing.T) {
	run, ran := "Run `bash scripts/ai-dlc/PART --map f` once.", "Run `PROGRAM part map f` once."
	fence := func(s string) string { return "```\n" + s + "\n```" }
	for name, row := range map[string]struct {
		was, now string
		names    int
	}{
		"a rename":                      {run, ran, 1},
		"wrapped elsewhere":             {"- Some words\n  here. " + run, "- Some words here.\n  " + ran, 1},
		"the short form of a bare name": {"See `PART --map` for it.", "See `part map` for it.", 1},
		"a bare name in prose":          {"PART says so, `f` too.", "part says so, `f` too.", -1},
		"another directory's engine":    {"Run `<lead engine>/PART --map f`.", "Run `<lead engine>/go/ai-dlc part map f`.", 1},
		"in a fence":                    {fence("scripts/ai-dlc/PART --map f"), fence("PROGRAM part map f"), 1},
		"a check named to the verdict":  {"Run `scripts/ai-dlc/VERDICT validate-locked-anchor <f>`.", "Run `PROGRAM gate verdict check locked-anchor <f>`.", 1},
		"one that stands there still":   {run + " It was `PART`.", ran + " It was `PART`.", 1},
		"two in one paragraph":          {run + "\n" + run, ran + "\n" + ran, 2},

		"no name at all":                              {"Run it once.", "Run it twice.", -1},
		"a word more":                                 {run, "Never r" + ran[1:], -1},
		"a word more in another place":                {run + "\n\nIt stops at 3.", ran + "\n\nIt stops at 4.", -1},
		"another command":                             {run, strings.Replace(ran, "map", "reassemble", 1), -1},
		"an argument less":                            {run, strings.Replace(ran, " f`", "`", 1), -1},
		"an option before the mode":                   {"Run `scripts/ai-dlc/PART --json x --map f`.", "Run `PROGRAM part map f`.", -1},
		"a name with no command":                      {"Run `DRIFT --adjudicated-codes` now.", "Run `ai-dlc-update classify --only layers` now.", -1},
		"the short form in a fence":                   {fence("scripts/ai-dlc/PART --map f"), fence("part map f"), -1},
		"the short form of a path":                    {"Run `scripts/ai-dlc/PART --map f`.", "Run `part map f`.", -1},
		"a program of another place":                  {"Run `.claude/hooks/PART --map f`.", "Run `.claude/hooks/go/ai-dlc part map f`.", -1},
		"an item out of its list":                     {"- When fresh:\n  - Delete it. " + run, "- When fresh:\n- Delete it. " + ran, -1},
		"a paragraph into an item":                    {"- one\n\nTwo. " + run, "- one\n  Two. " + ran, -1},
		"another marker":                              {"1. " + run, "- " + ran, -1},
		"a blank in a command":                        {run + "\n" + fence("rm -f out/*.tmp"), ran + "\n" + fence("rm -f out/* .tmp"), -1},
		"a key out of its parent":                     {run + "\n" + fence("a:\n  b: 1"), ran + "\n" + fence("a:\nb: 1"), -1},
		"a line into frontmatter's next":              {"---\na: 1\nb: 2\n---\n" + run, "---\na: 1 b: 2\n---\n" + ran, -1},
		"text into code":                              {run + "\n\nTwo words", ran + "\n\n    Two words", -1},
		"code out of its fence":                       {run + "\n" + fence("x y"), ran + "\nx y", -1},
		"blanks in a code span":                       {run + " `X=1`", ran + " `X = 1`", -1},
		"a line end that is kept":                     {"One  \ntwo. " + run, "One\ntwo. " + ran, -1},
		"a heading's underline":                       {run + "\n\nTitle\n-----", ran + "\n\nTitle -----", -1},
		"a sentence put elsewhere":                    {run + " One. Two.", ran + " Two. One.", -1},
		"a command across a sentence":                 {"Run `scripts/ai-dlc/PART x; y --map`.", "Run `PROGRAM part map x; y`.", -1},
		"a heading that ends elsewhere":               {run + "\n\n## Delete when\nstale only.", ran + "\n\n## Delete\nwhen stale only.", -1},
		"text into a heading":                         {run + "\n\n## Never\ndelete it.", ran + "\n\n## Never delete it.", -1},
		"text into a table row":                       {run + "\n\n| a | b |\nc d", ran + "\n\n| a | b | c d", -1},
		"text into a row without rims":                {run + "\n\na | b\nc d", ran + "\n\na | b c d", -1},
		"text into a comment line":                    {run + "\n\n<!-- a -->\nc d", ran + "\n\n<!-- a --> c d", -1},
		"a short underline":                           {run + "\n\nT\n=", ran + "\n\nT =", -1},
		"a code span like a fence":                    {run + "\n\n```a```\n\n" + fence("rm x # then\nkeep y"), ran + "\n\n```a```\n\n" + fence("rm x # then keep y"), -1},
		"a fence in a longer fence":                   {run + "\n````\n```\na\nb\n````", ran + "\n````\n```\na b\n````", -1},
		"a whole fence in a longer one":               {run + "\n````\n```\na\nb\n```\nc\n````", ran + "\n````\n```\na b\n```\nc\n````", -1},
		"a code span like a fence, wrapped elsewhere": {run + "\n\n```a``` b\nc", ran + "\n\n```a``` b c", 1},
		"a fence that opens in a fence":               {run + "\n```\n```sh\n```\na\nb", ran + "\n```\n```sh\n```\na b", -1},
		"a fence behind an item":                      {run + "\n- ```\n  a\n  b\n  ```", ran + "\n- ```\n  a b\n  ```", -1},
		"a flag that others share":                    {"Run `scripts/ai-dlc/BUDGET --measure f`.", "Run `PROGRAM check artifact-budget f`.", -1},
		"that flag alone":                             {"Run `scripts/ai-dlc/BUDGET --measure`.", "Run `PROGRAM check artifact-budget`.", -1},
		"that flag, kept":                             {"Run `scripts/ai-dlc/BUDGET --measure f`.", "Run `PROGRAM check artifact-budget --measure f`.", 1},
		"another checkout":                            {"Run `../main/scripts/ai-dlc/PART --map f`.", "Run `PROGRAM part map f`.", -1},
		"a flag outside a code span":                  {"Run scripts/ai-dlc/WAIT --mark x.", "Run PROGRAM round wait --mark x.", -1},
		"no flag outside a code span":                 {"Run scripts/ai-dlc/WAIT x.", "Run PROGRAM round wait x.", 1},
		"a flag after a quoted path":                  {"Run `\"scripts/ai-dlc/WAIT\" --mark x`.", "Run `\"PROGRAM round wait\" --mark x`.", -1},
		"a flag behind an argument":                   {"Run `scripts/ai-dlc/WAIT x --mark`.", "Run `PROGRAM round wait x --mark`.", -1},
		"blank lines in a fence":                      {run + "\n" + fence("a\n\n\nb"), ran + "\n" + fence("a\n\nb"), -1},
		"bash in front of the program":                {"Run `bash scripts/ai-dlc/PART --map f`.", "Run `bash PROGRAM part map f`.", -1},
		"a home directory":                            {"Run `~/x/scripts/ai-dlc/PART --map f`.", "Run `~PROGRAM part map f`.", -1},
		"the second line of an indented block":        {run + "\n\n    a # x\n    b # y\n    c d", ran + "\n\n    a # x\n    b # y c d", -1},
		"an indented block, unchanged":                {run + "\n\n    a # x\n    b # y", ran + "\n\n    a # x\n    b # y", 1},
		"an indented block under a heading":           {run + "\n\n## H\n    a # x\n    b", ran + "\n\n## H\n    a # x b", -1},
		"an indented block with a marker":             {run + "\n\n    - a # x\n      b", ran + "\n\n    - a # x b", -1},
		"a quoted fence shown in a fence":             {run + "\n```\n> ```\na # x\nb\n> ```\n```", ran + "\n```\n> ```\na # x b\n> ```\n```", -1},
		"a deeper fence shown in a fence":             {run + "\n```\n    ```\na # x\nb\n    ```\n```", ran + "\n```\n    ```\na # x b\n    ```\n```", -1},
		"a shell with an option":                      {"Run `bash -x scripts/ai-dlc/PART --map f`.", "Run `bash -x PROGRAM part map f`.", -1},
		"a mode in a later span":                      {"Run `scripts/ai-dlc/WAIT f`, or with `--mark`.", "Run `PROGRAM round wait f`, or with `--mark`.", -1},
		"a mode with a value":                         {"Run scripts/ai-dlc/RULES --fail-on=local.", "Run PROGRAM check rule-files --fail-on=local.", -1},
		"a mode in brackets":                          {"Run `scripts/ai-dlc/WAIT [--mark] f`.", "Run `PROGRAM round wait [--mark] f`.", -1},
		"a mode beside a bar":                         {"Run `scripts/ai-dlc/WAIT --mark|--status f`.", "Run `PROGRAM round wait --mark|--status f`.", -1},
		"a mode beside a slash":                       {"Run `scripts/ai-dlc/WAIT --mark/--status f`.", "Run `PROGRAM round wait --mark/--status f`.", -1},
		"a mode and its value in one":                 {"Run `scripts/ai-dlc/WAIT --mark=x`.", "Run `PROGRAM round wait --mark=x`.", -1},
		"a mode in bold, later":                       {"Run `scripts/ai-dlc/WAIT f` with **--mark**.", "Run `PROGRAM round wait f` with **--mark**.", -1},
		"other brackets":                              {"Run `scripts/ai-dlc/WAIT [--since <t>] f`.", "Run `PROGRAM round wait [--since <t>] f`.", 1},
		"an item that begins with code":               {run + "\n\n-     a # x\n      b", ran + "\n\n-     a # x b", -1},
		"a line behind a comment":                     {run + "\n\n<!-- a\nb -->\nc d", ran + "\n\n<!-- a\nb --> c d", -1},
		"a shell with an option and its value":        {"Run `bash -o pipefail scripts/ai-dlc/PART --map f`.", "Run `bash -o pipefail PROGRAM part map f`.", -1},
		"a shell by its path":                         {"Run `/bin/bash scripts/ai-dlc/PART --map f`.", "Run `/bin/bash PROGRAM part map f`.", -1},
		"a shell in the command before":               {"Run `bash x.sh; scripts/ai-dlc/PART --map f`.", "Run `bash x.sh; PROGRAM part map f`.", 1},
		"a mode with a value, in its place":           {"Run `scripts/ai-dlc/RULES --fail-on=local`.", "Run `PROGRAM check rule-files --fail-on local`.", 1},
		"a plain mode right behind":                   {"Run scripts/ai-dlc/SPRINT sprint-id now.", "Run PROGRAM sprint status sprint-id now.", -1},
		"a plain mode as a word":                      {"Run `scripts/ai-dlc/WAIT f` and mark --marked.", "Run `PROGRAM round wait f` and mark --marked.", 1},
	} {
		n := rereadTestNames()
		was, now := rereadOldNames.Replace(row.was), rereadOldNames.Replace(row.now)
		used, ok := n.proven(n.pieces(was, false), n.pieces(now, false))
		if ok != (row.names > 0) || ok && len(used) != row.names {
			t.Errorf("%s: proven %v with %v, want %d names\n%s\n%s", name, ok, used, row.names, was, now)
		}
	}
}

// What is proven is left out; everything else that git shows as changed is in a passage.
func TestRereadCompare(t *testing.T) {
	n := rereadTestNames()
	was := rereadOldNames.Replace("# Top\n\nRun `PART --map`. It stops when: one is there; two are not.\n\n2. First of it.\n   Moved words here.\n\nThe end.\n")
	now := "# Top\n\nRun `part map`. It stops when: one is there; three are not.\n\nMoved words here.\n\nThe end.\n"
	passages, left := n.compare(n.pieces(was, true), n.pieces(now, true))
	if len(left) != 1 || left[0].From != 3 || left[0].To != 3 || len(left[0].Used) != 1 {
		t.Errorf("left out: %+v", left)
	}
	var got []string
	for _, x := range passages {
		for _, p := range x.From {
			got = append(got, "-"+p.Text+"|"+p.Open)
		}
		for _, p := range x.To {
			got = append(got, "+"+p.Text+"|"+p.Open)
		}
	}
	want := []string{"-two are not.|It stops when: one is there;", "-2. First of it.|", "-Moved words here.|",
		"+three are not.|It stops when: one is there;", "+Moved words here.|"}
	if !slices.Equal(got, want) {
		t.Errorf("passages:\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	// A sentence may end inside a command: what stands in it is compared as far as it goes.
	x, y := rereadOldNames.Replace("Run `PART --map a; b` now."), "Run `part map a; b` now."
	if passages, left := n.compare(n.pieces(x, true), n.pieces(y, true)); len(left) != 1 || len(passages) != 0 {
		t.Errorf("a command in two pieces: %+v, left out %+v", passages, left)
	}
	if at := rereadWhere("# A\n```\n## no\n```\n### B\nx\n## C", 6); at != "### B" {
		t.Errorf("under %q", at)
	}
}

func TestRereadParse(t *testing.T) {
	for line, good := range map[string]bool{
		"--theirs a": true, "--theirs a --dist b --record": true, "--record --dist b --theirs a": true,
		"": false, "--dist b": false, "--theirs": false, "--theirs --record": false, "--theirs a --theirs b": false,
		"--theirs a --record --record": false, "--theirs a --base b": false, "--theirs a x": false,
	} {
		if a, why := rereadParse(base.FieldsAwk(line)); (why == "") != good || good && a.Theirs != "a" {
			t.Errorf("%q: %+v %q", line, a, why)
		}
	}
}

func TestRereadQuoted(t *testing.T) {
	long := "A line with enough letters in it to be quoted."
	for text, want := range map[string]string{
		"## " + long + "\nshort\n\t" + long + " \n": long, "short\n": "", long[:10] + "\u00e9" + long[10:]: "",
	} {
		if got := rereadQuoted(text); got != want {
			t.Errorf("%q: %q", text, got)
		}
	}
}

// A section that one side does not have proves nothing, and one that both have runs over its children.
func TestRereadSections(t *testing.T) {
	was, now := "## 1. A\nx\n### In it\ny\n## 2. B\nz\n", "## 1. A\nx\n### In it\ny\n## 3. C\nz\n"
	if a, b, ok := rereadSections(was, now, []string{"1. A"}); !ok || a[0] != (rereadSpan{1, 4}) || b[0] != a[0] {
		t.Errorf("%v %v %v", a, b, ok)
	}
	for _, name := range []string{"2. B", "3. C", "4. D"} {
		if _, _, ok := rereadSections(was, now, []string{"1. A", name}); ok {
			t.Errorf("%s is on both sides", name)
		}
	}
}

// Where the fences of a text do not pair, a heading behind the open one still counts as one.
func TestRereadParents(t *testing.T) {
	for text, want := range map[string]string{
		"# T\n```\n## 1. A\n### 1a. B":        "# T|## 1. A",
		"# T\n```\n## no\n```\n### 1a. B":     "# T",
		"# T\n## 1. A\n### x\n## 2. C\n### B": "# T|## 2. C",
	} {
		if got := strings.Join(rereadParents(text, strings.Count(text, "\n")+1), "|"); got != want {
			t.Errorf("%q stands under %q", text, got)
		}
	}
}
