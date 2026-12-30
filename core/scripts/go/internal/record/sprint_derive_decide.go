package record

import (
	"fmt"
	"path"
	"strings"

	"ai-dlc/internal/base"
)

// SprintDeriveRule is the rule name on every finding of `sprint derive`.
const SprintDeriveRule = "sprint-derive"

// sprintDecl is the project's declared story fields as the verb read them.
type sprintDecl struct {
	State string
	Names []string
	Bad   []string
	Rel   string // the declaring file as the project names it
}

// sprintDeriveWrite is one view's new bytes.
type sprintDeriveWrite struct {
	View, Path string
	Was, Data  string
}

// sprintDeriveDecide writes each story file's declared fields back into the entry that names it, or with
// check only reports the drift. It rewrites a value an entry already carries: it never creates an entry and
// never adds a field. Only the value token of a line changes; line endings, comments, order and every other
// byte stay. The required fields of the schema are always derived; the declaration adds to them. With check
// and a --story, a view of the sprint on disk that holds no entry of the story while another holds one is a
// finding of its own, beside whatever else was found. A --story that names a story file is held by an entry
// that leads to that file; a key or an index, by an entry it selects.
func sprintDeriveDecide(s *SprintSchema, views []sprintStoryView, ask sprintStoryAsk, io sprintStoryIO, decl sprintDecl, check bool) (sprintVerdict, []sprintDeriveWrite) {
	verb := "sprint derive"
	var v sprintVerdict
	find := func(p string, line int, format string, a ...any) {
		v.Findings = append(v.Findings, base.Finding{Rule: SprintDeriveRule, Path: p, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	if sprintUnreadDecide(verb, views, &v) {
		return v, nil
	}
	rel := decl.Rel
	if rel == "" {
		rel = "<undeclared>"
	}
	if decl.State == sprintDeclMalformed {
		bad := decl.Bad
		if len(bad) > 4 {
			bad = bad[:4]
		}
		text := fmt.Sprintf("%s carries a block that cannot be read as a field list: %s. The grammar is one `field: <name>` line per derivable field, or the literal `none`. A malformed list is not an empty one, and deriving against a partial read would write some fields and skip others.", rel, strings.Join(bad, "; "))
		v.say("%s: FAIL: %s", verb, text)
		find(ask.Tree, 0, "%s", text)
		v.Outcome, v.Exit = SprintOutcomeFindings, 1
		return v, nil
	}
	floor := make([]string, len(s.StatusFloor))
	for i, f := range s.StatusFloor {
		floor[i] = "`" + f + "`"
	}
	if decl.State == sprintDeclNone || decl.State == sprintDeclLiteral {
		why := "declares no `consumer_story_fields_file:`, or the file it names is not on disk, so this project predates the declaration"
		if decl.State == sprintDeclLiteral {
			why = "declares the literal `none`, so this project derives nothing beyond the schema's own floor"
		}
		beyond := strings.Join(floor, ", ")
		if beyond == "" {
			beyond = "the floor"
		}
		v.say("%s: WORKLIST: %s %s. Nothing beyond %s was derived and nothing is wrong; declare the fields to widen it.", verb, rel, why, beyond)
	}
	want := append([]string(nil), s.StatusFloor...)
	for _, f := range decl.Names {
		if !sprintIn(want, f) {
			want = append(want, f)
		}
	}
	extra := ", fields " + strings.Join(want, ", ")
	if check {
		extra += " (--check: nothing will be written)"
		verb += " --check"
	}
	v.say("%s", sprintHeader("sprint derive", ask, extra))
	if ask.Story != "" && len(ask.Selected) == 0 && sprintAbsentDecide(verb, ask, io, &v) {
		return v, nil
	}

	var drifted, roundtrip, zero []base.Finding
	var zeroNames []string
	filesMatched, wrote := 0, 0
	seenEntries, seenResolved := map[string]bool{}, map[string]bool{}
	noEntryViews, otherViews := 0, 0
	var writes []sprintDeriveWrite
	holders := 0 // views of the sprint that hold an entry of --story
	// A --story that names a story file, and is no entry's key, is held by an entry that leads to that file.
	byName := strings.HasSuffix(ask.Story, ".md") && !sprintIn(ask.Selected, ask.Story)
	type lack struct {
		vw        sprintStoryView
		elsewhere []string // where the view's selected entries lead
		another   bool     // one of them leads to another file
	}
	var without []lack
	lacks := func(vw sprintStoryView, elsewhere []string, another bool) {
		without = append(without, lack{vw, elsewhere, another})
	}

	for _, vw := range views {
		note := func(format string, a ...any) { v.say("  %-15s %s", vw.View+":", fmt.Sprintf(format, a...)) }
		if !vw.There {
			otherViews++
			note("no status file on disk")
			continue
		}
		if vw.File.HasSprint && vw.File.Sprint != ask.Sprint {
			otherViews++
			note("holds sprint %d, not %d: not derived", vw.File.Sprint, ask.Sprint)
			continue
		}
		if vw.File.StoriesState != SprintOK {
			// An empty or absent mapping declares no story; content that yields no entry is a mapping in a
			// shape no reader takes, and "add the entries" is the wrong instruction for it.
			if vw.File.StoriesState == SprintEmpty || vw.File.StoriesState == SprintNoBlock {
				noEntryViews++
			} else {
				otherViews++
			}
			note("no entry to derive (`stories:` %s)", vw.File.StoriesState)
			lacks(vw, nil, false)
			continue
		}
		raw := string(vw.File.Raw)
		lines, ends := sprintSplit(raw)
		changed := false
		viewEntries, viewResolved := 0, 0
		held := false
		var elsewhere []string // where the selected entries lead that do not hold the story file
		another := false
		for _, e := range vw.File.Entries {
			if ask.Story != "" && !sprintIn(ask.Selected, e.Key) {
				continue
			}
			viewEntries++
			seenEntries[e.Key] = true
			one, many := io.Resolve(vw.View, e, ask.Sprint)
			switch {
			case !byName || one != "" && io.Named(one):
				held = true
			case one != "":
				another = true
				elsewhere = append(elsewhere, fmt.Sprintf("its entry `%s` leads to %s", e.Key, one))
			case len(many) > 0:
				elsewhere = append(elsewhere, fmt.Sprintf("its entry `%s` leads to %d files: %s", e.Key, len(many), strings.Join(many, ", ")))
			default:
				elsewhere = append(elsewhere, fmt.Sprintf("its entry `%s` leads to no story file", e.Key))
			}
			if one == "" {
				continue // unresolved or ambiguous: check reports it; derive does not guess
			}
			filesMatched++
			viewResolved++
			seenResolved[e.Key] = true
			text, readable := io.Read(one)
			comparisons := 0
			for _, field := range want {
				have, carries := e.Fields[field]
				if !carries || !readable {
					continue
				}
				val, _, ok := sprintStoryField(s, text, field)
				if !ok {
					continue // the story file does not carry it: not invented
				}
				comparisons++
				if val == have {
					continue
				}
				drifted = append(drifted, base.Finding{Rule: SprintDeriveRule, Path: vw.Path, Line: e.Line,
					Text: fmt.Sprintf("DRIFT [%s] %s.%s: entry `%s` -> story file `%s` (%s)", vw.View, e.Key, field, have, val, path.Base(one))})
				if check {
					continue
				}
				// The field's own line inside this entry: from the key's line to the next line no deeper
				// than the key.
				at := e.Line - 1
				if at < 0 || at >= len(lines) {
					continue
				}
				indent := sprintIndent(lines[at])
				for j := at + 1; j < len(lines); j++ {
					lj := lines[j]
					if sprintStrip(lj) == "" {
						continue
					}
					if sprintIndent(lj) <= indent {
						break
					}
					m := s.StoryFieldRE.FindStringSubmatch(lj)
					if m == nil || m[2] != field {
						continue
					}
					// The value is read back through the file's own grammar before the line is taken: a
					// value that does not read back as itself is a finding that writes nothing.
					line := sprintRewriteValue(lj, val)
					back := s.StoryFieldRE.FindStringSubmatch(line)
					if back == nil || sprintStripValue(back[3]) != val {
						reads := "<unparseable>"
						if back != nil {
							reads = sprintStripValue(back[3])
						}
						roundtrip = append(roundtrip, base.Finding{Rule: SprintDeriveRule, Path: vw.Path, Line: j + 1,
							Text: fmt.Sprintf("UNWRITABLE [%s] %s.%s: the value could not be written in a form this file reads back as itself (wanted `%s`, the line would read as `%s`). Nothing was written for this key.", vw.View, e.Key, field, val, reads)})
						break
					}
					if line != lj {
						lines[j] = line
						changed = true
						wrote++
					}
					break
				}
			}
			if comparisons == 0 {
				zeroNames = append(zeroNames, fmt.Sprintf("[%s] %s (%s)", vw.View, e.Key, path.Base(one)))
				zero = append(zero, base.Finding{Rule: SprintDeriveRule, Path: vw.Path, Line: e.Line,
					Text: fmt.Sprintf("COMPARED NOTHING [%s] %s (%s): every declared field, `status` included, was unreadable", vw.View, e.Key, path.Base(one))})
			}
		}
		if held {
			holders++
		} else {
			lacks(vw, elsewhere, another)
		}
		note("%d entr%s, %d resolved", viewEntries, sprintEntries(viewEntries), viewResolved)
		if changed && !check {
			writes = append(writes, sprintDeriveWrite{View: vw.View, Path: vw.Path, Was: raw, Data: sprintJoin(lines, ends)})
		}
	}

	storiesN, entriesN := len(seenResolved), len(seenEntries)
	v.say("")
	// A --story that names a file is refused where no view holds it too: an entry selected by another view's
	// reading, or by a name alone, would else be compared with another file and pass.
	if !check || len(ask.Selected) == 0 || holders == 0 && !byName {
		without = nil
	}
	var lacking []base.Finding
	for _, l := range without {
		text := fmt.Sprintf("NO ENTRY [%s] %s holds no entry for --story %s", l.vw.View, l.vw.Path, ask.Story)
		if len(l.elsewhere) > 0 {
			text += " (" + strings.Join(l.elsewhere, "; ") + ")"
		}
		if holders > 0 {
			text += fmt.Sprintf(", and another view of sprint %d does", ask.Sprint)
		} else {
			text += fmt.Sprintf(", and no view of sprint %d has an entry that leads to it", ask.Sprint)
		}
		if l.another {
			text += ". If that entry is this story's, correct its `file:` line by hand; if it is the other story's, this story needs its own new key in both views"
			if holders > 0 {
				text += ", written by hand"
			}
		}
		lacking = append(lacking, base.Finding{Rule: SprintDeriveRule, Path: l.vw.Path, Text: text})
	}
	for _, f := range lacking {
		v.Findings = append(v.Findings, f)
		v.say("%s: %s", verb, f.Text)
	}
	switch {
	case filesMatched == 0:
		tail := ""
		if entriesN == 0 && noEntryViews > 0 && otherViews == 0 {
			tail = " DERIVE NEVER CREATES AN ENTRY: write each story's entry from its file with `" + base.Command("sprint set", "--story <file> --add") + "`, then --check."
		}
		text := fmt.Sprintf("MATCHED NO STORY FILES: %d entr%s parsed for sprint %d and not one resolved to a story file on disk. This is not a clean run: it compared nothing.%s", entriesN, sprintEntries(entriesN), ask.Sprint, tail)
		v.say("%s: %s", verb, text)
		find(ask.Tree, 0, "%s", text)
		v.Outcome, v.Exit = SprintOutcomeNoStoryFiles, 1
		return v, nil
	case len(roundtrip) > 0:
		v.Findings = append(v.Findings, roundtrip...)
		v.say("%s: FAIL: %d value(s) could not be written in a form this file reads back as itself. NOTHING was written for those keys.", verb, len(roundtrip))
		v.Outcome, v.Exit = SprintOutcomeFindings, 1
	case len(zero) > 0:
		v.Findings = append(v.Findings, zero...)
		if len(zeroNames) > 5 {
			zeroNames = zeroNames[:5]
		}
		v.say("%s: EXAMINED NOTHING, COMPARED NOTHING for %d stor%s: %s. Every declared field, `status` included, was unreadable for %s. 'Matched files but verified nothing' is the same failure as 'matched no files' and must not print a clean line.",
			verb, len(zero), sprintEntries(len(zero)), strings.Join(zeroNames, "; "), sprintPlural(len(zero), "it", "them"))
		v.Outcome, v.Exit = SprintOutcomeComparedNothing, 1
	case check && len(drifted) > 0:
		v.Findings = append(v.Findings, drifted...)
		v.say("%s: FAIL: %d drifted key(s) over %d stor%s, %d entr%s declared; NOTHING was written.", verb, len(drifted), storiesN, sprintEntries(storiesN), entriesN, sprintEntries(entriesN))
		v.Outcome, v.Exit = SprintOutcomeFindings, 1
	case len(lacking) > 0:
		v.say("%s: FAIL: %d view(s) lack the story's entry; NOTHING was written.", verb, len(lacking))
		v.Outcome, v.Exit = SprintOutcomeFindings, 1
	case check:
		v.say("%s: PASS: 0 drifted key(s) over %d stor%s, %d entr%s declared", verb, storiesN, sprintEntries(storiesN), entriesN, sprintEntries(entriesN))
		v.Outcome = SprintOutcomePass
	default:
		v.say("%s: PASS: %d value(s) written over %d stor%s, %d entr%s declared", verb, wrote, storiesN, sprintEntries(storiesN), entriesN, sprintEntries(entriesN))
		v.Outcome = SprintOutcomePass
	}
	return v, writes
}
