package shard

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The verbs that map and split the requirements step's subject: a spec and the PRD, reviewed as one.
const (
	PartSubjectMapVerb   = "part subject map"
	PartSubjectSplitVerb = "part subject split"
)

func init() {
	base.Register(base.Verb{Name: PartSubjectMapVerb, Usage: "<N> [--base <sha>] [--read-only|--manifest <path>]", Run: partSubjMapRun})
	base.Register(base.Verb{Name: PartSubjectSplitVerb, Usage: "<N> <dir> [--base <sha>] [--expect-sha <list|@file>]", Run: partSubjSplitRun})
}

func partSubjMapRun(w base.World, args []string) base.Result {
	p := partDocParse(args, 1, map[string]string{"--base": "a value", "--read-only": "", "--manifest": "a path"})
	if p.bad == "" && len(p.words) == 0 {
		p.bad = "usage: " + PartSubjectMapVerb + " <N> [--base <sha>] [--read-only|--manifest <path>]"
	}
	if p.bad != "" {
		return partDocEnd(w, partSubjCannot("%s", p.bad))
	}
	m, err := PartSubjectMap(w, PartSubjectAsk{Sprint: p.words[0], Base: p.flags["--base"],
		ReadOnly: p.has("--read-only"), Manifest: p.flags["--manifest"]})
	if err != nil {
		return partDocEnd(w, err)
	}
	if m.Serial != "" {
		return partDocSerial(w, m.Serial)
	}
	fmt.Fprint(w.Stdout, m.Text())
	return base.Result{}
}

func partSubjSplitRun(w base.World, args []string) base.Result {
	p := partDocParse(args, 2, map[string]string{"--base": "a value", "--expect-sha": "a value"})
	if p.bad == "" && (len(p.words) < 2 || p.words[1] == "") {
		p.bad = "usage: " + PartSubjectSplitVerb + " <N> <dir> [--base <sha>] [--expect-sha <list|@file>]"
	}
	if p.bad != "" {
		return partDocEnd(w, partSubjCannot("%s", p.bad))
	}
	s, err := PartSubjectSplit(w, p.words[0], p.words[1], p.flags["--base"], p.flags["--expect-sha"])
	if err != nil {
		return partDocEnd(w, err)
	}
	cut := ""
	for _, stem := range s.Sectioned {
		cut += " " + stem
	}
	fmt.Fprintf(w.Stdout, "SPLIT: %d parts of the sprint %s subject into %s (%d sectioned stem(s):%s)\n",
		len(s.Record.Parts), s.Record.Sprint, base.ShownName(s.Dir), len(s.Sectioned), cut)
	return base.Result{}
}

// PartSubjectMap maps a sprint's subject: each file that differs from the base, the spec whole and any other
// in the parts that differ. The sprint's first map fixes the base and writes the subject manifest; every
// later one reads it there.
func PartSubjectMap(w base.World, ask PartSubjectAsk) (PartSubjectMapped, error) {
	m, bad := partSubjMap(w, ask)
	if bad != nil {
		return PartSubjectMapped{}, bad
	}
	return m, nil
}

// partSubjMap also gives, beside a refusal, what it had found by then.
func partSubjMap(w base.World, ask PartSubjectAsk) (m PartSubjectMapped, bad *PartDocRefusal) {
	sprint, ok := partSubjSprint(ask.Sprint)
	if !ok {
		return m, partSubjCannot("the sprint must be a number (got '%s')", sprint)
	}
	m.sprint, m.bytes = sprint, map[string][]byte{}
	m.bases, m.spots, m.gitDir = map[string]partDocBase{}, map[string]partDocSpot{}, map[string]string{}
	first := false // this map writes the manifest
	if ask.Manifest != "" {
		bad = partSubjFromManifest(w, ask.Manifest, &m)
	} else {
		first, bad = partSubjFromTree(w, ask.ReadOnly, &m)
	}
	if bad != nil {
		return m, bad
	}
	full, ok := partDocGitLine(w, m.Root, "rev-parse", "--verify", "--quiet", m.Base+"^{commit}")
	if !ok {
		return m, partSubjCannot("the base %s does not name a commit in %s", m.Base, m.Root)
	}
	m.Base = full
	if ask.Base != "" {
		out := partDocGit(w, m.Root, "rev-parse", "--verify", "--quiet", ask.Base+"^{commit}")
		if out.Err != nil || out.Exit != 0 && out.Exit != 1 { // 1 is git's answer for a name that names nothing
			return m, partSubjCannot("git cannot resolve --base %s in %s", ask.Base, m.Root)
		}
		if out.Exit != 0 || strings.TrimRight(string(out.Stdout), "\n") != full {
			return m, partSubjState("--base %s is not the subject's base %s (the manifest's, or the first map's merge-base); the base is read, never re-chosen", ask.Base, full)
		}
	}
	for _, f := range m.Files {
		at, ok, err := partSubjAt(w, m.Root, f.Path)
		var data []byte
		if ok && err == nil {
			data, err = base.ReadPlain(w.FS, at)
		}
		if !ok || err != nil {
			return m, partSubjCannot("cannot read the subject file %s", f.Path)
		}
		m.bytes[f.Stem] = data
	}
	for _, f := range m.Files {
		rows, bad := partSubjFile(w, m, f)
		if bad != nil {
			return m, bad
		}
		m.Rows = append(m.Rows, rows...)
	}
	if len(m.Rows) == 0 {
		return m, partSubjState("no subject file differs from the base %s; there is nothing to review", full)
	}
	if first {
		man := record.PartSubjectManifest{Sprint: sprint, Trunk: partSubjTrunk(w), Base: full, Files: m.Files}
		if err := w.FS.WriteFile(m.Manifest, record.PartSubjectManifestEncode(man), 0o644); err != nil {
			return m, partSubjCannot("cannot write the subject manifest %s", m.Manifest)
		}
	}
	m.Serial = partSubjNumber(m.Rows)
	return m, nil
}

// partSubjAt is the path every file call on a subject file uses: the file the system opens for the words a
// manifest holds, never those words cleaned as text. ok is false when no file is there; the error is a path that
// could not be looked at.
func partSubjAt(w base.World, root, rel string) (at string, ok bool, err error) {
	return partDocFileAt(w, root+"/"+rel)
}

// gitDirOf is the git directory of the root's repository, asked for once in a map; "" when git does not say.
func (m PartSubjectMapped) gitDirOf(w base.World) string {
	if dir, asked := m.gitDir[m.Root]; asked {
		return dir
	}
	dir, ok := partDocGitLine(w, m.Root, "rev-parse", "--absolute-git-dir")
	if !ok {
		return ""
	}
	if m.gitDir != nil {
		m.gitDir[m.Root] = dir
	}
	return dir
}

// partSubjFile is one file's rows; none when it is what the base holds.
func partSubjFile(w base.World, m PartSubjectMapped, f record.PartSubjectFile) ([]record.PartSubjectRow, *PartDocRefusal) {
	data := m.bytes[f.Stem]
	blob := m.Base + ":./" + f.Path
	held, ok := partDocHeld(w, m.Root, m.Base, f.Path)
	if !ok {
		return nil, partSubjCannot("git cannot say whether %s holds %s", m.Base, f.Path)
	}
	var known *partDocKnown // a file that is not held under this path may still be one: a directory on the way can be a link
	if held {
		old := partDocGit(w, m.Root, "cat-file", "blob", blob)
		if old.Err != nil || old.Exit != 0 {
			return nil, partSubjCannot("cannot read %s at %s", f.Path, m.Base)
		}
		if bytes.Equal(old.Stdout, data) {
			return nil, nil
		}
		known = &partDocKnown{root: m.Root, path: f.Path, commit: m.Base, data: old.Stdout}
	}
	if f.Stem == partSubjSpec {
		return partSubjRowsOf(f, data, PartDocMap{}), nil
	}
	if known != nil {
		known.git = m.gitDirOf(w)
	}
	file := m.Root + "/" + f.Path
	at, err := partDocAbs(w, file)
	if err != nil {
		return nil, partSubjCannot("cannot read the subject file %s", f.Path)
	}
	old, bad := partDocBaseOf(w, file, at, m.Base, m.spots, known)
	var dm PartDocMap
	if bad == nil {
		dm, bad = partDocMapBase(w, file, at, data, old)
	}
	if bad != nil {
		return nil, partSubjCannot("%s exited %d: %s", partSubjMapAt(f.Path, m.Base), bad.Exit, bad.Error())
	}
	m.bases[f.Path] = old
	return partSubjRowsOf(f, data, dm), nil
}

func partSubjTrunk(w base.World) string {
	if t := w.Env("AI_DLC_TRUNK"); t != "" {
		return t
	}
	return "main"
}

// partSubjOld says on standard error that a manifest's four files are served as they were recorded.
func partSubjOld(w base.World, manifest string) {
	fmt.Fprintf(w.Stderr, "SUBJECT: SKIP pre-era %s\n", base.ShownName(manifest))
}

// partSubjListed checks that every file a manifest names is there.
func partSubjListed(w base.World, m *PartSubjectMapped) *PartDocRefusal {
	for _, f := range m.Files {
		_, ok, err := partSubjAt(w, m.Root, f.Path)
		if err != nil {
			return partSubjCannot("cannot look at %s, which %s names, under %s", f.Path, m.Manifest, m.Root)
		}
		if !ok {
			return partSubjCannot("%s names %s, which is not a file under %s", m.Manifest, f.Path, m.Root)
		}
	}
	return nil
}

func partSubjBase(m *PartSubjectMapped, base string) *PartDocRefusal {
	if m.Base = base; base == "" {
		return partSubjState("%s records no base", m.Manifest)
	}
	return nil
}

// partSubjFromManifest takes the subject from a manifest alone. The root is the nearest directory above it
// that holds the first file it names.
func partSubjFromManifest(w base.World, file string, m *PartSubjectMapped) *PartDocRefusal {
	abs, is, err := partDocFileAt(w, file)
	if err != nil || !is {
		return partSubjCannot("no subject manifest at %s", file)
	}
	m.Manifest = abs
	raw, err := w.FS.ReadFile(abs)
	if err != nil {
		return partSubjCannot("cannot read %s", abs)
	}
	man := record.PartSubjectManifestParse(raw)
	m.Files = man.Files
	if partSubjHas(man.Files, partSubjOldStems) {
		partSubjOld(w, abs)
	} else if !partSubjHas(man.Files, partSubjStems) {
		return partSubjState("%s does not list the subject stems (%s) in order", abs, strings.Join(partSubjStems, " "))
	}
	first := man.Files[0].Path
	for d, _ := partDocDirBase(abs); d != "/"; d, _ = partDocDirBase(d) {
		_, ok, err := partSubjAt(w, d, first)
		if err != nil { // the root may be this one, so none above it is taken
			return partSubjCannot("cannot tell whether %s holds %s", d, first)
		}
		if ok {
			m.Root = d
			break
		}
	}
	if m.Root == "" {
		return partSubjCannot("no directory above %s holds %s", abs, first)
	}
	if bad := partSubjListed(w, m); bad != nil {
		return bad
	}
	if bad := partSubjBase(m, man.Base); bad != nil {
		return bad
	}
	if man.Sprint != m.sprint {
		return partSubjState("%s is not sprint %s's manifest", abs, m.sprint)
	}
	return nil
}

// partSubjFromTree derives the subject from the project and holds the sprint's manifest to it. first is true
// when there is no manifest yet and the base was taken from the trunk.
func partSubjFromTree(w base.World, readOnly bool, m *PartSubjectMapped) (first bool, bad *PartDocRefusal) {
	root, err := partDocPhysicalDir(w, w.Root)
	if err != nil {
		return false, partSubjCannot("the project root %s does not exist", w.Root)
	}
	m.Root = root
	specs := record.OutputName + "/specs/s" + m.sprint
	names, err := w.FS.ReadDir(root + "/" + specs)
	if err != nil && !base.NothingThere(err) { // no such directory: no spec
		return false, partSubjCannot("cannot list %s under %s", specs, root)
	}
	var found []string
	for _, n := range names {
		p := specs + "/" + n + "/SPEC.md"
		if strings.HasPrefix(n, ".") {
			continue
		}
		is, err := partDocIsFile(w, root+"/"+p)
		if err != nil {
			return false, partSubjCannot("cannot look at %s under %s", p, root)
		}
		if is {
			found = append(found, p)
		}
	}
	if len(found) != 1 {
		return false, partSubjState("%s/*/SPEC.md matches %d file(s) under %s; the subject takes exactly one spec kernel", specs, len(found), root)
	}
	plan := record.OutputName + "/planning-artifacts"
	m.Files = []record.PartSubjectFile{{Stem: partSubjSpec, Path: found[0]}, {Stem: "prd", Path: plan + "/prd.md"}}
	for _, f := range m.Files {
		is, err := partDocIsFile(w, root+"/"+f.Path)
		if err != nil {
			return false, partSubjCannot("cannot look at the subject file %s (%s)", f.Path, f.Stem)
		}
		if !is {
			return false, partSubjCannot("the subject file %s (%s) does not exist", f.Path, f.Stem)
		}
	}
	m.Manifest = root + "/" + plan + "/s" + m.sprint + "/" + partSubjManifestName
	made, err := partDocIsFile(w, m.Manifest)
	if err != nil { // never taken for the sprint's first map, which chooses the base and writes the manifest
		return false, partSubjCannot("cannot tell whether %s is there", m.Manifest)
	}
	if !made {
		return true, partSubjFirstBase(w, readOnly, m)
	}
	raw, err := w.FS.ReadFile(m.Manifest)
	if err != nil {
		return false, partSubjCannot("cannot read %s", m.Manifest)
	}
	man := record.PartSubjectManifestParse(raw)
	if partSubjHas(man.Files, partSubjOldStems) {
		m.Files = man.Files
		if bad := partSubjListed(w, m); bad != nil {
			return false, bad
		}
		partSubjOld(w, m.Manifest)
	} else if !partSubjSame(m.Files, man.Files) {
		return false, partSubjState("%s records a subject other than the one this tree derives (%svs %s); the subject moved under a running cycle",
			m.Manifest, partSubjList(man.Files), partSubjList(m.Files))
	}
	return false, partSubjBase(m, man.Base)
}

// partSubjFirstBase is the base of a sprint's first map: where its branch left the trunk.
func partSubjFirstBase(w base.World, readOnly bool, m *PartSubjectMapped) *PartDocRefusal {
	if readOnly {
		return partSubjState("no subject manifest at %s; the subject's first `%s` writes it", m.Manifest, base.Command(PartSubjectMapVerb, m.sprint))
	}
	trunk := partSubjTrunk(w)
	if _, ok := partDocGitLine(w, m.Root, "rev-parse", "--verify", "--quiet", trunk+"^{commit}"); !ok {
		return partSubjCannot("trunk '%s' does not resolve to a commit in %s; set AI_DLC_TRUNK if this project's trunk is not '%s'", trunk, m.Root, trunk)
	}
	base, ok := partDocGitLine(w, m.Root, "merge-base", trunk, "HEAD")
	if !ok || base == "" {
		return partSubjCannot("git merge-base %s HEAD has no answer in %s", trunk, m.Root)
	}
	m.Base = base
	return nil
}

// PartSubjectSplitDone is what a subject split left.
type PartSubjectSplitDone struct {
	Dir       string // the repair directory, with no link in it
	Sectioned []string
	Record    record.PartSubjectSplit
}

// PartSubjectSplit cuts the subject for repair: a sections directory for each file mapped into sections, a
// copy of each file that is one part, and last the .subject record that joins them. What it wrote is taken
// away again when it cannot finish.
func PartSubjectSplit(w base.World, sprint, dir, baseRef, expect string) (PartSubjectSplitDone, error) {
	none := PartSubjectSplitDone{}
	m, bad := partSubjMap(w, PartSubjectAsk{Sprint: sprint, Base: baseRef})
	if bad != nil {
		return none, bad
	}
	if m.Serial != "" {
		return none, partSubjState("the subject maps to one part; a one-part subject is repaired by one remediator, never split")
	}
	place, noPlace := partDocPlace(w, dir)
	if noPlace == nil {
		taken, err := partDocThere(w, place+"/.subject")
		if err != nil {
			return none, partSubjCannot("cannot tell whether %s/.subject already exists", dir)
		}
		if taken {
			return none, partSubjState("%s/.subject already exists; a split never overwrites", dir)
		}
	}
	if file, at := strings.CutPrefix(expect, "@"); at {
		path, err := partDocAbs(w, file)
		var data []byte
		if err == nil {
			data, err = w.FS.ReadFile(path)
		}
		if err != nil {
			return none, partSubjCannot("--expect-sha file %s does not exist", file)
		}
		expect = string(data)
	}
	var shas []record.PartSubjectSHA
	for _, f := range m.Files {
		shas = append(shas, record.PartSubjectSHA{Stem: f.Stem, SHA256: partDocSHA(m.bytes[f.Stem])})
	}
	if expect != "" {
		if bad := partSubjExpect(expect, shas); bad != nil {
			return none, bad
		}
	}
	if noPlace == nil && !partDirResolves(w, place) {
		// A split that could not be resolved once made is refused before anything is made.
		return none, partSubjCannot("cannot resolve %s", dir)
	}
	if noPlace != nil || w.FS.Mkdir(place, 0o755) != nil {
		return none, partSubjCannot("cannot create %s", dir)
	}
	real, err := partDocPhysicalDir(w, place)
	if err != nil {
		return none, partSubjCannot("cannot resolve %s", dir)
	}
	rel, in := strings.CutPrefix(real, m.Root+"/")
	if !in || !partSubjInside(w, dir, place) {
		return none, partSubjCannot("%s is not under the project root %s", dir, m.Root)
	}
	stems := partSubjOf(m.Rows, false)
	for _, stem := range stems {
		taken, err := partDocThere(w, real+"/"+stem+"/sections")
		if err != nil {
			return none, partSubjCannot("cannot tell whether %s/%s/sections already exists", dir, stem)
		}
		if taken {
			return none, partSubjState("%s/%s/sections already exists; a split never overwrites", dir, stem)
		}
	}
	cut, undo, bad := partSubjWrite(w, m, real, rel, stems, shas)
	if bad != nil {
		for i := len(undo) - 1; i >= 0; i-- {
			undo[i]()
		}
		return none, bad
	}
	return PartSubjectSplitDone{Dir: real, Sectioned: stems, Record: partSubjRecord(m, rel, shas, partSubjParts(cut))}, nil
}

// partSubjInside says whether a directory made at place is under the project root by the names both were asked
// for: one asked for by another name than the root's is not.
func partSubjInside(w base.World, dir, place string) bool {
	stored, root, err := base.PhysicalPathAsked(w.FS, w.Cwd, w.Root)
	if err != nil {
		return false
	}
	if _, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, dir); err == nil {
		return strings.HasPrefix(asked, root+"/")
	}
	// Dots after a directory that is not there: no name on the way may be another than the stored one.
	for at := dir; ; at, _ = partDocDirBase(at) {
		if _, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, at); err == nil && !held {
			return false
		}
		if at == "." || at == "/" {
			break
		}
	}
	_, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, place)
	return err == nil && held && root == stored
}

func partSubjParts(cut map[string]PartDocSplit) map[string][]record.PartSectionRow {
	out := map[string][]record.PartSectionRow{}
	for stem, s := range cut {
		out[stem] = s.Manifest.Parts()
	}
	return out
}

// partSubjMake makes a directory, and gives what takes it away again: nothing when something had its name
// before.
func partSubjMake(w base.World, dir string) (undo func(), err error) {
	undo = func() {}
	if _, there := w.FS.Lstat(dir); errors.Is(there, fs.ErrNotExist) {
		undo = func() { w.FS.Remove(dir) }
	}
	return undo, w.FS.Mkdir(dir, 0o755)
}

// partSubjKeep writes a copy, and gives what takes it away again, or puts back the file that had its name.
func partSubjKeep(w base.World, path string, data []byte, mode uint32) (undo func(), err error) {
	if path, err = base.PhysicalPath(w.FS, w.Cwd, path); err != nil { // a link there is written through
		return nil, err
	}
	undo = func() { w.FS.Remove(path) }
	st, err := w.FS.Lstat(path)
	if err == nil {
		was, err := w.FS.ReadFile(path)
		if err != nil {
			return nil, err
		}
		undo = func() { w.FS.WriteFile(path, was, st.Mode) }
	} else if !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	if err := w.FS.WriteFile(path, data, mode); err != nil {
		return nil, err
	}
	return undo, nil
}

// partSubjMapAt is a document mapped at the subject's base, written as the verb takes it.
func partSubjMapAt(doc, at string) string {
	return "`" + base.Command(PartMapVerb, base.ShellWord(doc), "--scope-ref", base.ShellWord(at)) + "`"
}

// partSubjSplitAt is a document split into a directory, written as the verb takes it.
func partSubjSplitAt(doc, dir, at string) string {
	return "`" + base.Command(PartSplitVerb, base.ShellWord(doc), base.ShellWord(dir), "--scope-ref", base.ShellWord(at)) + "`"
}

// partSubjWrite writes a subject split's files. It gives back the sections made and, also beside a refusal,
// the steps that take away what it wrote, to be run last first: only what this run made is on them.
func partSubjWrite(w base.World, m PartSubjectMapped, real, rel string, stems []string, shas []record.PartSubjectSHA) (cut map[string]PartDocSplit, undo []func(), bad *PartDocRefusal) {
	cut = map[string]PartDocSplit{}
	path := map[string]string{}
	for _, f := range m.Files {
		path[f.Stem] = f.Path
	}
	for _, stem := range stems {
		if _, err := w.FS.Lstat(real + "/" + stem); errors.Is(err, fs.ErrNotExist) {
			undo = append(undo, func() { w.FS.Remove(real + "/" + stem) }) // the split below makes it
		}
		var read *partDocBase
		if old, asked := m.bases[path[stem]]; asked {
			read = &old
		}
		s, err := partDocSplitFrom(w, m.Root+"/"+path[stem], real+"/"+stem, "", m.Base, read)
		if err != nil {
			ran := partSubjSplitAt(path[stem], rel+"/"+stem, m.Base)
			bad := partSubjState("%s failed: %v", ran, err)
			if r, ok := err.(*PartDocRefusal); ok {
				bad.Exit = r.Exit
				bad.Reason = fmt.Sprintf("%s exited %d: %v", ran, r.Exit, err)
			}
			return cut, undo, bad
		}
		if s.Serial == "" {
			cut[stem] = s
			undo = append(undo, func() { partDocUnsplit(w, s.Sections, s.Manifest) })
		}
		if !partSubjReproduces(stem, m.Rows, s.Manifest.Parts()) {
			return cut, undo, partSubjState("the split of %s does not reproduce its map rows; the file moved during the split", path[stem])
		}
	}
	for _, stem := range partSubjOf(m.Rows, true) {
		file, _, err := partSubjAt(w, m.Root, path[stem])
		var st base.Info
		if err == nil {
			st, err = w.FS.Stat(file)
		}
		var back func()
		if err == nil {
			back, err = partSubjMake(w, real+"/.before")
			undo = append(undo, back)
		}
		if err == nil {
			if back, err = partSubjKeep(w, real+"/.before/"+stem, m.bytes[stem], st.Mode); err == nil {
				undo = append(undo, back)
			}
		}
		if err != nil {
			return cut, undo, partSubjCannot("cannot keep the pre-repair copy of %s in %s/.before", path[stem], real)
		}
	}
	for _, f := range m.Files { // the hashes recorded are of the bytes mapped: they must still be the files'
		at, there, err := partSubjAt(w, m.Root, f.Path)
		moved := !there
		if err == nil && there {
			moved, err = partDocAgain(w, at, m.bytes[f.Stem])
		}
		if err != nil {
			return cut, undo, partSubjCannot("cannot read %s again after the split", f.Path)
		}
		if moved {
			return cut, undo, partSubjState("%s moved during the split", f.Path)
		}
	}
	text := record.PartSubjectSplitEncode(partSubjRecord(m, rel, shas, partSubjParts(cut)))
	if err := w.FS.WriteFile(real+"/.subject", text, 0o644); err != nil {
		return cut, undo, partSubjCannot("cannot write %s/.subject", real)
	}
	return cut, undo, nil
}

// PartSubjectAssembled is one file of a subject put back together.
type PartSubjectAssembled struct {
	Stem string
	PartDocAssembly
}

// Line is the answer as printed, with no newline.
func (a PartSubjectAssembled) Line() string { return a.Stem + " " + a.PartDocAssembly.Line() }

// PartSubjectAssemble assembles every file a subject split cut, in order. A second run changes nothing. A
// refusal comes with the files assembled before it.
func PartSubjectAssemble(w base.World, dir string) (done []PartSubjectAssembled, err error) {
	file := dir + "/.subject"
	at, is, err := partDocFileAt(w, file)
	if err != nil || !is {
		return nil, partSubjCannot("no subject split record at %s; run `%s` first", file, base.Command(PartSubjectSplitVerb, "<N>", base.ShellWord(dir)))
	}
	raw, err := w.FS.ReadFile(at)
	if err != nil {
		return nil, partSubjCannot("cannot read %s", file)
	}
	rec, err := record.PartSubjectSplitParse(raw)
	if err != nil {
		return nil, partSubjCannot("cannot read %s: %v", file, err)
	}
	last := ""
	for _, p := range rec.Parts {
		if p.Section == "-" || p.Stem == last {
			continue
		}
		last = p.Stem
		a, err := PartAssemble(w, dir+"/"+p.Stem, false)
		if err != nil {
			bad := partSubjState("the sections of %s did not assemble; the stems before it are assembled and a re-run answers UNCHANGED for them", p.Stem)
			if r, ok := err.(*PartDocRefusal); ok {
				bad.Cause, bad.Exit = r, r.Exit
			}
			return done, bad
		}
		done = append(done, PartSubjectAssembled{p.Stem, a})
	}
	return done, nil
}
