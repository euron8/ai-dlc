package record

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// refShas is the commits of that history, by the names above.
type refShas struct{ empty, two, born, second, third string }

// refRepo is a repository with a short history of the implementation view:
//
//	empty  nothing but the schema
//	two    sprint 2 with one story
//	born   the roll to sprint 3: the old entry goes, alpha comes, the sprint's stories directory is created
//	second beta is added
//	third  beta's key is renamed over the same file
//
// and a working tree that differs from every commit.
type refRepo struct {
	*tw
	refShas
	alpha, beta string
}

// refMade is a project that holds the schema and that history, and refMadeShas its commits, set once that is made.
var (
	refMadeShas refShas
	refMade     = basetest.Prepare(func(m *basetest.Making) error {
		var err error
		refMadeShas, err = refBuild(m)
		return err
	})
)

// newRefRepoToChange is a copy of refMade for a test that then changes the repository with git itself.
func newRefRepoToChange(t *testing.T, why basetest.WhyChange) *refRepo {
	t.Helper()
	w, c, _ := refMade.CopyToChange(t, why)
	x := &refRepo{tw: &tw{t: t, w: w, c: c, s: schemaOf(t)}, refShas: refMadeShas}
	x.alpha, x.beta = x.storyRel(3, "story-3-1-alpha.md"), x.storyRel(3, "story-3-2-beta.md")
	return x
}

// refHistory writes that history into a project that holds the schema, through put and commit.
func refHistory(s *SprintSchema, put func(rel, content string), commit func(msg string) string) (x refShas) {
	storyRel := (&tw{s: s}).storyRel
	alpha, beta := storyRel(3, "story-3-1-alpha.md"), storyRel(3, "story-3-2-beta.md")
	x.empty = commit("empty")
	// Sprint 2 holds one story of its own and one entry whose file is outside any stories directory.
	put(implView, viewText(2, "done", entry("story-2-1", "done", "story-2-1-old.md"), entry("loose", "done", "docs/loose.md")))
	put(storyRel(2, "story-2-1-old.md"), storyText("done"))
	put("docs/loose.md", storyText("done"))
	x.two = commit("sprint 2")
	put(implView, viewText(3, "in_progress", entry("story-3-1", "review", "story-3-1-alpha.md")))
	put(alpha, storyText("review"))
	x.born = commit("roll to 3")
	// A CRLF view with a byte that is not UTF-8 in a comment.
	put(implView, strings.ReplaceAll(viewText(3, "in_progress",
		entry("story-3-1", "review", "story-3-1-alpha.md"),
		entry("story-3-2", "ready", "story-3-2-beta.md"))+"# caf\xe9\n", "\n", "\r\n"))
	put(beta, storyText("ready"))
	x.second = commit("beta")
	put(implView, viewText(3, "in_progress",
		entry("story-3-1", "review", "story-3-1-alpha.md"),
		entry("story-3-2b", "ready", "story-3-2-beta.md")))
	x.third = commit("rename the key")
	// The working tree moves on, uncommitted.
	put(implView, viewText(3, "in_progress", entry("story-3-1", "done", "story-3-1-alpha.md"), entry("story-3-9", "draft", "story-3-9-new.md")))
	put(alpha, storyText("done"))
	put(storyRel(3, "story-3-9-new.md"), storyText("draft"))
	return x
}

func TestSprintReadsAtARef(t *testing.T) {
	x := newRefRepoToChange(t, basetest.BetweenRuns)
	root := x.w.Root
	// The commit is read, never the working tree.
	f, found, err := SprintReadAt(x.w, root, x.second)
	if err != nil || !found || f.Sprint != 3 || len(f.Entries) != 2 || f.Entries[1].Fields["status"] != "ready" {
		t.Fatalf("the view at the second commit: %v %v %+v", err, found, f)
	}
	if _, found, err = SprintReadAt(x.w, root, x.empty); err != nil || found {
		t.Fatalf("a commit with no view: %v %v", err, found)
	}
	stories, err := SprintStoriesAt(x.w, root, x.second)
	if err != nil || len(stories) != 2 || stories[0].Resolved != x.alpha || stories[1].Resolved != x.beta || stories[1].Key != "story-3-2" {
		t.Fatalf("stories at the second commit: %v %+v", err, stories)
	}
	// An entry whose file is only in the working tree does not resolve at the commit.
	if stories, err = SprintStoriesAt(x.w, root, x.born); err != nil || len(stories) != 1 || stories[0].Status != "review" {
		t.Fatalf("stories at the creating commit: %v %+v", err, stories)
	}
	// A view that gives no answer is an error, never an empty list.
	var se *SprintError
	if _, err = SprintStoriesAt(x.w, root, x.empty); !errors.As(err, &se) || se.Exit != 1 || !strings.Contains(se.Msg, "no implementation view tracked at") {
		t.Fatalf("stories where no view is tracked: %v", err)
	}
	if _, err = SprintStoriesAt(x.w, root, "no-such-ref"); !errors.As(err, &se) || se.Exit != 2 {
		t.Fatalf("a ref that does not resolve: %v", err)
	}

	at, err := SprintStoryStatusAt(x.w, root, x.third, x.alpha)
	if err != nil || !at.Tracked || at.Status != "review" || at.How != "frontmatter" || at.RowStatus != "review" || at.RowKey != "story-3-1" || at.RowLine != 4 {
		t.Fatalf("alpha at the third commit (the working tree says done): %v %+v", err, at)
	}
	// The story half is answered when the view half gives no answer.
	if err := os.Remove(x.abs(implView)); err != nil {
		t.Fatal(err)
	}
	noView := x.commit("the view untracked")
	if at, err = SprintStoryStatusAt(x.w, root, noView, x.alpha); err != nil || !at.Tracked || at.Status != "done" || !at.ViewMissing || at.RowStatus != "" || !strings.Contains(at.RowWhy, "no implementation view tracked") {
		t.Fatalf("the story half without the view half: %v %+v", err, at)
	}
	// Not tracked is told apart from no status.
	if at, err = SprintStoryStatusAt(x.w, root, x.third, x.storyRel(3, "story-3-9-new.md")); err != nil || at.Tracked || !strings.HasPrefix(at.How, "not tracked at ") || !strings.Contains(at.RowWhy, "no entry of") {
		t.Fatalf("a story not tracked at the commit: %v %+v", err, at)
	}
}

func TestSprintViewHistory(t *testing.T) {
	w, _, places := refShared.ReadOnly(t)
	x := struct {
		w base.World
		refShas
		alpha, beta string
	}{w: w, refShas: refSharedShas}
	storyRel := (&tw{s: schemaOf(t)}).storyRel
	x.alpha, x.beta = storyRel(3, "story-3-1-alpha.md"), storyRel(3, "story-3-2-beta.md")
	root := x.w.Root
	h, err := SprintViewHistory(x.w, root, x.third, "", 3, x.alpha, false)
	if err != nil {
		t.Fatal(err)
	}
	// The retired sprint-2 story is not named: the roll removed it. The entry the roll removed whose file was
	// not in sprint 2's stories directory is no retired story, and is named.
	if h.Since != x.born || !reflect.DeepEqual(h.Files, []string{"docs/loose.md", "story-3-1-alpha.md", "story-3-2-beta.md"}) || h.Pairs != nil {
		t.Fatalf("history: %+v, want since %s", h, x.born)
	}
	h, err = SprintViewHistory(x.w, root, x.third, x.second, 3, x.alpha, true)
	wantPairs := []SprintPair{{"story-3-1", "story-3-1-alpha.md"}, {"story-3-2", "story-3-2-beta.md"}, {"story-3-2b", "story-3-2-beta.md"}}
	if err != nil || !reflect.DeepEqual(h.Pairs, append([]SprintPair{{"loose", "docs/loose.md"}}, wantPairs...)) || !reflect.DeepEqual(h.Window, wantPairs) || h.Files != nil {
		t.Fatalf("keyed history with a base: %v %+v", err, h)
	}
	// Up to the second commit the renamed key was never written.
	if h, err = SprintViewHistory(x.w, root, x.second, "", 3, x.alpha, true); err != nil || len(h.Pairs) != 3 || h.Window != nil {
		t.Fatalf("keyed history at the second commit: %v %+v", err, h)
	}
	for _, tc := range []struct {
		name, ref, baseRef, story, has string
		sprint                         int
	}{
		{"another sprint at the ref", x.third, "", x.alpha, "which is not sprint 4", 4},
		{"another sprint at the base", x.third, x.two, x.alpha, "at the base", 3},
		{"a story outside the sprint's directory", x.third, "", "docs/x.md", "is not in sprint 3's stories directory", 3},
		{"a ref that does not resolve", "nope", "", x.alpha, "does not resolve", 3},
		{"a base that does not resolve", x.third, "nope", x.alpha, "does not resolve", 3},
	} {
		if _, err := SprintViewHistory(x.w, root, tc.ref, tc.baseRef, tc.sprint, tc.story, false); err == nil || !strings.Contains(err.Error(), tc.has) {
			t.Errorf("%s: %v", tc.name, err)
		}
	}

	// A shallow clone's boundary reads as a root: unknown history, never an answer.
	shallow := places[refShallow]
	if _, err := SprintViewHistory(x.w, shallow, "HEAD", "", 3, x.alpha, false); err == nil || !strings.Contains(err.Error(), "shallow repository") {
		t.Fatalf("a shallow repository: %v", err)
	}
	// The control: a full clone answers.
	full := places[refFull]
	if h, err := SprintViewHistory(x.w, full, "HEAD", "", 3, x.alpha, false); err != nil || h.Since != x.born {
		t.Fatalf("a full clone: %v %+v", err, h)
	}
}

func TestSprintRefIgnoresReplaceObjectsAndGrafts(t *testing.T) {
	x := newRefRepoToChange(t, basetest.OnlyThisTest)
	root := x.w.Root
	// A replace object over the view's blob at the second commit.
	blob := x.git("rev-parse", x.second+":"+implView)
	x.put("forged.yaml", viewText(3, "in_progress", entry("forged", "done", "story-3-1-alpha.md")))
	forged := x.git("hash-object", "-w", "forged.yaml")
	x.git("replace", blob, forged)
	// The control: a plain git reads the forged bytes.
	if plain := x.git("cat-file", "blob", blob); !strings.Contains(plain, "forged") {
		t.Fatalf("the replace object is not live; the test would prove nothing:\n%s", plain)
	}
	f, _, err := SprintReadAt(x.w, root, x.second)
	if err != nil || len(f.Entries) != 2 || f.Entries[0].Key != "story-3-1" {
		t.Fatalf("the view at the second commit under a replace object: %v %+v", err, f.Entries)
	}

	// A graft that cuts the second commit off from its parent.
	if err := os.MkdirAll(filepath.Join(root, ".git", "info"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, ".git", "info", "grafts"), []byte(x.second+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	grafted := x.w.Run(base.Cmd{Dir: root, Argv: []string{"git", "rev-list", "--count", x.third}})
	if strings.TrimSpace(string(grafted.Stdout)) == "5" {
		t.Skip("this git does not read a grafts file; the graft half has no subject here")
	}
	h, err := SprintViewHistory(x.w, root, x.third, "", 3, x.alpha, false)
	if err != nil || h.Since != x.born {
		t.Fatalf("history under a graft: %v %+v", err, h)
	}
}
