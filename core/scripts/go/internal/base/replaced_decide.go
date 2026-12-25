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

// matchOld finds which old file a name means. olds are the distinct Old paths of the table. A name matches
// by the path from the distribution's root, by the installed path, or by its bare file name where exactly
// one old file outside the old tests has that name. ok is false for no match and for a shared bare name.
func matchOld(olds []string, name string) (old string, ok bool) {
	name = strings.TrimPrefix(name, "./")
	if name == "" {
		return "", false
	}
	for _, o := range olds {
		if name == o {
			return o, true
		}
		if inst, mapped := MapToInstalled(o); mapped && name == inst {
			return o, true
		}
	}
	if strings.Contains(name, "/") {
		return "", false
	}
	n := 0
	for _, o := range olds {
		if !underOldTests(o) && bareName(o) == name {
			old = o
			n++
		}
	}
	return old, n == 1
}

// PickReplacement is what a reader does with the rows of one old file when it must RUN the value. args is
// the old argument text after the script's name, as written. A row whose Form is that whole text wins and
// its Verb is run exactly as written (whole is true). Otherwise the row whose Form is the old line's flag
// or mode word (modeWord: the first word, after any leading options that are no row's Form, with the
// value each takes), else the row with Form "", and no argument of the old line is
// passed on. ok is false for no row, a row with an empty Verb, or more than one candidate.
func PickReplacement(rows []Replacement, args string) (r Replacement, whole, ok bool) {
	args = strings.TrimSpace(args)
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
	first := modeWord(strings.Fields(args), forms)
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
