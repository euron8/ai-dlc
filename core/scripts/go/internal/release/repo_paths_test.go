package release

import (
	"fmt"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// repoOut is the pipeline's root directory; no file of this unit writes it with a name after it.
const repoOut = "_bmad" + "-output"

// repoPlaces is findings and an error as one text, a line each: the rule, the path, the line and the text.
func repoPlaces(out []base.Finding, err error) string {
	var b strings.Builder
	for _, f := range out {
		fmt.Fprintln(&b, base.FindingLine(f))
	}
	if err != nil {
		fmt.Fprintln(&b, "error:", err)
	}
	return b.String()
}

// repoWants compares what a rule said with the texts that must stand in it, one a line; none means silence.
func repoWants(t *testing.T, name, said string, want ...string) {
	t.Helper()
	if strings.Count(said, "\n") != len(want) {
		t.Errorf("%s: want %d lines, got:\n%s", name, len(want), said)
		return
	}
	for _, w := range want {
		if !strings.Contains(said, w) {
			t.Errorf("%s: no %q in:\n%s", name, w, said)
		}
	}
}

func repoGrammar(ledger string) string {
	return "# g\n```\nareas:\n  " + repoOut + "/plan\n  docs/reviews\n```\n\n```scan-roots\n" + repoOut + "\ndocs/reviews\n```\n\n" +
		"```" + repoLedgerFence + "\n" + ledger + "```\n\n" + repoArchiveDest + "\n"
}

func TestRepoPathsJudge(t *testing.T) {
	roots := []string{repoOut, "docs/reviews"}
	areas := []string{repoOut + "/plan", "docs/reviews"}
	at := repoStepsDir + "/a" + repoMD
	for _, c := range []struct {
		name, text string
		want       []string
	}{
		{"conforming", "`docs/reviews/s<N>/review.md`, docs/reviews/s12/x.md and docs/reviews/s*/x.md.", nil},
		{"token in a name", "x\ndocs/reviews/sprint-<N>.md", []string{at + ":2: docs/reviews/sprint-<N>.md"}},
		{"no token in a name", "docs/reviews/sprinter-<M>.md", nil},
		{"token in a directory", "docs/reviews/s<N>/story-S7-a/x.md", []string{`"story-S7-a"`}},
		{"two on a line", "docs/reviews/a-s1.md docs/reviews/b-s2.md", []string{"a-s1.md", "b-s2.md"}},
		{"token by a variable", "docs/reviews/retro-s${N}.md", []string{"I82: "}},
		{"token by a variable in the slot", "docs/reviews/s<N>/retro-s${N}.md", []string{`"retro-s${N}.md"`}},
		{"slot by a variable", "docs/reviews/s${N}/${KIND}.md", nil},
		{"variable with no slot", "docs/reviews/dev-${NAME}.md", []string{`"dev-${NAME}.md"`}},
		{"variable in the slot", "docs/reviews/s<N>/dev-${NAME}.md", nil},
		{"variable in a directory", "docs/reviews/${NAME}/x.md", nil},
		{"hidden id", "docs/reviews/<story-id>-review.md", []string{"I99: "}},
		{"hidden id in the slot", "docs/reviews/s<N>/<story-id>-review.md", []string{"I99: "}},
		{"hidden number", "docs/reviews/r-<N>.md", []string{"I99: "}},
		{"number in the slot", "docs/reviews/s<N>/r-<N>.md", nil},
		{"index hides nothing", "docs/reviews/<story-index>-review.md", nil},
		{"token beside an id is one finding", "docs/reviews/<id>-s<N>.md", []string{"I82: "}},
		{"id in a directory", "docs/reviews/<id>/x.md", nil},
		{"directory with no slot", "docs/reviews/party/.", []string{"I82b: " + at + ":1: the directory docs/reviews/party/ "}},
		{"file with no slot", "docs/reviews/party", nil},
		{"the area itself", "docs/reviews/", nil},
		{"directory in the slot", "docs/reviews/s<N>/party/", nil},
		{"directory under no area", repoOut + "/party/", nil},
		{"slot under no area", repoOut + "/x/s<N>/a.md", []string{`I82b: ` + at + `:1: ` + repoOut + `/x/s<N>/a.md`}},
		{"slot below a directory of an area", "docs/reviews/x/s<N>/a.md", []string{"I82b: "}},
		{"two slots", "docs/reviews/s1/s2/a.md", nil},
		{"under no root", "docs/other/a-s1.md docs/reviewsx/a-s1.md", nil},
		{"a tab ends it", "docs/reviews/a\t-s1.md", nil},
		{"CRLF ends it", "docs/reviews/party/\r\nx\r\n", []string{"docs/reviews/party/ is under"}},
		{"a wide letter ends it", "docs/reviews/aé-s1.md", nil},
		{"a wide space ends it", "docs/reviews/a\u00a0-s1.md", nil},
	} {
		got := repoPathsJudge(repoPathUses([]repoFile{{at, c.text}}, roots), repoGrammar(""), areas, roots)
		repoWants(t, c.name, repoPlaces(got, nil), c.want...)
	}

	uses := repoPathUses([]repoFile{{at, "docs/reviews/a-s1.md docs/reviews/<id>.md docs/reviews/party/"}}, roots)
	repoWants(t, "ledger", repoPlaces(repoPathsJudge(uses, repoGrammar("docs/reviews/a-s1.md\ndocs/reviews/<id>.md\n\n"), areas, roots), nil), "I82b: ")
	repoWants(t, "stale ledger", repoPlaces(repoPathsJudge(nil, repoGrammar("docs/reviews/a-s1.md\n"), areas, roots), nil),
		"I82: "+repoGrammarFile+":14: the ledger excuses docs/reviews/a-s1.md")
	repoWants(t, "area under no root", repoPlaces(repoPathsJudge(nil, "", append(areas, "docs/reviewsx"), roots), nil), "the area docs/reviewsx")
	repoWants(t, "archive", repoPlaces(repoArchiveJudge(repoGrammar("")), nil))
	repoWants(t, "no archive", repoPlaces(repoArchiveJudge("s<N>/<basename>-archive.md"), nil), "I102: ")
}

func repoPathWorld(t *testing.T, made base.World) base.World {
	w := repoFolder(t, made)
	put(t, w, repoGrammarFile, repoGrammar(""))
	put(t, w, repoSkillFile, "docs/reviews/s<N>/a.md\n")
	put(t, w, repoStepsDir+"/a"+repoMD, "a\n")
	put(t, w, repoRolesDir+"/a"+repoMD, "a\n")
	put(t, w, repoRolesDir+"/appendix/a"+repoMD, "a\n")
	return w
}

func TestRepoPathRules(t *testing.T) {
	made, _ := basetest.World(t)
	for _, c := range []struct {
		name, path, text string
		want             []string
	}{
		{name: "clean"},
		{"skill root", repoSkillDir + "/b" + repoMD, "docs/reviews/a-s1.md", []string{"I82: "}},
		{"step", repoStepsDir + "/b" + repoMD, "docs/reviews/a-s1.md", []string{"I82: "}},
		{"role", repoRolesDir + "/b" + repoMD, "docs/reviews/a-s1.md", []string{"I82: "}},
		{"appendix", repoRolesDir + "/appendix/b" + repoMD, "docs/reviews/a-s1.md", []string{"I82: "}},
		{"no prose", repoStepsDir + "/b.txt", "docs/reviews/a-s1.md", nil},
		{"a layer's own text", repoSkillDir + "/extensions/README" + repoMD, "docs/reviews/a-s1.md", nil},
		{"the grammar is not its own subject", repoGrammarFile, repoGrammar("") + "docs/reviews/a-s1.md", nil},
		{"no path at all", repoSkillFile, "none", []string{"error: no artifact path"}},
		{"NUL", repoStepsDir + "/b" + repoMD, "a\x00", []string{"error: "}},
		{"no text", repoStepsDir + "/b" + repoMD, "\xff", []string{"error: "}},
		{"grammar is no text", repoGrammarFile, "\xff", []string{"error: "}},
		{"grammar declares nothing", repoGrammarFile, "x", []string{"I102: ", "error: "}},
		{"grammar has no root", repoGrammarFile, "```\nareas:\n  docs/reviews\n```\n" + repoArchiveDest, []string{"error: "}},
	} {
		w := repoPathWorld(t, made)
		if c.path != "" {
			put(t, w, c.path, c.text)
		}
		repoWants(t, c.name, repoPlaces(repoPathRules(newRepoTree(w))), c.want...)
	}
	w := repoFolder(t, made)
	put(t, w, repoGrammarFile, repoGrammar(""))
	repoWants(t, "no steps", repoPlaces(repoPathRules(newRepoTree(w))), "error: no "+repoMD+" file in "+repoStepsDir)
}

func TestRepoStateVarRule(t *testing.T) {
	made, _ := basetest.World(t)
	reader := repoGoDir + "/internal/steer/wait_beat.go"
	for _, c := range []struct {
		name  string
		files map[string]string
		want  []string
	}{
		{"one reader", nil, nil},
		{"prose of the form", map[string]string{"core/a.md": "a " + repoStateVar + "=<dir> b " + repoStateVar + "=<dir>\r\n"}, nil},
		{"prose that names it", map[string]string{"core/a.md": "x\n" + repoStateVar + "=<d> then " + repoStateVar + "\n"}, []string{"I136: core/a.md:2: "}},
		{"prose with a value", map[string]string{"core/a.md": repoStateVar + "=/tmp"}, []string{"core/a.md:1"}},
		{"the form in no prose", map[string]string{"core/a.yaml": repoStateVar + "=<dir>"}, []string{"core/a.yaml:1"}},
		{"template", map[string]string{"templates/b": repoStateVar}, []string{"templates/b:1"}},
		{"bytes that are no text", map[string]string{"core/a.bin": "\x00\xff" + repoStateVar}, []string{"core/a.bin:1"}},
		{"another name", map[string]string{"core/a.go": strings.TrimSuffix(repoStateVar, "R")}, nil},
		{"another Go file", map[string]string{repoGoDir + "/a.go": repoStateVar}, []string{"a.go:1: names"}},
		{"a wait file that is no Go", map[string]string{repoGoDir + "/wait_a.txt": repoStateVar}, []string{"wait_a.txt:1"}},
		{"a wait file outside the Go tree", map[string]string{"core/wait_a.go": repoStateVar}, []string{"core/wait_a.go:1"}},
		{"second reader", map[string]string{repoGoDir + "/wait_a.go": repoStateVar}, []string{"already reads"}},
		{"a reader that joins the name from parts", map[string]string{reader: "// the override\nfunc waitStateName() string { return \"AI_DLC_\" + \"STATE\" + \"_DIR\" }\n"}, nil},
		{"parts over a line end", map[string]string{reader: "a := \"AI_DLC_STATE\"+\n\t\"_DIR\"\n"}, nil},
		{"parts with another word between them", map[string]string{reader: "\"AI_DLC_\" + \"STATE\" + x + \"_DIR\""}, []string{"no wait_*.go file"}},
		{"a second reader that joins the name", map[string]string{repoGoDir + "/wait_a.go": "\"AI_DLC_\" + \"STATE_DIR\""}, []string{"already reads"}},
		{"no reader", map[string]string{reader: "package steer"}, []string{"no wait_*.go file"}},
		{"no templates", map[string]string{"templates/a": ""}, nil},
	} {
		w := repoFolder(t, made)
		put(t, w, reader, "x "+repoStateVar)
		put(t, w, "templates/a", "a")
		for p, s := range c.files {
			put(t, w, p, s)
		}
		repoWants(t, c.name, repoPlaces(repoStateVarRule(newRepoTree(w))), c.want...)
	}
	w := repoFolder(t, made)
	put(t, w, reader, repoStateVar)
	repoWants(t, "nothing under templates", repoPlaces(repoStateVarRule(newRepoTree(w))), "error: no file under templates")
}
