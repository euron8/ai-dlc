package round

import (
	"os"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
)

// Each thing that a record needs to be judged by the file, taken away once: the record is inside, and without that one thing it is not.
func TestConvInside(t *testing.T) {
	basetest.Beside(t)
	one, was, two := convFormSha("7-1-a", convFormOne), convFormSha("", convFormWas), convFormSha("7-2-b", convFormTwo)
	type world struct {
		kind, first, stop, before, after, next string // the shas of p1, p2, the record and p3
		art1, art2, artRec, art3               string // the artifact: of each, below the stories directory; "-" for none
		declares                               bool
		last                                   string // the verdict of p3; "" for no p3
		more                                   []string
		lost, gone                             string
		noSchema                               bool
	}
	whole := func() world {
		return world{kind: "REVERT_REPAIR", first: one, stop: was, before: was, after: convFormSha("", convFormOne), next: convFormSha("", convFormOne),
			art1: "7-1-a.md", art2: "7-1-a.md", artRec: "7-1-a.md", art3: "7-1-a.md", declares: true, last: convVerdictNotMet}
	}
	under := func(w *world) { // every value a list, every artifact: the directory of the stories
		w.stop, w.before, w.after, w.next = convFormSha("7-1-a", convFormWas), convFormSha("7-1-a", convFormWas), one, one
		w.art1, w.art2, w.artRec, w.art3 = "", "", "", ""
	}
	for _, c := range []struct {
		name string
		edit func(w *world)
		in   bool
	}{
		{"everything known", func(w *world) {}, true},
		{"the last pass met its exit", func(w *world) { w.last = convVerdictMet }, false},
		{"for the last pass, which met its exit", func(w *world) { w.last = "" }, true},
		{"the after sha empty", func(w *world) { w.after = "" }, false},
		{"the after sha to come", func(w *world) { w.after = "PENDING" }, false},
		{"the count empty", func(w *world) { w.more = []string{"artifact_bytes_after:"} }, false},
		{"the count to come", func(w *world) { w.more = []string{"artifact_bytes_after: PENDING"} }, false},
		{"the count to come, with a number beside the word", func(w *world) { w.more = []string{"artifact_bytes_after: PENDING, some 800"} }, false},
		{"a word of the after value that is no sha", func(w *world) { w.after += " 7-1-a.md" }, false},
		{"a word of the resolved pass that is no sha", func(w *world) { w.stop += " x" }, false},
		{"a word of the declaring pass that is no sha", func(w *world) { w.next += " x" }, false},
		{"the same word, and it declares nothing", func(w *world) { w.next += " x"; w.declares = false }, true},
		{"a word of the earlier pass that is no sha", func(w *world) { w.first += " x" }, false},
		{"the same word beside other bytes", func(w *world) { w.first = two + " x" }, true},
		{"the same word, and the record is a change", func(w *world) { w.first += " x"; w.kind = "CHANGE_APPROACH" }, true},
		{"no artifact: in the record", func(w *world) { w.artRec = "-" }, false},
		{"no artifact: in the resolved pass", func(w *world) { w.art2 = "-" }, false},
		{"no artifact: in the declaring pass", func(w *world) { w.art3 = "-" }, false},
		{"no artifact: in the earlier pass, which lists the story", func(w *world) { w.art1 = "-" }, true},
		{"the artifact: of the record nowhere", func(w *world) { w.artRec = "7-9-gone.md" }, false},
		{"a story that is gone", func(w *world) { w.stop = convFormSha("7-1-a", convFormWas) + " " + two; w.gone = "7-2-b.md" }, false},
		{"the same story there", func(w *world) { w.stop = convFormSha("7-1-a", convFormWas) + " " + two }, true},
		{"a stem that is a path to nothing", func(w *world) { w.stop = convFormSha("x/7-1-a", convFormWas) }, false},
		{"a path that cannot be resolved", func(w *world) { w.lost = "7-1-a.md" }, false},
		{"lists under the directory", under, true},
		{"lists under the directory, a path that cannot be resolved", func(w *world) { under(w); w.lost = "7-1-a.md" }, false},
		{"lists under the directory, the stories directory not known", func(w *world) { under(w); w.noSchema = true }, false},
		{"the stories directory not known, and a list", func(w *world) { w.noSchema = true }, false},
		{"the stories directory not known, and no list", func(w *world) { w.noSchema, w.first = true, convFormSha("", convFormOne) }, true},
	} {
		w := whole()
		c.edit(&w)
		s, rel, at := convFormScene(t)
		for name, text := range map[string]string{"7-1-a.md": convFormOne, "7-2-b.md": convFormTwo} {
			if name != w.gone {
				s.put(at(name), text)
			}
		}
		if w.noSchema {
			schema, _ := base.InLayout(s.w.Layout, "core/schemas/sprint-status.json")
			if err := os.Remove(s.w.Root + "/" + schema); err != nil {
				t.Fatal(err)
			}
		}
		lines := func(art, sha string, more ...string) []string {
			if art != "-" {
				more = append(more, "artifact: "+rel+"/"+art)
			}
			return append(more, "artifact_sha: "+sha)
		}
		s.pass(1, convVerdictNotMet, 2, 0, "", lines(w.art1, w.first)...)
		verdict := convVerdictDivergent
		if w.last == "" {
			verdict = convVerdictMet
		}
		s.pass(2, verdict, 2, 0, "", lines(w.art2, w.stop)...)
		if w.last != "" {
			p3 := lines(w.art3, w.next)
			if w.declares {
				p3 = append(p3, "resolves_divergence: x-resolution-p2.md")
			}
			s.pass(3, w.last, 0, 0, "", p3...)
		}
		rec := append([]string{"artifact_sha_before: " + w.before, "artifact_sha_after: " + w.after}, w.more...)
		if w.artRec != "-" {
			rec = append(rec, "artifact: "+rel+"/"+w.artRec)
		}
		s.rec(w.kind, 2, "a", "b", rec...)
		if w.lost != "" {
			s.w.FS = convUnreadFS{s.w.FS, "lstat " + at(w.lost), map[string]bool{}}
		}
		r := convTestOpen(t, s.w, convModeState, s.args()...)
		file, err := r.convRecordRead(s.recAt(2))
		if err != nil {
			t.Fatal(err)
		}
		if _, in := r.convInside(s.recAt(2), convRecordFactsOf(file.Data), 1); in != c.in {
			t.Errorf("%s: inside %v, want %v", c.name, in, c.in)
		}
	}
}

// The file that a word names: one that is there, by the artifact: beside it alone.
func TestConvFileOf(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(at("7-2-b.md"), convFormTwo)
	s.put(s.w.Root+"/docs/spec.md", "# spec\n")
	s.put(s.w.Root+"/docs/7-1-a.md", "# another file of that name\n")
	s.put(s.w.Root+"/plan/SPEC.md", "# spec\n")
	s.put(s.dir+"/"+convJ2Manifest, "file: SPEC plan/SPEC.md\nfile: PRD plan/PRD.md\n")
	if err := os.Symlink(at("7-1-a.md"), s.w.Root+"/linked.md"); err != nil {
		t.Fatal(err)
	}
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	r := convTestOpen(t, s.w, convModeState, s.args()...)
	real := func(p string) string {
		got, err := base.PhysicalPath(s.w.FS, s.w.Cwd, p)
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	for _, c := range []struct{ art, stem, want string }{
		{rel + "/7-1-a.md", "-", at("7-1-a.md")},
		{"linked.md", "-", at("7-1-a.md")},
		{rel + "/7-1-a.md", "7-1-a", at("7-1-a.md")},
		{rel + "/7-1-a.md", "7-2-b.md", at("7-2-b.md")},
		{rel, "7-2-b", at("7-2-b.md")},
		{"docs", "spec", s.w.Root + "/docs/spec.md"},
		{"docs", "7-1-a", ""}, // one in docs and a story: two files
		{"docs/spec.md", "spec", ""},
		{rel + "/7-1-a.md", "7-9-gone", ""},
		{rel + "/7-9-gone.md", "-", ""},
		{rel + "/7-1-a.md", "x/7-1-a", ""},
		{"", "-", ""},
		{"", "7-1-a", at("7-1-a.md")},
		{s.dir + "/" + convJ2Manifest, "SPEC", s.w.Root + "/plan/SPEC.md"},
		{s.dir + "/" + convJ2Manifest, "PRD", ""},
		{s.dir + "/" + convJ2Manifest, "7-1-a", ""},
	} {
		want := ""
		if c.want != "" {
			want = real(c.want)
		}
		if got, ok := r.convFileOf(r.passes[0], c.art, c.stem); got != want || ok != (want != "") {
			t.Errorf("%q under %q: %q %v, want %q", c.stem, c.art, got, ok, want)
		}
	}
}

// What two known values say, and which pass a revert goes back to.
func TestConvSame(t *testing.T) {
	a, b := convSceneSha("a"), convSceneSha("b")
	value := func(words ...string) convKnown { // file, sha, file, sha
		v := convKnown{}
		for i := 0; i < len(words); i += 2 {
			if v[words[i]] == nil {
				v[words[i]] = map[string]bool{}
			}
			v[words[i]][words[i+1]] = true
		}
		return v
	}
	for _, c := range []struct {
		name string
		a, b convKnown
		want bool
	}{
		{"one file, one sha", value("x", a), value("x", a), true},
		{"two files in another order", value("x", a, "y", b), value("y", b, "x", a), true},
		{"another sha", value("x", a), value("x", b), false},
		{"another file", value("x", a), value("y", a), false},
		{"one file more", value("x", a, "y", b), value("x", a), false},
		{"one sha more", value("x", a, "x", b), value("x", a), false},
	} {
		if convSame(c.a, c.b) != c.want || convSame(c.b, c.a) != c.want {
			t.Errorf("%s: want %v", c.name, c.want)
		}
	}
	in := convInsideOf{After: value("x", a), Was: value("x", b), Earlier: map[int]convKnown{0: value("x", a), 1: value("y", a), 2: value("x", a), 3: value("x", b)}}
	if got := in.back(); got != 2 {
		t.Errorf("back to %d, want 2", got)
	}
	if in.Was = value("x", a); in.back() != -1 {
		t.Errorf("back to %d, where nothing was restored", in.back())
	}
	if got := string(convAfterAs([]byte("artifact_sha_after: out\n"+convRecordOpen+"\nartifact_sha_after: in\nartifact_sha_after: second\n"), "new")); strings.Count(got, "new") != 1 || !strings.Contains(got, "\nartifact_sha_after: new\nartifact_sha_after: second\n") {
		t.Errorf("%q", got)
	}
}

// A revert that is taken in the form of the earlier pass keeps that form for the rest of the run, one that is not keeps its own, and what is
// said of a record is said once.
func TestConvRevertForm(t *testing.T) {
	basetest.Beside(t)
	for _, c := range []struct {
		name            string
		answered, twice bool // the operator's words are there; p2 is bare over another story of the same bytes
		ok, kept        bool
	}{{"taken", true, false, true, false}, {"not authorized", false, false, false, true}, {"taken by the text too", true, true, true, false}} {
		s, rel, at := convFormScene(t)
		if s.approves(1); c.answered {
			s.approves(3)
		}
		s.put(at("7-1-a.md"), convFormOne)
		s.put(at("7-2-b.md"), convFormOne)
		art := "artifact: " + rel + "/7-1-a.md"
		s.pass(1, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormOne))
		if s.pass(2, convVerdictNotMet, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormWas)); c.twice {
			s.pass(2, convVerdictNotMet, 2, 0, "", "artifact: "+rel+"/7-2-b.md", "artifact_sha: "+convFormSha("", convFormOne))
		}
		s.pass(3, convVerdictDivergent, 2, 0, "", art, "artifact_sha: "+convFormSha("7-1-a", convFormWas))
		s.rec("REVERT_REPAIR", 3, "a", "b", art, "artifact_sha_before: "+convFormSha("7-1-a", convFormWas), "artifact_sha_after: "+convFormSha("", convFormOne))
		r := convTestOpen(t, s.w, convModeState, s.args()...)
		was, err := r.convRecordRead(s.recAt(3))
		if err != nil {
			t.Fatal(err)
		}
		a, err := r.convRecordByFile(s.recAt(3), 2)
		if err != nil || a.OK != c.ok {
			t.Errorf("%s: %+v %v", c.name, a, err)
		}
		if now := r.core.files[s.recAt(3)]; (string(now.Data) == string(was.Data)) != c.kept || !c.kept && convRecordFactsOf(now.Data).RawAfter != convFormSha("7-1-a", convFormOne) {
			t.Errorf("%s: the after value is %q", c.name, convRecordFactsOf(now.Data).RawAfter)
		}
		if !c.twice {
			continue
		}
		// With no transcript to ask, the state verb says so of the record, and once.
		r = convTestOpen(t, s.w, convModeState, "--series", s.dir+"/x-adversarial-")
		said := len(s.c.Stderr())
		if _, err := r.convRecordByFile(s.recAt(3), 2); err != nil || strings.Count(s.c.Stderr()[said:], "NOT VERIFIED: ") != 1 {
			t.Errorf("%s: %v %s", c.name, err, s.c.Stderr()[said:])
		}
	}
}

// convLookFS counts the looks at a path that a question makes.
type convLookFS struct {
	base.FS
	looks *int
}

func (f convLookFS) Lstat(p string) (base.Info, error) { *f.looks++; return f.FS.Lstat(p) }
func (f convLookFS) Stat(p string) (base.Info, error)  { *f.looks++; return f.FS.Stat(p) }

// A word is looked for once in a run, found or not, and a place that two words name is resolved once.
func TestConvFileOfOnce(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.put(at("7-1-a.md"), convFormOne)
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	s.pass(2, convVerdictNotMet, 1, 0, "b")
	looks := 0
	s.w.FS = base.FSOver(convLookFS{s.w.FS, &looks}, s.w.FS)
	r := convTestOpen(t, s.w, convModeState, s.args()...)
	for _, stem := range []string{"7-1-a", "7-9-gone"} {
		looks = 0
		first, ok := r.convFileOf(r.passes[0], rel+"/7-1-a.md", stem)
		if looks == 0 || ok != (stem == "7-1-a") {
			t.Errorf("%s: %q after %d looks", stem, first, looks)
		}
		looks = 0
		if again, known := r.convFileOf(r.passes[1], rel+"/7-1-a.md", stem); again != first || known != ok || looks != 0 {
			t.Errorf("%s, for the next pass: %q after %d looks, want %q and none", stem, again, looks, first)
		}
	}
	// The same words beside a pass of another directory may name another file.
	s.put(s.w.Root+"/apart/docs/note.md", "# a note\n")
	s.put(s.w.Root+"/docs/note.md", "# another\n")
	here, _ := r.convFileOf(r.passes[0], "docs/note.md", "-")
	there, _ := r.convFileOf(convPass{File: s.w.Root + "/apart/x-adversarial-p1.md"}, "docs/note.md", "-")
	if here == "" || there == "" || here == there {
		t.Errorf("one file for two directories: %q and %q", here, there)
	}
	if other, _ := r.convFileOf(r.passes[0], rel+"/7-1-a.md", "-"); other == "" || other == here {
		t.Errorf("one file for two artifacts: %q and %q", here, other)
	}
	spelled := s.w.Root + "/docs/../docs/note.md"
	looks = 0
	if got := r.convMadeReal(spelled); got != here || looks == 0 {
		t.Errorf("a place not asked before: %q after %d looks", got, looks)
	}
	looks = 0
	if got := r.convMadeReal(spelled); got != here || looks != 0 {
		t.Errorf("the same place again: %q after %d looks", got, looks)
	}
	if len(r.core.real) != 4 {
		t.Errorf("places resolved: %v", r.core.real)
	}
}

// A file that could not be looked at is not known, the second time it is asked for as the first; it is never taken for one that is not there.
func TestConvFileOfUnread(t *testing.T) {
	basetest.Beside(t)
	s, rel, at := convFormScene(t)
	s.put(at("7-1-a.md"), convFormOne)
	s.put(s.w.Root+"/docs/7-1-a.md", "# another file of that name\n")
	s.pass(1, convVerdictNotMet, 1, 0, "a")
	open := func() *convRun { return convTestOpen(t, s.w, convModeState, s.args()...) }
	if got, ok := open().convFileOf(convPass{File: s.passAt(1)}, rel+"/7-1-a.md", "-"); !ok {
		t.Fatalf("with every look allowed: %q", got)
	}
	s.w.FS = base.FSOver(convUnreadFS{s.w.FS, "stat " + at("7-1-a.md"), map[string]bool{}}, s.w.FS)
	r := open()
	for _, when := range []string{"first", "again"} {
		for _, stem := range []string{"-", "7-1-a"} {
			if got, ok := r.convFileOf(r.passes[0], rel+"/7-1-a.md", stem); ok || got != "" {
				t.Errorf("%s, %s: %q is known", when, stem, got)
			}
		}
		// The story cannot be looked at, so the file of that name in docs is not known to be the only one.
		if got, ok := r.convFileOf(r.passes[0], "docs", "7-1-a"); ok || got != "" {
			t.Errorf("%s, beside a file of that name: %q is known", when, got)
		}
	}
}
