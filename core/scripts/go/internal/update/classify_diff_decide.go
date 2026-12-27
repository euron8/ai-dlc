package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/derive"
	"ai-dlc/internal/record"
)

// The statuses of ClassifyDerivation. A derivation that reproduces on both sides has no row.
const (
	ClassifyDerivedFailing      = "NEWLY-FAILING"
	ClassifyDerivedShifted      = "LINE-SHIFTED" // the text it cites is the same, on other lines
	ClassifyDerivedPassing      = "NEWLY-PASSING"
	ClassifyDerivedStale        = "STALE-BOTH"
	ClassifyDerivedUnassessable = "UNASSESSABLE"
)

// The words of ClassifyDerivation.Before and After.
const (
	classifyDerivedPass    = "PASS"
	classifyDerivedOld     = "STALE"
	classifyDerivedRefused = "ALLOWLIST"
	classifyDerivedStdin   = "READS-STDIN"
	classifyDerivedGrammar = "GRAMMAR"
	classifyDerivedUnrun   = "UNRUN"
)

// classifyDerived is one recorded derivation with what each side said of it.
type classifyDerived struct {
	file       string // from the project's root
	from, into derive.Derivation
	shifted    *record.OwedRow // its line numbers alone moved; the row that says so
	ignored    bool            // with the project's ignored files laid into the base tree both sides print the same
}

func classifyDerivedWord(kind string) string {
	switch kind {
	case derive.KindReproduced, derive.KindLineShift: // a shift an earlier pull recorded is accepted
		return classifyDerivedPass
	case derive.KindStale:
		return classifyDerivedOld
	case derive.KindRefused:
		return classifyDerivedRefused
	case derive.KindReadsStdin:
		return classifyDerivedStdin
	}
	return classifyDerivedUnrun
}

func (d classifyDerived) superseded() bool { return d.from.Kind == derive.KindSuperseded }

// status is "" for a derivation that reproduces on both sides.
func (d classifyDerived) status() string {
	from, into := classifyDerivedWord(d.from.Kind), classifyDerivedWord(d.into.Kind)
	switch pass, old := classifyDerivedPass, classifyDerivedOld; {
	case from == pass && into == pass:
		return ""
	case from == pass && into == old && d.ignored, from == old && into == old:
		return ClassifyDerivedStale
	case from == pass && into == old && d.shifted != nil:
		return ClassifyDerivedShifted
	case from == pass && into == old:
		return ClassifyDerivedFailing
	case from == old && into == pass:
		return ClassifyDerivedPassing
	}
	return ClassifyDerivedUnassessable
}

func (d classifyDerived) key() string { return fmt.Sprintf("%s:%d", d.file, d.into.Line) }

func (d classifyDerived) row() ClassifyDerivation {
	r := ClassifyDerivation{Status: d.status(), File: d.file, Line: d.into.Line, Command: d.into.Command,
		Before: classifyDerivedWord(d.from.Kind), After: classifyDerivedWord(d.into.Kind)}
	if d.ignored {
		r.Before = classifyDerivedOld
	}
	if r.Status == ClassifyDerivedFailing {
		r.Recorded, r.Actual = d.into.Recorded, d.into.Actual
	}
	return r
}

// classifyDerivedJoin puts the two reports of one set of files together. They list the same derivations in the same
// order unless a file changed between the two reads; why says so.
func classifyDerivedJoin(root string, from, into derive.Report) (all []classifyDerived, why string) {
	if len(from.Derivations) != len(into.Derivations) {
		return nil, "the records changed while their derivations were run"
	}
	for i, a := range from.Derivations {
		b := into.Derivations[i]
		if a.Path != b.Path || a.Line != b.Line || a.Command != b.Command || (a.Kind == derive.KindSuperseded) != (b.Kind == derive.KindSuperseded) {
			return nil, "the records changed while their derivations were run"
		}
		all = append(all, classifyDerived{file: strings.TrimPrefix(b.Path, root+"/"), from: a, into: b})
	}
	return all, ""
}

// classifyDerivedCounts is how many of the derivations reproduce on each side, how many a later copy replaces, and
// one that a side could not judge. Such a run did not measure the records, whatever the other derivations say.
func classifyDerivedCounts(all []classifyDerived) (from, into, superseded int, unrun *classifyDerived) {
	for i, d := range all {
		if d.superseded() {
			superseded++
			continue
		}
		a, b := classifyDerivedWord(d.from.Kind), classifyDerivedWord(d.into.Kind)
		if a == classifyDerivedPass {
			from++
		}
		if b == classifyDerivedPass {
			into++
		}
		if unrun == nil && (a == classifyDerivedUnrun || b == classifyDerivedUnrun) {
			unrun = &all[i]
		}
	}
	return from, into, superseded, unrun
}

// classifyDerivedRows is every row, with the blocks no side could read, by file and line, and how many of each
// status; "" counts those that reproduce on both sides.
func classifyDerivedRows(root string, all []classifyDerived, grammar []derive.GrammarFinding) (rows []ClassifyDerivation, count map[string]int) {
	count = map[string]int{}
	for _, d := range all {
		if d.superseded() {
			continue
		}
		r := d.row()
		if count[r.Status]++; r.Status != "" {
			rows = append(rows, r)
		}
	}
	for _, g := range grammar {
		count[ClassifyDerivedUnassessable]++
		rows = append(rows, ClassifyDerivation{Status: ClassifyDerivedUnassessable, File: strings.TrimPrefix(g.Path, root+"/"), Line: g.Line,
			Before: classifyDerivedGrammar, After: classifyDerivedGrammar})
	}
	slices.SortStableFunc(rows, func(a, b ClassifyDerivation) int {
		if c := strings.Compare(a.File, b.File); c != 0 {
			return c
		}
		return a.Line - b.Line
	})
	return rows, count
}

// classifyOwedNew is the text to append to a record of owed derivations that holds have. A row it has for the same
// pull is not written twice. full spells the range of a pull with whole commit ids: the shell wrote it as it was typed.
func classifyOwedNew(have string, rows []record.OwedRow, full func(string) string) (text string, already int) {
	type id [6]string
	of := func(r record.OwedRow) id {
		r.Range = full(r.Range)
		if r.Kind == record.OwedKindOwed { // what it printed may differ from run to run
			return id{r.Kind, r.Key, r.Range}
		}
		return id{r.Kind, r.Key, r.Range, r.Command, r.Recorded, r.Actual}
	}
	seen := map[id]bool{}
	for _, r := range record.OwedParseLoose(have) {
		seen[of(r)] = true
	}
	for _, r := range rows {
		line := r.Text()
		if written := record.OwedParseLoose(line); len(written) == 1 {
			r = written[0]
		}
		if seen[of(r)] {
			already++
			continue
		}
		seen[of(r)] = true
		text += line + "\n"
	}
	if text != "" && have != "" && !strings.HasSuffix(have, "\n") {
		text = "\n" + text
	}
	return text, already
}

// classifyOperands are the words of a command that may name a path: split at blanks, a quote at either end taken
// off, no option, no absolute path, nothing the shell would expand.
func classifyOperands(command string) []string {
	var out []string
	for _, word := range strings.FieldsFunc(command, func(r rune) bool { return r == ' ' || r == '\t' || r == '\n' }) {
		if word[0] == '"' || word[0] == '\'' {
			word = word[1:]
		}
		if n := len(word); n > 0 && (word[n-1] == '"' || word[n-1] == '\'') {
			word = word[:n-1]
		}
		if word == "" || word[0] == '-' || word[0] == '/' || strings.ContainsAny(word, "$*?[|;&<>`") {
			continue
		}
		out = append(out, word)
	}
	return out
}

// classifyIgnored reads git status --porcelain -z --ignored -uall: the ignored files that lie below none of the kept
// places, the pull writing there. why is what makes the list unusable.
func classifyIgnored(status string, kept []string) (files []string, why string) {
	for _, e := range strings.Split(status, "\x00") {
		p, is := strings.CutPrefix(e, "!! ")
		if !is {
			continue
		}
		if slices.ContainsFunc(strings.Split(p, "/"), func(part string) bool { return part == "" || part == "." || part == ".." }) {
			return nil, "git lists " + base.ShownName(p) + " as ignored, which is a directory or a place outside the project, not one file"
		}
		if !slices.ContainsFunc(kept, func(k string) bool { return p == k || strings.HasSuffix(k, "/") && strings.HasPrefix(p, k) }) {
			files = append(files, p)
		}
	}
	return files, ""
}

// classifyKeptPlaces are the places of a project this pull may write: where each directory of core goes, the files
// made from templates, and the records.
func classifyKeptPlaces(core ...[]string) []string {
	kept := []string{".claude/", record.OutputName + "/"}
	for _, s := range classifyTemplateSites {
		kept = append(kept, s.Project)
	}
	for _, files := range core {
		for _, p := range files {
			parts := strings.SplitN(p, "/", 3)
			if len(parts) < 3 || parts[0] != "core" {
				continue
			}
			const probe = "__probe__"
			if at, ok := base.MapToInstalled("core/" + parts[1] + "/" + probe); ok {
				kept = append(kept, strings.TrimSuffix(at, probe))
			}
		}
	}
	slices.Sort(kept)
	return slices.Compact(kept)
}
