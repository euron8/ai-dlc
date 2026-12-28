package base

import "strings"

// OldHit is one place in a text that names an old file: the line, counted from 1, and the old file's path
// from the distribution's root as it was given to NewOldFinder.
type OldHit struct {
	Line int
	Old  string
}

// oldLibrary is the directory of the Python programs' library, under the scripts of either layout.
const oldLibrary = "ai_dlc/"

// OldFinder finds the names of old files in text, by the one rule Replaced uses for a single name.
type OldFinder struct {
	olds  []string
	bare  map[string]bool // the last path component of each old file outside the old tests
	tests map[string]string
}

// NewOldFinder takes the old files by path from the distribution's root. A directory of the old tests is
// given with a closing slash: core/fixtures/<test>/.
func NewOldFinder(olds []string) *OldFinder {
	f := &OldFinder{olds: olds, bare: map[string]bool{}, tests: map[string]string{}}
	for _, o := range olds {
		if test, under := oldTestOf(o); under {
			if test != "" && strings.HasSuffix(o, "/") {
				f.tests[test] = o
			}
			continue
		}
		f.bare[bareName(o)] = true
	}
	return f
}

// Find returns every old file the text names, each at most once a line, in the order written.
//
// A name is a run of ASCII letters, digits and `_ . / -`, less the dots, dashes and slashes at its end; every
// other byte ends it. A script, hook or engine file is named by its path, by its installed path, or by its bare
// file name where one old file has that name, each with any directories in front. An old test is named only by a
// path that holds core/fixtures/<test>, tests/fixtures/<test> or, for a listed test, fixtures/<test>. Not found: a name
// written without its extension or as a pattern, one with an underscore against it, and all but the last of names
// joined by slashes.
//
// A file of the Python library is named only by a path that holds the library's directory: any project may have a
// runner.py of its own.
func (f *OldFinder) Find(text string) []OldHit {
	return f.FindBut(text, nil)
}

// FindBut is Find less every name that own says is not an old file's: own is given the name as it is written.
func (f *OldFinder) FindBut(text string, own func(name string) bool) []OldHit {
	var hits []OldHit
	for i, line := range strings.Split(text, "\n") {
		seen := map[string]bool{}
		for _, word := range strings.FieldsFunc(line, notInName) {
			name := strings.TrimRight(word, "./-")
			old, ok := f.word(name)
			if ok && !seen[old] && (own == nil || !own(name)) {
				seen[old] = true
				hits = append(hits, OldHit{Line: i + 1, Old: old})
			}
		}
	}
	return hits
}

func notInName(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return false
	}
	return r != '_' && r != '.' && r != '/' && r != '-'
}

func (f *OldFinder) word(word string) (string, bool) {
	if test, under := oldTestOf(word); under {
		old, ok := f.tests[test]
		return old, ok
	}
	if old, ok := f.shortTest(word); ok {
		return old, true
	}
	if !f.bare[bareName(strings.TrimLeft(word, "-"))] {
		return "", false
	}
	for rest := strings.TrimLeft(word, "-"); ; {
		if old, ok := matchOld(f.olds, rest); ok {
			inLibrary := strings.HasPrefix(old, "core/scripts/"+oldLibrary)
			return old, !inLibrary || strings.Contains("/"+word, "/"+oldLibrary)
		}
		_, after, more := strings.Cut(rest, "/")
		if !more {
			return "", false
		}
		rest = after
	}
}

// shortTest is the listed old test a path names from its fixtures/ directory on, with nothing of ours in front.
func (f *OldFinder) shortTest(word string) (string, bool) {
	rest, ok := strings.CutPrefix(strings.TrimLeft(word, "./"), "fixtures/")
	if !ok {
		return "", false
	}
	test, _, _ := strings.Cut(rest, "/")
	old, ok := f.tests[test]
	return old, ok
}

// oldTestOf is the name of the old test a path lies in. under is false for a path outside the old tests;
// test is "" for their directory itself.
func oldTestOf(path string) (test string, under bool) {
	for _, d := range oldTestDirs {
		rest, ok := strings.CutPrefix(path, d)
		if !ok {
			_, rest, ok = strings.Cut(path, "/"+d)
		}
		if ok {
			test, _, _ = strings.Cut(rest, "/")
			return test, true
		}
	}
	return "", false
}
