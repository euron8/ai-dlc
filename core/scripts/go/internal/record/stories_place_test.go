package record

import (
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// The edges between the stories of a sprint are read from the directory the schema declares, wherever that is.
func TestSprintEdgesStoriesPlace(t *testing.T) {
	for _, c := range []struct{ name, declared string }{
		{"today's", ""},
		{"moved", OutputName + "/planning-artifacts/s{sprint}/tales"},
		{"moved, the sprint last", "docs/tales/{sprint}"},
	} {
		x := newWorld(t)
		declared := x.s.StoriesDirT
		if c.declared != "" {
			declared = c.declared
			rel, _ := base.InLayout(x.w.Layout, sprintSchemaDist)
			x.put(rel, strings.Replace(string(realSchema(t)), `"`+x.s.StoriesDirT+`"`, `"`+declared+`"`, 1))
		}
		dir := strings.ReplaceAll(declared, x.s.SprintSlot, "3")
		x.put(implView, viewText(3, "in_progress", entry("one", "review", "story-3-1-a.md"), entry("two", "review", "story-3-2-b.md")))
		x.put(dir+"/story-3-1-a.md", storyText("review"))
		x.put(dir+"/story-3-2-b.md", storyText("review", "needs_tip: [s3-3-1]"))
		r, out, errOut := x.run(SprintEdgesVerb)
		if r.Exit != 0 || out != "two\tone\tdev/sprint-3/story-3-1\n" {
			t.Errorf("%s: exit %d %q %q", c.name, r.Exit, out, errOut)
		}
		// A predecessor whose file lies in no sprint's stories directory gives no branch, and the refusal says where
		// it has to be.
		x.put("docs/story-3-1-a.md", storyText("review"))
		x.put(implView, viewText(3, "in_progress", entry("one", "review", "docs/story-3-1-a.md"), entry("two", "review", "story-3-2-b.md")))
		x.put(dir+"/story-3-2-b.md", storyText("review", "needs_tip: [one]"))
		shape := map[string]string{"": "s<N>/stories/", "docs/tales/{sprint}": "tales/<N>/"}[c.declared]
		if shape == "" {
			shape = "s<N>/tales/"
		}
		if r, out, errOut = x.run(SprintEdgesVerb); r.Exit != 1 || out != "" || !strings.Contains(errOut, "no file shaped "+shape+"story-<index>-*.md (resolved: docs/story-3-1-a.md)") {
			t.Errorf("%s, elsewhere: exit %d %q %q", c.name, r.Exit, out, errOut)
		}
	}
	// A declared directory git spells another way is no answer.
	x := edgeTree(t)
	rel, _ := base.InLayout(x.w.Layout, sprintSchemaDist)
	x.put(rel, strings.Replace(string(realSchema(t)), `"`+x.s.StoriesDirT+`"`, `"`+x.s.StoriesDirT+`/"`, 1))
	if r, out, errOut := x.run(SprintEdgesVerb); r.Exit != 2 || out != "" || !strings.Contains(errOut, "a path with an empty step") {
		t.Errorf("a slash at the end: exit %d %q %q", r.Exit, out, errOut)
	}
}

func TestStoriesPlace(t *testing.T) {
	for _, c := range []struct{ template, path, of, at, tail string }{
		{"a/s{n}/stories", "a/s7/stories/x.md", "7", "7", "s9/stories"},
		{"a/s{n}/stories", "/r/b/s07/stories/x/y.md", "07", "", "s9/stories"},
		{"a/s{n}/stories", "s7/stories/x\ny.md", "7", "7", "s9/stories"},
		{"a/s{n}/stories", "s7/stories/s8/stories/x.md", "7", "8", "s9/stories"},
		{"a/s{n}/stories", "a/xs7/stories/x.md", "", "", "s9/stories"},
		{"a/s{n}/stories", "a/s7/stories", "", "", "s9/stories"},
		{"a/s{n}/stories", "a/s7/xstories/x.md", "", "", "s9/stories"},
		{"a/s{n}/stories", "a/s/stories/x.md", "", "", "s9/stories"},
		{"a/b.c/{n}", "b.c/7/x.md", "7", "7", "b.c/9"},
		{"a/b.c/{n}", "bxc/7/x.md", "", "", "b.c/9"},
		{"a/b.c/{n}", "a/7/x.md", "", "", "b.c/9"},
		{"{n}/a", "z/7/a/x.md", "7", "7", "9/a"},
		{"a/{n}-b/c{n}", "7-b/c8/x.md", "", "", "9-b/c9"},
		{"a/{n}-b/c{n}", "7-b/c7/x.md", "7", "7", "9-b/c9"},
	} {
		p := StoriesPlace{c.template, "{n}"}
		if of, at := p.SprintOf(c.path), p.SprintAt(c.path); of != c.of || at != c.at {
			t.Errorf("%s: %q lies under sprint %q, in %q", c.template, c.path, of, at)
		}
		if got := p.Tail("9"); got != c.tail {
			t.Errorf("%s: the tail is %q, want %q", c.template, got, c.tail)
		}
	}
}
