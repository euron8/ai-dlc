package hooks

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

const (
	writePlaceSkill = ".claude/skills/ai-dlc/"
	writePlaceHome  = record.OutputName + "/"
	writePlacePlan  = writePlaceHome + "planning-artifacts/"
	// Two scan roots stand on one line, and one has blanks round it.
	writePlaceRoots = "# g\n\n```scan-roots\n" + record.OutputName + "\ndocs/reviews docs/log\n\t docs/free \t\n```\n"
	writePlaceAreas = "\nareas:\n  " + record.OutputName + "/planning-artifacts\n  " + record.OutputName + "/implementation-artifacts\n  docs/reviews\n"
)

func writePlaceWorld(t *testing.T) base.World {
	t.Helper()
	w := writeArtpathWorld(t)
	writeArtpathPut(t, w, writePlaceSkill+"artifact-path-grammar.md", writePlaceRoots+writePlaceAreas)
	writeArtpathPut(t, w, ".gitignore", "docs/reviews/ign/\n")
	writeArtpathPut(t, w, "docs/reviews/s5/x.md", "k\n")
	return w
}

func writePlaceTry(t *testing.T, w base.World, path string, content any) string {
	t.Helper()
	return writeArtpathWrite(w, writeArtpathCall(t, evPre, "Write", map[string]any{"file_path": path, "content": content}, nil)).Deny
}

// Each blamed path has, in both arms of the hook, the place the migration gives it, and the path check takes that place.
func TestWriteArtpathPlace(t *testing.T) {
	w := writePlaceWorld(t)
	r, _, err := state.SyncPathsDeclared(w, "")
	if err != nil || len(r.Roots) != 4 || len(r.Areas) != 3 {
		t.Fatalf("the project's rules: %+v %v", r, err)
	}
	const two = "names 2 different sprints"
	for _, c := range []struct {
		name, path string
		dest       string // where it belongs; "" for no place
		why        string // with no place, or a place that is taken: the reason
		near       string // the nearest path that stays quiet
		class      string // what the path check calls the place, "" for conforming
		content    string // the file's text
	}{
		{name: "deeper than its area", path: "docs/reviews/new/deep/s312-x.md", dest: "docs/reviews/s312/new/deep/x.md", near: "docs/reviews/s311/deep/s312-x.md"},
		{name: "directly in the home of the areas", path: writePlaceHome + "s312-log.md", dest: writePlaceHome + "implementation-artifacts/s312/log.md", near: writePlaceHome + "s311-s312-log.md"},
		{name: "in an area nobody declares", path: writePlaceHome + "research/s312-x.md", dest: writePlaceHome + "research/s312/x.md", near: writePlaceHome + "research/s311/s312-x.md"},
		{name: "only the sprint", path: "docs/reviews/s312.md", dest: "docs/reviews/s312/reviews.md", near: "docs/reviews/s311/s312.md"},
		{name: "only the sprint and two extensions", path: "docs/reviews/builds/s312.tar.gz", dest: "docs/reviews/s312/builds.tar.gz", near: "docs/reviews/s311/s312.tar.gz"},
		{name: "leading zeros", path: "docs/reviews/s007-x.md", dest: "docs/reviews/s7/x.md", near: "docs/reviews/s8/s007-x.md"},
		{name: "a directory above with the same sprint", path: "docs/reviews/s312-dir/s312-x.md", dest: "docs/reviews/s312/dir/x.md", near: "docs/reviews/s311-dir/s312-x.md"},
		{name: "the slot is there", path: "docs/reviews/s312/s312-y.md", dest: "docs/reviews/s312/y.md", near: "docs/reviews/s313/s312-y.md"},
		{name: "one sprint in two spellings", path: "docs/reviews/s7/s007-x.md", why: two, near: "docs/reviews/s7/s008-x.md"},
		{name: "a sprint directory where an area should be", path: writePlaceHome + "s312/s312-x.md", why: "directly under a scan root that is no area", near: writePlaceHome + "s312/s311-x.md"},
		{name: "a name that still reads as a sprint", path: "docs/reviews/sprint--7-s8.md", why: "`" + checks.ArtpathVerb + "` answers", near: "docs/reviews/sprint-7-s8.md"},
		{name: "the second root of a line", path: "docs/log/s312-x.md", dest: "docs/log/s312/x.md", near: "docs/log/s311/s312-x.md"},
		{name: "a root with blanks round it", path: "docs/free/s312-x.md", dest: "docs/free/s312/x.md", near: "docs/free/s311/s312-x.md"},
		{name: "a file is there", path: "docs/reviews/s5-x.md", dest: "docs/reviews/s5/x.md", why: "already", near: "docs/reviews/s4/s5-x.md"},
		{name: "a story whose place the check takes", path: writePlacePlan + "stories/story-s3-1-login.md", dest: writePlacePlan + "s3/stories/story-1-login.md", near: writePlacePlan + "stories/story-s3-s4-login.md"},
		// The one place the check does not call conforming: it looks for a sprint directory above stories/.
		{name: "a story directly in the home of the areas", path: writePlaceHome + "stories/story-s1-1-login.md", dest: writePlaceHome + "stories/s1/story-1-login.md", near: writePlaceHome + "stories/story-s1-s2-login.md", class: checks.ArtpathStoryNoSprint},
		{name: "a story whose own header settles its number", path: writePlacePlan + "stories/story-102-1-s53-x.md", dest: writePlacePlan + "s53/stories/story-1-x.md", near: writePlacePlan + "stories/story-102-1-s53-s54-x.md", content: "# T\n**Sprint:** 53\n"},
		{name: "the same story with no header", path: writePlacePlan + "stories/story-103-1-s53-x.md", why: two, near: writePlacePlan + "stories/story-103-1-x.md"},
	} {
		h := state.SyncPathsReadHeader([]byte(c.content))
		if a := state.SyncPathsDecide(r, c.path, h); a.Dest != c.dest || (a.Rule == "") != (c.dest != "") {
			t.Errorf("%s: the migration answers %+v", c.name, a)
		}
		if c.dest != "" {
			class := c.class
			if class == "" {
				class = checks.ArtpathConforming
			}
			if got := checks.ArtpathClassify(checks.ArtpathInput{Paths: []string{c.dest}, Areas: r.Areas, ScanRoots: r.Roots, NotSprintIDs: r.NotSprint})[0]; got.Class != class {
				t.Errorf("%s: the path check calls %s %s, want %s", c.name, c.dest, got.Class, class)
			}
		}
		deny, want := writePlaceTry(t, w, c.path, c.content), "Write it to `"+c.dest+"` instead"
		switch {
		case c.dest == "":
			want = "Where it belongs cannot be told: "
		case c.why != "":
			want = "It belongs at `" + c.dest + "`, but "
		}
		if !strings.Contains(deny, want) || !strings.Contains(deny, c.why) || c.dest == "" && strings.Contains(deny, "Write it to") {
			t.Errorf("%s: %q, want %q and %q", c.name, deny, want, c.why)
		}
		if deny := writePlaceTry(t, w, c.near, c.content); deny != "" {
			t.Errorf("%s: beside it %s is refused: %s", c.name, c.near, deny)
		}
		writeArtpathPut(t, w, c.path, c.content)
		writeArtpathPut(t, w, c.near, c.content)
		got := writeArtpathRun(t, w, "touch "+c.path+" "+c.near, nil)
		want = "\n- " + c.path + " -> " + c.dest + "    remedy: mkdir -p "
		switch {
		case c.dest == "":
			want = "\n- " + c.path + " has no place: "
		case c.why != "":
			want = "\n- " + c.path + " -> " + c.dest + "    no `mv` is given: "
		}
		if strings.Count(got, "\n- ") != 1 || !strings.Contains(got, want) || !strings.Contains(got, c.why) || (c.why != "") == strings.Contains(got, "&& mv ") {
			t.Errorf("%s: after a call %q, want %q and %q", c.name, got, want, c.why)
		}
		for _, p := range []string{c.path, c.near} {
			if err := os.Remove(filepath.Join(w.Root, p)); err != nil {
				t.Fatal(err)
			}
		}
	}
}

// What stands in the way of a Write's place is said: a file on the way too, and not a directory reached by a link.
func TestWriteArtpathTaken(t *testing.T) {
	w := writePlaceWorld(t)
	writeArtpathPut(t, w, "docs/reviews/s6", "a file\n")
	if deny := writePlaceTry(t, w, "docs/reviews/s6-x.md", ""); !strings.Contains(deny, "but docs/reviews/s6 is a file") {
		t.Errorf("a file on the way: %q", deny)
	}
	if err := os.Symlink(t.TempDir(), filepath.Join(w.Root, "docs/reviews/s8")); err != nil {
		t.Fatal(err)
	}
	if deny := writePlaceTry(t, w, "docs/reviews/s8-x.md", ""); !strings.Contains(deny, "Write it to `docs/reviews/s8/x.md` instead") {
		t.Errorf("a link on the way: %q", deny)
	}
	// What is at the place itself: a directory, a file, a link.
	writeArtpathPut(t, w, "docs/reviews/s312/notes/k.md", "k\n")
	writeArtpathPut(t, w, "docs/reviews/s313/notes", "k\n")
	writeArtpathPut(t, w, "docs/reviews/s314/k.md", "k\n")
	if err := os.Symlink("nowhere", filepath.Join(w.Root, "docs/reviews/s314/notes")); err != nil {
		t.Fatal(err)
	}
	for n, want := range map[string]string{"312": "a directory is there, so the file needs another name", "313": "a file is there already", "314": "a link is there already"} {
		if deny := writePlaceTry(t, w, "docs/reviews/notes-s"+n, ""); !strings.Contains(deny, "It belongs at `docs/reviews/s"+n+"/notes`, but "+want) {
			t.Errorf("s%s: %q", n, deny)
		}
	}
	// A content that is no text says nothing of the story's sprint, and is not taken for a story that is silent.
	for _, content := range []any{nil, 7} {
		if deny := writePlaceTry(t, w, writePlacePlan+"stories/story-3-1-s3-x.md", content); !strings.Contains(deny, "could not be read") {
			t.Errorf("content %v: %q", content, deny)
		}
	}
	if deny := writePlaceTry(t, w, writePlacePlan+"stories/story-3-1-s3-x.md", ""); !strings.Contains(deny, "Write it to `"+writePlacePlan+"s3/stories/story-1-x.md`") {
		t.Errorf("an empty content: %q", deny)
	}
}

// With areas or ids that cannot be read a blamed file is refused with that reason; no other file is.
func TestWriteArtpathRulesUnread(t *testing.T) {
	const bad, id, why = "docs/reviews/s312-x.md", "docs/reviews/s93-2-x.md", "beside its scan roots could not be read: "
	for _, c := range []struct {
		name, file, text string
		idRefused        bool // ids that could not be read exempt nothing
	}{
		{"no areas", "artifact-path-grammar.md", writePlaceRoots, false},
		{"a declaration that is no text", "artifact-paths.md", "not-sprint-ids:\n  s93-2\n\xff\n", true},
	} {
		w := writePlaceWorld(t)
		writeArtpathPut(t, w, writePlaceSkill+c.file, c.text)
		if deny := writePlaceTry(t, w, bad, "x"); !strings.Contains(deny, why) || strings.Contains(deny, "Write it to") {
			t.Errorf("%s: %q", c.name, deny)
		}
		if deny := writePlaceTry(t, w, id, "x"); (deny != "") != c.idRefused {
			t.Errorf("%s: a declared id: %q", c.name, deny)
		}
		for _, quiet := range []string{"docs/plans/s312-x.md", "docs/reviews/ign/s312-x.md", "docs/reviews/s311/s312-x.md", "docs/reviews/x.md"} {
			if deny := writePlaceTry(t, w, quiet, "x"); deny != "" {
				t.Errorf("%s: %s is refused: %q", c.name, quiet, deny)
			}
		}
		// The place is not known yet, so the file stays reportable.
		writeArtpathPut(t, w, bad, "x")
		for range 2 {
			if got := writeArtpathRun(t, w, bad, nil); !strings.Contains(got, "\n- "+bad+" has no place: ") || !strings.Contains(got, why) || strings.Contains(got, "&& mv ") {
				t.Errorf("%s, after a call: %q", c.name, got)
			}
		}
		if m := writeArtpathMarks(t, w); len(m) != 0 {
			t.Errorf("%s: markers %v", c.name, m)
		}
		writeArtpathPut(t, w, writePlaceSkill+"artifact-path-grammar.md", writePlaceRoots+writePlaceAreas)
		writeArtpathPut(t, w, writePlaceSkill+"artifact-paths.md", "not-sprint-ids:\n  s93-2\n")
		if got := writeArtpathRun(t, w, bad, nil); !strings.Contains(got, "&& mv ") {
			t.Errorf("%s, mended: %q", c.name, got)
		}
	}
	// A target git ignores is quiet where it has no place too.
	w := writePlaceWorld(t)
	if deny := writePlaceTry(t, w, "docs/reviews/ign/s7/s007-x.md", "x"); deny != "" {
		t.Errorf("an ignored file with no place: %q", deny)
	}
}

// Two files that need one place: no command moves either, whichever of them the call names and whenever it came.
func TestWriteArtpathCollision(t *testing.T) {
	const wanted = "is wanted by more than one file"
	line := func(got, p string) string {
		for _, l := range strings.Split(got, "\n") {
			if strings.HasPrefix(l, "- "+p+" -> ") {
				return l
			}
		}
		return ""
	}
	held := func(got, p string) bool {
		l := line(got, p)
		return strings.Contains(l, wanted) && !strings.Contains(l, "&& mv ")
	}
	w := writePlaceWorld(t)
	same := writeSameLetters(t, w, "docs", "DOCS")
	put := func(names ...string) string {
		var all []string
		for _, n := range names {
			writeArtpathPut(t, w, "docs/reviews/"+n, "x")
			all = append(all, "docs/reviews/"+n)
		}
		return "touch " + strings.Join(all, " ")
	}
	got := writeArtpathRun(t, w, put("s312-x.md", "x-s312.md", "s312-w.md"), nil)
	if !held(got, "docs/reviews/s312-x.md") || !held(got, "docs/reviews/x-s312.md") {
		t.Errorf("two in one call: %q", got)
	}
	if !strings.Contains(line(got, "docs/reviews/s312-w.md"), "&& mv ") {
		t.Errorf("one beside them: %q", got)
	}
	got = writeArtpathRun(t, w, put("s313-Y.md", "y-s313.md"), nil)
	if held(got, "docs/reviews/s313-Y.md") != same || held(got, "docs/reviews/y-s313.md") != same || strings.Count(got, "\n- ") != 2 {
		t.Errorf("two that differ in letter case, one name on this disk %v: %q", same, got)
	}
	// The first was reported with its command in an earlier call, and has not been moved yet.
	if got = writeArtpathRun(t, w, put("s314-z.md"), nil); !strings.Contains(line(got, "docs/reviews/s314-z.md"), "&& mv ") {
		t.Errorf("the first alone: %q", got)
	}
	if got = writeArtpathRun(t, w, put("z-s314.md"), nil); !held(got, "docs/reviews/z-s314.md") || strings.Count(got, "\n- ") != 1 {
		t.Errorf("the second, a call later: %q", got)
	}
	// The other is there and no call has named it.
	put("s315-z.md")
	if got = writeArtpathRun(t, w, put("z-s315.md"), nil); !held(got, "docs/reviews/z-s315.md") || strings.Count(got, "\n- ") != 1 {
		t.Errorf("one beside a file no call named: %q", got)
	}
	// Letters outside ASCII: each file gets its command, and where the disk takes both names as one the second command
	// moves nothing. Run in turn, both contents are there afterwards.
	for _, c := range []struct {
		name, one, two, atOne, atTwo string
		single                       bool // the two places are one on this disk
	}{
		{"an accented letter in both cases", "s316-\u00e9.md", "\u00c9-s316.md", "s316/\u00e9.md", "s316/\u00c9.md", same},
		{"names with no letter in common", "s317-\u8981\u4ef6.md", "s317-\u8a2d\u8a08.md", "s317/\u8981\u4ef6.md", "s317/\u8a2d\u8a08.md", false},
	} {
		run := func(got, p string) int {
			_, remedy, ok := strings.Cut(line(got, "docs/reviews/"+p), "    remedy: ")
			if !ok || !strings.Contains(remedy, "&& mv ") {
				t.Fatalf("%s: no command for %s: %q", c.name, p, got)
			}
			out := w.Run(base.Cmd{Dir: w.Root, Argv: []string{"/bin/sh", "-c", remedy}})
			if out.Err != nil {
				t.Fatal(out.Err)
			}
			return out.Exit
		}
		writeArtpathPut(t, w, "docs/reviews/"+c.one, "first")
		writeArtpathPut(t, w, "docs/reviews/"+c.two, "second")
		got = writeArtpathRun(t, w, "touch "+c.one+" "+c.two, nil)
		first, second := run(got, c.one), run(got, c.two)
		if first != 0 || (second != 0) != c.single {
			t.Errorf("%s: exits %d and %d, one place %v", c.name, first, second, c.single)
		}
		atTwo := c.atTwo
		if c.single {
			atTwo = c.two
		}
		for at, want := range map[string]string{c.atOne: "first", atTwo: "second"} {
			if b, err := os.ReadFile(filepath.Join(w.Root, "docs/reviews", at)); string(b) != want {
				t.Errorf("%s: %s holds %q (%v), want %q", c.name, at, b, err, want)
			}
		}
	}
}

// A scan root line is a root as it is written too: a file under one that holds a blank is refused, with no place.
func TestWriteArtpathRootWithBlank(t *testing.T) {
	w := writePlaceWorld(t)
	writeArtpathPut(t, w, writePlaceSkill+"artifact-path-grammar.md", "# g\n\n```scan-roots\ndocs/my reviews\ndocs/reviews\n```\nareas:\n  docs/reviews\n")
	const bad, quiet, plain, why = "docs/my reviews/s312-x.md", "docs/my plans/s312-x.md", "docs/reviews/s312-x.md", "under no declared area and under no scan root as written"
	if deny := writePlaceTry(t, w, bad, "x"); !strings.Contains(deny, "Where it belongs cannot be told: ") || !strings.Contains(deny, why) {
		t.Errorf("a Write: %q", deny)
	}
	if deny := writePlaceTry(t, w, quiet, "x"); deny != "" {
		t.Errorf("a Write outside it: %q", deny)
	}
	if deny := writePlaceTry(t, w, plain, "x"); !strings.Contains(deny, "Write it to `docs/reviews/s312/x.md` instead") {
		t.Errorf("a Write under the plain root: %q", deny)
	}
	for _, p := range []string{bad, quiet, plain} {
		writeArtpathPut(t, w, p, "x")
	}
	got := writeArtpathRun(t, w, "touch s312-x.md", nil)
	if !strings.Contains(got, "\n- "+bad+" has no place: ") || !strings.Contains(got, why) || strings.Contains(got, quiet) || strings.Count(got, "\n- ") != 2 {
		t.Errorf("after a call: %q", got)
	}
}

// The migration moves no link, and no command is printed for one.
func TestWriteArtpathLinkSource(t *testing.T) {
	w := writePlaceWorld(t)
	const link, file = "docs/reviews/s320-l.md", "docs/reviews/s320-r.md"
	writeArtpathPut(t, w, "docs/plain/t.md", "k\n")
	writeArtpathPut(t, w, file, "x")
	if err := os.Symlink("../plain/t.md", filepath.Join(w.Root, link)); err != nil {
		t.Fatal(err)
	}
	got := writeArtpathRun(t, w, "ln "+link+" "+file, nil)
	if !strings.Contains(got, "\n- "+link+" -> docs/reviews/s320/l.md    no `mv` is given: no regular file is there (a link,") {
		t.Errorf("a link: %q", got)
	}
	if !strings.Contains(got, "\n- "+file+" -> docs/reviews/s320/r.md    remedy: mkdir ") || strings.Count(got, "&& mv ") != 1 {
		t.Errorf("a file beside it: %q", got)
	}
}

// A story that cannot be read is reported by each call that names it, and once more when it can be. One that is a link is
// reported once.
func TestWriteArtpathStoryUnread(t *testing.T) {
	w := writePlaceWorld(t)
	const story, link = "docs/reviews/stories/story-4-1-s4-y.md", "docs/reviews/stories/story-3-1-s3-x.md"
	writeArtpathPut(t, w, story, "x\n")
	writeArtpathPut(t, w, "docs/plain/t.md", "k\n")
	if err := os.Symlink("../../plain/t.md", filepath.Join(w.Root, link)); err != nil {
		t.Fatal(err)
	}
	at := filepath.Join(w.Root, story)
	if err := os.Chmod(at, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(at); err == nil {
		t.Skip("this user reads every file")
	}
	for call := range 2 {
		got := writeArtpathRun(t, w, "cat "+story+" "+link, nil)
		if !strings.Contains(got, "\n- "+story+" has no place: ") || !strings.Contains(got, "could not be read") {
			t.Errorf("call %d: %q", call+1, got)
		}
		if strings.Contains(got, "\n- "+link+" has no place: it is a symbolic link, ") != (call == 0) || strings.Count(got, "\n- ") != 2-call {
			t.Errorf("a link, call %d: %q", call+1, got)
		}
	}
	if m := writeArtpathMarks(t, w); len(m) != 1 || m[writeArtpathKey(link)] != link+"\n" {
		t.Errorf("markers %v", m)
	}
	if err := os.Chmod(at, 0o644); err != nil {
		t.Fatal(err)
	}
	if got := writeArtpathRun(t, w, "cat "+story, nil); !strings.Contains(got, "\n- "+story+" -> docs/reviews/s4/stories/story-1-y.md    remedy: ") {
		t.Errorf("readable: %q", got)
	}
	if got := writeArtpathRun(t, w, "cat "+story, nil); got != "" {
		t.Errorf("reported again: %q", got)
	}
}
