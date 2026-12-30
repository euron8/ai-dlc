package base

import "strings"

// Replacement is one row of the table that says what took the place of a deleted file.
type Replacement struct {
	Old  string // the file's path from the distribution's root: core/scripts/sprint-status.sh
	Form string // which use of the old file this row replaces: a flag or mode, as "--mark"; or the whole
	// old argument text; "" for every use
	Verb string // the whole replacing invocation from the program name on: "ai-dlc sprint status"; with
	// arguments only in a row whose Form is a whole argument text; "" when no command replaces it
	Note string // with an empty Verb: where the work went, or that nothing replaces it
}

// oldTestDirs are where the old tests live, in the distribution and installed. A file under one is never
// matched by its bare name: names such as run.sh recur in every test.
var oldTestDirs = []string{"core/fixtures/", "tests/fixtures/"}

func underOldTests(p string) bool {
	for _, d := range oldTestDirs {
		if strings.HasPrefix(p, d) || strings.Contains(p, "/"+d) {
			return true
		}
	}
	return false
}

func bareName(p string) string {
	if i := strings.LastIndex(p, "/"); i >= 0 {
		return p[i+1:]
	}
	return p
}

// oldIndex answers which old file a name means, for the old files added to it, each by its path from the
// distribution's root. A name matches by that path, by the installed path, or by its bare file name where exactly
// one old file outside the old tests has that name.
type oldIndex struct {
	path map[string]string // a path of either layout, and the first old file added that has it
	bare map[string]oldBare
}

// oldBare is the first old file of one bare name, and how many have it.
type oldBare struct {
	old string
	n   int
}

func newOldIndex() oldIndex {
	return oldIndex{path: map[string]string{}, bare: map[string]oldBare{}}
}

func (x oldIndex) add(old string) {
	x.addPath(old, old)
	if at, ok := MapToInstalled(old); ok {
		x.addPath(at, old)
	}
	if underOldTests(old) {
		return
	}
	b := x.bare[bareName(old)]
	if b.n == 0 {
		b.old = old
	}
	b.n++
	x.bare[bareName(old)] = b
}

func (x oldIndex) addPath(at, old string) {
	if _, taken := x.path[at]; !taken {
		x.path[at] = old
	}
}

// match is the old file a name means. ok is false for no match and for a shared bare name.
func (x oldIndex) match(name string) (old string, ok bool) {
	name = strings.TrimPrefix(name, "./")
	if name == "" {
		return "", false
	}
	if old, ok = x.path[name]; ok {
		return old, true
	}
	if b := x.bare[name]; b.n == 1 {
		return b.old, true
	}
	return "", false
}

// PickReplacement is what a reader does with the rows of one old file when it must RUN the value. args is
// the old argument text after the script's name, as written. A row whose Form is that whole text wins and
// its Verb is run exactly as written (whole is true). Otherwise the row whose Form is the old line's flag
// or mode word (modeWord: the first word, after any leading options that are no row's Form, with the
// value each takes), else the row with Form "", and no argument of the old line is
// passed on. ok is false for no row, a row with an empty Verb, or more than one candidate.
func PickReplacement(rows []Replacement, args string) (r Replacement, whole, ok bool) {
	args = TrimSpaceC(args)
	var cands []Replacement
	if args != "" {
		for _, row := range rows {
			if row.Form == args {
				cands = append(cands, row)
			}
		}
		if len(cands) == 1 && cands[0].Verb != "" {
			return cands[0], true, true
		}
		if len(cands) > 0 {
			return Replacement{}, false, false
		}
	}
	forms := map[string]bool{}
	for _, row := range rows {
		forms[row.Form] = true
	}
	first := modeWord(FieldsAwk(args), forms)
	if first != "" {
		for _, row := range rows {
			if row.Form == first {
				cands = append(cands, row)
			}
		}
	}
	if len(cands) == 0 {
		for _, row := range rows {
			if row.Form == "" {
				cands = append(cands, row)
			}
		}
	}
	if len(cands) != 1 || cands[0].Verb == "" {
		return Replacement{}, false, false
	}
	return cands[0], false, true
}

// modeWord finds the word of an old argument line that says which use it is: the first word that is some
// row's Form. Options in front of it that are no row's Form are passed over, each with the one word after
// it when that word is not a Form either (the option's value). The search ends at the first word that is
// neither: an argument, after which nothing is a mode. "" for none.
func modeWord(words []string, forms map[string]bool) string {
	afterOption := false
	for _, w := range words {
		switch {
		case w != "" && forms[w]:
			return w
		case strings.HasPrefix(w, "-"):
			afterOption = !strings.Contains(w, "=") // --name=value carries its value itself
		case afterOption:
			afterOption = false // the option's value
		default:
			return ""
		}
	}
	return ""
}
