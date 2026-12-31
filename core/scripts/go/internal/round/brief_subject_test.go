package round

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// tBriefSubject is a project whose sprint 7 has a requirements subject of two files, both new since the
// base, and the subject's own map of it.
type tBriefSubject struct {
	w        base.World
	said     *bytes.Buffer
	printed  *bytes.Buffer
	manifest string
	rows     []record.PartSubjectRow
	base     string
}

// tBriefMade is the project at the base of the subject: the requirements file differs from it in both its sections later.
var tBriefMade = basetest.Prepare(tBriefBase, basetest.Installed())

// tBriefBase commits the base of the subject.
func tBriefBase(m *basetest.Making) error {
	w := m.World
	if err := w.FS.Mkdir(w.Root+"/specs", 0o755); err != nil {
		return err
	}
	if err := w.FS.WriteFile(w.Root+"/specs/prd.md", []byte("# P\n\n## One\n\nold one\n\n## Two\n\nold two\n"), 0o644); err != nil {
		return err
	}
	if err := joinSeatTestGit(w, 1000, "add", "-A"); err != nil {
		return err
	}
	return joinSeatTestGit(w, 1000, "commit", "-q", "--allow-empty", "-m", "x")
}

func tBriefSubjectScene(t *testing.T) *tBriefSubject {
	t.Helper()
	w, _, _ := tBriefMade.Copy(t)
	return tBriefSubjectOver(t, w, "HEAD")
}

// tBriefSubjectOver is the subject in a copy whose base is the commit rev.
func tBriefSubjectOver(t *testing.T, w base.World, rev string) *tBriefSubject {
	t.Helper()
	b := &tBriefSubject{w: w, said: &bytes.Buffer{}, printed: &bytes.Buffer{}}
	b.w.Stderr, b.w.Stdout = b.said, b.printed
	// The requirements file is at the base and differs from it in both its sections; the spec is new.
	o := b.w.Run(base.Cmd{Dir: b.w.Root, Argv: []string{"git", "rev-parse", rev}})
	if o.Err != nil || o.Exit != 0 {
		t.Fatalf("git rev-parse: %v %s", o.Err, o.Stderr)
	}
	b.base = strings.TrimSuffix(string(o.Stdout), "\n")
	tBriefFiles(t, b.w)
	tWaitPut(t, b.w, "specs/SPEC.md", "# Spec\n\n## CAP-1\n\ntext\n")
	tWaitPut(t, b.w, "specs/"+record.JoinMemlogName, "- (decision) x\n")
	tWaitPut(t, b.w, "specs/prd.md", "# P\n\n## One\n\ntext one\n\n## Two\n\ntext two\n")
	b.manifest = tWaitPlanning("s" + tBriefSprint + "/requirements-subject" + ".md")
	man := record.PartSubjectManifest{Sprint: tBriefSprint, Trunk: "main", Base: b.base,
		Files: []record.PartSubjectFile{{Stem: "SPEC", Path: "specs/SPEC.md"}, {Stem: "prd", Path: "specs/prd.md"}}}
	tWaitPut(t, b.w, b.manifest, string(record.PartSubjectManifestEncode(man)))
	m, err := shard.PartSubjectMap(b.w, shard.PartSubjectAsk{Sprint: tBriefSprint, Manifest: b.manifest})
	if err != nil || m.Serial != "" || len(m.Rows) < 2 {
		t.Fatalf("the subject does not map: %v serial %q rows %d", err, m.Serial, len(m.Rows))
	}
	b.rows = m.Rows
	text := ""
	for _, r := range m.Rows {
		text += r.Line() + "\n"
	}
	tWaitPut(t, b.w, "in/smap.tsv", text)
	return b
}

func (b *tBriefSubject) sha(t *testing.T, rel string) string {
	t.Helper()
	sum := sha256.Sum256([]byte(tWaitRead(t, filepath.Join(b.w.Root, rel))))
	return hex.EncodeToString(sum[:])
}

func (b *tBriefSubject) reviewArgs(out string) []string {
	return []string{"--round", "review", "--axis", "subject", "--sprint", tBriefSprint, "--artifact", "requirements", "--pass", "1",
		"--shard-dir", tBriefShards("requirements-p1"), "--map", "in/smap.tsv", "--out-dir", out, "--focus", "in/focus.txt"}
}

func TestBriefAdversaryOfTheSubjectNotarizesEveryFile(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, out := b.w, tBriefRounds("r1")
	r := BriefAdversary(w, b.reviewArgs(out))
	if r.Exit != 0 || r.Values[BriefValueBriefs] != strconv.Itoa(len(b.rows)+1) {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, b.said.String())
	}
	notarize := "\n\nYour provenance block notarizes the whole subject. Write these two lines in it exactly as they stand here, both values whole, whatever file your findings cite:\nartifact: " + b.manifest +
		"\nartifact_sha: SPEC@" + b.sha(t, "specs/SPEC.md") + " prd@" + b.sha(t, "specs/prd.md") + "\n\nReview focus: "
	k := strconv.Itoa(len(b.rows))
	for _, row := range b.rows {
		brief := tWaitRead(t, filepath.Join(w.Root, out, row.Ordinal+".brief"))
		for _, want := range []string{"\nshard: " + row.Ordinal + "/" + k + " " + row.Stem + " " + row.Heading + "\n", " of the requirements subject (read that range of the real file, read-only, never a copy, ",
			"citing ONLY your own ordinal (" + row.Ordinal + ")." + notarize, "`lead_role: requirements" + ".md`"} {
			if !strings.Contains(brief, want) {
				t.Errorf("%s.brief does not hold %q:\n%s", row.Ordinal, want, brief)
			}
		}
	}
	cross := tWaitRead(t, filepath.Join(w.Root, out, "cross.brief"))
	mapText := strings.TrimSuffix(tWaitRead(t, filepath.Join(w.Root, "in/smap.tsv")), "\n")
	for _, want := range []string{"Subject: the whole requirements subject, every file of it: specs/SPEC.md, specs/prd.md (read each whole and read-only, ",
		"\nThe map (" + k + " parts; ordinal, file, first line, last line, part):\n" + mapText + notarize} {
		if !strings.Contains(cross, want) {
			t.Errorf("cross.brief does not hold %q:\n%s", want, cross)
		}
	}
}

// The subject's manifest is found beside the shards directory however --shard-dir is spelled from the place
// the caller stands in.
func TestBriefAdversaryOfTheSubjectFindsTheManifestFromAnyDirectory(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	shards := filepath.Dir(tBriefShards("requirements-p1"))
	if err := os.MkdirAll(filepath.Join(b.w.Root, shards), 0o755); err != nil {
		t.Fatal(err)
	}
	for i, row := range []struct{ from, spelled string }{
		{filepath.Dir(shards), "shards/requirements-p1"},
		{shards, "requirements-p1"},
		{shards, "../shards/requirements-p1"},
	} {
		w, out := b.w, tBriefRounds("from"+strconv.Itoa(i))
		w.Cwd = filepath.Join(b.w.Root, row.from)
		w.FS = base.OSFS(w.Cwd)
		args := b.reviewArgs(filepath.Join(w.Root, out))
		for _, f := range []string{"in/smap.tsv", "in/focus.txt"} {
			for j := range args {
				if args[j] == f {
					args[j] = filepath.Join(w.Root, f)
				}
			}
		}
		r := BriefAdversary(w, tBriefSet(args, "--shard-dir", row.spelled))
		if r.Exit != 0 {
			t.Errorf("%s from %s: exit %d: %s", row.spelled, row.from, r.Exit, b.said.String())
			continue
		}
		ord := b.rows[0].Ordinal
		if want, got := "\nDeliverable: "+tBriefShards("requirements-p1")+"/"+ord+".md\n", tWaitRead(t, filepath.Join(w.Root, out, ord+".brief")); !strings.Contains(got, want) || !strings.Contains(got, "\nartifact: "+b.manifest+"\n") {
			t.Errorf("%s from %s: the brief does not hold %q and the manifest %s:\n%s", row.spelled, row.from, want, b.manifest, got)
		}
	}
}

func TestBriefAdversaryOfTheSubjectRefusesBeforeItWrites(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, out := b.w, tBriefRounds("r1")
	args := b.reviewArgs(out)
	first := b.rows[0]
	tWaitPut(t, w, "in/other.tsv", first.Ordinal+"\t"+first.File+"\t"+strconv.Itoa(first.First)+"\t"+strconv.Itoa(first.Last+1)+"\t"+first.Stem+" "+first.Heading+"\n")
	tWaitPut(t, w, "in/big.txt", strings.Repeat("x", record.BriefLimit)+"\n")
	rows := []struct {
		name string
		args []string
		exit int
		word string
	}{
		{"a shard directory of another name", tBriefSet(args, "--shard-dir", tBriefShards("requirements-px")), 1, BriefRefusedShardDir},
		{"an elicitation's directory for a review", tBriefSet(args, "--shard-dir", tBriefShards("requirements-elicitation")), 1, BriefRefusedShardDir},
		{"an out directory outside the area", tBriefSet(args, "--out-dir", "elsewhere/r"), 1, BriefRefusedArea},
		{"a row that is not the subject's", tBriefSet(args, "--map", "in/other.tsv"), 1, BriefRefusedMap},
		{"a brief over the limit", tBriefSet(args, "--focus", "in/big.txt"), 1, BriefRefusedSize},
		{"a gated file that is not there", append(args, "--gated", "in/absent.txt"), 2, ""},
		{"an elicitation under a numbered pass", tBriefSet(args, "--round", "elicitation"), 2, ""},
	}
	before := tWaitTree(t, w)
	for _, row := range rows {
		tBriefRefused(t, row.name, BriefAdversary(w, row.args), row.exit, row.word)
		tWaitSameTree(t, row.name, before, tWaitTree(t, w))
	}
	// An out directory spelled inside the area that a link takes outside it is outside it; nothing is made.
	tWaitPut(t, w, "elsewhere/keep", "")
	link := filepath.Join(w.Root, tWaitPlanning("link"))
	if err := os.Symlink(filepath.Join(w.Root, "elsewhere"), link); err != nil {
		t.Fatal(err)
	}
	tBriefRefused(t, "an out directory a link takes outside", BriefAdversary(w, tBriefSet(args, "--out-dir", tWaitPlanning("link/r"))), 1, BriefRefusedArea)
	if _, err := os.Stat(filepath.Join(w.Root, "elsewhere", "r")); err == nil {
		t.Errorf("a refused out directory was made")
	}
	if err := os.Remove(link); err != nil {
		t.Fatal(err)
	}
	// A subject whose file changed since the map was printed is of other bytes.
	tWaitPut(t, w, "specs/prd.md", "# P\n\n## One\n\ntext one, longer\n\nand longer\n\n## Two\n\ntext two\n")
	before = tWaitTree(t, w)
	tBriefRefused(t, "a file that changed", BriefAdversary(w, args), 1, BriefRefusedMap)
	tWaitSameTree(t, "a file that changed", before, tWaitTree(t, w))
	if err := os.Remove(filepath.Join(w.Root, b.manifest)); err != nil {
		t.Fatal(err)
	}
	before = tWaitTree(t, w)
	tBriefRefused(t, "no manifest", BriefAdversary(w, args), 1, BriefRefusedSubject)
	tWaitSameTree(t, "no manifest", before, tWaitTree(t, w))
	if b.printed.Len() != 0 {
		t.Errorf("a refused run printed:\n%s", b.printed.String())
	}
}

func TestBriefRepairOfTheSubjectReadsEachPartFromTheSplit(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, out := b.w, tBriefRounds("r1")
	rd := tBriefShards("requirements-repair-p1")
	split := record.PartSubjectSplit{Sprint: tBriefSprint, Base: b.base, Manifest: b.manifest}
	var specOrd, prdOrd, copied string
	for _, row := range b.rows {
		part := record.PartSubjectPart{PartSubjectRow: row, Section: "-"}
		if row.Heading != record.PartSubjectWhole {
			part.Section = rd + "/sections/" + row.Stem + "-" + row.Ordinal + ".md"
			tWaitPut(t, w, part.Section, "copy\n")
			copied = filepath.Join(w.Root, part.Section)
		}
		if row.Stem == "SPEC" {
			specOrd = row.Ordinal
		} else {
			prdOrd = row.Ordinal
		}
		split.Parts = append(split.Parts, part)
	}
	record1 := rd + "/." + "subject"
	tWaitPut(t, w, record1, string(record.PartSubjectSplitEncode(split)))
	tWaitPut(t, w, "in/sfind/"+specOrd+".txt", "x/1.md#F-1\n")
	tWaitPut(t, w, "in/sfind/"+prdOrd+".txt", "x/2.md#F-2\n")
	args := []string{"--axis", "subject", "--sprint", tBriefSprint, "--artifact", "requirements", "--pass", "1", "--shard-dir", rd,
		"--map", "in/smap.tsv", "--findings-dir", "in/sfind", "--out-dir", out}
	refused := func(name string, exit int, word string, a []string) {
		t.Helper()
		before := tWaitTree(t, w)
		tBriefRefused(t, name, BriefRepair(w, a), exit, word)
		tWaitSameTree(t, name, before, tWaitTree(t, w))
	}
	refused("an out directory outside the area", 1, BriefRefusedArea, tBriefSet(args, "--out-dir", "elsewhere"))
	refused("a pass that is none of the join's", 2, "", tBriefSet(args, "--pass", "final"))
	tWaitPut(t, w, "in/sfind/99.txt", "x\n")
	refused("a findings file no part names", 1, BriefRefusedFindings, args)
	if err := os.Remove(filepath.Join(w.Root, "in/sfind/99.txt")); err != nil {
		t.Fatal(err)
	}
	whole := tWaitRead(t, filepath.Join(w.Root, record1))
	tWaitPut(t, w, record1, strings.TrimSuffix(whole, "\n"))
	refused("a split record with no last line end", 1, BriefRefusedSplit, args)
	tWaitPut(t, w, record1, strings.Replace(whole, "\tSPEC\t", "\tSPEC\t\t", 1))
	refused("a split record row with an empty field", 1, BriefRefusedSplit, args)
	tWaitPut(t, w, record1, whole)
	if copied == "" {
		t.Fatalf("the scene has no part with a section copy: %+v", b.rows)
	}
	if err := os.Rename(copied, copied+".aside"); err != nil {
		t.Fatal(err)
	}
	refused("a section copy that is not on disk", 1, BriefRefusedSplit, args)
	if err := os.Rename(copied+".aside", copied); err != nil {
		t.Fatal(err)
	}
	memlog := filepath.Join(w.Root, "specs", record.JoinMemlogName)
	if err := os.Rename(memlog, memlog+".aside"); err != nil {
		t.Fatal(err)
	}
	refused("a spec part with no memlog", 1, BriefRefusedSubject, args)
	if err := os.Rename(memlog+".aside", memlog); err != nil {
		t.Fatal(err)
	}
	if b.printed.Len() != 0 {
		t.Errorf("a refused run printed:\n%s", b.printed.String())
	}
	r := BriefRepair(w, args)
	if r.Exit != 0 || r.Values[BriefValueBriefs] != "2" {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, b.said.String())
	}
	k := strconv.Itoa(len(b.rows))
	spec := tWaitRead(t, filepath.Join(w.Root, out, specOrd+".brief"))
	for _, want := range []string{"\nshard: " + specOrd + "/" + k + " SPEC (whole file)\n", "\n\nRender before you mark: a finding whose fix lies in `specs/SPEC.md` is repaired by",
		", both BEFORE your " + WaitMarkVerb + "; the lead dispatches no render agent;", " Every `edit:` line for a SPEC fix cites `specs/" + record.JoinMemlogName + "`.",
		tBriefEngine(w) + "/go/ai-dlc round mark " + rd + "/" + specOrd + ".md requirements remediator " + specOrd + " findings=<n>"} {
		if !strings.Contains(spec, want) {
			t.Errorf("the spec part's brief does not hold %q:\n%s", want, spec)
		}
	}
	prd := tWaitRead(t, filepath.Join(w.Root, out, prdOrd+".brief"))
	for _, want := range []string{"you do not edit `SPEC.md` or its `" + record.JoinMemlogName + "`; the hand-off to the SPEC owner is a second entry of your record,",
		"which the lead reads with `" + briefProgram + " " + JoinEscalationsVerb + " <record>`.\n\n" + tBriefFindHead + "\nx/2.md#F-2\n\nEdit with Write or Edit, never Bash."} {
		if !strings.Contains(prd, want) {
			t.Errorf("the requirements part's brief does not hold %q:\n%s", want, prd)
		}
	}
	// A map whose rows are not the split's, row for row, is refused.
	lines := strings.Split(strings.TrimSuffix(tWaitRead(t, filepath.Join(w.Root, "in/smap.tsv")), "\n"), "\n")
	lines[0], lines[len(lines)-1] = lines[len(lines)-1], lines[0]
	tWaitPut(t, w, "in/smap.tsv", strings.Join(lines, "\n")+"\n")
	refused("a map in another order", 1, BriefRefusedSplit, args)
}

func TestBriefAdversaryOfSectionsTakesKFromTheDocumentsOwnMap(t *testing.T) {
	b := tBriefSubjectScene(t)
	tBriefCurrent(t, false)
	w, out := b.w, tBriefRounds("r1")
	doc := "in/doc.md"
	text := "# Doc\n\nintro\n"
	for _, h := range []string{"One", "Two", "Three"} {
		text += "\n## " + h + "\n\n" + strings.Repeat("words of the section\n", 40)
	}
	tWaitPut(t, w, doc, text)
	m, err := shard.PartSections(w, doc, "")
	if err != nil || m.Serial != "" || len(m.Rows) < 2 {
		t.Fatalf("the document does not map: %v serial %q rows %d", err, m.Serial, len(m.Rows))
	}
	// The round is given one row of the map; K and the ordinals a cross finding may cite are the whole map's.
	tWaitPut(t, w, "in/one.tsv", m.Rows[1].Line()+"\n")
	args := []string{"--round", "review", "--axis", "sections", "--sprint", tBriefSprint, "--artifact", "doc", "--pass", "2",
		"--shard-dir", tBriefShards("doc-p2"), "--map", "in/one.tsv", "--out-dir", out, "--focus", "in/focus.txt", "--doc", doc}
	if r := BriefAdversary(w, args); r.Exit != 0 || r.Values[BriefValueBriefs] != "2" {
		t.Fatalf("exit %d values %v: %s", r.Exit, r.Values, b.said.String())
	}
	k := strconv.Itoa(len(m.Rows))
	var ords, cover []string
	for i, r := range m.Rows {
		ords, cover = append(ords, r.Ordinal), append(cover, strconv.Itoa(i+1))
	}
	row := m.Rows[1]
	part := tWaitRead(t, filepath.Join(w.Root, out, row.Ordinal+".brief"))
	if want := "\nshard: " + row.Ordinal + "/" + k + " " + row.Heading + "\nrole: adversary\n\nYour span: lines " + strconv.Itoa(row.First) + "-" + strconv.Itoa(row.Last) + " of the REAL document " + doc + " ("; !strings.Contains(part, want) {
		t.Errorf("the part's brief does not hold %q:\n%s", want, part)
	}
	cross := tWaitRead(t, filepath.Join(w.Root, out, "cross.brief"))
	for _, want := range []string{"\nshard: cross/" + k + " g1/1 " + strings.Join(cover, ", ") + "\n", "citing two or more of the map ordinals (" + strings.Join(ords, ", ") + ")."} {
		if !strings.Contains(cross, want) {
			t.Errorf("cross.brief does not hold %q:\n%s", want, cross)
		}
	}
	tWaitPut(t, w, "in/moved.tsv", row.Ordinal+"\t"+strconv.Itoa(row.First)+"\t"+strconv.Itoa(row.Last+1)+"\t"+row.Heading+"\n")
	tWaitPut(t, w, "in/small.md", "# Small\n\ntext\n")
	before := tWaitTree(t, w)
	tBriefRefused(t, "a row of another span", BriefAdversary(w, tBriefSet(args, "--map", "in/moved.tsv")), 1, BriefRefusedMap)
	tBriefRefused(t, "a document that does not partition", BriefAdversary(w, tBriefSet(args, "--doc", "in/small.md")), 1, BriefRefusedSerial)
	tWaitSameTree(t, "sections", before, tWaitTree(t, w))
}
