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

// walk adds every file below a directory. A link to a directory is not followed.
func (s *adjudSubject) walk(rel string, into map[string]bool) error {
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
			if err := s.walk(p, into); err != nil {
				return err
			}
		default:
			if st.IsLink {
				if is, err := s.isDir(p); err == nil && is {
					continue
				}
			}
			into[p] = true // a link that cannot be followed is a file here, and hash refuses it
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
	if !t.tree {
		return s.glob("", t.parts, into)
	}
	top, err := s.spelled(t.parts)
	if err != nil {
		return err
	}
	rel := strings.Join(top, "/")
	if is, err := s.isDir(rel); err != nil || !is {
		return err
	}
	return s.walk(rel, into)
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
				out[rel] = true
			} else if !slices.ContainsFunc(parts, adjudPruned) {
				if err := s.walk(rel, out); err != nil {
					return nil, err
				}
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
			if adjudExcludes(t, strings.Split(f, "/")) {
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
