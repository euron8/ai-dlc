package checks

import (
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

// adjudDeriveWait is how long the derivations of a gate's subjects may take. Past it they are unrun, and
// nothing is carried on them.
const adjudDeriveWait = 120 * time.Second

// adjudPruned: directories no walk goes into.
func adjudPruned(name string) bool { return name == ".git" || name == "node_modules" }

// adjudSubject reads what the checks of one gate pass are judged over. The set of files is the gate's, not a
// check's.
type adjudSubject struct {
	w      base.World
	m      AdjudMap
	schema string // the schema's path
	gate   string // the gate type
	sprint string
	soft   bool // a malformed declaration of roots is a note and reads as no roots
	names  map[string][]string
	rootsQ *[]string
	nowQ   *adjudSubjectNow
	// real holds, for a file recorded by a path through a link, its other names from the project's root: below
	// the resolved directory it was met in, and with no link at all. An exclusion that names any of them leaves
	// the file out; the file stays recorded, and hashed, under the path it was met by.
	// A chain of links is resolved whole: any middle name other than these is not tested, and an exclusion that
	// names only such a one does not hold.
	real map[string][]string
}

// adjudSubjectNow is the files with their hashes, and the one hash over all of them.
type adjudSubjectNow struct {
	files    []record.AdjudSubjectFile
	combined string
}

func (s *adjudSubject) abs(rel string) string { return strings.TrimRight(s.w.Root, "/") + "/" + rel }

// roots is the gate type's read roots: the project's own extension file for it, else the map's list, else none.
func (s *adjudSubject) roots() ([]string, error) {
	if s.rootsQ != nil {
		return *s.rootsQ, nil
	}
	roots, bad, err := s.readRoots()
	if err != nil {
		return nil, err
	}
	if bad != "" {
		if !s.soft {
			return nil, errors.New(bad)
		}
		checksSay(s.w.Stderr, "NOTE: %s. It reads as no read_roots here.\n", bad)
		roots = nil
	}
	s.rootsQ = &roots
	return roots, nil
}

// readRoots reads the declarations. bad is what is wrong with one that was read; an error is one that cannot be read.
func (s *adjudSubject) readRoots() (roots []string, bad string, err error) {
	if n, ok := s.m.Top["read_roots"]; ok {
		if n.Kind != AdjudMapMap {
			return nil, "READ-ROOTS-MAP: read_roots of the enforcement map is not a map", nil
		}
		r := &adjudMapRow{fields: n.Map}
		roots = r.texts(s.gate)
		if r.err != nil {
			return nil, "READ-ROOTS-MAP: " + r.err.Error(), nil
		}
	}
	path := s.m.Path[:strings.LastIndexByte(s.m.Path, '/')+1] + manifestRootsName
	data, err := checksReadFile(s.w, path)
	if err != nil && !checksAbsent(s.w, path, err) {
		return nil, "", checksErrorf("READ-ROOTS-EXTENSION: %w", err)
	}
	if err == nil {
		own, ok := manifestReadRoots(data)
		for _, list := range own {
			ok = ok && len(list) > 0
		}
		if !ok {
			return nil, "READ-ROOTS-EXTENSION: " + path + " is not an object of lists of text, none empty, keyed by gate type", nil
		}
		if list, has := own[s.gate]; has {
			roots = list
		}
	}
	for _, t := range roots {
		if strings.Contains(strings.TrimSuffix(t, "/**"), "**") {
			return nil, fmt.Sprintf("READ-ROOTS-GLOB: the root %q for %s uses ** other than as a last /**", t, s.gate), nil
		}
	}
	return roots, "", nil
}

// list is a directory's names, asked once. One that is not there has none.
func (s *adjudSubject) list(rel string) ([]string, error) {
	if n, ok := s.names[rel]; ok {
		return n, nil
	}
	n, err := s.w.FS.ReadDir(s.abs(rel))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, checksErrorf("CARRY-UNREADABLE: the directory %s cannot be read: %v", rel, err)
	}
	if s.names == nil {
		s.names = map[string][]string{}
	}
	s.names[rel] = n
	return n, nil
}

// stat looks at a path: the zero Info when nothing is there. What cannot be looked at is an error.
func (s *adjudSubject) stat(rel string) (base.Info, error) {
	st, _, err := checksStat(s.w, s.abs(rel))
	if err != nil {
		return st, checksErrorf("CARRY-UNREADABLE: %s cannot be looked at: %v", rel, err)
	}
	return st, nil
}

func (s *adjudSubject) isDir(rel string) (bool, error) {
	st, err := s.stat(rel)
	return st.IsDir, err
}

func adjudFold(s string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + 'a' - 'A'
		}
		return r
	}, s)
}

// spelled is a path with each name written as its directory lists it, so that one file has one path on a disk
// that ignores case. A name the directory does not list keeps its own spelling.
func (s *adjudSubject) spelled(parts []string) ([]string, error) {
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		dir := strings.Join(out, "/")
		var names []string
		if !adjudMagic(p) {
			is, err := s.isDir(dir)
			if err == nil && is {
				names, err = s.list(dir)
			}
			if err != nil {
				return nil, err
			}
		}
		if len(names) > 0 && !slices.Contains(names, p) {
			for _, n := range names {
				if adjudFold(n) != adjudFold(p) {
					continue
				}
				if same, err := s.w.FS.SameFile(s.abs(adjudUnder(dir, n)), s.abs(adjudUnder(dir, p))); err == nil && same {
					p = n
					break
				}
			}
		}
		out = append(out, p)
	}
	return out, nil
}

func adjudUnder(dir, name string) string {
	if dir == "" {
		return name
	}
	return dir + "/" + name
}

// resolved is where a path of the project leads once no link is in it, from the project's root: "." for the root
// itself, "" for a place outside the project, whose names say nothing about the project's own. whole says that
// the place is the root or a directory above it.
//
// A path that cannot be resolved reads as "" too, and the name it would have given is not tested; the other
// names of the file are (add). That is no lost refusal: base.PhysicalPath refuses a path through a directory of
// the project that may be entered but not listed, and a link through one leads to files that can be read. A name
// not tested can only leave a file in, and a file more only makes a subject move (adjudWords); what cannot be
// read the walk and the hash refuse.
func (s *adjudSubject) resolved(rel string) (real string, whole bool) {
	root, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.w.Root)
	if err != nil {
		return "", false
	}
	phys, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.abs(rel))
	if err != nil {
		return "", false
	}
	if phys == root {
		return ".", true
	}
	if below, ok := strings.CutPrefix(phys, strings.TrimRight(root, "/")+"/"); ok {
		return below, false
	}
	return "", strings.HasPrefix(root, strings.TrimRight(phys, "/")+"/")
}

// add records a file by the path it was met by. dir is its directory as resolved gives it; link says that the
// last name may be a link.
func (s *adjudSubject) add(rel, dir string, link bool, into map[string]bool) {
	into[rel] = true
	var other []string
	if dir != "" {
		other = append(other, strings.TrimPrefix(dir+"/"+rel[strings.LastIndexByte(rel, '/')+1:], "./"))
	}
	if link {
		real, _ := s.resolved(rel)
		other = append(other, real)
	}
	other = slices.DeleteFunc(other, func(p string) bool { return p == "" || p == rel })
	if len(other) == 0 {
		return
	}
	if s.real == nil {
		s.real = map[string][]string{}
	}
	s.real[rel] = other
}

// addNamed records a file that was named, not met in a walk.
func (s *adjudSubject) addNamed(rel string, into map[string]bool) {
	dir, _ := s.resolved(rel[:strings.LastIndexByte(rel, '/')+1])
	s.add(rel, dir, true, into)
}

// walk adds every file below a directory; real is the directory as resolved gives it. A link to a directory is
// not followed, so what is below real is where each file is.
func (s *adjudSubject) walk(rel, real string, into map[string]bool) error {
	names, err := s.list(rel)
	if err != nil {
		return err
	}
	for _, n := range names {
		p := adjudUnder(rel, n)
		st, err := s.w.FS.Lstat(s.abs(p))
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return checksErrorf("CARRY-UNREADABLE: %s cannot be read: %v", p, err)
		}
		switch {
		case st.IsDir && adjudPruned(n):
		case st.IsDir:
			below := real
			if real != "" {
				below = strings.TrimPrefix(real+"/"+n, "./")
			}
			if err := s.walk(p, below, into); err != nil {
				return err
			}
		default:
			if st.IsLink {
				if is, err := s.isDir(p); err == nil && is {
					continue
				}
			}
			s.add(p, real, st.IsLink, into) // a link that cannot be followed is a file here, and hash refuses it
		}
	}
	return nil
}

// glob adds every plain file the names of a pattern lead to.
func (s *adjudSubject) glob(at string, parts []string, into map[string]bool) error {
	if len(parts) == 0 {
		st, err := s.stat(at)
		if err == nil && st.IsRegular {
			into[at] = true
		}
		return err
	}
	if !adjudMagic(parts[0]) {
		sp, err := s.spelled(append(adjudParts(at), parts[0]))
		if err != nil {
			return err
		}
		return s.glob(strings.Join(sp, "/"), parts[1:], into)
	}
	if is, err := s.isDir(at); err != nil || !is {
		return err
	}
	names, err := s.list(at)
	if err != nil {
		return err
	}
	for _, n := range names {
		if adjudMatch(parts[0], n) {
			if err := s.glob(adjudUnder(at, n), parts[1:], into); err != nil {
				return err
			}
		}
	}
	return nil
}

// expand adds the files a template names.
func (s *adjudSubject) expand(template string, into map[string]bool) error {
	t, err := adjudFill(template, s.sprint)
	if err != nil || t.slash || t.dot {
		return err
	}
	if !t.tree && slices.ContainsFunc(t.parts, adjudMagic) {
		return s.glob("", t.parts, into)
	}
	top, err := s.spelled(t.parts)
	if err != nil {
		return err
	}
	rel := strings.Join(top, "/")
	st, err := s.stat(rel)
	if err != nil {
		return err
	}
	if t.tree && st.IsDir {
		real, _ := s.resolved(rel)
		return s.walk(rel, real, into)
	} else if !t.tree && st.IsRegular {
		s.addNamed(rel, into)
	}
	return nil
}

// rootFiles is every file under the gate's read roots.
func (s *adjudSubject) rootFiles() (map[string]bool, error) {
	roots, err := s.roots()
	if err != nil {
		return nil, err
	}
	files := map[string]bool{}
	for _, t := range roots {
		if err := s.expand(t, files); err != nil {
			return nil, err
		}
	}
	return files, nil
}

func (s *adjudSubject) gone(rel string) bool {
	_, err := s.w.FS.Lstat(s.abs(rel))
	return errors.Is(err, fs.ErrNotExist)
}

// markdown is the whole paths of the Markdown files of a set that are still there.
func (s *adjudSubject) markdown(files map[string]bool) []string {
	var out []string
	for f := range files {
		if strings.HasSuffix(f, ".md") && !s.gone(f) {
			out = append(out, s.abs(f))
		}
	}
	slices.Sort(out)
	return out
}

// operands is the files the derivations recorded in a set of files read.
func (s *adjudSubject) operands(files map[string]bool) (map[string]bool, error) {
	out := map[string]bool{}
	md := s.markdown(files)
	if len(md) == 0 {
		return out, nil
	}
	listed, err := derive.List(s.w, derive.Options{Targets: md, Root: s.w.Root})
	if again := s.markdown(files); err != nil && len(again) < len(md) {
		listed, err = derive.List(s.w, derive.Options{Targets: again, Root: s.w.Root}) // one went while they were read
	}
	if err != nil {
		return nil, checksErrorf("CARRY-DERIVATION-LIST: %v", err)
	}
	for _, l := range listed {
		for _, word := range adjudWords(l.Command) {
			if strings.HasPrefix(word, "/") || slices.Contains(strings.Split(word, "/"), "..") ||
				strings.ContainsRune(word, 0) {
				continue
			}
			parts := adjudParts(word)
			if len(parts) == 0 {
				continue // the project itself, which is as often a pattern
			}
			if adjudMagic(word) {
				if err := s.glob("", parts, out); err != nil {
					return nil, err
				}
			}
			st, err := s.stat(strings.Join(parts, "/"))
			if err != nil {
				return nil, err
			}
			if !st.IsDir && !st.IsRegular {
				continue
			}
			if parts, err = s.spelled(parts); err != nil {
				return nil, err
			}
			rel := strings.Join(parts, "/")
			if st.IsRegular {
				s.addNamed(rel, out)
				continue
			}
			real, whole := s.resolved(rel)
			if whole {
				continue // a link to the project itself, or to a directory that holds it
			}
			if slices.ContainsFunc(parts, adjudPruned) || slices.ContainsFunc(strings.Split(real, "/"), adjudPruned) {
				continue
			}
			if err := s.walk(rel, real, out); err != nil {
				return nil, err
			}
		}
	}
	return out, nil
}

// spec is the files that decide how a check is judged, those that are there.
func (s *adjudSubject) spec() ([]string, error) {
	var out []string
	for _, rels := range [][]string{ // the first of each that is there
		{".claude/skills/ai-dlc/steps/gate-validation.md", "core/skills/ai-dlc/steps/gate-validation.md"},
		{".claude/team-roles/gate-adjudicator.md", "core/team-roles/gate-adjudicator.md"},
		{"VERSION"}, {".claude/.ai-dlc-version"},
	} {
		for _, r := range rels {
			st, err := s.stat(r)
			if err != nil {
				return nil, err
			}
			if st.IsRegular {
				out = append(out, r)
				break
			}
		}
	}
	root, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.w.Root)
	if err != nil {
		return nil, err
	}
	for _, p := range []string{s.m.Path, s.schema} {
		phys, err := base.PhysicalPath(s.w.FS, s.w.Cwd, p)
		if err != nil {
			return nil, err
		}
		out = append(out, strings.TrimPrefix(phys, root+"/"))
	}
	return out, nil
}

// now hashes the subject as it stands. A file that went since it was listed is no member; one that is there and
// cannot be read is an error.
func (s *adjudSubject) now() (adjudSubjectNow, error) {
	if s.nowQ != nil {
		return *s.nowQ, nil
	}
	// What an earlier listing of the roots left: another process can write while derivations runs its commands. A
	// carry plan asks for the derivations first and then for this; the check of a planned carry asks for this
	// first, on a subject of its own, and refuses a hash that is not the planned one. The roots read from the
	// declarations, s.rootsQ, are kept across the two. What is written while this runs can still be missed.
	s.real = nil
	s.names = nil
	files, err := s.rootFiles()
	if err != nil {
		return adjudSubjectNow{}, err
	}
	ops, err := s.operands(files)
	if err != nil {
		return adjudSubjectNow{}, err
	}
	for f := range ops {
		files[f] = true
	}
	for _, text := range s.m.CarryExclude {
		t, err := adjudFill(text, s.sprint)
		if err != nil {
			return adjudSubjectNow{}, err
		}
		if t.parts, err = s.spelled(t.parts); err != nil {
			return adjudSubjectNow{}, err
		}
		for f := range files {
			excluded := func(p string) bool { return adjudExcludes(t, strings.Split(p, "/")) }
			if excluded(f) || slices.ContainsFunc(s.real[f], excluded) {
				delete(files, f)
			}
		}
	}
	out := adjudSubjectNow{combined: record.AdjudEmptySubject}
	if len(files) > 0 {
		spec, err := s.spec()
		if err != nil {
			return adjudSubjectNow{}, err
		}
		if out, err = s.hash(files, spec); err != nil {
			return adjudSubjectNow{}, err
		}
	}
	s.nowQ = &out
	return out, nil
}

func (s *adjudSubject) hash(files map[string]bool, spec []string) (adjudSubjectNow, error) {
	all := slices.Clone(spec)
	for f := range files {
		all = append(all, f)
	}
	slices.Sort(all)
	var (
		out  adjudSubjectNow
		text strings.Builder
		own  int
	)
	for _, f := range slices.Compact(all) {
		path := f
		if !strings.HasPrefix(f, "/") {
			path = s.abs(f)
		}
		data, err := checksReadFile(s.w, path)
		if err != nil {
			if !slices.Contains(spec, f) && s.gone(f) {
				continue
			}
			return adjudSubjectNow{}, checksErrorf("CARRY-UNREADABLE: the subject file %s cannot be read: %v", f, err)
		}
		if files[f] {
			own++
		}
		sha := seal.Sha(data)
		out.files = append(out.files, record.AdjudSubjectFile{Path: f, SHA: sha})
		text.WriteString(f + "\x00" + sha + "\n")
	}
	if own == 0 {
		return adjudSubjectNow{combined: record.AdjudEmptySubject}, nil
	}
	out.combined = seal.Sha([]byte(text.String()))
	return out, nil
}

// derivations re-runs what the gate's files record they derived; "" when each came out the same.
func (s *adjudSubject) derivations() (string, error) {
	files, err := s.rootFiles()
	if err != nil {
		return "", err
	}
	md := s.markdown(files)
	if len(md) == 0 {
		return "", nil
	}
	run := func(md []string) derive.Report {
		return derive.Run(s.w, derive.Options{Targets: md, Root: s.w.Root, Deadline: s.w.Now().Add(adjudDeriveWait)})
	}
	r := run(md)
	if again := s.markdown(files); r.Refused != "" && len(again) < len(md) {
		r = run(again)
	}
	switch r.Outcome {
	case derive.OutcomeReproduce:
		return "", nil
	case derive.OutcomeStale:
		return "CARRY-DERIVATIONS-FAIL", nil
	}
	return "CARRY-DERIVATIONS-UNRUN", nil
}

// record is the subject as the record of a pass holds it, one combined hash for each declared check.
func (s *adjudSubject) record(declared []string) ([]byte, error) {
	out := record.AdjudSubjects{Combined: map[string]string{}}
	if len(declared) > 0 {
		now, err := s.now()
		if err != nil {
			return nil, err
		}
		out.Files = now.files
		for _, c := range declared {
			out.Combined[c] = now.combined
		}
	}
	return record.AdjudSubjectsEncode(out)
}
