package shard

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

// The files under testdata were recorded once, by hand, from the partitioner this package replaces. @ROOT@
// stands for the project root, @BASE@ for the subject's base commit and @MAP@ for the verb that maps a subject.

const partDocWriter = "`" + PartSubjectMapVerb + "`"

func partDocText(t *testing.T, path string) string {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

func partDocWrite(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
}

// partDocRepo runs git in a test World's repository and returns what it printed.
func partDocRepo(t *testing.T, w base.World, args ...string) string {
	t.Helper()
	out := base.Git(w, w.Root, append([]string{"-c", "user.name=t", "-c", "user.email=t@invalid", "-c", "commit.gpgsign=false",
		"-c", "maintenance.auto=false"}, args...)...)
	if out.Err != nil || out.Exit != 0 {
		t.Fatalf("git %v: %v %s", args, out.Err, out.Stderr)
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

func partDocCommit(t *testing.T, w base.World) string {
	t.Helper()
	partDocRepo(t, w, "add", "-A")
	partDocRepo(t, w, "commit", "-q", "--allow-empty", "-m", "c")
	return partDocRepo(t, w, "rev-parse", "HEAD")
}

// partDocVerb runs a verb and returns its result and what it wrote.
func partDocVerb(w base.World, name string, args ...string) (base.Result, string, string) {
	r := base.Call(w, name, args...)
	return r, string(r.Printed), string(r.PrintedErr)
}

func partDocNewlines(s string) int { return strings.Count(s, "\n") }

// partDocBases is a commit that holds the base of every recorded document that has one.
var partDocBases = prepare(func(s *seeder) {
	bases, err := filepath.Glob("testdata/part_doc/sc-*.base.txt")
	if s.err = err; len(bases) == 0 && err == nil {
		s.err = fmt.Errorf("no recorded base")
	}
	for _, at := range bases {
		s.put(strings.TrimSuffix(filepath.Base(at), ".base.txt")+".txt", s.read(at))
	}
	s.commit()
})

// Every recorded document: the map's printed rows, the digests, and a split's files (must-nots 1 and 10).
func TestPartDocGoldens(t *testing.T) {
	docs, err := filepath.Glob("testdata/part_doc/*.doc.txt")
	if err != nil || len(docs) < 25 {
		t.Fatalf("%d recorded documents, %v", len(docs), err)
	}
	for _, path := range docs {
		stem := strings.TrimSuffix(path, ".doc.txt")
		name := filepath.Base(stem)
		t.Run(name, func(t *testing.T) {
			var w base.World
			doc := name + ".txt"
			scope, ref := []string(nil), ""
			if strings.HasPrefix(name, "sc-") {
				w, _, _ = partDocBases.Copy(t)
				ref = "HEAD"
				scope = []string{"--scope-ref", ref}
			} else {
				w, _ = basetest.World(t)
			}
			partDocWrite(t, w.Root+"/"+doc, partDocText(t, path))
			want := partDocText(t, stem+".map.txt")
			serial, _ := strings.CutPrefix(strings.TrimSuffix(want, "\n"), "SERIAL: ")
			isSerial := strings.HasPrefix(want, "SERIAL: ")

			r, out, errb := partDocVerb(w, PartMapVerb, append([]string{doc}, scope...)...)
			if out != want || errb != "" || r.Exit != 0 || isSerial != (r.Values["serial"] == serial && serial != "") {
				t.Errorf("map: exit %d values %v\n%s%swant\n%s", r.Exit, r.Values, out, errb, want)
			}
			if ref == "" {
				d, err := PartDigests(w, doc, "")
				if err != nil || d.Text() != partDocText(t, stem+".digests.txt") {
					t.Errorf("digests: %v\n%s", err, d.Text())
				}
			}
			r, out, errb = partDocVerb(w, PartSplitVerb, append([]string{doc, "out"}, scope...)...)
			sec := w.Root + "/out/sections"
			switch {
			case isSerial:
				if out != want || r.Exit != 0 || r.Values["serial"] != serial || partDocExists(w, w.Root+"/out") {
					t.Errorf("split: %+v %s", r, out)
				}
				return
			case want == "":
				if r.Exit != 1 || !strings.Contains(errb, "there is no part to split") || partDocExists(w, w.Root+"/out") {
					t.Errorf("split with nothing in scope: %+v %s", r, errb)
				}
				return
			}
			if line := fmt.Sprintf("SPLIT: %d parts of %s/%s into %s\n", partDocNewlines(want), w.Root, doc, sec); out != line || r.Exit != 0 {
				t.Errorf("split: %d %q %q", r.Exit, out, errb)
			}
			var got strings.Builder
			got.WriteString(strings.ReplaceAll(partDocText(t, sec+"/.manifest"), w.Root+"/", "@ROOT@/"))
			names, _ := w.FS.ReadDir(sec)
			for _, n := range names {
				if !strings.HasPrefix(n, ".") {
					fmt.Fprintf(&got, "file %s %s\n", n, partDocSHA([]byte(partDocText(t, sec+"/"+n))))
				}
			}
			fmt.Fprintf(&got, "file .before %s\n", partDocSHA([]byte(partDocText(t, sec+"/.before"))))
			if want := partDocText(t, stem+".split.txt"); got.String() != want {
				t.Errorf("split wrote\n%swant\n%s", got.String(), want)
			}
		})
	}
}

// The recorded cross groups for every K, and the recorded owners.
func TestPartCrossGolden(t *testing.T) {
	w, _ := basetest.World(t)
	k, owners := 0, 0
	want := map[int]string{}
	for _, l := range strings.Split(strings.TrimSuffix(partDocText(t, "testdata/part_doc/cross.txt"), "\n"), "\n") {
		var ok, a, b, g int
		if n, _ := fmt.Sscanf(l, "K %d", &k); n == 1 {
			continue
		}
		if n, _ := fmt.Sscanf(l, "owner %d %d,%d %d", &ok, &a, &b, &g); n == 4 {
			owners++
			_, out, _ := partDocVerb(w, PartCrossOwnerVerb, fmt.Sprint(ok), fmt.Sprintf("%d,%d,%d,%d", b, a, b, ok))
			if out != fmt.Sprintf("%d\n", g) {
				t.Errorf("%s: got %q", l, out)
			}
			continue
		}
		want[k] += l + "\n"
	}
	for k := 2; k <= 40; k++ {
		if r, out, _ := partDocVerb(w, PartCrossGroupsVerb, fmt.Sprint(k)); out != want[k] || out == "" || r.Exit != 0 {
			t.Errorf("K=%d: %q, want %q", k, out, want[k])
		}
	}
	if owners < 100 {
		t.Errorf("only %d recorded owners", owners)
	}
}

// partSubjLay lays a recorded subject out: the base committed on the trunk, the changed files on disk.
func partSubjLay(name string) func(s *seeder) {
	return func(s *seeder) {
		from := "testdata/part_subject/" + name + "/"
		const plan, spec = record.OutputName + "/planning-artifacts/", record.OutputName + "/specs/s3/kernel/SPEC.md"
		four := name == "four"
		put := func(which, brief string, impact int) {
			s.put(spec, s.read(from+"spec."+which+".txt"))
			s.put(plan+"prd.md", s.read(from+"prd."+which+".txt"))
			if four {
				s.put(plan+"product-brief.md", brief)
				text := ""
				for i := 1; i <= impact; i++ {
					text += fmt.Sprintf("impact %d\n", i)
				}
				s.put(plan+"architecture-impact.md", text)
			}
		}
		put("base", "brief\n", 3)
		s.commit()
		s.git("checkout", "-q", "-b", "work")
		put("now", "brief two\n", 4)
		if s.err == nil {
			s.err = os.MkdirAll(s.w.Root+"/"+plan+"s3", 0o755)
		}
		if four {
			s.put(plan+"s3/"+partSubjManifestName, strings.ReplaceAll(s.read(from+"manifest.txt"), "@BASE@", s.git("rev-parse", "main")))
		}
	}
}

var partSubjStates = map[string]prepared{"two": prepare(partSubjLay("two")), "four": prepare(partSubjLay("four"))}

// partSubjWorld is a copy of a recorded subject that several tests begin from, with the subject's base.
func partSubjWorld(t *testing.T, name string) (w base.World, commit string) {
	t.Helper()
	w, _, _ = partSubjStates[name].Copy(t)
	return w, branches(t, w)["main"]
}

func TestPartSubjectGoldens(t *testing.T) {
	for _, c := range []struct {
		name string
		opts []basetest.Option // the installed layout once: no program of a subject asks for the layout
	}{{"two", nil}, {"two", []basetest.Option{basetest.Installed()}}, {"specrow", nil}, {"four", nil}} {
		name := c.name
		var w base.World
		if _, shared := partSubjStates[name]; shared && c.opts == nil {
			w, _ = partSubjWorld(t, name)
		} else {
			w = seedAlone(t, partSubjLay(name), c.opts...)
		}
		commit := branches(t, w)["main"]
		from := "testdata/part_subject/" + name + "/"
		want := func(file string) string {
			return strings.NewReplacer("@ROOT@", w.Root, "@BASE@", commit, "@MAP@", partDocWriter).Replace(partDocText(t, from+file))
		}
		manifest := w.Root + "/" + record.OutputName + "/planning-artifacts/s3/" + partSubjManifestName
		if name != "four" {
			if r, _, errb := partDocVerb(w, PartSubjectMapVerb, "3", "--read-only"); r.Exit != 1 || !strings.Contains(errb, "no subject manifest at") || partDocExists(w, manifest) {
				t.Errorf("%s: read-only before the first map: %d %s", name, r.Exit, errb)
			}
		}
		r, out, errb := partDocVerb(w, PartSubjectMapVerb, "3", "--base", commit)
		if out != want("map.txt") || errb != want("map.err.txt") || r.Exit != 0 || strings.HasPrefix(out, "SERIAL: ") != (r.Values["serial"] != "") {
			t.Errorf("%s: map: %+v\n%s%s", name, r, out, errb)
		}
		if got := partDocText(t, manifest); got != want("manifest.txt") {
			t.Errorf("%s: manifest\n%s", name, got)
		}
		if _, out, errb := partDocVerb(w, PartSubjectMapVerb, "3", "--manifest", manifest); out != want("map.txt") || errb != want("map.err.txt") {
			t.Errorf("%s: the manifest alone:\n%s%s", name, out, errb)
		}
		dir := filepath.Dir(manifest) + "/repair"
		r, out, errb = partDocVerb(w, PartSubjectSplitVerb, "s3", dir)
		if out != want("split.txt") || errb != want("split.err.txt") || (r.Exit == 0) != (out != "") || r.Exit > 1 {
			t.Errorf("%s: split: %d\n%s%s", name, r.Exit, out, errb)
		}
		if out == "" {
			continue
		}
		if got := partDocText(t, dir+"/.subject"); got != want("subject.txt") {
			t.Errorf("%s: record\n%s", name, got)
		}
		if got := partDocText(t, dir+"/.before/SPEC"); got != partDocText(t, from+"spec.now.txt") {
			t.Errorf("%s: the spec's copy: %q", name, got)
		}
		done, err := PartSubjectAssemble(w, dir)
		if err != nil || len(done) != 1 || done[0].Line()+"\n" != want("assemble.txt") {
			t.Errorf("%s: assemble: %v %v", name, done, err)
		}
		if done, err := PartSubjectAssemble(w, dir); err != nil || len(done) != 1 || done[0].Word != "UNCHANGED" {
			t.Errorf("%s: assemble again: %v %v", name, done, err)
		}
	}
}

var partDirOneMade = prepare(func(s *seeder) {
	s.put(record.OutputName+"/planning-artifacts/prd.md", "## A\n")
	s.commit()
})

// The recorded answers of the pass-directory call. exit is the verb's own number; the recorded one differs
// where the exit numbers were ruled anew.
func TestPartDirGoldens(t *testing.T) {
	prd := record.OutputName + "/planning-artifacts/prd.md"
	in3 := []string{"--sprint", "3"}
	row := func(p int) string {
		return fmt.Sprintf(`{"v":1,"path":"%s/planning-artifacts/s3/shards/prd-p%d/a.md"}`+"\n", record.OutputName, p)
	}
	for _, c := range []struct {
		name  string
		files map[string]string // under planning-artifacts
		args  []string
		exit  int
	}{
		{"open", nil, append([]string{prd, "1"}, in3...), 0},
		{"restart", nil, append([]string{prd, "2"}, in3...), 0},
		{"ledger", map[string]string{".artifact-writes.jsonl": row(1) + row(2)}, append([]string{prd, "1"}, in3...), 1},
		{"merged", map[string]string{"s3/prd-adversarial-p1.md": "x"}, append([]string{prd, "1"}, in3...), 1},
		{"holds", map[string]string{"s3/shards/prd-p1/.note": "x"}, append([]string{prd, "1"}, in3...), 1},
		{"dirty", map[string]string{"s3/shards/prd-p1/.era": base.EraToken + "\n", "s3/prd-repair-p1.md": "x", "prd.md": "changed\n"}, append([]string{prd, "2"}, in3...), 1},
		{"preera", map[string]string{"s3/shards/prd-p1/": "", "s3/prd-repair-p1.md": "x"}, append([]string{prd, "2"}, in3...), 0},
		{"disagree", nil, append([]string{record.OutputName + "/planning-artifacts/s4/x.md", "1"}, in3...), 2},
		{"absent", nil, append([]string{"--existing", prd, "1"}, in3...), 1},
		{"nosprint", nil, []string{prd, "1"}, 2},
		{"series", nil, []string{record.OutputName + "/planning-artifacts/s3/prd-adversarial.md", "1"}, 2},
		{"pass0", nil, append([]string{prd, "0"}, in3...), 2},
	} {
		w, _, _ := partDirOneMade.Copy(t)
		plan := w.Root + "/" + record.OutputName + "/planning-artifacts/"
		for f, text := range c.files {
			if strings.HasSuffix(f, "/") {
				os.MkdirAll(plan+f, 0o755)
				continue
			}
			partDocWrite(t, plan+f, text)
		}
		r, out, errb := partDocVerb(w, PartDirVerb, c.args...)
		got := ""
		add := func(kind, text string) {
			for _, l := range strings.SplitAfter(text, "\n") {
				if l != "" {
					got += kind + " " + l
				}
			}
		}
		add("out", out)
		add("err", errb)
		eras, _ := filepath.Glob(plan + "s3/shards/*/.era")
		for _, e := range eras {
			add("era", partDocText(t, e))
		}
		_, want, _ := strings.Cut(partDocText(t, "testdata/part_dir/"+c.name+".txt"), "\n")
		if got = strings.ReplaceAll(got, w.Root, "@ROOT@"); got != want || r.Exit != c.exit {
			t.Errorf("%s: exit %d, want %d\n%swant\n%s", c.name, r.Exit, c.exit, got, want)
		}
		maps, _ := filepath.Glob(plan + "s3/shards/*/.map")
		if (len(maps) == 1) != (c.exit == 0) || len(maps) > 1 {
			t.Errorf("%s: map records %v after exit %d", c.name, maps, r.Exit)
		}
	}
}

// The subject's manifest, and the refusals of a map or a split made for a subject, name the verbs that do the work.
func TestPartSubjectNamesItsVerbs(t *testing.T) {
	manifest := string(record.PartSubjectManifestEncode(record.PartSubjectManifest{Sprint: "3"}))
	if !strings.Contains(manifest, "\nWritten by `"+PartSubjectMapVerb+"` at the subject's first map. ") || strings.Contains(manifest, "partition-subject") {
		t.Errorf("the manifest:\n%s", manifest)
	}
	if got := partSubjMapAt("a/prd.md", "abc"); got != "`scripts/ai-dlc/go/ai-dlc part map a/prd.md --scope-ref abc`" {
		t.Errorf("the map: %s", got)
	}
	if got := partSubjSplitAt("a/prd.md", "rep/prd", "abc"); got != "`scripts/ai-dlc/go/ai-dlc part split a/prd.md rep/prd --scope-ref abc`" {
		t.Errorf("the split: %s", got)
	}
}

// A path with a space in it stays one word of the printed command.
func TestPartSubjectQuotesAPath(t *testing.T) {
	if got := partSubjSplitAt("a b/prd.md", "rep/prd x", "abc"); got != "`scripts/ai-dlc/go/ai-dlc part split 'a b/prd.md' 'rep/prd x' --scope-ref abc`" {
		t.Errorf("the split: %s", got)
	}
}
