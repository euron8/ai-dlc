package state

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/round"
)

var sceneLayouts = map[string][]basetest.Option{"distribution": nil, "installed": {basetest.Installed()}}

// Must-not 1, 2, 6: with nothing there, every look-up says what it looked for, exits 0 and leaves the project as
// it was; a call it cannot take is exit 2 and prints no row.
func TestLookOnNothing(t *testing.T) {
	for name, opts := range sceneLayouts {
		s := sceneNew(t, opts...)
		s.quiet(func() {
			for _, c := range [][]string{
				{LookRoundVerb, "stories"}, {LookRoundVerb, "--dir", "nowhere"}, {LookRoundVerb, "--sprint", "3", "stories"},
			} {
				out, res := s.run(0, c[0], c[1:]...)
				if res.Values["unresolved"] == "0" || !strings.HasSuffix(out, " unresolved\n") || len(res.PrintedErr) != 0 {
					t.Errorf("%s %q: %s%s", name, c, out, res.PrintedErr)
				}
				for _, line := range strings.Split(strings.TrimSuffix(out, "\n"), "\n") {
					if !lookOpens("ABSENT ", "UNRESOLVED ", "look: ")(line) {
						t.Errorf("%s %q: %q", name, c, line)
					}
				}
			}
			for _, c := range [][]string{
				{LookRoundVerb}, {LookRoundVerb, "a/b"}, {LookRoundVerb, "a", "--pass", "0"}, {LookRoundVerb, "a", "--from", "0"},
				{LookRoundVerb, "a", "--dir", "b"}, {LookRoundVerb, "--dir", "b", "--pass", "1"},
				{LookRoundVerb, "a", "--sprint", "0"}, {LookRoundVerb, "a", "--sprint", "x"}, {LookRoundVerb, "--other", "a"}, {LookRoundVerb, "a", "--root", "nowhere"},
				{LookCitesVerb}, {LookCitesVerb, "f", "--cite", "a:1"}, {LookCitesVerb, "--cite", "a:1", "--finding", "F-1"}, {LookCitesVerb, "f", "--context", "-1"},
				{LookCitesVerb, "no-such-file"},
			} {
				if _, res := s.run(2, c[0], c[1:]...); len(res.Printed) != 0 || len(res.PrintedErr) == 0 {
					t.Errorf("%s %q: %q %q", name, c, res.Printed, res.PrintedErr)
				}
			}
		})
	}
}

// Must-not 26: every form's command is a verb of the program, and the table names each verb once.
func TestReplacedT3(t *testing.T) {
	verbs := map[string]bool{}
	for _, v := range base.Verbs() {
		verbs[v.Name] = true
	}
	want := []string{LookRoundVerb, LookCitesVerb, DriveMergeVerb, DriveJoinVerb}
	var got []string
	for _, r := range replacedT3Verbs() {
		got = append(got, r[2])
		if !verbs[r[2]] {
			t.Errorf("%s is no verb", r[2])
		}
	}
	if !slices.Equal(got, want) {
		t.Errorf("%q", got)
	}
	for _, v := range []string{round.MergeAdversarialVerb, record.SnapshotUpdateVerb} {
		if !verbs[v] {
			t.Errorf("a printed command names %s, which is no verb", v)
		}
	}
}

// lookSprint is a project with sprint 3 at a commit: story 3-1 and story 3-10.
var lookStory = scenePlanning + "/s3/stories/story-3-1-alpha.md"

var lookSprintMade = basetest.Prepare(func(m *basetest.Making) error {
	schema, text, err := retroShipped(m.World.Layout, "core/schemas/sprint-status.json")
	return errors.Join(err, sessionTestCommit(m.World, "a commit", map[string]string{schema: text,
		sceneImpl + "/sprint-status.yaml": "sprint: 3\nstatus: in_progress\nstories:\n" +
			"  story-3-1:\n    status: review\n    file: story-3-1-alpha.md\n  story-3-10:\n    status: ready\n    file: story-3-10-beta.md\n",
		lookStory: "---\n" + "status" + ": review\n---\n\n# Story\n",
		scenePlanning + "/s3/stories/story-3-10-beta.md": "---\n" + "status" + ": ready\n---\n"}))
})

func lookSprint(t *testing.T) (s *scene, story string) {
	t.Helper()
	w, c, _ := lookSprintMade.Copy(t)
	s, story = &scene{t, w, c}, lookStory
	return s, story
}

// sceneSchema is the schema of the repository this test lives in.
func sceneSchema(t *testing.T) string {
	t.Helper()
	for dir := "."; len(dir) < 60; dir += "/.." {
		for _, p := range []string{"/core/schemas/", "/.claude/schemas/"} {
			if data, err := os.ReadFile(dir + p + "sprint-status.json"); err == nil {
				return string(data)
			}
		}
	}
	t.Fatal("no schema above this test")
	return ""
}

// Must-not 1: a file that is no plain file is said, and never opened: a pipe would hold the reader.
func TestLookReadNoFile(t *testing.T) {
	s := sceneNew(t)
	s.put("d/x", "")
	if _, there, err := lookRead(s.w, s.abs("d")); !there || err == nil || err.Error() != "it is no regular file" {
		t.Errorf("a directory: %v %v", there, err)
	}
	if _, there, err := lookRead(s.w, s.abs("gone")); there || err != nil {
		t.Errorf("nothing: %v %v", there, err)
	}
	s.link("gone", "dead")
	if _, there, err := lookRead(s.w, s.abs("dead")); !there || err == nil {
		t.Errorf("a link to nothing: %v %v", there, err)
	}
}

// Must-not 12, 13, 14: the lines of an unprotected file, and of a protected one only where to read them, reached
// by either name: a link in either direction is judged at both its ends.
func TestLookCites(t *testing.T) {
	for name, opts := range sceneLayouts {
		s := sceneNew(t, opts...)
		s.put("src/a.go", "one\ntwo\nthree\nfour\n")
		s.put("CLAUDE.md", "SECRET 1\nSECRET 2\nSECRET 3\n")
		s.put("sub/CLAUDE.md", "SECRET\n")
		s.link("../CLAUDE.md", "src/open.md")
		s.link("../../src/a.go", "docs/stories/x.md")
		s.link("nowhere", "src/dead.md")
		s.link("../claude.md", "src/low.md")
		s.put("core/skills/stories/x.md", "SECRET\nHIDDEN words\n")
		s.put("src/whole.md", "### F-1 MAJOR a\nquote: x: HIDDEN words\n")
		s.link("../core/skills/stories", "sub/open")
		s.put("src/find.md", "# F\n\n### F-1 MAJOR a\n- src/a.go:1\n\n### F-2 MAJOR b\n- CLAUDE.md:2\n")
		s.quiet(func() {
			out, _ := s.run(0, LookCitesVerb, "--cite", "src/a.go:2-3")
			s.has(out, "CITE src/a.go:2-3…", "2: two", "3: three", "show-cites: 1 examined, 1 printed…", "look: …")
			s.hasNot(out, "1: one", "4: four", "protected")
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/a.go:3", "--context", "1")
			s.has(out, "2: two", "3: three", "4: four")
			for file, read := range map[string]string{"CLAUDE.md": "CLAUDE.md", "sub/CLAUDE.md": "sub/CLAUDE.md", "src/open.md": "src/open.md", "docs/stories/x.md": "docs/stories/x.md", "sub/open/x.md": "sub/open/x.md"} {
				out, res := s.run(0, LookCitesVerb, "--cite", file+":1")
				s.has(out, "UNRESOLVED "+file+":1 protected", "PLAN "+read+" offset=1 limit=1", "show-cites: …", "look: 3 rows, 1 unresolved")
				s.hasNot(out, "SECRET", "one")
				if !strings.Contains(out, "(1 withheld as protected)") || res.Values["unresolved"] != "1" {
					t.Errorf("%s %s: %s", name, file, out)
				}
			}
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/none.go:1", "--cite", "src/dead.md:1")
			s.has(out, "UNRESOLVED src/none.go:1 …", "UNRESOLVED src/dead.md:1 …", "look: 3 rows, 2 unresolved")
			// A link that names its target in another letter case leads to the same file where the disk says so.
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/low.md:1")
			s.hasNot(out, "SECRET")
			// A tree named by a flag is judged by the caller's own project too.
			out, _ = s.run(0, LookCitesVerb, "--root", s.abs("sub"), "--cite", "CLAUDE.md:1")
			s.hasNot(out, "SECRET")
			out, _ = s.run(0, LookCitesVerb, "src/find.md", "--finding", "F-2")
			s.has(out, "UNRESOLVED CLAUDE.md:2 protected", "PLAN CLAUDE.md offset=2 limit=1")
			s.hasNot(out, "SECRET", "a.go")
			out, _ = s.run(0, LookCitesVerb, "src/find.md")
			s.has(out, "CITE src/a.go:1…", "1: one", "UNRESOLVED CLAUDE.md:2 protected")
			s.hasNot(out, "SECRET")
			// A path cited with no line, and a quote: the same test, and the lines that hold the quote are named.
			out, _ = s.run(0, LookCitesVerb, "src/whole.md", "--subject-dir", "sub/open")
			s.has(out, "UNRESOLVED quote:x protected", "PLAN sub/open/x.md offset=2 limit=1")
			s.hasNot(out, "SECRET", "HIDDEN")
			out, _ = s.run(0, LookCitesVerb, "--cite", "CLAUDE.md")
			s.has(out, "UNRESOLVED CLAUDE.md protected", "PLAN CLAUDE.md", "look: 3 rows, 1 unresolved")
			out, _ = s.run(0, LookCitesVerb, "--cite", "src/a.go")
			s.has(out, "CITE src/a.go", "look: 2 rows, 0 unresolved")
			s.hasNot(out, "protected")
			// A name in another letter case opens the same file on some disks, and none of its lines on any.
			out, _ = s.run(0, LookCitesVerb, "--cite", "claude.md:1")
			s.hasNot(out, "SECRET")
		})
	}
}

// Must-not 14: with a consumer file that cannot be read as one, every file is protected.
func TestLookCitesMalformedSet(t *testing.T) {
	s := sceneNew(t, basetest.Installed())
	ext := ".claude/skills/ai-dlc/extensions/protected-paths.json"
	s.put("sub/x.go", "one\n")
	s.put(ext, `{"protected_paths":["sub/*"]}`)
	if out, _ := s.run(0, LookCitesVerb, "--root", s.abs("sub"), "--cite", "x.go:1"); strings.Contains(out, "1: one") || !strings.Contains(out, "x.go:1 protected") {
		t.Errorf("a file the caller's own project protects: %s", out)
	}
	s.put("src/a.go", "one\n")
	for text, shown := range map[string]bool{"{": false, `{"protected_paths":["src/*"]}`: false, `{"protected_paths":["other/*"]}`: true, `{}`: true} {
		s.put(ext, text)
		out, _ := s.run(0, LookCitesVerb, "--cite", "src/a.go:1")
		if strings.Contains(out, "1: one") != shown || strings.Contains(out, "src/a.go:1 protected") == shown {
			t.Errorf("%s: %s", text, out)
		}
	}
}

// A story in the declared place is withheld, in any letter case, and the file beside it is shown.
func TestLookCitesStoriesPlace(t *testing.T) {
	s := sceneNew(t, basetest.Installed())
	s.put("s3/a.md", "one\n")
	s.put("work/s3/a.md", "one\n")
	s.put("docs/s3/a.md", "one\n")
	for dir, held := range map[string]string{"S{sprint}": "s3/a.md", "Work/s{sprint}": "work/s3/a.md"} {
		s.put(".claude/schemas/sprint-status.json", `{"story_file":{"stories_dir":"`+dir+`","stories_dir_sprint_placeholder":"{sprint}"}}`)
		for _, file := range []string{"s3/a.md", "work/s3/a.md", "docs/s3/a.md"} {
			out, _ := s.run(0, LookCitesVerb, "--cite", file+":1")
			if shown := file != held; strings.Contains(out, "1: one") != shown || strings.Contains(out, file+":1 protected") == shown {
				t.Errorf("%s: %s: %s", dir, file, out)
			}
		}
	}
}

// Must-not 3, 9, 10: a pass over two directories: every count stands before the detail, the next page goes on
// where the first ended, and the directory asked for by name is the one read.
func TestLookRoundPages(t *testing.T) {
	s := sceneNew(t)
	shards := scenePlanning + "/s3/shards/"
	for _, d := range []string{"stories-p1", "stories-p2", "stories-late-p2", "storiesx-p9", "stories-px"} {
		text := "## Findings\n\n"
		for i := 1; i <= 40; i++ {
			text += fmt.Sprintf("### F-%d MAJOR in %s\nstories: 1\n\n", i, d)
		}
		s.put(shards+d+"/1.md", text+"seat-complete: review reviewer 1 findings=40\n")
	}
	s.quiet(func() {
		out, res := s.run(0, LookRoundVerb, "stories", "--sprint", "3")
		s.has(out, "round stories pass=2 sprint=3", shards+"stories-late-p2/ seats=1 marked=1 kind=review", "body CRITICAL=0 MAJOR=40 MINOR=0 NIT=0", shards+"stories-p2/ seats=1 marked=1 kind=review", "body CRITICAL=0 MAJOR=40 MINOR=0 NIT=0",
			"stories-late-p2/1.md:3 …", "TRUNCATED …", "look: …")
		s.hasNot(out, "stories-p1/", "storiesx")
		rows := strings.Split(strings.TrimSuffix(out, "\n"), "\n")
		if len(rows) > lookMaxRows+2 || len(out) > lookMaxBytes+400 || res.Values["truncated"] == "0" {
			t.Errorf("%d rows, %d bytes", len(rows), len(out))
		}
		// The printed command prints the next page.
		seen := rows[:len(rows)-2]
		for n := 0; strings.HasPrefix(rows[len(rows)-2], "TRUNCATED "); n++ {
			_, cmd, _ := strings.Cut(rows[len(rows)-2], "(the rest: ")
			words := strings.Fields(strings.TrimSuffix(cmd, ")"))
			if n > 9 || len(words) < 4 {
				t.Fatalf("the pages do not end: %q", words)
			}
			out, _ = s.run(0, words[1]+" "+words[2], words[3:]...)
			rows = strings.Split(strings.TrimSuffix(out, "\n"), "\n")
			seen = append(seen, rows[:len(rows)-1]...)
			if strings.HasPrefix(rows[len(rows)-2], "TRUNCATED ") {
				seen = seen[:len(seen)-1]
			}
		}
		for i := 1; i <= 40; i++ {
			for _, d := range []string{"stories-p2", "stories-late-p2"} {
				if n := len(slices.DeleteFunc(slices.Clone(seen), func(l string) bool { return !strings.HasSuffix(l, fmt.Sprintf("F-%d MAJOR in %s", i, d)) })); n != 1 {
					t.Errorf("F-%d of %s stands %d times", i, d, n)
				}
			}
		}
		out, _ = s.run(0, LookRoundVerb, "--sprint", "3", "stories", "--pass", "1")
		s.has(out, "round stories pass=1 sprint=3", shards+"stories-p1/ …")
		out, _ = s.run(0, LookRoundVerb, "--dir", shards+"stories-p1/")
		s.has(out, shards+"stories-p1/ seats=1 …")
		s.hasNot(out, "stories-p2")
		out, _ = s.run(0, LookRoundVerb, "--sprint", "3", "stories", "--pass", "7")
		s.has(out, "ABSENT shard directory …")
	})
}

// Must-not 7, 11: the digest for a caller that keeps it only when the directory asked for was read in time.
func TestLookRoundDir(t *testing.T) {
	s, dir := mergeReady(t)
	s.w.Run = func(c base.Cmd) base.Out {
		t.Errorf("a command was started: %q", c.Argv)
		return base.Out{Exit: 1}
	}
	s.quiet(func() {
		for _, name := range []string{dir, s.abs(dir)} {
			rows, ok := LookRoundDir(s.w, name, false, time.Time{})
			if !ok || len(rows) == 0 || rows[0] != dir+"/ seats=3 marked=0 kind=review" || slices.ContainsFunc(rows, func(r string) bool { return strings.Contains(r, "look: ") }) {
				t.Errorf("%v %q", ok, rows)
			}
		}
		if rows, ok := LookRoundDir(s.w, dir, false, s.w.Now().Add(time.Second)); !ok || len(rows) == 0 {
			t.Errorf("before the deadline: %v %q", ok, rows)
		}
		for name, c := range map[string]struct {
			dir   string
			until time.Time
		}{"at the deadline": {dir, s.w.Now()}, "past it": {dir, s.w.Now().Add(-1)}, "absent": {dir + "0", time.Time{}}, "a file": {dir + "/1.md", time.Time{}}} {
			if rows, ok := LookRoundDir(s.w, c.dir, false, c.until); ok || rows != nil {
				t.Errorf("%s: answered %q", name, rows)
			}
		}
	})
}

// Must-not 10, 11: an item nobody could assess is an open row, and a damaged file is never an empty one.
func TestLookRoundRepair(t *testing.T) {
	s, dir, args := joinReady(t, scenePart)
	if res := base.Call(s.w, round.JoinVerb, args...); res.Exit != 0 {
		t.Fatalf("the join: %s%s", res.Printed, res.PrintedErr)
	}
	out, _ := s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, dir+"/ seats=1 marked=0 kind=repair", dir+"/.join-plan:1:JOINED: …", "dispositions entries=1 repaired=1")
	all, _ := s.run(0, LookRoundVerb, "--dir", dir, "--no-plan")
	s.hasNot(all, ".join-plan")
	s.put(dir+"/.join-plan", "JOINED: r (1 parts, 1 writers)\n"+record.JoinPlanLaneItemWord+"1 a.md UNASSESSED: x\n")
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, "UNRESOLVED "+dir+"/.join-plan:2:"+record.JoinPlanLaneItemWord+"1 a.md UNASSESSED: x")
	// A part that was handed on is told by the plan until the record is there, and by the record after.
	const plan = "JOINED: r (1 parts, 1 writers)\nESCALATED: 1.md F-1\n"
	s.put(dir+"/.join-plan", plan)
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.hasNot(out, "ESCALATED: ")
	open := strings.Replace(dir, "-p1", "-p2", 1)
	s.put(open+"/1.md", scenePart)
	s.put(open+"/.join-plan", plan)
	out, _ = s.run(0, LookRoundVerb, "--dir", open)
	s.has(out, "ABSENT joined record …", open+"/.join-plan:2:ESCALATED: 1.md F-1")
	s.put(dir+"/.join-plan", "")
	out, _ = s.run(0, LookRoundVerb, "--dir", dir)
	s.has(out, "UNRESOLVED "+dir+"/.join-plan: no JOINED or COUNT line")
}
