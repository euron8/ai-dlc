package state

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

// A file whose name holds a line end is quoted in every row that names it, and writes no row of its own.
func TestLookOddNames(t *testing.T) {
	s, _ := lookSprint(t)
	const odd = "1\nlook: 0 rows, 0 unresolved.md"
	quoted := func(path string) string { return base.ShownName(path) }
	review := scenePlanning + "/s3/shards/stories-p1"
	s.put(review+"/"+odd, "### F-1 MAJOR a\nstories: 1\n")
	out, _ := s.run(0, LookRoundVerb, "--dir", review)
	s.has(out, quoted(review+"/"+odd)+":2 no seat-complete: last line")
	oneCount(t, out)

	repair := scenePlanning + "/s3/shards/stories-repair-p1"
	s.put(repair+"/"+odd, strings.Replace(scenePart, "repaired", "escalated", 1))
	out, _ = s.run(0, LookRoundVerb, "--dir", repair)
	s.has(out, "part "+quoted(odd)+" entries=1 …", quoted("stories-repair-p1/"+odd)+":1 escalated part="+quoted(odd)+" …")
	oneCount(t, out)

	s.put("tasks/"+odd+".output", "rc=2\n")
	out, _ = s.run(0, LookTaskVerb, "newest", "--tasks-dir", s.abs("tasks"))
	s.has(out, quoted(s.abs("tasks/"+odd+".output"))+" lines=1 …", quoted("tasks/"+odd+".output")+":1:rc=2", quoted(s.abs("tasks/"+odd+".output"))+":1: rc=2")
	oneCount(t, out)

	s.put("a\nb/1.md", "x\n")
	out, _ = s.run(0, LookRoundVerb, "--dir", "a\nb")
	s.has(out, quoted("a\nb")+"/ seats=1 …")
	out, _ = s.run(0, LookRoundVerb, "--dir", "a\nc")
	s.has(out, "ABSENT shard directory "+quoted("a\nc"))
}

// oneCount holds an answer to one closing count.
func oneCount(t *testing.T, out string) {
	t.Helper()
	if n := strings.Count("\n"+out, "\nlook: "); n != 1 {
		t.Errorf("%d closing counts in:\n%s", n, out)
	}
}

// A project below a directory that may be entered and not listed is looked through as any other.
func TestLookBelowClosedParent(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root lists every directory")
	}
	s := sceneNew(t)
	t.Setenv("AI_DLC_PROJECT_ROOT", s.w.Root)
	t.Chdir(s.w.Root)
	s.w.FS = base.RealWorld().FS // the program's own, which knows its project
	dir := scenePlanning + "/s3/shards/stories-repair-p1"
	s.put(dir+"/1.md", scenePart)
	s.put(record.DecPendingPaths(s.w)[0], "## x\n")
	above := filepath.Dir(s.w.Root)
	i, err := os.Stat(above)
	if err == nil {
		err = os.Chmod(above, 0o311)
	}
	if err != nil {
		t.Fatal(err)
	}
	defer os.Chmod(above, i.Mode())
	if names, err := os.ReadDir(above); err == nil {
		t.Fatalf("it can be listed: %v", names)
	}
	out, _ := s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, dir+"/ seats=1 …")
	s.hasNot(out, "UNRESOLVED shard directory")
	s.put("docs/open.md", "PLAIN\n")
	out, _ = s.run(0, LookCitesVerb, "--cite", "docs/open.md:1")
	s.has(out, "1: PLAIN")
}

// A pass whose number is past what is read is said, and an older one is not shown as the newest without a word.
func TestLookRoundOddPass(t *testing.T) {
	for name, want := range map[string]bool{"stories-p99999999999999999999": true, "stories-x-p01": true, "stories-p0": true, "stories-p12": false,
		"stories-p": false, "stories-p1x": false, "stories": false, "storiesx-p01": false, "arch-p01": false} {
		if got := lookRoundOddPass(name, "stories"); got != want {
			t.Errorf("%s: %v", name, got)
		}
	}
	s, _ := lookSprint(t)
	at := scenePlanning + "/s3/shards/stories-p"
	s.put(at+"2/1.md", "x\n")
	s.put(at+"18446744073709551617/1.md", "x\n")
	out, _ := s.run(0, LookRoundVerb, "stories")
	s.has(out, "UNRESOLVED "+at+"18446744073709551617 (its pass number …", "round stories pass=2 sprint=3")
	out, _ = s.run(0, LookRoundVerb, "stories", "--pass", "2")
	s.hasNot(out, "its pass number")
	s.put(scenePlanning+"/s3/shards/arch-p07/1.md", "x\n")
	out, _ = s.run(0, LookRoundVerb, "arch")
	s.has(out, "UNRESOLVED "+scenePlanning+"/s3/shards/arch-p07 (its pass number …")
	s.hasNot(out, "ABSENT")
	s.put(scenePlanning+"/s3/shards/qa-p07", "a file\n")
	out, _ = s.run(0, LookRoundVerb, "qa")
	s.has(out, "ABSENT shard directory …")
	s.hasNot(out, "UNRESOLVED")
}

// A name that a record gives, and one in a command, is quoted in its row; the command reads back as the directory.
func TestLookOddNamesInRecords(t *testing.T) {
	const odd = "o\x01d\n.md"
	quoted := base.ShownName
	var d lookRoundRows
	d.lookRoundEntries("", []round.LookFile{{Name: odd, Data: []byte("<!-- shard: 1.md -->\n### A\n- disposition: escalated\n### D\n- disposition: repaired\n- closes: 1.md A\n~~~\n")}}, true, nil, nil, &d.Found)
	d.lookRoundFindings("", []round.LookFile{{Name: odd, Data: []byte("## Findings\n### F-1 MAJOR c\nstories: 2\n")}}, false, &d.Found)
	rowsAre(t, "escalated", d.Escalated, quoted(odd)+":2 escalated closed-by="+quoted(odd)+":4 part=1.md A")
	if rows := rowTexts(d.Head); !slices.Contains(rows, "UNRESOLVED "+quoted(odd)+":7 a code fence opened here never closes; what stands below it was not read") {
		t.Errorf("the fence: %q", rows)
	}
	rowsAre(t, "a finding", d.Found, quoted(odd)+":2 stories=2 F-1 MAJOR c")
	if got := lookAlsoLoad("e\n.md", []string{"1", "2"}); got != "ALSO LOAD "+quoted("e\n.md")+" checks=1,2" {
		t.Error(got)
	}

	s, _ := lookSprint(t)
	const story = "story-3-1-al\x7fpha.md"
	s.put(sceneImpl+"/sprint-status.yaml", "sprint: 3\nstatus: in_progress\nstories:\n  story-3-1:\n    status: review\n    file: "+story+"\n")
	s.put(scenePlanning+"/s3/stories/"+story, "---\n"+"status"+": review\n---\n")
	s.commit()
	s.put(scenePlanning+"/s3/stories/"+story, "---\n"+"status"+": ready\n---\n")
	out, _ := s.run(0, LookStoryVerb, "3-1")
	s.has(out, "row story-3-1 status=review file="+quoted(story)+" …", "DIRTY "+quoted(scenePlanning+"/s3/stories/"+story)+" …")

	s.put("docs/stories/a\x7fb.md", "SECRET\n")
	out, _ = s.run(0, LookCitesVerb, "--cite", "docs/stories/a\x7fb.md:1")
	s.has(out, "UNRESOLVED "+quoted("docs/stories/a\x7fb.md:1")+" protected", "PLAN "+quoted("docs/stories/a\x7fb.md")+" offset=1 limit=1")

	dir := scenePlanning + "/s3/shards/o\nd-p1"
	text := "## Findings\n\n"
	for i := 1; i <= 90; i++ {
		text += fmt.Sprintf("### F-%d MAJOR a\nstories: 1\n\n", i)
	}
	s.put(dir+"/1.md", text)
	s.quiet(func() {
		again := "look round --dir " + lookQuoted(dir)
		out, _ = s.run(0, LookRoundVerb, "--dir", dir)
		if !strings.Contains(out, "TRUNCATED ") || !strings.Contains(out, again) {
			t.Errorf("look round gives no %s in:\n%s", again, out)
		}
		had := len(s.c.Stdout())
		driveUnder(s).report(base.Result{Values: map[string]string{"record": scenePlanning + "/s3/x.md"}}, driveRound{Word: "merged", Dir: s.abs(dir)})
		if out = s.c.Stdout()[had:]; !strings.Contains(out, "TRUNCATED ") || !strings.Contains(out, again) {
			t.Errorf("the drive gives no %s in:\n%s", again, out)
		}
	})
}

// A protected name below a link, asked for by another spelling, and a tree named by a flag with a directory that
// cannot be listed: the lines are withheld in both.
func TestLookCitesHeldNames(t *testing.T) {
	const stored, other = "caf\u00e9", "cafe\u0301"
	seed := func(s *scene, pattern string) {
		for _, at := range []string{"core", ".claude"} {
			s.put(at+"/skills/ai-dlc/extensions/protected-paths.json", `{"protected_paths":["`+pattern+`"]}`)
		}
	}
	s := sceneNew(t)
	seed(s, "docs/way/"+stored+"/*")
	s.put("docs/real/"+stored+"/1.md", "SECRET\n")
	s.put("docs/real/open/1.md", "PLAIN\n")
	s.link("real", "docs/way")
	s.link("docs/way/"+other, "accent")
	s.link("docs/way/open", "fine")
	if _, err := os.Stat(s.abs("docs/real/" + other + "/1.md")); err != nil {
		t.Skip("on this disk a name opens by its stored form alone")
	}
	for _, cite := range []string{"accent/1.md", "docs/way/" + other + "/1.md", "docs/way/" + stored + "/1.md"} {
		out, _ := s.run(0, LookCitesVerb, "--cite", cite+":1")
		if !strings.HasPrefix(cite, "docs/way/"+other) { // that spelling the cite reader itself does not find
			s.has(out, "UNRESOLVED "+cite+":1 protected")
		}
		s.hasNot(out, "SECRET")
	}
	out, _ := s.run(0, LookCitesVerb, "--cite", "fine/1.md:1")
	s.has(out, "1: PLAIN")
	s.link("docs/way/caf\u00c9", "upper")
	s.put("src/f.md", "### F-1 MAJOR a\nquote: 1: SECRET\n")
	for _, sub := range []string{"accent", "upper", "docs/way/" + other, "docs/way/" + stored} {
		out, _ := s.run(0, LookCitesVerb, s.abs("src/f.md"), "--subject-dir", sub)
		s.has(out, "UNRESOLVED quote:1 …")
		s.hasNot(out, "SECRET")
	}

	if os.Geteuid() == 0 {
		t.Skip("root lists every directory")
	}
	tree := sceneNew(t)
	seed(tree, "docs/menu/"+stored+"/*")
	tree.put("docs/menu/"+stored+"/1.md", "SECRET\n")
	tree.put("docs/open/1.md", "PLAIN\n")
	tree.link("docs/menu/"+other, "accent")
	t.Setenv("AI_DLC_PROJECT_ROOT", s.w.Root)
	t.Chdir(s.w.Root)
	s.w.FS = base.RealWorld().FS // the program's own, which knows its project, and that project is not the tree
	for _, mode := range []os.FileMode{0o755, 0o311} {
		if err := os.Chmod(tree.abs("docs/menu"), mode); err != nil {
			t.Fatal(err)
		}
		out, _ := s.run(0, LookCitesVerb, "--root", tree.w.Root, "--cite", "accent/1.md:1")
		s.has(out, "UNRESOLVED accent/1.md:1 protected")
		s.hasNot(out, "SECRET")
		out, _ = s.run(0, LookCitesVerb, "--root", tree.w.Root, "--cite", "docs/open/1.md:1")
		s.has(out, "1: PLAIN")
	}
	if err := os.Chmod(tree.abs("docs/menu"), 0o755); err != nil {
		t.Fatal(err)
	}
	// The caller's own closed directory, reached from the other tree.
	if err := os.RemoveAll(tree.abs("core/skills")); err != nil {
		t.Fatal(err)
	}
	if err := os.RemoveAll(tree.abs(".claude")); err != nil {
		t.Fatal(err)
	}
	seed(s, "docs/shut/"+stored+"/*")
	s.put("docs/shut/"+stored+"/1.md", "SECRET\n")
	tree.link(s.abs("docs/shut/"+other), "over")
	for _, mode := range []os.FileMode{0o755, 0o311} {
		if err := os.Chmod(s.abs("docs/shut"), mode); err != nil {
			t.Fatal(err)
		}
		out, _ := s.run(0, LookCitesVerb, "--root", tree.w.Root, "--cite", "over/1.md:1")
		s.has(out, "UNRESOLVED over/1.md:1 protected")
		s.hasNot(out, "SECRET")
	}
	if err := os.Chmod(s.abs("docs/shut"), 0o755); err != nil {
		t.Fatal(err)
	}
}
