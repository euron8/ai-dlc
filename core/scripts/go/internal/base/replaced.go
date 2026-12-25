package base

import "sync"

var (
	replacedMu   sync.Mutex
	replacedRows []Replacement
)

// AddReplaced adds one row. Called from init() in a unit's own replaced_<unit>.go. It panics on a row with
// no Old, on one with both a Verb and a Note or with neither, and on a second row for one Old and Form.
func AddReplaced(r Replacement) {
	replacedMu.Lock()
	defer replacedMu.Unlock()
	if r.Old == "" {
		panic("base.AddReplaced: a row with no Old")
	}
	if (r.Verb == "") == (r.Note == "") {
		panic("base.AddReplaced: " + r.Old + ": a row carries a Verb or a Note, one of the two")
	}
	for _, have := range replacedRows {
		if have.Old == r.Old && have.Form == r.Form {
			panic("base.AddReplaced: " + r.Old + " form \"" + r.Form + "\" added twice")
		}
	}
	replacedRows = append(replacedRows, r)
}

// Replaced returns every row for the old file a name means, in the order added; nil for none. The name is
// the file's path from the distribution's root, its installed path, or its bare file name where exactly
// one old file has that name.
func Replaced(oldName string) []Replacement {
	replacedMu.Lock()
	defer replacedMu.Unlock()
	var olds []string
	seen := map[string]bool{}
	for _, r := range replacedRows {
		if !seen[r.Old] {
			seen[r.Old] = true
			olds = append(olds, r.Old)
		}
	}
	old, ok := matchOld(olds, oldName)
	if !ok {
		return nil
	}
	var out []Replacement
	for _, r := range replacedRows {
		if r.Old == old {
			out = append(out, r)
		}
	}
	return out
}

// ReplacedAll returns every row, in the order added.
func ReplacedAll() []Replacement {
	replacedMu.Lock()
	defer replacedMu.Unlock()
	return append([]Replacement(nil), replacedRows...)
}
