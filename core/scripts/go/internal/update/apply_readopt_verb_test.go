package update

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyReadoptVerbs(t *testing.T) {
	basetest.Beside(t)
	const (
		old  = "The first rule everyone here obeys."
		new  = "The first rule nobody here obeys now."
		core = "core/skills/ai-dlc/"
		file = applyOverridesRel + "o.md"
	)
	w, _, r := classifyPair(t,
		classifyFiles{core + "steps/a.md": "## One\n\n" + old + "\n", core + "steps/c.md": "## One rule\n\n" + old + "\n", core + "steps/b.md": "## Two\n\ntext\n", core + "s.md": "## Rule\n\n" + old + "\n"},
		classifyFiles{core + "steps/a.md": "## One\n\n" + new + "\n", core + "steps/c.md": "## One rule\n\n" + new + "\n", core + "s.md": "## Rule\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n"},
		classifyFiles{".claude/x": ""})
	short := strings.TrimSpace(git(t, w, r.Dist.Dir(), "rev-parse", "--short", r.Theirs))
	git(t, w, w.Root, "commit", "-q", "--allow-empty", "-m", "project")
	at := filepath.Join(w.Root, file)
	for _, c := range []struct {
		name, shadows, body, how, note string
		exit                           int
		says                           string // on either stream
	}{
		{"check, old text kept", "steps/a.md#One", old, "", "", 1, "STALE-CORE-TEXT"},
		{"check, new text taken", "steps/a.md#One", new, "", "", 0, "OK  o.md"},
		{"check, new text not taken", "steps/a.md#One", "ours", "", "", 0, "UNADOPTED-CORE-TEXT"},
		{"check, two files", "steps/a.md#One, steps/b.md#Two", new, "", "", 1, "several core files (steps/a.md, steps/b.md)"},
		{"check, no heading named", "steps/a.md", new, "", "", 1, "names no heading"},
		{"check, heading not in core", "steps/a.md#Three", new, "", "", 1, "#Three is no heading in core/skills/ai-dlc/steps/a.md at " + short},
		{"check, a step that can be run", "steps/a.md#One", old, "", "", 1, ApplyReadoptStampVerb + " --dist " + r.Dist.Dir() + " --theirs " + short + " " + file + " reaffirm"},
		{"check, a lost base", "steps/a.md#One", new, "", "", 1, "Set `base_sha:` to the release commit"},
		{"check, a pointer", "s.md#Rule", new, "", "", 1, "BLOCKED"},
		{"readopt", "steps/a.md#One", new, "readopt", "", 0, "STAMPED"},
		{"readopt, not all taken", "steps/a.md#One", "ours", "readopt", "", 0, "UNADOPTED-CORE-TEXT"},
		{"readopt, old text kept", "steps/a.md#One", old, "readopt", "", 1, "REFUSED"},
		{"readopt, conflict marks", "steps/a.md#One", "<<<<<<< a\n" + new, "readopt", "", 1, "line(s) 8"},
		{"reaffirm, conflict marks", "steps/a.md#One", "<<<<<<< a\n" + new, "reaffirm", "it stands", 1, "line(s) 8"},
		{"readopt, two files", "steps/a.md#One, steps/b.md#Two", new, "readopt", "", 1, "one override for each core file"},
		{"readopt, no heading named", "steps/a.md", new, "readopt", "", 1, "REFUSED"},
		{"readopt, a pointer", "s.md#Rule", new, "readopt", "", 1, "POINTER-STUB"},
		{"readopt with a note", "steps/a.md#One", new, "readopt", "x", 2, "goes with reaffirm"},
		{"reaffirm", "steps/a.md#One", old, "reaffirm", "ours stays", 0, "STAMPED"},
		{"reaffirm, two files", "steps/a.md#One, steps/b.md#Two", old, "reaffirm", "ours stays", 0, "STAMPED"},
		{"reaffirm, no reason given", "steps/a.md#One", old, "reaffirm", "", 1, "needs --note"},
		{"reaffirm, a blank reason", "steps/a.md#One", old, "reaffirm", " ", 1, "needs --note"},
		{"reaffirm, the printed command as it stands", "steps/a.md#One", old, "reaffirm", applyReadoptWhy, 1, "needs --note"},
		{"reaffirm, a reason of two lines", "steps/a.md#One", old, "reaffirm", "a\nb", 2, "one line"},
		{"reaffirm, a pointer", "s.md#Rule", old, "reaffirm", "ours stays", 1, "POINTER-STUB"},
		{"reaffirm, a pointer named with a backslash", `s\.md#Rule`, old, "reaffirm", "ours stays", 2, "holds a backslash"},
		{"check, a heading named with a backslash", `s.md#Ru\le`, old, "", "", 2, "holds a backslash"},
		{"readopt, a tab before the #", "steps/c.md\t#One rule", new, "readopt", "", 1, "REFUSED"},
		{"readopt, a second #", "steps/c.md#One rule#zebra", new, "readopt", "", 1, "REFUSED"},
		{"readopt, a comma first", ",steps/c.md#One rule", new, "readopt", "", 1, "REFUSED"},
		{"readopt, a last heading that is a tab", "steps/c.md#One rule, #\t", new, "readopt", "", 1, "has no heading after it"},
		{"readopt, a last heading that is a CR", "steps/c.md#One rule, #\r", new, "readopt", "", 1, "REFUSED"},
		{"readopt, one of two headings left out", "steps/c.md#One rule, #One rule#", new, "readopt", "", 1, "has no heading after it"},
		{"readopt, the heading after a second #", "steps/c.md#zebra#One rule", new, "readopt", "", 0, "STAMPED"},
		{"readopt, a space in the file", "steps/c .md #One rule", new, "readopt", "", 0, "STAMPED"},
		{"reaffirm, a tab before the #", "steps/c.md\t#One rule", old, "reaffirm", "ours stays", 0, "STAMPED"},
		{"retire, a second #", "steps/c.md#One rule#zebra", old, "retire", "", 0, "RETIRED"},
		{"retire", "s.md#Rule", old, "retire", "", 0, "RETIRED"},
		{"no such word", "steps/a.md#One", new, "adopt", "", 2, "not one of"},
	} {
		text := fmt.Sprintf("---\nshadows: %s\nbase_sha: %s\nreason: r\n---\n\n## One\n%s\n", c.shadows, r.Base, c.body)
		if strings.HasSuffix(c.name, "a lost base") {
			text = strings.Replace(text, r.Base, strings.Repeat("1", 40), 1)
		}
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
