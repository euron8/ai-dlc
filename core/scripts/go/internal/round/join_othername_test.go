package round

import (
	"os"
	"slices"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// joinOtherName is the path p with its last letter in the other case, where the disk opens the same file by it.
func joinOtherName(t *testing.T, p string) string {
	t.Helper()
	at := strings.LastIndexFunc(p, func(r rune) bool { return strings.ToUpper(string(r)) != strings.ToLower(string(r)) })
	other := p[:at] + strings.ToUpper(p[at:at+1]) + p[at+1:]
	if other == p {
		other = p[:at] + strings.ToLower(p[at:at+1]) + p[at+1:]
	}
	a, err := os.Stat(p)
	if err != nil {
		t.Fatal(err)
	}
	if b, err := os.Stat(other); err != nil || !os.SameFile(a, b) {
		t.Skipf("this disk does not open %s by the name %s", p, other)
	}
	return other
}

// The round's repair directory and its document are taken by the names they are asked for by.
func TestJoinDocumentOtherName(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		label, says string
		spell       func(s *joinDocTestScene) (doc, dir string)
	}{
		{"as split", "", func(s *joinDocTestScene) (string, string) { return s.doc, s.dir }},
		{"the document", " is not the document ", func(s *joinDocTestScene) (string, string) { return joinOtherName(t, s.doc), s.dir }},
		{"the shards directory", " is not ", func(s *joinDocTestScene) (string, string) {
			at := joinPathDir(s.dir)
			return s.doc, joinOtherName(t, at) + s.dir[len(at):]
		}},
	} {
		s := joinDocTestNew(t)
		s.shifted()
		doc, dir := c.spell(s)
		res, _, errs := s.run("--document", doc, dir, "--since", s.one[0], "--until", s.one[1])
		if want := min(len(c.says), 1); res.Exit != want || !strings.Contains(errs, c.says) || s.there(s.record()) != (want == 0) {
			t.Errorf("%s: exit %d, record %v\n%s", c.label, res.Exit, s.there(s.record()), errs)
		}
	}
}

// Where a cited path or a source is held to the state directory's own path, that path has the names the caller asked
// for, less its links.
func TestJoinStateOtherName(t *testing.T) {
	w, _ := basetest.World(t)
	if err := w.FS.Mkdir(record.OutputDir(w), 0o755); err != nil {
		t.Fatal(err)
	}
	_, stored, err := base.PhysicalPathAsked(w.FS, w.Cwd, w.Root)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.Root+"/proj", 0o755); err != nil {
		t.Fatal(err)
	}
	stored += "/proj"
	if err := os.Mkdir(stored+"/"+record.OutputName, 0o755); err != nil {
		t.Fatal(err)
	}
	other := joinOtherName(t, stored)
	w.Root, w.Cwd = other, other
	tree := joinTreeOf(w, "")
	if tree.Err != nil || tree.ParentPhysical != other+"/" {
		t.Errorf("the tree: %q %v", tree.ParentPhysical, tree.Err)
	}
	token := stored + "/" + record.OutputName + "/x.md"
	if got := joinCiteLedger(tree.Place(), token); got != token {
		t.Errorf("a cite by the stored name: %q", got)
	}
	if got := joinCiteLedger(tree.Place(), other+"/"+record.OutputName+"/x.md"); got != record.OutputName+"/x.md" {
		t.Errorf("a cite by the name asked for: %q", got)
	}
	link := w.Root + "/link"
	for _, c := range []struct{ to, rel string }{{other, record.OutputName}, {stored, ""}} {
		if err := os.Symlink(c.to, link); err != nil {
			t.Fatal(err)
		}
		spell, _, err := joinWrSpellings(w, "/."+link+"/"+record.OutputName)
		if err != nil || spell.Rel != c.rel {
			t.Errorf("through a link to %s: %q %v, want %q", c.to, spell.Rel, err, c.rel)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
	name, err := joinWlNamer(w)
	if err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{stored, other} {
		if got := name(root + "/a.md"); got != "a.md" {
			t.Errorf("a file of the worklist under %s: %q", root, got)
		}
	}
}

// A part named through a `..` step is judged by its names only where they lead to its directory by those names.
func TestJoinPartOtherName(t *testing.T) {
	w, _ := basetest.World(t)
	at := w.Root + "/_x/planning-artifacts/s7/shards/stories-repair-p1"
	joinPartTestPut(t, w, at+"/1.md", joinPartTestGood)
	if err := w.FS.Mkdir(at+"/sub", 0o755); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		to    string
		fault bool
	}{{at + "/sub", false}, {joinOtherName(t, at) + "/sub", true}} {
		link := at + "/link"
		if err := os.Symlink(c.to, link); err != nil {
			t.Fatal(err)
		}
		got := JoinCheckPart(w, link+"/../1.md", []byte(joinPartTestGood))
		if strings.Contains(got.Fault, "crosses a link") != c.fault {
			t.Errorf("through %s: %q", c.to, got.Fault)
		}
		if err := os.Remove(link); err != nil {
			t.Fatal(err)
		}
	}
}

// The spec's repository and the seats' are the project's by whatever name the project is asked for: what holds the
// round to more is not lost to a name.
func TestJoinRepositoryOtherName(t *testing.T) {
	basetest.Beside(t)
	s := joinAskTestSeats(t)
	w := s.w
	w.Root = joinOtherName(t, s.w.Root+"/"+record.OutputName)
	if mine, fault := joinSpecTop(w, w.Root); mine || fault != "" {
		t.Errorf("control, a directory under the top: %v %s", mine, fault)
	}
	w = s.w
	w.Root = joinOtherName(t, s.w.Root)

	if mine, fault := joinSpecTop(w, s.w.Root); !mine || fault != "" {
		t.Errorf("the top by another name: %v %s", mine, fault)
	}
	run := s.w.Run
	w.Run = func(c base.Cmd) base.Out {
		if slices.Contains(c.Argv, "status") {
			return base.Out{Exit: 128, Stderr: []byte("fatal: no\n")}
		}
		return run(c)
	}
	if got := JoinSeatRound(w, "p", 7, record.OutputDir(w)); got.Fault == "" {
		t.Errorf("seats inside by another name: %+v", got)
	}
}

// A lane round and a subject round with the project asked for by another name than the splitter recorded: the record
// names each file from the project root.
func TestJoinRootOtherName(t *testing.T) {
	basetest.Beside(t)
	s := joinDocTestNew(t)
	s.keep()
	s.edit("a3", "2", 500, "who may call the program", "who must call the program")
	s.part(s.lane, "1", "2", "")
	s.w.Root = joinOtherName(t, s.w.Root)
	res, _, errs := s.laneJoin(s.sectionsRel())
	if res.Exit != 0 || !strings.Contains(s.read(s.laneRecord()), "\n- artifact: "+s.slotRel+"/prd.md\n") {
		t.Errorf("a lane round: exit %d\n%s", res.Exit, errs)
	}

	s = joinDocTestNew(t)
	s.shifted()
	root := s.w.Root
	s.w.Root = joinOtherName(t, root)
	res, out, errs := s.run("--document", s.doc, s.w.Root+s.dir[len(root):], "--since", s.one[0], "--until", s.one[1])
	if res.Exit != 0 || !strings.Contains(s.read(s.record()), "\n- artifact: "+s.slotRel+"/prd.md\n") || !strings.Contains(out, "LANE: 1 files: "+s.slotRel+"/prd.md parts: ") {
		t.Errorf("a document by its stored name: exit %d\n%s\n%s", res.Exit, out, errs)
	}

	u := joinSubjTestNew(t, joinSubjTestSetup{})
	u.repaired("")
	rec := u.rec()
	u.w.Root = joinOtherName(t, u.w.Root)
	res, _, errs = u.join()
	data, err := u.w.FS.ReadFile(rec)
	if res.Exit != 0 || err != nil || !strings.Contains(string(data), "\n- artifact: "+record.OutputName+"/planning-artifacts/s7/"+joinSubjectManifest+"\n") ||
		strings.Contains(string(data), "- artifact: /") {
		t.Errorf("a subject round: exit %d %v\n%s\n%s", res.Exit, err, errs, data)
	}
}

// A state directory that is a link out of the project, its target spelled otherwise than it is stored: a file under
// either spelling is named as the write ledger names it.
func TestJoinLedgerNameOtherName(t *testing.T) {
	r := &joinRound{rootPhysical: "/p", rootStored: "/p", statePhysical: "/x/OUT", stateStored: "/x/out"}
	r.tree.Name = "state"
	for in, want := range map[string]string{"/x/OUT/a.md": "state/a.md", "/x/out/a.md": "state/a.md", "/x/outer/a.md": "/x/outer/a.md", "/p/b.md": "b.md"} {
		if got := r.ledgerRel(in); got != want {
			t.Errorf("%s: %s, want %s", in, got, want)
		}
	}
}

// A record, a repair directory or a part named otherwise than its directory holds it is refused: what each check does
// is read off that name.
func TestJoinNameAsHeld(t *testing.T) {
	s := joinTestNew(t)
	rec := s.slot + "/stories-repair-p1.md"
	joinPartTestPut(t, s.w, rec, joinPartTestGood)
	other := joinOtherName(t, rec[:len(rec)-len(".md")]+".md")
	for _, at := range []string{rec, other} {
		for _, args := range [][]string{{at}, {"--sprint", "7", at}} {
			_, _, errs := joinOddRun(s.w, func(w base.World) base.Result {
				if len(args) == 1 {
					return JoinRecordEscalations(w, args)
				}
				return JoinRecordSources(w, args)
			})
			if strings.Contains(errs, "is not named as its directory holds it") != (at == other) {
				t.Errorf("%s: %s", at, errs)
			}
		}
	}

	s = joinTestNew(t)
	party := s.slot + "/shards/x-party-repair-p1"
	joinPartTestPut(t, s.w, party+"/1.md", joinPartTestGood)
	upper := s.slot + "/shards/x-PARTY-repair-p1"
	joinOtherName(t, party) // skips where a name opens by its stored name alone
	const says = "is not named as its directory holds it"
	// The directory itself, then a link to it whose text spells its target by the stored name and by another.
	for _, text := range []string{"", "real", "REAL"} {
		if text == "real" {
			if err := os.Rename(party, s.slot+"/shards/real"); err != nil {
				t.Fatal(err)
			}
		}
		if text != "" {
			os.Remove(party)
			if err := os.Symlink(text, party); err != nil {
				t.Fatal(err)
			}
		}
		for _, dir := range []string{party, upper} {
			got := JoinCheckPart(s.w, dir+"/1.md", []byte(joinPartTestGood))
			if strings.Contains(strings.Join(got.Refusals, "\n"), says) != (dir == upper) || strings.Contains(got.Fault, "named") {
				t.Errorf("link text %q, %s: %q %q", text, dir, got.Refusals, got.Fault)
			}
		}
		if got := JoinCheckPart(s.w, party+"/1.MD", []byte(joinPartTestGood)); len(got.Refusals) != 1 || got.Fault != "" {
			t.Errorf("link text %q, a part: %q %q", text, got.Refusals, got.Fault)
		}
		for artifact, want := range map[string]bool{"x-party": false, "x-PARTY": true} {
			res, _, errs := joinOddRun(s.w, func(w base.World) base.Result {
				return Join(w, append(append([]string{}, s.args...), "--artifact", artifact))
			})
			if strings.Contains(errs, says) != want || res.Exit == 0 {
				t.Errorf("link text %q, --artifact %s: exit %d %s", text, artifact, res.Exit, errs)
			}
		}
	}

	// A record that is a link, by its own name and by another.
	joinPartTestPut(t, s.w, s.slot+"/kept.md", joinPartTestGood)
	for _, text := range []string{"kept.md", "KEPT.md"} {
		at := s.slot + "/y-repair-p1.md"
		os.Remove(at)
		if err := os.Symlink(text, at); err != nil {
			t.Fatal(err)
		}
		for name, want := range map[string]bool{"y-repair-p1.md": false, "Y-repair-p1.md": true} {
			_, _, errs := joinOddRun(s.w, func(w base.World) base.Result {
				return JoinRecordEscalations(w, []string{s.slot + "/" + name})
			})
			if strings.Contains(errs, says) != want {
				t.Errorf("link text %q, %s: %s", text, name, errs)
			}
		}
	}
}
