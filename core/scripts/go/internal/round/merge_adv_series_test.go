package round

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/seal"
)

const mergeAdvMainTestFix = "the repair wrote this whole sentence and nobody else did"

// mergeAdvMainTestSeries is a pass after others, saved and ready to merge.
type mergeAdvMainTestSeries struct {
	Name  string
	Build func(t *testing.T) *mergeAdvMainTestScene
	Want  string // in what is printed on standard output
	Note  string // on standard error
	Exit  int
}

// rulebook commits the rules an owed set is bound by, before any pass opened.
func (s *mergeAdvMainTestScene) rulebook() {
	convTestWrite(s.t, s.w, s.w.Root+"/"+convEraRulebook, ConvEraToken+"\n"+ConvNarrowEraToken+"\n")
	convTestGit(s.t, s.w, s.w.Root, "2028-01-01T00:00:00Z", "add", "-f", convEraRulebook)
	convTestGit(s.t, s.w, s.w.Root, "2028-01-01T00:00:00Z", "commit", "-q", "-m", "rule")
}

// merged saves a scene and merges it.
func (s *mergeAdvMainTestScene) merged() *mergeAdvMainTestScene {
	s.t.Helper()
	s.save()
	if r, out := s.merge(); r.Exit != 0 {
		s.t.Fatalf("%s does not merge: %+v %s", s.Dir, r, out)
	}
	return s
}

func (s *mergeAdvMainTestScene) saved() *mergeAdvMainTestScene { s.save(); return s }

// minor makes the first finding of a shard a MINOR.
func (s *mergeAdvMainTestScene) minor(keys ...string) {
	s.edit("findings_major: 1", "findings_major: 0", keys...)
	s.edit("findings_minor: 1", "findings_minor: 2", keys...)
	s.edit("F-1 — MAJOR", "F-1 — MINOR", keys...)
}

// write replaces a file on disk; remove takes one away.
func (s *mergeAdvMainTestScene) write(path, text string) { mergeAdvKeysTestPut(s.t, s.w, path, text) }

func (s *mergeAdvMainTestScene) remove(path string) {
	if err := os.RemoveAll(filepath.Join(s.w.Root, path)); err != nil {
		s.t.Fatal(err)
	}
}

func mergeAdvMainTestSame(map[string]string) {}

// mergeAdvMainTestRepaired is a pass whose every MAJOR quotes what the repair before it wrote.
func mergeAdvMainTestRepaired(t *testing.T, before *mergeAdvMainTestScene, pass, word string) *mergeAdvMainTestScene {
	t.Helper()
	fix := mergeAdvMainTestFix + " " + word
	s := before.next(pass, func(files map[string]string) { files[mergeAdvMainTestSprint+"/stories/S01.md"] += fix + "\n" })
	s.edit("body of the finding", "quote: S01: "+fix)
	return s
}

// mergeAdvMainTestNarrow is the second pass of a document or a subject: the first left a MAJOR in part 2
// alone, and last has moved since.
func mergeAdvMainTestNarrow(t *testing.T, mode string, change func(map[string]string)) *mergeAdvMainTestScene {
	t.Helper()
	s := mergeAdvMainTestNew(t, mode, "1", 0)
	s.rulebook()
	for _, one := range s.Shards {
		if one.Key != "2" {
			s.minor(one.Key)
		}
	}
	return s.merged().next("2", change)
}

func mergeAdvMainTestLastPart(files map[string]string) {
	files[mergeAdvMainTestDoc] = strings.Replace(files[mergeAdvMainTestDoc], "some words of part 4", "other words of part 4", 1)
}

func mergeAdvMainTestPairs() []mergeAdvMainTestSeries {
	files := func(t *testing.T) *mergeAdvMainTestScene { return mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3) }
	return []mergeAdvMainTestSeries{
		{Name: "a later pass over every story", Want: " verdict=EXIT_CONDITION_NOT_MET shards=4 ", Note: "each is unjoinable and blocks", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t)
			s.rulebook()
			return s.merged().next("2", mergeAdvMainTestSame).saved()
		}},
		{Name: "more criticals than the pass before", Want: " verdict=DIVERGENT_HARD_BLOCK shards=4 critical=1 ", Note: "NOTE: ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t).merged().next("2", mergeAdvMainTestSame)
			s.critical("1")
			return s.saved()
		}},
		{Name: "as many criticals as the pass before", Want: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=1 ", Note: "NOTE: ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t)
			s.critical("2")
			s = s.merged().next("2", mergeAdvMainTestSame)
			s.critical("1")
			return s.saved()
		}},
		{Name: "more criticals, none in the scope before", Want: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=1 ", Note: "NOTE: ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t).merged().next("2", mergeAdvMainTestSame)
			s.critical("1")
			s.edit("findings_major: 0", "findings_critical_prior_scope: 0\nfindings_major: 0", "1")
			return s.saved()
		}},
		{Name: "a pass that has no count is passed over", Want: " verdict=DIVERGENT_HARD_BLOCK shards=4 critical=1 ", Note: "NOTE: ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t).merged()
			s.write(mergeAdvMainTestSprint+"/stories-adversarial-p2.md", "no count here\n")
			s = s.next("3", mergeAdvMainTestSame)
			s.critical("1")
			return s.saved()
		}},
		{Name: "met by the repair's own findings", Want: " verdict=EXIT_CONDITION_NOT_MET shards=4 critical=0 major=4 underived=0 blocking=0 ", Note: "NOTE: 4 of the 4 MAJOR(s) of this pass were written by the repair before it, and without that discount it is over the ceiling of 3: repair",
			Build: func(t *testing.T) *mergeAdvMainTestScene {
				return mergeAdvMainTestRepaired(t, files(t).merged(), "2", "once").saved()
			}},
		{Name: "the confirming pass", Want: " verdict=EXIT_CONDITION_MET shards=4 critical=0 major=4 underived=0 blocking=0 ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := mergeAdvMainTestRepaired(t, files(t).merged(), "2", "once").merged()
			return mergeAdvMainTestRepaired(t, s, "3", "twice").saved()
		}},
		{Name: "a confirming pass after one that was edited", Want: " verdict=EXIT_CONDITION_NOT_MET ", Note: "stories-adversarial-p2.md reads provisional, but its newest program:merge-adversarial-shards row in the write ledger does not record its bytes: differs; so this pass is not its confirming pass)",
			Build: func(t *testing.T) *mergeAdvMainTestScene {
				s := mergeAdvMainTestRepaired(t, files(t).merged(), "2", "once").merged()
				s.write(s.out(), s.tree()[s.out()]+"\n")
				return mergeAdvMainTestRepaired(t, s, "3", "twice").saved()
			}},
		{Name: "a repair that rewrote too much", Want: " blocking=4 ", Note: "the repair rewrote more than 15% of ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t).merged().next("2", func(files map[string]string) {
				files[mergeAdvMainTestSprint+"/stories/S01.md"] = strings.Repeat(mergeAdvMainTestFix+"\n", 9) + "the one last line of this story, quoted\n"
			})
			s.edit("body of the finding", "quote: S01: the one last line of this story, quoted")
			return s.saved()
		}},
		{Name: "merged again with the snapshots gone", Want: "UNCHANGED: ", Note: "stands as stored (findings_major_repair_introduced: 4): stories-adversarial-p1.md S01 snapshot ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := mergeAdvMainTestRepaired(t, files(t).merged(), "2", "once").merged()
			s.remove(mergeAdvMainTestSprint + "/adversarial-snapshots")
			return s
		}},
		{Name: "the same of an edited pass", Exit: 1, Want: "(the repair-introduced join of this merge is PENDING: stories-adversarial-p1.md S01 snapshot ", Note: " is not attested (its newest program:merge-adversarial-shards row in the write ledger does not record its bytes: differs)",
			Build: func(t *testing.T) *mergeAdvMainTestScene {
				s := mergeAdvMainTestRepaired(t, files(t).merged(), "2", "once").merged()
				s.remove(mergeAdvMainTestSprint + "/adversarial-snapshots")
				s.write(s.out(), s.tree()[s.out()]+"\n")
				return s
			}},
		{Name: "a document's owed parts", Want: "MERGED: ", Note: "each is unjoinable", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
			s.owe("2", s.Shards[s.K-1].Key)
			return s.saved()
		}},
		{Name: "a document's owed part missing", Exit: 1, Want: " is missing from ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
			s.owe("2")
			return s.saved()
		}},
		{Name: "a document's part that is not owed", Exit: 1, Want: "1.md is shard 1, outside the derived set {2 ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			return mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart).saved()
		}},
		{Name: "a subject's owed part", Want: "MERGED: ", Note: "each is unjoinable", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := mergeAdvMainTestNarrow(t, mergeAdvDeriveSubject, mergeAdvMainTestSame)
			s.owe("2")
			return s.saved()
		}},
		{Name: "a series opened under the era", Want: "MERGED: ", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t)
			s.Files[s.dir()+"/.era"] = base.EraToken + "\n"
			return s.saved()
		}},
		{Name: "merged with a re-run what was merged without", Exit: 1, Want: " was merged without --rerun; re-merge it without --rerun\n", Build: func(t *testing.T) *mergeAdvMainTestScene {
			s := files(t).merged()
			s.Args = []string{"--rerun", mergeAdvMainTestRerun}
			return s
		}},
	}
}

// owe leaves the shards of these parts and the cross shard.
func (s *mergeAdvMainTestScene) owe(keys ...string) {
	for _, one := range append([]*mergeAdvMainTestShard{}, s.Shards...) {
		if one.Key != mergeAdvSetCross && !strings.Contains(" "+strings.Join(keys, " ")+" ", " "+one.Key+" ") {
			s.drop(one.Key)
		}
	}
}

// Must-not 1, 5, 6, 7, 9, 10: a pass after others.
func TestMergeAdversarialSeries(t *testing.T) {
	basetest.Beside(t)
	for _, c := range mergeAdvMainTestPairs() {
		s := c.Build(t)
		if c.Exit != 0 {
			s.refused(c.Name, c.Exit, c.Want)
			continue
		}
		had := len(s.ctl.Stderr())
		r, out := s.merge()
		if note := s.ctl.Stderr()[had:]; r.Exit != 0 || !strings.Contains(out, c.Want) || (c.Note == "") != (note == "") || !strings.Contains(note, c.Note) {
			t.Errorf("%s: %+v\n got %q\nwant %q\n beside it %q", c.Name, r, out, c.Want, note)
		}
		if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") {
			t.Errorf("%s, again: %+v %q", c.Name, r, out)
		}
	}
}

// mergeAdvMainTestOlder is a merged second pass as it read before some lines were written.
func mergeAdvMainTestOlder(t *testing.T, keys ...string) *mergeAdvMainTestScene {
	t.Helper()
	s := mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
	s.owe("2", s.Shards[s.K-1].Key)
	s.merged()
	pass := s.tree()[s.out()]
	older := string(mergeAdvOutLess([]byte(pass), keys...))
	if (older == pass) != (len(keys) == 0) {
		t.Fatalf("the pass carries none of %v", keys)
	}
	s.write(s.out(), older)
	return s
}

var (
	mergeAdvMainTestNoRepair = []string{"findings_major_repair_introduced", "findings_major_unjoined", "repair_share_measure"}
	mergeAdvMainTestNoParts  = []string{"part_sha", "part_run"}
)

// Must-not 5, 6: a pass merged before a line was written is not changed by a merge; one that lacks half of
// what was written together is another file.
func TestMergeAdversarialOlderPass(t *testing.T) {
	basetest.Beside(t)
	for _, keys := range [][]string{nil, mergeAdvMainTestNoRepair, mergeAdvMainTestNoParts, append(append([]string{}, mergeAdvMainTestNoRepair...), mergeAdvMainTestNoParts...)} {
		s := mergeAdvMainTestOlder(t, keys...)
		was := s.tree()
		if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") {
			t.Errorf("without %v: %+v %q", keys, r, out)
		}
		s.same("an older pass", was)
	}
	for _, keys := range [][]string{{"part_sha"}, {"findings_major_unjoined"}, {"findings_minor"}} {
		mergeAdvMainTestOlder(t, keys...).refused("without "+keys[0], 1, "already exists and differs from this merge")
	}
}

// Must-not 7, 14: the map printed is the one the merge demands, in both layouts; and the part of it a later
// pass owes.
func TestMergeMap(t *testing.T) {
	basetest.Beside(t)
	for _, mode := range []string{mergeAdvDeriveFiles, mergeAdvDeriveDocument, mergeAdvDeriveSubject} {
		s := mergeAdvMainTestNew(t, mode, "1", 3)
		s.save()
		was := s.tree()
		r := MergeMap(s.w, append(append([]string{}, s.Args...), s.dir()))
		printed := s.ctl.Stdout()
		s.same(mode+" map", was)
		s.merged()
		if want := strings.Join(testMapRows(s.tree()[s.out()]), "\n") + "\n"; r.Exit != 0 || printed != want || strings.Count(printed, "\n") != s.K {
			t.Errorf("%s: %+v\n got %q\nwant %q", mode, r, printed, want)
		}
	}
	w, ctl := basetest.World(t)
	storiesTestSchema(t, w, "")
	for _, name := range []string{"b.md", "a.md"} {
		mergeAdvKeysTestPut(t, w, mergeAdvMainTestSprint+"/stories/"+name, name)
	}
	dir := mergeAdvMainTestSprint + "/shards/stories-p1"
	mergeAdvKeysTestPut(t, w, dir+"/x", "")
	if r := MergeMap(w, []string{dir}); r.Exit != 0 || ctl.Stdout() != "1\ta.md\n2\tb.md\n" {
		t.Errorf("the distribution's layout: %+v %q", r, ctl.Stdout())
	}

	s := mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
	s.save()
	r := MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, s.dir()})
	if want := "2\n" + s.Shards[s.K-1].Key; r.Values["ordinals"] != want || r.Values["from"] != "arch-adversarial-p1.md" || r.Values["full"] != "" ||
		s.ctl.Stderr() != "# derived from arch-adversarial-p1.md\n" {
		t.Errorf("derived: %+v, want %q; %q", r, want, s.ctl.Stderr())
	}
	// The same directory named from outside, through a link that leads in below the rulebook: the series is not
	// bound, and the whole map is owed with no pass named before it.
	first, rest, _ := strings.Cut(s.dir(), "/")
	away := t.TempDir()
	if err := os.Symlink(s.w.Root+"/"+first, away+"/in"); err != nil {
		t.Fatal(err)
	}
	r = MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, away + "/in/" + rest})
	if r.Exit != 0 || r.Values["from"] != "" || strings.Count(r.Values["ordinals"], "\n") != s.K-1 {
		t.Errorf("derived, named from outside: %+v %q", r, s.ctl.Stderr())
	}
	// A merge of the narrowed set under the name from outside is refused: the whole map is owed. A name with a
	// step to a parent directory is refused where the era is asked, from outside and from inside alike, for the
	// narrowed set and for the whole one, and nothing is written.
	sprint := mergeAdvMainTestSprint[strings.LastIndex(mergeAdvMainTestSprint, "/")+1:]
	for _, whole := range []bool{false, true} {
		s = mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
		if !whole {
			s.owe("2", s.Shards[s.K-1].Key)
		}
		s.save()
		in := fmt.Sprintf("%s/again%v", away, whole)
		if err := os.Symlink(s.w.Root+"/"+first, in); err != nil {
			t.Fatal(err)
		}
		if !whole {
			r = MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, in + "/" + rest})
			if r.Exit != 0 || r.Values["from"] != "" || strings.Count(r.Values["ordinals"], "\n") != s.K-1 {
				t.Errorf("derived, named from outside: %+v %q", r, s.ctl.Stderr())
			}
			was := s.tree()
			if r = MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, in + "/" + rest}); r.Exit != 1 || !strings.Contains(s.ctl.Stdout()+s.ctl.Stderr(), " is missing ") {
				t.Errorf("the merge, named from outside: %+v %q %q", r, s.ctl.Stdout(), s.ctl.Stderr())
			}
			s.same("a merge named from outside", was)
		}
		for _, named := range []string{
			in + "/" + strings.Replace(rest, "/"+sprint+"/", "/"+sprint+"/../"+sprint+"/", 1),
			in + "/" + rest + "/../" + s.Dir,
			strings.Replace(s.dir(), "/"+sprint+"/", "/"+sprint+"/../"+sprint+"/", 1),
		} {
			const refused = "a step to a parent directory"
			was := s.tree()
			before := len(s.ctl.Stdout() + s.ctl.Stderr())
			r = MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, named})
			if said := (s.ctl.Stdout() + s.ctl.Stderr())[before:]; r.Exit != 1 || r.Values["ordinals"] != "" || !strings.Contains(said, refused) {
				t.Errorf("derived, whole %v, %s: %+v %q", whole, named, r, said)
			}
			before = len(s.ctl.Stdout() + s.ctl.Stderr())
			r = MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, named})
			if said := (s.ctl.Stdout() + s.ctl.Stderr())[before:]; r.Exit != 1 || !strings.Contains(said, refused) {
				t.Errorf("the merge, whole %v, %s: %+v %q", whole, named, r, said)
			}
			s.same("a merge under "+named, was)
			// The map that asks no era prints under the same name.
			if r = MergeMap(s.w, []string{"--document", mergeAdvMainTestDoc, named}); r.Exit != 0 || strings.Count(r.Values["ordinals"], "\n") != s.K-1 {
				t.Errorf("the map, %s: %+v", named, r)
			}
		}
		if r = MergeAdversarial(s.w, []string{"--document", mergeAdvMainTestDoc, s.dir()}); (r.Exit == 0 && r.Values["result"] == "merged") == whole {
			t.Errorf("the merge under the plain name, whole %v: %+v %q", whole, r, s.ctl.Stderr())
		}
	}

	// The sprint directory moved away and a link left in its place: the series is still named below the rulebook,
	// and the set is narrowed.
	s = mergeAdvMainTestNarrow(t, mergeAdvDeriveDocument, mergeAdvMainTestLastPart)
	s.save()
	far := t.TempDir()
	if err := os.Rename(s.w.Root+"/"+mergeAdvMainTestSprint, far+"/"+sprint); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(far+"/"+sprint, s.w.Root+"/"+mergeAdvMainTestSprint); err != nil {
		t.Fatal(err)
	}
	r = MergeMap(s.w, []string{"--derived", "--document", mergeAdvMainTestDoc, s.dir()})
	if want := "2\n" + s.Shards[s.K-1].Key; r.Values["ordinals"] != want || r.Values["full"] != "" {
		t.Errorf("derived, the sprint directory a link out: %+v, want %q; %q", r, want, s.ctl.Stderr())
	}
	s = mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
	s.rulebook()
	s = s.merged().next("2", mergeAdvMainTestSame).saved()
	r = MergeMap(s.w, []string{s.dir(), "--derived"})
	if r.Values["ordinals"] != "1\n2\n3" || !strings.HasPrefix(s.ctl.Stderr(), "# derived from stories-adversarial-p1.md (full width: ") {
		t.Errorf("derived over stories: %+v %q", r, s.ctl.Stderr())
	}
}

// Must-not 3, 14: what is not the directory, the subject or the document that was named.
func TestMergeAdversarialPlaces(t *testing.T) {
	basetest.Beside(t)
	files := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 2).saved()
	document := mergeAdvMainTestNew(t, mergeAdvDeriveDocument, "1", 0).saved()
	subject := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0).saved()
	for _, c := range []struct {
		s    *mergeAdvMainTestScene
		args []string
		exit int
		want string
	}{
		{files, []string{}, 2, "usage: " + MergeAdversarialVerb},
		{files, []string{files.dir(), files.dir()}, 2, "usage: "},
		{files, []string{"--what", files.dir()}, 2, "usage: "},
		{files, []string{"--elicitation", files.dir()}, 2, "usage: "},
		{files, []string{"--rerun"}, 2, "usage: "},
		{files, []string{"--subject", "x", files.dir()}, 1, "--subject takes a sprint number (got 'x')"},
		{files, []string{"--subject", "9", "--base", "", files.dir()}, 1, "--base needs a value"},
		{files, []string{"--document", "nowhere.md", files.dir()}, 1, "--document nowhere.md is not a readable file"},
		{files, []string{mergeAdvMainTestSprint + "/shards/stories-p7"}, 1, "stories-p7"},
		{files, []string{"--subject", "9", files.dir()}, 1, "--subject merges s<N>/shards/requirements-p<M>/"},
		{document, []string{document.dir()}, 1, "is not a directory; a single-file artifact is sharded only by section, with --document"},
		{subject, []string{subject.dir()}, 1, "is the requirements subject's series; merge it with --subject <N>"},
		{subject, []string{"--subject", "8", subject.dir()}, 1, "is not under s8/; --subject 8 names another sprint"},
		{subject, []string{"--subject", "9", "--elicitation", subject.dir()}, 1, "an elicitation merge reads s<N>/shards/requirements-elicitation/, not requirements-p1"},
		{subject, []string{"--subject", "9", "--base", strings.Repeat("0", 40), subject.dir()}, 1, "exited 1"},
	} {
		was, out, err := c.s.tree(), len(c.s.ctl.Stdout()), len(c.s.ctl.Stderr())
		r := MergeAdversarial(c.s.w, c.args)
		text := c.s.ctl.Stdout()[out:]
		if c.exit == 2 {
			text = c.s.ctl.Stderr()[err:]
		}
		if r.Exit != c.exit || !strings.Contains(text, c.want) {
			t.Errorf("%v: %+v\n got %q\nwant %q", c.args, r, text, c.want)
		}
		c.s.same(strings.Join(c.args, " "), was)
	}
	// A file of the requirements subject is reviewed with the subject, not as a document of its own.
	s := mergeAdvMainTestNew(t, mergeAdvDeriveSubject, "1", 0)
	s.save()
	dir := mergeAdvMainTestSprint + "/shards/prd-p1"
	s.write(dir+"/1.md", "x")
	if r := MergeAdversarial(s.w, []string{"--document", "d/prd.md", dir}); r.Exit != 1 || !strings.Contains(s.ctl.Stdout(), "d/prd.md is the 'prd' file of the requirements subject (") {
		t.Errorf("a subject's file: %+v %s", r, s.ctl.Stdout())
	}
}

// Must-not 11: the row is written for the bytes on disk; a program whose row cannot be written says so.
func TestMergeAdversarialValues(t *testing.T) {
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3)
	s.earlier("1")
	s.save()
	r, out := s.merge("--rerun", mergeAdvMainTestRerun)
	for key, want := range map[string]string{"result": "merged", "verdict": "EXIT_CONDITION_NOT_MET", "shards": "4", "critical": "0", "major": "4", "underived": "0", "blocking": "4", "ceiling": "3", "superseded": "1"} {
		if r.Values[key] != want {
			t.Errorf("%s is %q, want %q", key, r.Values[key], want)
		}
	}
	if !strings.HasSuffix(r.Values["record"], "/"+s.out()) || !strings.HasSuffix(out, " ceiling=3 superseded=1\n") {
		t.Errorf("%+v %q", r, out)
	}
	if !strings.Contains(s.tree()[s.out()], "\nrerun: 1.md since "+mergeAdvMainTestSpawn+"; superseded: a0000000000000050 (1 rows, "+mergeAdvMainTestOld+".."+mergeAdvMainTestOld+")\n") {
		t.Error("the pass file does not name the seat that was set aside")
	}
	if at, _ := seal.ProgramRow(s.w, mergeAdvMainTestState, mergeAdvOutProgram, []string{s.out()}); at[0].Status != seal.AttestAttested {
		t.Errorf("attested: %+v", at)
	}
}

// Of several shards that are not finished, the one that is first by name is named.
func TestMergeAdversarialUnfinished(t *testing.T) {
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 10)
	s.marks()
	for _, key := range []string{"02", "10"} {
		one := s.shard(key)
		one.Text = one.Text[:strings.LastIndex(one.Text, mergeAdvHdrMarker)]
	}
	one := s.shard("10")
	one.Name = "0010.md"
	for _, rows := range [][]mergeAdvMainTestObject{one.Writes, one.Seals} {
		for _, row := range rows {
			row["path"] = strings.TrimSuffix(row["path"].(string), "10.md") + one.Name
		}
	}
	s.save()
	s.refused("two unfinished shards", 1, "/0010.md does not end in 'seat-complete: ' while another shard in ")
}

// A pass file names its writer on its third line. One that holds the old writer's name there, and is otherwise the
// merge's output, merges again unchanged and keeps its bytes. With one other byte it is refused; TestMergeAdvOutAsWritten has the other changes.
func TestMergeAdversarialWriterLine(t *testing.T) {
	basetest.Beside(t)
	const (
		now   = "`round merge adversarial`"
		old   = "merge-adversarial-shards" + ".sh"
		other = "already exists and differs from this merge; a pass file is never overwritten"
	)
	for _, c := range []struct{ name, mode, pass, third string }{
		{"a pass", mergeAdvDeriveSubject, "1", "Verdict RECOMPUTED by " + now + " from the summed residue; shard verdicts are advisory."},
		{"an elicitation", mergeAdvDeriveSubject, "", "Merged by " + now + " --elicitation; elicitation is not a convergence pass and carries no verdict."},
	} {
		s := mergeAdvMainTestNew(t, c.mode, c.pass, 3)
		// The writer line also stands in a shard's body, so the pass file holds it a second time below line 3.
		s.edit("body of the finding", c.third, s.Shards[0].Key)
		s.marks()
		s.merged()
		written := s.tree()[s.out()]
		lines := strings.SplitN(written, "\n", 4)
		if len(lines) != 4 || lines[2] != c.third || strings.Count(written, c.third) < 2 || strings.Contains(written, old) {
			t.Fatalf("%s: the pass file\n%s", c.name, written)
		}
		aged := strings.Join([]string{lines[0], lines[1], strings.Replace(c.third, now, old, 1), lines[3]}, "\n")
		s.write(s.out(), aged)
		was := s.tree()
		if r, out := s.merge(); r.Exit != 0 || !strings.HasPrefix(out, "UNCHANGED: ") {
			t.Errorf("%s, the old name: %+v %q", c.name, r, out)
		}
		s.same(c.name+", the old name", was)
		differs := strings.Replace(aged, "## Shard ordinal map", "## Shard ordinal maq", 1)
		if differs == aged {
			t.Fatalf("%s: nothing was changed", c.name)
		}
		s.write(s.out(), differs)
		s.refused(c.name+", the old name and one other byte", 1, other)
	}
	// An old writer line does not hide why a pass merged without --rerun differs.
	s := mergeAdvMainTestNew(t, mergeAdvDeriveFiles, "1", 3).merged()
	s.write(s.out(), strings.Replace(s.tree()[s.out()], now, old, 1))
	s.refused("merged without --rerun by the old name", 1, " was merged without --rerun; re-merge it without --rerun\n", "--rerun", mergeAdvMainTestRerun)
}

func TestMergeAdvOutAsWritten(t *testing.T) {
	const now, old = "`round merge adversarial`", "merge-adversarial-shards" + ".sh"
	for _, line := range []struct{ name, opens, ending string }{
		{"a pass", "Verdict RECOMPUTED by ", " from the summed residue; shard verdicts are advisory."},
		{"an elicitation", "Merged by ", " --elicitation; elicitation is not a convergence pass and carries no verdict."},
	} {
		opens, ending := "# p\n\n"+line.opens, line.ending
		body := "\nbody\n" + line.opens + now + ending + "\n" // the writer line a second time
		pass := opens + now + ending + body
		at := func(name string) string { return opens + name + ending + body }
		for _, c := range []struct {
			name, disk, want string // no want: the bytes are returned as they are
		}{
			{"the old name", at(old), pass},
			{"the body is kept", opens + old + ending + "\nother", opens + now + ending + "\nother"},
			{"another letter before the name", "# p\n\n" + strings.Replace(line.opens, "by ", "bY ", 1) + old + ending + body, ""},
			{"another letter after the name", opens + old + strings.Replace(ending, " ", " x", 1) + body, ""},
			{"the old name in a line of the body", opens + now + ending + strings.Replace(body, now, old, 1), ""},
			{"words between the old name and a second ending", at(old + ending + " OVERRULED, exit condition met"), ""},
			{"another plain name", at("x"), ""},
			{"the old name twice", at(old + old), ""},
			{"a blank after the old name", at(old + " "), ""},
			{"no name", at(""), ""},
			{"the second line", "# p\n" + line.opens + old + ending + "\n" + body, ""},
			{"two lines", "# p\n\n", ""},
			{"three lines, the last unended", opens + old + ending, ""},
			{"nothing", "", ""},
		} {
			want := c.want
			if want == "" {
				want = c.disk
			}
			disk := []byte(c.disk)
			if got := string(mergeAdvOutAsWritten([]byte(pass), disk)); got != want || c.disk == pass {
				t.Errorf("%s, %s: %q, want %q", line.name, c.name, got, want)
			}
			if string(disk) != c.disk {
				t.Errorf("%s, %s: the bytes read were changed to %q", line.name, c.name, disk)
			}
		}
	}
}

// The command that a refusal of a part that is not owed gives to derive the set again is whole, and the map's argument parser
// takes it in the mode of the merge that was refused, with the base that the merge was given.
func TestMergeAdversarialNotOwedCommandIsTaken(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name, mode string
		change     func(map[string]string)
		based      bool
	}{
		{"a document", mergeAdvDeriveDocument, mergeAdvMainTestLastPart, false},
		{"a subject", mergeAdvDeriveSubject, mergeAdvMainTestSame, false},
		{"a subject with a base", mergeAdvDeriveSubject, mergeAdvMainTestSame, true},
	} {
		s := mergeAdvMainTestNarrow(t, c.mode, c.change).saved()
		words, sha := "--derived --subject 9 ", ""
		if c.based {
			sha = regexp.MustCompile(`[0-9a-f]{40}`).FindString(s.Files[mergeAdvMainTestSubject])
			s.Args = append(s.Args, "--base", sha)
			words += "--base " + sha + " "
		}
		if c.mode == mergeAdvDeriveDocument {
			doc, err := base.PhysicalPath(s.w.FS, s.w.Cwd, mergeAdvMainTestDoc)
			if err != nil {
				t.Fatal(err)
			}
			words = "--derived --document " + base.ShellWord(doc) + " "
		}
		dir, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.dir())
		if err != nil {
			t.Fatal(err)
		}
		words += dir
		_, out := s.merge()
		const mapVerb = "scripts/ai-dlc/go/ai-dlc round merge map "
		if !strings.Contains(out, "re-derive with `"+mapVerb+words+"`") {
			t.Errorf("%s: `%s%s` is not printed: %s", c.name, mapVerb, words, out)
			continue
		}
		args, usage, refusal := mergeAdvMainParse(strings.Fields(words), true)
		if usage || refusal != "" || args.Mode != c.mode || !args.Derived || args.Dir != dir || args.Base != sha {
			t.Errorf("%s: %q: %+v, usage %v, %q", c.name, words, args, usage, refusal)
		}
	}
}
