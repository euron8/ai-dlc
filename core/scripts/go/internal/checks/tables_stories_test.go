package checks

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// declare writes the bed's schema, which lead has written once, with another stories directory; "" is the one it
// had.
func (b *tablesBed) declare(schema []byte, template string) {
	b.t.Helper()
	rel, _ := base.InLayout(b.w.Layout, "core/schemas/sprint-status"+".json")
	b.write(b.w.Root, rel, string(schema))
	if template == "" {
		return
	}
	s, err := record.SprintLoadSchema(b.w)
	if err != nil {
		b.t.Fatal(err)
	}
	b.write(b.w.Root, rel, strings.Replace(string(schema), `"`+s.StoriesDirT+`"`, `"`+template+`"`, 1))
	if s, err = record.SprintLoadSchema(b.w); err != nil || s.StoriesDirT != template {
		b.t.Fatalf("the schema declares %v (%v), want %s", s, err, template)
	}
}

// Table 7 takes the sprint's stories directory from where it is declared. The rows take turns in one repository.
func TestTablesArtifactsStoriesPlace(t *testing.T) {
	basetest.Beside(t)
	const (
		front = "---\ndeferred_acs: [AC2]\n---\n"
		moved = record.OutputName + "/planning-artifacts/s{sprint}/tales"
		other = "is not among the story files of sprint "
	)
	s3 := tablesPlanning + "/s3/"
	here := s3 + "a.yaml\n"
	b := tablesFrom(t, tablesNamed, basetest.BetweenRuns)
	b.next(s3+"a.yaml", "")
	b.lead(tablesStory)
	rel, _ := base.InLayout(b.w.Layout, "core/schemas/sprint-status"+".json")
	schema, err := os.ReadFile(filepath.Join(b.w.Root, rel))
	if err != nil {
		t.Fatal(err)
	}
	seven := func(story, sprint string) base.Result {
		return base.Call(b.w, TablesVerb, "7", "--story-file", story, "--base", b.base, "--sha", b.head, "--sprint", sprint, "--lead-root", ".")
	}

	rows := []struct {
		name, declared, sprint string
		refs, loose            string // what the story names beside a.yaml; a file of the lead checkout no entry names
		exit                   int
		say                    string
	}{
		{"produced among the stories", "", "3", s3 + "stories/no.md", "", 1, "missing=" + s3 + "stories/no.md"},
		{"produced beside them", "", "3", s3 + "tales/no.md", "", 0, "produced=1"},
		{"a story file no entry names", "", "3", "", s3 + "stories/one.md", 1, "story-files-without-entry=one.md"},
		{"a file beside them", "", "3", "", s3 + "tales/one.md", 0, "7 PASS"},
		{"produced among the stories of a sprint given as 03", "", "03", tablesPlanning + "/s03/stories/no.md", "", 1, "missing="},
		{"moved: produced among the stories", moved, "3", s3 + "tales/no.md", "", 1, "missing=" + s3 + "tales/no.md"},
		{"moved: produced beside them", moved, "3", s3 + "stories/no.md", "", 0, "produced=1"},
		{"moved: a story file no entry names", moved, "3", "", s3 + "tales/one.md", 1, "story-files-without-entry=one.md"},
		{"moved: a file beside them", moved, "3", "", s3 + "stories/one.md", 0, "7 PASS"},
	}
	// One commit holds every row's story, at a path of its own.
	at := func(i int) string { return fmt.Sprintf("st/row%d.md", i) }
	texts, files := make([]string, len(rows)), []string(nil)
	for i, c := range rows {
		texts[i] = front + here
		if c.refs != "" {
			texts[i] += c.refs + " (AC2)\n"
		}
		files = append(files, at(i), texts[i])
	}
	b.next(files...)
	opened := map[string]tablesCommits{} // no row writes with git
	for _, sprint := range []string{"3", "03"} {
		opened[sprint] = b.opened("7", "--sprint", sprint, "--lead-root", ".")
	}
	for i, c := range rows {
		b.lead(at(i))
		b.declare(schema, c.declared)
		if c.loose != "" {
			b.write(b.w.Root, c.loose, "x\n")
		}
		tablesWant(t, c.name, b.judged(opened[c.sprint], b.head, at(i), texts[i]), c.exit, "", c.say)
		if c.loose != "" {
			if err := os.Remove(filepath.Join(b.w.Root, c.loose)); err != nil {
				t.Fatal(err)
			}
		}
	}

	// A story in a directory with the stories directory's name that is none of the sprint's is refused, an entry's
	// file or not.
	s4, docs, tale := tablesPlanning+"/s4/stories/two.md", "docs/stories/two.md", tablesPlanning+"/s4/tales/two.md"
	b.next(s4, here, docs, here, tale, here)
	three := b.opened("7", "--sprint", "3", "--lead-root", ".") // again, after the commit; nothing below writes with git
	for _, c := range []struct{ name, declared, story string }{
		{"of another sprint", "", s4},
		{"outside the planning directory", "", docs},
		{"moved: of another sprint", moved, tale},
	} {
		b.lead(tablesStory, c.story)
		b.declare(schema, c.declared)
		tablesWant(t, "a story "+c.name, b.judged(three, b.head, c.story, here), 2, "", other+"3")
	}

	// A directory no path from git is spelled under is refused: nothing would be found in it.
	b.lead(tablesStory)
	for _, odd := range []string{moved + "/", "./" + moved, record.OutputName + "/x/../s{sprint}/tales"} {
		b.declare(schema, odd)
		tablesWant(t, "declared as "+odd, b.judged(three, b.head, tablesStory, here), 2, "", "a path with an empty step")
	}
	if err := os.Remove(filepath.Join(b.w.Root, rel)); err != nil {
		t.Fatal(err)
	}
	tablesWant(t, "no schema", seven(tablesStory, "3"), 2, "", "table 7: the declared stories directory: ")
}

func TestTablesStoryPlace(t *testing.T) {
	const slot = "{n}"
	for _, c := range []struct {
		declared, path string
		want           bool
	}{
		{"a/s{n}/stories", "a/s3/stories/x.md", true},
		{"a/s{n}/stories", "b/stories/c/x.md", true},
		{"a/s{n}/stories", "stories/x.md", false},
		{"a/s{n}/stories", "a/s3/stories/x.txt", false},
		{"a/s{n}/stories", "a/s3/my-stories/x.md", false},
		{"a/s{n}/stories", "a/s3/tales/x.md", false},
		{"a/s{n}/t.les", "a/s3/tales/x.md", false},
		{"a/s{n}/t.les", "a/s3/t.les/x.md", true},
		{"a/stories/s{n}", "a/stories/s4/x.md", true},
		{"a/stories/s{n}", "a/stories/x.md", false},
		{"tales-{n}", "tales-4/x.md", true},
		{"tales-{n}", "a/tales-4/x.md", true},
		{"tales-{n}", "my-tales-4/x.md", false},
	} {
		if got := tablesStoryPlace(c.declared, slot, c.path); got != c.want {
			t.Errorf("%s under %s: %v", c.path, c.declared, got)
		}
	}
}
