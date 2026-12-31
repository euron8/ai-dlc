package update

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

const applyMergeAt = applyOverridesRel + "o.md"

// The release's text before and after: One and Deep change, Two does not. Deep stands inside Four.
var applyMergeCore = [2]string{
	"# T\n\n## One\n\nalpha\nbeta\ngamma\ndelta\n\n## Two\n\nsame\n\n## Four\n\nin four\n\n### Deep\n\nd1\nd2\nd3\n",
	"# T\n\n## One\n\nalpha\nbeta\ngamma\ndelta, now more\n\n## Two\n\nsame\n\n## Four\n\nin four\n\n### Deep\n\nd1\nd2\nd3, now more\n",
}

var applyMergeCases = []struct {
	name, shadows, body string
	outcome             string
	want                string // the body; "": as it was. "marks": git's marks are in it
	says                string // in a row
}{
	{"theirs' line, our line", "steps/a.md#One", "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta\n", ApplyMerged, "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta, now more\n", ""},
	{"no line end at the end", "steps/a.md#One", "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta", ApplyMerged, "\n## One\n\nalpha, ours\nbeta\ngamma\ndelta, now more", ""},
	{"blank lines about it", "steps/a.md#One", "\n\n\n## One\n\nalpha\nbeta\ngamma\ndelta\n\n\n", ApplyMerged, "\n\n\n## One\n\nalpha\nbeta\ngamma\ndelta, now more\n\n\n", ""},
	{"no heading, one section", "steps/a.md#Four", "in four\n\nmore of ours\n\n### Deep\n\nd1\nd2\nd3\n", ApplyMerged, "in four\n\nmore of ours\n\n### Deep\n\nd1\nd2\nd3, now more\n", ""},
	{"two sections, one moved, prose between", "steps/a.md#One, steps/a.md#Two", "ours first\n\n## Two\n\nsame, ours\n\n## Mine\n\nx\n\n## One\n\nalpha\nbeta\ngamma\ndelta\n\n## Last\n\ny\n",
		ApplyMerged, "ours first\n\n## Two\n\nsame, ours\n\n## Mine\n\nx\n\n## One\n\nalpha\nbeta\ngamma\ndelta, now more\n\n## Last\n\ny\n", ""},
	{"already there", "steps/a.md#One", "\n## One\n\nalpha\nbeta\ngamma\ndelta, now more\n", ApplyMerged, "", ""},
	{"nothing moved", "steps/a.md#Two", "\n## Two\n\nours\n", ApplyMerged, "", ""},
	{"both changed it", "steps/a.md#One", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n", ApplyConflict, "marks", ""},
	{"both changed it, text after", "steps/a.md#One, steps/a.md#Two", "\n## One\n\nalpha\nbeta\ngamma\ndelta, ours\n\n\n## Two\n\nsame\n", ApplyConflict, "marks", ""},
	{"one inside the other", "steps/a.md#Four, steps/a.md#Deep", "## Four\n\nin four\n\n### Deep\n\nd1\nd2\nd3\n", ApplyMerged, "## Four\n\nin four\n\n### Deep\n\nd1\nd2\nd3, now more\n", ""},
	{"inside another, not so in core", "steps/a.md#One, steps/a.md#Deep", "## One\n\nalpha\n\n### Deep\n\nd1\n", ApplyRefused, "", "share lines"},
	{"a changed one that the body lacks", "steps/a.md#Two, steps/a.md#One", "## Two\n\nsame\n", ApplyMerged, "", "core changed #One"},
	{"two and none in the body", "steps/a.md#One, steps/a.md#Two", "ours\n", ApplyRefused, "", "holds none of them"},
	{"marks of an earlier merge", "steps/a.md#One", "\n## One\n\n<<<<<<< a\nalpha\n=======\nb\n>>>>>>> c\n", ApplyRefused, "", "line(s) 9 11 13"},
	{"no such heading in core", "steps/a.md#Three", "x\n", ApplyRefused, "", "#Three is no heading"},
	{"a pointer", "s.md#Rule", "x\n", ApplyStub, "", "only points to"},
}

// applyMergeIDs is the commits of the release of applyMergeMade: base and theirs.
var applyMergeIDs []string

// applyMergeMade is a project with one empty commit, and beside it the release whose step and stub a merge readopts.
var applyMergeMade = basetest.Prepare(func(m *basetest.Making) error {
	const core = "core/skills/ai-dlc/"
	stub := "## Rule\n\nREAD AND FOLLOW `rule-bodies/rule-7.md`\n"
	t, dir := preparing{}, m.Place("release")
	must(t, os.Mkdir(dir, 0o755))
	gitMade(m.World, dir, "init", "-q", "-b", "main")
	applyMergeIDs = releaseCommits(m.World, dir, []classifyFiles{{core + "steps/a.md": applyMergeCore[0], core + "s.md": stub},
		{core + "steps/a.md": applyMergeCore[1]}})
	classifyFiles{".claude/x": ""}.lay(t, m.World.Root)
	gitMade(m.World, m.World.Root, "commit", "-q", "--allow-empty", "-m", "project")
	return nil
}, basetest.Installed())

func applyMergeWorld(t *testing.T) (base.World, ClassifyRefs) {
	t.Helper()
	w, _, places := applyMergeMade.Copy(t)
	return w, releaseRefs(t, w, places["release"], applyMergeIDs)
}

func applyMergeHead(r ClassifyRefs, shadows string) string {
	return "---\nshadows: " + shadows + "\nbase_sha: " + r.Base + "\nreason: r\n---\n"
}

func TestApplyReadoptMerge(t *testing.T) {
	basetest.Beside(t)
	w, r := applyMergeWorld(t)
	at := filepath.Join(w.Root, applyMergeAt)
	short := strings.TrimSpace(git(t, w, r.Dist.Dir(), "rev-parse", "--short", r.Theirs))
	for _, c := range applyMergeCases {
		head := applyMergeHead(r, c.shadows)
		put(t, w.Root, applyMergeAt, head+c.body)
		must(t, os.Chmod(at, 0o640))
		m, err := ApplyReadoptMerge(w, ApplyRequest{Dist: r.Dist, Theirs: "HEAD"}, applyMergeAt)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		data, err := os.ReadFile(at)
		must(t, err)
		got, want := strings.TrimPrefix(string(data), head), c.want
		if want == "" {
			want = c.body
		}
		if want == "marks" {
			if len(applyConflictLines(data)) != 3 || !strings.Contains(got, "<<<<<<< override (yours)\n") || !strings.Contains(got, "\n>>>>>>> core@"+short+"\n") {
				t.Errorf("%s: no marks in\n%s", c.name, got)
			}
		} else if got != want {
			t.Errorf("%s: the body is\n%q\nnot\n%q", c.name, got, want)
		}
		if m.Outcome != c.outcome || m.Wrote != (string(data) != head+c.body) || (m.Blob != "") != (c.outcome == ApplyMerged) || (m.Digest != "") != (c.outcome == ApplyConflict) {
			t.Errorf("%s: %+v", c.name, m)
		}
		if said := applyRowsText(t, m.Rows); !strings.Contains(said, c.says) || (said == "") != (c.says == "") {
			t.Errorf("%s: rows %q", c.name, said)
		}
		if info, err := os.Stat(at); err != nil || info.Mode().Perm() != 0o640 {
			t.Errorf("%s: mode %v %v", c.name, info.Mode(), err)
		}
	}
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	dir, err := keyDir(p)
	must(t, err)
	if left, _ := filepath.Glob(dir + "/merge*"); len(left) > 0 {
		t.Errorf("left behind: %q", left)
	}
}

func applyRowsText(t *testing.T, rows []ApplyRow) string {
	t.Helper()
	var out strings.Builder
	for _, row := range rows {
		line, err := ApplyRowLine(row)
		must(t, err)
		out.WriteString(line + "\n")
	}
	return out.String()
}
