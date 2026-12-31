package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// The stamp writes into the project, and git commits there before the first run: degree 4.
func TestApplyReadoptVerbs(t *testing.T) {
	basetest.Beside(t)
	const (
		old  = "The first rule everyone here obeys."
		new  = "The first rule nobody here obeys now."
		core = "core/skills/ai-dlc/"
		file = applyOverridesRel + "o.md"
	)
	w, _, r := classifyPairToChange(t, basetest.OnlyThisTest,
		classifyFiles{core + "steps/a.md": "## One\n\n" + old + "\n", core + "steps/c.md": "## One rule\n\n" + old + "\n", core + "steps/b.md": "## Two\n\ntext\n", core + "s.md": "## Rule\n\n" + old + "\n"},
		classifyFiles{core + "steps/a.md": "## One\n\n" + new + "\n", core + "steps/c.md": "## One rule\n\n" + new + "\n", core + "s.md": "## Rule\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n",
			core + "p.md": "## Ru\u2028le\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n\n## A\tb\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n"},
		classifyFiles{".claude/x": ""})
	short := strings.TrimSpace(git(t, w, r.Dist.Dir(), "rev-parse", "--short", r.Theirs))
	git(t, w, w.Root, "commit", "-q", "--allow-empty", "-m", "project")
	at := filepath.Join(w.Root, file)
	lay := func(shadows, body string) string {
		return fmt.Sprintf("---\nshadows: %s\nbase_sha: %s\nreason: r\n---\n\n## One\n%s\n", shadows, r.Base, body)
	}
	// Each outcome of the two verbs, whole: what is said, the exit and the write.
	for _, c := range []struct {
		name, shadows, body, how, note string
		exit                           int
		says                           string // on either stream
	}{
		{"check, new text taken", "steps/a.md#One", new, "", "", 0, "OK  o.md"},
		{"check, new text not taken", "steps/a.md#One", "ours", "", "", 0, "UNADOPTED-CORE-TEXT"},
		{"check, no heading named", "steps/a.md", new, "", "", 1, "names no heading"},
		{"check, a step that can be run", "steps/a.md#One", old, "", "", 1, ApplyReadoptStampVerb + " --dist " + r.Dist.Dir() + " --theirs " + short + " " + file + " reaffirm"},
		{"check, a pointer", "s.md#Rule", new, "", "", 1, "BLOCKED"},
		{"readopt", "steps/a.md#One", new, "readopt", "", 0, "STAMPED"},
		{"readopt, not all taken", "steps/a.md#One", "ours", "readopt", "", 0, "UNADOPTED-CORE-TEXT"},
		{"readopt, old text kept", "steps/a.md#One", old, "readopt", "", 1, "REFUSED"},
		{"readopt with a note", "steps/a.md#One", new, "readopt", "x", 2, "goes with reaffirm"},
		{"reaffirm", "steps/a.md#One", old, "reaffirm", "ours stays", 0, "STAMPED"},
		{"reaffirm, no reason given", "steps/a.md#One", old, "reaffirm", "", 1, "needs --note"},
		{"reaffirm, a reason of two lines", "steps/a.md#One", old, "reaffirm", "a\nb", 2, "one line"},
		{"reaffirm, a pointer named with a backslash", `s\.md#Rule`, old, "reaffirm", "ours stays", 2, "holds a backslash"},
		{"check, a heading named with a backslash", `s.md#Ru\le`, old, "", "", 2, "holds a backslash"},
		{"readopt, the heading after a second #", "steps/c.md#zebra#One rule", new, "readopt", "", 0, "STAMPED"},
		{"readopt, a space in the file", "steps/c .md #One rule", new, "readopt", "", 0, "STAMPED"},
		{"retire, a second #", "steps/c.md#One rule#zebra", old, "retire", "", 0, "RETIRED"},
		{"no such word", "steps/a.md#One", new, "adopt", "", 2, "not one of"},
	} {
		text := lay(c.shadows, c.body)
		put(t, w.Root, file, text)
		must(t, os.Chmod(at, 0o640))
		args := []string{"--dist", r.Dist.Dir(), "--theirs", "HEAD", file}
		run := ApplyReadoptCheck
		if c.how != "" {
			run, args = ApplyReadoptStamp, append(args, c.how)
			if c.note != "" {
				args = append(args, "--note", c.note)
			}
		}
		var said strings.Builder
		v := w
		v.Stdout, v.Stderr = &said, &said
		if got := run(v, args); got.Exit != c.exit || !strings.Contains(said.String(), c.says) || strings.Count(said.String(), "no heading after it") > 1 {
			t.Errorf("%s: exit %d, said:\n%s", c.name, got.Exit, &said)
		}
		want := text
		if c.exit == 0 && c.how != "" {
			want = strings.Replace(text, r.Base, short, 1)
			if c.note != "" {
				want = strings.Replace(want, "reason: r\n", "reason: r\n  RE-AFFIRMED against "+short+": "+c.note+"\n", 1)
			}
		}
		got, err := os.ReadFile(at)
		if c.how == "retire" {
			if !os.IsNotExist(err) {
				t.Errorf("%s: the file is still there: %v", c.name, err)
			}
			continue
		}
		must(t, err)
		if string(got) != want {
			t.Errorf("%s: the file holds\n%s", c.name, got)
		}
		if info, err := os.Stat(at); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("%s: mode %v, %v", c.name, info.Mode(), err)
		}
	}

	// What the text of an override makes of those outcomes, asked of the functions that the verbs ask before they write.
	for _, c := range []struct {
		name, shadows, body, how, note string
		outcome                        string // of the check; of a stamp "refused", or "" where it may be made
		says                           string
	}{
		{"check, old text kept", "steps/a.md#One", old, "", "", applyReadoptStale, "STALE-CORE-TEXT"},
		{"check, two files", "steps/a.md#One, steps/b.md#Two", new, "", "", applyReadoptUndecidable, "several core files (steps/a.md, steps/b.md)"},
		{"check, heading not in core", "steps/a.md#Three", new, "", "", applyReadoptUndecidable, "#Three is no heading in core/skills/ai-dlc/steps/a.md at " + short},
		{"check, a heading that ends a line, not in core", "steps/a.md#Thr\u2028ee", new, "", "", applyReadoptUndecidable, `#"Thr\u2028ee" is no heading in core/skills/ai-dlc/steps/a.md at ` + short},
		{"check, a heading that holds an escape, not in core", "steps/a.md#Thr\x1bee", new, "", "", applyReadoptUndecidable, `#"Thr\x1bee" is no heading in `},
		{"check, a heading with a tab, not in core", "steps/a.md#Thr\tee", new, "", "", applyReadoptUndecidable, "#Thr\tee is no heading in "},
		{"check, a pointer under a heading that ends a line", "p.md#Ru\u2028le", new, "", "", applyReadoptStub, `#"Ru\u2028le" (p.md) at ` + short + " only points to rule-bodies/rule-7.md"},
		{"check, a pointer under a heading with a tab", "p.md#A\tb", new, "", "", applyReadoptStub, "#A\tb (p.md) at " + short + " only points to rule-bodies/rule-7.md"},
		{"check, a body sent to its own file, the heading ends a line", "rule-bodies/rule-7.md#Ru\u2028le", "READ AND FOLLOW `rule-bodies/rule-7.md`", "", "", applyReadoptStub, `#"Ru\u2028le" (rule-bodies/rule-7.md): the body sends its reader`},
		{"check, a body sent to its own file", "rule-bodies/rule-7.md#Rule", "READ AND FOLLOW `rule-bodies/rule-7.md`", "", "", applyReadoptStub, "#Rule (rule-bodies/rule-7.md): the body sends its reader"},
		{"check, a lost base", "steps/a.md#One", new, "", "", applyReadoptUndecidable, "Set `base_sha:` to the release commit"},
		{"readopt, conflict marks", "steps/a.md#One", "<<<<<<< a\n" + new, "readopt", "", "refused", "line(s) 8"},
		{"reaffirm, conflict marks", "steps/a.md#One", "<<<<<<< a\n" + new, "reaffirm", "it stands", "refused", "line(s) 8"},
		{"readopt, two files", "steps/a.md#One, steps/b.md#Two", new, "readopt", "", "refused", "one override for each core file"},
		{"readopt, no heading named", "steps/a.md", new, "readopt", "", "refused", "names no heading"},
		{"readopt, a pointer", "s.md#Rule", new, "readopt", "", "refused", "POINTER-STUB"},
		{"reaffirm, two files", "steps/a.md#One, steps/b.md#Two", old, "reaffirm", "ours stays", "", ""},
		{"reaffirm, a blank reason", "steps/a.md#One", old, "reaffirm", " ", "refused", "needs --note"},
		{"reaffirm, the printed command as it stands", "steps/a.md#One", old, "reaffirm", applyReadoptWhy, "refused", "needs --note"},
		{"reaffirm, a pointer", "s.md#Rule", old, "reaffirm", "ours stays", "refused", "POINTER-STUB"},
		{"readopt, a tab before the #", "steps/c.md\t#One rule", new, "readopt", "", "refused", "#One rule is no heading in "},
		{"readopt, a second #", "steps/c.md#One rule#zebra", new, "readopt", "", "refused", "#zebra is no heading in "},
		{"readopt, a comma first", ",steps/c.md#One rule", new, "readopt", "", "refused", "several core files"},
		{"readopt, a last heading that is a tab", "steps/c.md#One rule, #\t", new, "readopt", "", "refused", "has no heading after it"},
		{"readopt, a last heading that is a CR", "steps/c.md#One rule, #\r", new, "readopt", "", "refused", "has no heading after it"},
		{"readopt, one of two headings left out", "steps/c.md#One rule, #One rule#", new, "readopt", "", "refused", "has no heading after it"},
		{"reaffirm, a tab before the #", "steps/c.md\t#One rule", old, "reaffirm", "ours stays", "", ""},
		{"retire", "s.md#Rule", old, "retire", "", "", ""},
	} {
		text := lay(c.shadows, c.body)
		if c.name == "check, a lost base" {
			text = strings.Replace(text, r.Base, strings.Repeat("1", 40), 1)
		}
		put(t, w.Root, file, text)
		got, err := applyReadoptLoad(r.Dist, r.Proj, r.Theirs, file)
		must(t, err)
		outcome, lines := "", []string(nil)
		if c.how == "" {
			outcome, lines = applyReadoptVerdict(got)
		} else if lines = applyStampRefusal(got, c.how, c.note); len(lines) > 0 {
			outcome = "refused"
		}
		if said := strings.Join(lines, "\n"); outcome != c.outcome || !strings.Contains(said, c.says) || strings.Count(said, "no heading after it") > 1 {
			t.Errorf("%s: %q, said:\n%s", c.name, outcome, said)
		}
	}

	put(t, w.Root, file, "---\nshadows: steps/a.md#One\nbase_sha: "+r.Base+"\n---\n")
	put(t, w.Root, "docs/o.md", "x")
	must(t, os.Symlink("o.md", filepath.Join(w.Root, applyOverridesRel, "link.md")))
	for name, args := range map[string][]string{
		"unknown release":       {"--theirs", strings.Repeat("deadbeef", 5), file},
		"no release":            {file},
		"two overrides":         {"--theirs", "HEAD", file, file},
		"outside the overrides": {"--theirs", "HEAD", "docs/o.md"},
		"leaves them again":     {"--theirs", "HEAD", applyOverridesRel + "../../../../docs/o.md"},
		"a link":                {"--theirs", "HEAD", applyOverridesRel + "link.md"},
		"absent":                {"--theirs", "HEAD", applyOverridesRel + "none.md"},
	} {
		args = append([]string{"--dist", r.Dist.Dir()}, args...)
		if got := ApplyReadoptCheck(w, args); got.Exit != 2 {
			t.Errorf("check, %s: exit %d", name, got.Exit)
		}
		if got := ApplyReadoptStamp(w, append(args, "retire")); got.Exit != 2 {
			t.Errorf("retire, %s: exit %d", name, got.Exit)
		}
	}
	for _, f := range []string{file, "docs/o.md", applyOverridesRel + "link.md"} {
		if _, err := os.Lstat(filepath.Join(w.Root, f)); err != nil {
			t.Errorf("%s is gone: %v", f, err)
		}
	}
}
