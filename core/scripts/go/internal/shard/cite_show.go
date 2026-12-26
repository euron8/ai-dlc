package shard

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// CiteShow reads the lines a finding cites, so its reader has the cited text and not the finding's account of
// it. An error means no answer could be made: an input that cannot be taken, a findings file that cannot be
// read, a root or subject directory that is no directory. Everything else is an answer: a cite that cannot be
// shown is an item with its reason. A cited path is the file of that path under the root (a link there is
// followed, and the item carries the link's own path); else the one file under the root, outside .git and
// node_modules and through no link, whose path ends in it. It changes nothing.
func CiteShow(w base.World, in CiteShowInput) (CiteShowResult, error) {
	if err := citeShowCheck(in); err != nil {
		return CiteShowResult{}, err
	}
	root := in.Root
	if root == "" {
		root = w.Cwd
	}
	subject := in.SubjectDir
	if subject == "" {
		subject = root
	}
	var lines []string
	if in.FindingsPath != "" {
		info, err := w.FS.Stat(in.FindingsPath)
		if err != nil || !info.IsRegular {
			return CiteShowResult{}, fmt.Errorf("show-cites: cannot read findings file: %s", base.ShownName(in.FindingsPath))
		}
		data, err := w.FS.ReadFile(in.FindingsPath)
		if err != nil {
			return CiteShowResult{}, fmt.Errorf("show-cites: cannot read findings file: %s", base.ShownName(in.FindingsPath))
		}
		lines = citeLines(data)
	}
	if info, err := w.FS.Stat(root); err != nil || !info.IsDir {
		return CiteShowResult{}, fmt.Errorf("show-cites: the root is not a directory: %s", base.ShownName(root))
	}
	if info, err := w.FS.Stat(subject); err != nil || !info.IsDir {
		return CiteShowResult{}, fmt.Errorf("show-cites: the subject directory is not a directory: %s", base.ShownName(subject))
	}
	if in.Finding != "" {
		if lines = citeSlice(lines, in.Finding); len(lines) == 0 {
			return citeResult([]CiteItem{{
				Cite: in.Finding, Kind: CiteKindFinding, State: CiteUnresolved,
				Reason: "no such finding heading in " + in.FindingsPath,
			}}), nil
		}
	}
	s := citeShower{w: w, root: root, subject: subject, context: in.Context, trees: map[string]citeTree{}, read: map[string][]string{}, names: map[string]map[string]bool{}}
	if in.FindingsPath == "" {
		var items []CiteItem
		for _, entry := range citeShowEntries(in.Cites) {
			spans := citeShowEntrySpans(entry)
			if len(spans) == 0 {
				items = append(items, CiteItem{Cite: entry, Kind: CiteKindPath, State: CiteUnresolved, Reason: "not a cited path"})
			}
			for _, sp := range spans {
				items = append(items, s.path(sp))
			}
		}
		return citeResult(items), nil
	}
	spans, stemLines := citeShowSplit(lines)
	items := make([]CiteItem, 0, len(spans)+len(stemLines))
	for _, sp := range spans {
		items = append(items, s.path(sp))
	}
	for _, l := range stemLines {
		items = append(items, s.stem(l))
	}
	return citeResult(items), nil
}

// citeShower holds one call's reads: each directory is walked once and each file read once.
type citeShower struct {
	w             base.World
	root, subject string
	context       int
	trees         map[string]citeTree
	read          map[string][]string
	names         map[string]map[string]bool
}

func (s *citeShower) tree(dir string) citeTree {
	t, ok := s.trees[dir]
	if !ok {
		t = citeWalk(s.w, dir)
		s.trees[dir] = t
	}
	return t
}

// listed says whether every component of a cleaned path under the root is a name its directory lists. blind
// names a directory on the way that the system would not let us list.
func (s *citeShower) listed(clean string) (listed bool, blind string) {
	dir := s.root
	for _, name := range strings.Split(clean, "/") {
		names, ok := s.names[dir]
		if !ok {
			list, err := s.w.FS.ReadDir(dir)
			switch {
			case err == nil:
			case base.NothingThere(err):
				return false, ""
			default:
				return false, dir
			}
			names = make(map[string]bool, len(list))
			for _, n := range list {
				names[n] = true
			}
			s.names[dir] = names
		}
		if !names[name] {
			return false, ""
		}
		dir = citeJoin(dir, name)
	}
	return true, ""
}

func (s *citeShower) lines(file string) ([]string, error) {
	if l, ok := s.read[file]; ok {
		return l, nil
	}
	data, err := s.w.FS.ReadFile(file)
	if err != nil {
		return nil, err
	}
	l := citeLines(data)
	s.read[file] = l
	return l, nil
}

// file resolves a cited path to one file under the root. The exact path is taken with its doubled slashes
// and dot components removed, and only when every component is a name its directory lists: on a disk that
// ignores letter case a cite in another case is not that file. A path closed with `/` names no file. An
// exact path the system refuses to look at is "cannot tell", never absent. The walk takes the cite as written.
// Only a regular file is a file here: a fifo, a socket or a device, cited exactly or through a link, is absent
// and is never opened.
func (s *citeShower) file(cited string) (file, why string) {
	clean, dirOnly := citeClean(cited)
	exact := citeJoin(s.root, clean)
	listed, blind := s.listed(clean)
	if blind != "" {
		return "", fmt.Sprintf("cannot tell (%s cannot be read)", blind)
	}
	info, err := s.w.FS.Stat(exact)
	switch {
	case err != nil && !base.NothingThere(err):
		return "", fmt.Sprintf("cannot tell (%s cannot be read)", exact)
	case dirOnly:
		return "", "absent"
	case listed && err == nil && info.IsRegular:
		return exact, ""
	}
	rel, why := citePick(s.tree(s.root), cited)
	if why != "" {
		return "", why
	}
	return citeJoin(s.root, rel), ""
}

func (s *citeShower) path(sp CiteSpan) CiteItem {
	it := CiteItem{Cite: sp.Path, Kind: CiteKindPath, NoSpan: sp.Span == ""}
	file, why := s.file(sp.Path)
	if it.NoSpan {
		if why != "" {
			it.State, it.Reason = CiteNoSpanNotShown, why
			return it
		}
		it.File, it.Label = file, sp.Path
		return it
	}
	it.Cite = sp.Path + ":" + sp.Span
	if why != "" {
		it.State, it.Reason = CiteUnresolved, why
		return it
	}
	lines, err := s.lines(file)
	if err != nil {
		it.State, it.Reason = CiteUnresolved, fmt.Sprintf("cannot be read (%s)", file)
		return it
	}
	a, b, ok := citeSpanBounds(sp.Span)
	if !ok || !citeSpanIn(a, b, len(lines)) {
		it.State, it.Reason = CiteUnresolved, fmt.Sprintf("out of range (%s has %d lines)", file, len(lines))
		return it
	}
	it.File, it.Label, it.A, it.B = file, it.Cite, a, b
	it.Lines = citeNumbered(lines, a, b, s.context)
	return it
}

func (s *citeShower) stem(line string) CiteItem {
	stem, span, body, ok := citeStemParse(line)
	it := CiteItem{Cite: "quote:" + stem, Kind: CiteKindQuote, State: CiteUnresolved}
	if !ok {
		it.Cite, it.Reason = "quote:"+body, "no `<stem>: <span>` form"
		return it
	}
	rel, why := citePickStem(s.tree(s.subject), stem, s.subject)
	if why != "" {
		it.Reason = why
		return it
	}
	file := citeJoin(s.subject, rel)
	lines, err := s.lines(file)
	if err != nil {
		it.Reason = fmt.Sprintf("cannot be read (%s)", file)
		return it
	}
	count, first := citeOccurs(lines, span)
	if count != 1 {
		it.Reason = fmt.Sprintf("quote found %d times in %s.md (must be exactly once)", count, stem)
		return it
	}
	it.State, it.File, it.A, it.B = CiteShown, file, first, first
	it.Label = fmt.Sprintf("%s.md:%d", stem, first)
	it.Lines = citeNumbered(lines, first, first, s.context)
	return it
}
