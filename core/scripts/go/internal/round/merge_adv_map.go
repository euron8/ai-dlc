package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

func init() {
	base.Register(base.Verb{Name: MergeMapVerb, Usage: "[--derived] [--document <path> | --subject <N> [--base <sha>]] <shard-dir>", Run: MergeMap})
}

// MergeMap prints the ordinal map a merge of a shard directory demands, one row a part: what the briefs of
// the pass are cut from. With --derived it prints the rows this pass owes, and says on standard error which
// pass they were derived from. Values: `ordinals` are the ordinals printed, one a line; with --derived `from`
// is the file name of the pass before, "" for none, and `full` why every row is owed, "" for a narrowed set.
func MergeMap(w base.World, args []string) base.Result {
	a, usage, refusal := mergeAdvMainParse(args, true)
	if usage {
		return base.Usage(w, MergeMapVerb)
	}
	if refusal != "" {
		return mergeAdvMainEnd(w, mergeAdvMainNo("%s", refusal), false)
	}
	m, stop := mergeAdvMapBuild(w, a)
	if stop == nil && a.Derived {
		stop = mergeAdvMapDerive(w, &m)
	}
	if stop != nil {
		return mergeAdvMainEnd(w, stop, false)
	}
	values := map[string]string{"ordinals": strings.Join(m.Owed, "\n")}
	if a.Derived {
		values["from"], values["full"] = m.From, m.Full
		if head := mergeAdvMapHead(m); head != "" {
			mergeSay(w.Stderr, "%s", head)
		}
	}
	fmt.Fprint(w.Stdout, mergeAdvMapText(m))
	return base.Result{Values: values}
}

// mergeAdvMapBuild finds the shard directory, refuses one that is not for this kind of merge, and maps what
// the pass reviews.
func mergeAdvMapBuild(w base.World, a mergeAdvMainArgs) (m mergeAdvMapped, stop *mergeAdvMainStop) {
	if a.Mode == mergeAdvDeriveDocument {
		at, ok, err := mergeAdvPlaceFile(w, a.Document)
		if ok {
			_, ok, err = mergeAdvPlaceRead(w, at)
		}
		if err != nil {
			return m, mergeAdvMainCannot("--document %s cannot be read: %v", a.Document, err)
		}
		if !ok {
			return m, mergeAdvMainNo("--document %s is not a readable file; pass the path of the document the shards were split from", mergeAdvHdrOr(a.Document, "<empty>"))
		}
		a.Document = at
	}
	at, refusal, err := mergeAdvPlaceLocate(w, a.Dir)
	if err != nil {
		return m, mergeAdvMainCannot("%v", err)
	}
	if refusal != "" {
		return m, mergeAdvMainNo("%s", refusal)
	}
	if m, refusal = mergeAdvMapPlace(a, at); refusal != "" {
		return m, mergeAdvMainNo("%s", refusal)
	}
	if m.Phys, err = mergePhysical(w, at.SprintDir); err != nil {
		return m, mergeAdvMainCannot("the sprint directory %s does not resolve: %v", at.SprintDir, err)
	}
	if a.Mode == mergeAdvDeriveDocument {
		if stop = mergeAdvMapNoSubjectFile(w, m); stop != nil {
			return m, stop
		}
	}
	if refusal = mergeAdvMapSprint(m); refusal != "" {
		return m, mergeAdvMainNo("%s", refusal)
	}
	switch a.Mode {
	case mergeAdvDeriveSubject:
		stop = mergeAdvMapSubject(w, &m)
	case mergeAdvDeriveDocument:
		stop = mergeAdvMapDocument(w, &m)
	default:
		if m.Stories, err = mergeAdvStoriesDir(w, at.SprintDir, m.Artifact); err != nil {
			return m, mergeAdvMainCannot("%v", err)
		}
		is, err := mergeAdvPlaceIsDir(w, m.Stories)
		if err != nil {
			return m, mergeAdvMainCannot("the artifact under review %s cannot be read: %v", m.Stories, err)
		}
		if !is {
			return m, mergeAdvMainNo("the artifact under review %s is not a directory; a single-file artifact is sharded only by section, with --document", m.Stories)
		}
		if m.Units, refusal, err = mergeAdvSubjFilesMap(w, m.Stories); err != nil {
			return m, mergeAdvMainCannot("%v", err)
		}
		if refusal != "" {
			return m, mergeAdvMainNo("%s", refusal)
		}
		var rows []string
		for _, u := range m.Units {
			rows = append(rows, u.Ordinal+"\t"+u.Name)
		}
		m.mergeAdvMapTake(rows)
	}
	return m, stop
}

// mergeAdvMapNoSubjectFile refuses a document that is a file of the sprint's requirements subject: its review
// is the subject's, under one series. A manifest whose files are under no directory above it names none.
func mergeAdvMapNoSubjectFile(w base.World, m mergeAdvMapped) *mergeAdvMainStop {
	manifest := m.At.SprintDir + "/requirements-subject" + ".md"
	at, ok, err := mergeAdvPlaceFile(w, manifest)
	if err != nil {
		return mergeAdvMainCannot("cannot read %s: %v", manifest, err)
	}
	if !ok {
		return nil
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return mergeAdvMainCannot("cannot read %s: %v", manifest, err)
	}
	first := mergeAdvSubjFirst(data)
	if first == "" {
		return nil
	}
	root := ""
	for d := m.Phys; d != "/" && d != "."; d, _ = mergeAdvPlaceSplit(d) {
		_, ok, err := mergeAdvPlaceFile(w, d+"/"+first)
		if err != nil {
			return mergeAdvMainCannot("cannot read %s: %v", d+"/"+first, err)
		}
		if ok {
			root = d
			break
		}
	}
	if root == "" {
		return nil
	}
	// The document is one of the subject's files when both lead to one file, however each is named.
	document, err := mergeAdvMapFile(w, m.Document)
	if err != nil {
		return mergeAdvMainCannot("cannot read %s: %v", m.Document, err)
	}
	for _, f := range mergeAdvMapNames(data) {
		file, err := mergeAdvMapFile(w, root+"/"+f[1])
		if err != nil && !mergePathGone(err) {
			return mergeAdvMainCannot("cannot read %s: %v", root+"/"+f[1], err)
		}
		if err == nil && (file[0] == document[0] || file[1] == document[1]) {
			_, sprint := mergeAdvPlaceSplit(m.At.SprintDir)
			return mergeAdvMainNo("--document %s is the '%s' file of the requirements subject (%s); merge the subject with --subject %s, never one of its files by --document",
				m.Document, f[0], manifest, strings.TrimPrefix(sprint, "s"))
		}
	}
	return nil
}

// mergeAdvMapFile is a file as its directory holds its name and as it was asked for; the file is not followed.
func mergeAdvMapFile(w base.World, given string) (at [2]string, err error) {
	if at[0], err = base.PhysicalFile(w.FS, w.Cwd, given); err != nil {
		return at, err
	}
	dir, name := mergeAdvPlaceSplit(given)
	if dir, err = mergePhysical(w, dir+"/."); err != nil {
		return at, err
	}
	at[1] = strings.TrimSuffix(dir, "/") + "/" + name
	return at, nil
}

// mergeAdvMapSubject maps the requirements subject under the base its manifest records.
func mergeAdvMapSubject(w base.World, m *mergeAdvMapped) *mergeAdvMainStop {
	manifest, ok, err := mergeAdvSubjManifest(w, m.At.SprintDir)
	if err != nil {
		return mergeAdvMainCannot("the subject manifest of %s cannot be read: %v", m.At.SprintDir, err)
	}
	command := mergeCommand(shard.PartSubjectMapVerb, m.Subject)
	if !ok {
		return mergeAdvMainNo("no subject manifest at %s; the subject's first %s writes it", m.At.SprintDir+"/requirements-subject"+".md", command)
	}
	if m.Mapped, err = shard.PartSubjectMap(w, shard.PartSubjectAsk{Sprint: m.Subject, Base: m.Base, Manifest: manifest}); err != nil {
		return mergeAdvMapShard(command, err)
	}
	text := strings.TrimSuffix(m.Mapped.Text(), "\n")
	if m.Mapped.Serial != "" {
		return mergeAdvMainNo("the sprint %s subject maps to one part (%s); a one-part subject is reviewed by one adversary and never merged", m.Subject, text)
	}
	if len(m.Mapped.Rows) < 2 {
		return mergeAdvMainNo("%s printed %d part(s); a subject merge needs two or more", command, len(m.Mapped.Rows))
	}
	m.mergeAdvMapTake(strings.Split(text, "\n"))
	refusal := ""
	if m.Root, m.Stems, refusal, err = mergeAdvSubjStems(w, manifest); err != nil {
		return mergeAdvMainCannot("%v", err)
	}
	if refusal != "" {
		return mergeAdvMainNo("%s", refusal)
	}
	for _, s := range m.Stems {
		m.ShaList += " " + s.Stem + mergeAdvMapPair + s.SHA256
	}
	return nil
}

// mergeAdvMapDocument maps the document and hashes it.
func mergeAdvMapDocument(w base.World, m *mergeAdvMapped) *mergeAdvMainStop {
	command := mergeCommand(shard.PartMapVerb, base.ShellWord(m.Document))
	d, err := shard.PartSections(w, m.Document, "")
	if err != nil {
		return mergeAdvMapShard(command, err)
	}
	text := strings.TrimSuffix(d.Text(), "\n")
	if d.Serial != "" {
		return mergeAdvMainNo("%s does not partition (%s); a SERIAL document is reviewed by one adversary and never merged", m.Document, text)
	}
	if len(d.Rows) < 2 {
		return mergeAdvMainNo("%s printed %d part(s); a section merge needs two or more", command, len(d.Rows))
	}
	m.mergeAdvMapTake(strings.Split(text, "\n"))
	ok := false
	if m.DocSHA, ok, err = mergeAdvKeysSha(w, m.Document); !ok || err != nil {
		return mergeAdvMainCannot("cannot hash %s", m.Document)
	}
	return nil
}

// mergeAdvMapDerive hashes the parts a later pass will be held to, and narrows the map to what this pass
// owes. An elicitation round has neither.
func mergeAdvMapDerive(w base.World, m *mergeAdvMapped) *mergeAdvMainStop {
	if m.Elicitation {
		return nil
	}
	if m.Mode != mergeAdvDeriveFiles {
		if stop := mergeAdvMapHash(w, m); stop != nil {
			return stop
		}
	}
	var repo convEraRepo // nothing is written between the two eras asked of this series
	bound, err := mergeAdvDeriveBound(w, m.Phys, mergeAdvMapEraName(*m), m.Artifact, &repo)
	if errors.Is(err, errMergeAdvDeriveParent) {
		return mergeAdvMainNo("shard directory %s: %v", m.Dir, err)
	}
	if err != nil {
		return mergeAdvMainCannot("the derived set did not run: %v", err)
	}
	if !bound {
		return nil
	}
	got := mergeAdvDeriveOut{Full: mergeAdvDeriveFilesFull}
	if m.Mode == mergeAdvDeriveFiles {
		got.Pred, err = mergeAdvDerivePred(w, m.Phys, m.Artifact, m.PassN)
	} else {
		got, err = mergeAdvDeriveSet(w, mergeAdvDeriveIn{Mode: m.Mode, SprintDir: m.Phys, Named: mergeAdvMapEraName(*m), Artifact: m.Artifact, Pass: m.PassN,
			Map: m.Rows, PartSha: m.PartSha, PartRun: m.PartRun}, &repo)
	}
	if errors.Is(err, errMergeAdvDeriveCounts) {
		return mergeAdvMainNo("the derived set did not run: %v", err)
	}
	if err != nil {
		return mergeAdvMainCannot("the derived set did not run: %v", err)
	}
	if got.Pred == "" {
		return nil
	}
	_, m.From = mergeAdvPlaceSplit(got.Pred)
	if m.Full = got.Full; m.Full != "" {
		return nil
	}
	ok := false
	if m.Owed, ok = mergeAdvMapOwed(*m, got.Ordinals); !ok {
		return mergeAdvMainCannot("the derived set names an ordinal outside the map")
	}
	return nil
}

// mergeAdvMapHash fills the part digests, from the bytes the map was made of.
func mergeAdvMapHash(w base.World, m *mergeAdvMapped) *mergeAdvMainStop {
	var d shard.PartDocDigests
	var err error
	if m.Mode == mergeAdvDeriveDocument {
		d, err = shard.PartDigests(w, m.Document, m.DocSHA)
	} else {
		// The subject may lie in a second worktree, and the caller's GIT_DIR may rightly be the project's. Any other is
		// judged for the subject's own worktree.
		if own, err := base.OwnGitWorld(w, w.Root); err == nil {
			w = own
		}
		d, err = shard.PartDigestRows(w, m.Mapped)
	}
	if err != nil {
		return mergeAdvMapShard("hashing the parts of the map", err)
	}
	if m.Mode == mergeAdvDeriveSubject {
		for i, f := range m.Mapped.Files {
			sha, ok, err := mergeAdvKeysSha(w, m.Mapped.Root+"/"+f.Path)
			if err != nil {
				return mergeAdvMainCannot("cannot hash %s: %v", f.Path, err)
			}
			if !ok || i >= len(m.Stems) || sha != m.Stems[i].SHA256 {
				return mergeAdvMainNo("%s moved while the subject's parts were hashed", f.Path)
			}
		}
	}
	ok := false
	if m.PartSha, m.PartRun, ok = mergeAdvMapDigests(m.Ordinals, d); !ok {
		return mergeAdvMainNo("the part digests are of other parts than the ordinal map (%d digests, %d rows)", len(d.Parts), len(m.Rows))
	}
	return nil
}
