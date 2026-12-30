package gate

import (
	"os"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// A listed story that is a pipe stops the gate before any row runs; a plain one, a directory and a link that leads
// nowhere go to the rows.
func TestPlainListedArmsStory(t *testing.T) {
	w, _ := armsProject(t)
	w = atRoot(w, w.Root)
	stories := planDir + "/s7/stories/"
	put(t, w, stories+"b.md", "# B\n")
	if err := os.Mkdir(w.Root+"/"+stories+"c.md", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("none", w.Root+"/"+stories+"d.md"); err != nil {
		t.Fatal(err)
	}
	var ran []string
	known := map[string]ruleFunc{"r": func(w base.World, args []string) base.Result {
		ran = append(ran, args...)
		return armsPass("PASS")(w, args)
	}}
	g := armsToy(Row{ID: "x1", Kind: KindScript, Rule: "r", Args: []string{"{STORY}"}})
	w, opened := basetest.PlainOnly(w)

	pipe := w.Root + "/" + stories + "a.md"
	basetest.Pipe(t, pipe)
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 2 || o.Why != "the story "+pipe+" cannot be read: it is no plain file" || ran != nil {
		t.Errorf("a pipe: %+v, ran %q", o, ran)
	}
	if err := os.Remove(pipe); err != nil {
		t.Fatal(err)
	}
	put(t, w, stories+"a.md", "# A\n")
	var want []string
	for _, n := range []string{"a", "b", "c", "d"} {
		want = append(want, w.Root+"/"+stories+n+".md")
	}
	if o := armsWith(w, armsToyAsk, g, known); o.Exit != 0 || !reflect.DeepEqual(ran, want) {
		t.Errorf("no pipe: %+v, ran %q, want %q", o, ran, want)
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}

// A story the caller names is taken as it is named, and the close opens it.
func TestPlainTypedArmsStory(t *testing.T) {
	w, _ := basetest.World(t)
	pipe := w.Root + "/docs/a.md"
	basetest.Pipe(t, pipe)
	w, opened := basetest.PlainOnly(w)
	stories, err := armsStories(w, armsAsk{Sprint: "7", Stories: []string{"docs/a.md"}})
	if err != nil || !reflect.DeepEqual(stories, []string{pipe}) {
		t.Fatalf("%q %v", stories, err)
	}
	p := &closePass{w: w}
	p.run.Stories = stories
	if _, err := p.storyStates(); err == nil || !strings.HasPrefix(err.Error(), "the story "+pipe+" cannot be read: ") {
		t.Errorf("the close: %v", err)
	}
	if got := opened(); !reflect.DeepEqual(got, []string{pipe}) {
		t.Errorf("opened %q, want the pipe that was named", got)
	}
}

// A listed one-shot fix that is a pipe leaves check 17 without an answer; a plain one is judged.
func TestPlainListedFold(t *testing.T) {
	b := newTransitionBed(t)
	b.ready()
	at := record.OutputPath(b.w, "planning-artifacts/s7") + "/bug-fix-oneshot-a.md"
	var opened func() []string
	b.w, opened = basetest.PlainOnly(b.w)

	basetest.Pipe(t, at)
	b.stops("a pipe", 2, []string{"COULD NOT RUN check-17: " + at + " cannot be read: "}, b.threeArgs("1")...)
	if err := os.Remove(at); err != nil {
		t.Fatal(err)
	}
	b.put(at, "artifact: "+transitionStory+"\n")
	b.calls = nil
	b.pass(b.threeArgs("1")...)
	if said := strings.Join(b.calls, "\n"); !strings.Contains(said, transitionStory+" --require-skill bmad-review") {
		t.Errorf("a plain file: the story's review is not asked for:\n%s", said)
	}
	if got := opened(); len(got) != 0 {
		t.Errorf("opened %q", got)
	}
}
