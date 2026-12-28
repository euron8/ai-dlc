package update

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

func TestApplyRelabelEdits(t *testing.T) {
	basetest.Beside(t)
	edits, rows := applyRelabelEdits([]ClassifyHit{
		{Entry: "a.md", Line: 3, Heading: "### 1. A", Relabelled: "### 1. [ext:a] A"},
		{Entry: "b.md", Line: 4, Heading: "### 1. [ext:b] B", Labelled: true},
		{Entry: "c.md", Line: 5, Heading: "### 1. C"},
	})
	if want := []applyRelabelEdit{{"a.md", 3, "### 1. A", "### 1. [ext:a] A"}}; !reflect.DeepEqual(edits, want) {
		t.Errorf("edits %+v", edits)
	}
	if len(rows) != 1 || rows[0].Subject != "c.md:5" || !rows[0].Advisory {
		t.Errorf("rows %+v", rows)
	}
}

// A label is not written through a link, wherever it leads.
func TestApplyRelabelOwn(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	put(t, w.Root, "e/a.md", "x\n")
	must(t, os.Symlink("a.md", w.Root+"/e/b.md"))
	p, err := ProjOpen(w, w.Root)
	must(t, err)
	hits := []ClassifyHit{{Entry: "e/a.md", Relabelled: "A"}, {Entry: "e/b.md", Relabelled: "B"}}
	if got, err := applyRelabelOwn(p, hits); err != nil || got[0].Relabelled != "A" || got[1].Relabelled != "" || hits[1].Relabelled != "B" {
		t.Errorf("%+v, %v", got, err)
	}
}

func TestApplyRelabelArguments(t *testing.T) {
	basetest.Beside(t)
	w, _ := basetest.World(t, basetest.Installed())
	for _, args := range []string{"--theirs", "--dist", "--dist .", "--theirs none", "--dist . --theirs none", "x"} {
		if got := applyRelabel(w, strings.Fields(args)); got.Exit != 2 {
			t.Errorf("%q: exit %d", args, got.Exit)
		}
	}
}

// The command an owed row names is one that this verb takes, with each word as it was.
func TestApplyAdoptNamesAWholeCommand(t *testing.T) {
	basetest.Beside(t)
	row := applyAdoptOwed("extensions/it's x.md", applyAdoptPlan{IDs: []string{"40"}}, []string{"story", "sprint"}, nil)
	_, step, _ := strings.Cut(row.Detail, "Run ")
	if want := "`" + NextProgram + " " + ApplyAdoptVerb + ` --entry 'extensions/it'\''s x.md' --gate-types story,sprint --write` + "`"; step != want {
		t.Fatalf("it names %s\nnot %s", step, want)
	}
	if a, bad := applyAdoptParse([]string{"--entry", "extensions/it's x.md", "--gate-types", "story,sprint", "--write"}); bad != "" || !a.Write || len(a.Entries) != 1 {
		t.Errorf("%+v %s", a, bad)
	}
}

// An extension whose headings were compared with nothing is named: silence would read as clean.
func TestApplyRelabelNotCompared(t *testing.T) {
	basetest.Beside(t)
	w, c := basetest.World(t, basetest.Installed())
	ext := func(name, hooks string) {
		put(t, w.Root, classifyLayerExtensions+"/"+name+".md", "---\nid: "+name+"\nkind: check\n"+hooks+"---\n### 7. Mine\n")
	}
	put(t, w.Root, ".claude/skills/ai-dlc/steps/a.md", "### 8. Core\n")
	ext("sound", "hooks: steps/a.md\n")
	const clean = "no extension heading has"
	if res, out, _ := classifyCall(t, w, c, ApplyRelabelVerb); res.Exit != 0 || !strings.Contains(out, clean) || strings.Contains(out, "relabel-not-compared") {
		t.Errorf("a compared one: exit %d\n%s", res.Exit, out)
	}
	ext("gone", "hooks: steps/none.md\n")
	ext("bare", "")
	res, out, _ := classifyCall(t, w, c, ApplyRelabelVerb)
	if res.Exit != 0 || strings.Contains(out, clean) || strings.Count(out, "NOTE\trelabel-not-compared\t") != 2 || !strings.Contains(out, "gone.md") || !strings.Contains(out, "bare.md") {
		t.Errorf("two that were not: exit %d\n%s", res.Exit, out)
	}
}
