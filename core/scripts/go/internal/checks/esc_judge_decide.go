package checks

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// The rules a finding of the resolution check carries.
const (
	escRuleUncited        = "esc-uncited"
	escRuleShort          = "esc-short"
	escRuleUnsaid         = "esc-unsaid"
	escRuleUnverifiable   = "esc-unverifiable"
	escRuleNoCorpus       = "esc-no-corpus"
	escRuleInterpretation = "esc-interpretation"
	escRuleTimed          = "esc-timed"
	escRuleRelabel        = "esc-relabel"
)

// escTimed is what the timed-decision check said about one decision and one release.
type escTimed struct {
	Outcome string   // one of the timed-decision outcomes
	Exit    int      // 0 released, 1 refused or answered, 2 the question could not be put
	Line    string   // its first line
	Reply   []string // answered: the operator's own lines
	Late    []string // released: an operator record that came after the window
}

func (t escTimed) released() bool { return t.Exit == 0 && t.Outcome == record.DecReleased }

// escAsk puts one release to the timed-decision check: the decision, the kind and its targets.
type escAsk func(id, kind string, targets ...string) escTimed

// escVerdict is what the resolution rule says about one entry in scope.
type escVerdict struct {
	Rule     string   // "" when the entry is answered
	Text     string   // why not
	Released bool     // answered by a timed decision, not by a quoted message
	Cite     bool     // the entry's citation is still to be put to the citation check
	Quote    string   // the quote to put
	At       string   // the time the citation states, "" for none
	Report   string   // the corpus the citation was checked over
	Notes    []string // lines for the reader that change no verdict
}

// escShort is a heading as a message names it: without its marker, cut to 60 characters.
func escShort(header string) string { return escCutRunes(escNoMarker(header), 60) }

// escTimedEntry asks whether a timed decision releases an entry. A lead-interpretation entry is released
// only by its own disposition: the window passing on that option, or the operator typing exactly that option
// inside it. For a descope the second option is asked only when the decision was never shown with the first.
func escTimedEntry(rec escRecord, ask escAsk) (released bool, rule, text string, notes []string) {
	lateNotes := func(t escTimed) []string {
		var out []string
		for _, l := range t.Late {
			out = append(out, "NOTE: "+rec.Timed+": "+l)
		}
		return out
	}
	refusal := func(t escTimed) (bool, string, string, []string) {
		rule := escRuleTimed
		if t.Exit == 2 || t.Outcome == record.DecUnverifiable {
			rule = escRuleUnverifiable
		}
		return false, rule, fmt.Sprintf("[%s] is %s and names timed decision %s, which does not release it: %s", escShort(rec.Header), rec.Status, rec.Timed, t.Line), nil
	}
	id, disposition := escInterpretation(rec.Question)
	if id == "" {
		t := ask(rec.Timed, "ENTRY", rec.Header)
		if t.released() {
			return true, "", "", lateNotes(t)
		}
		ok, rule, text, _ := refusal(t)
		if t.Outcome == record.DecAnswered {
			text += "; the operator answered inside the window: record that message as this entry's operator authorization"
		}
		return ok, rule, text, nil
	}
	words := escDispositionWords(disposition)
	if words == nil {
		return false, escRuleInterpretation, fmt.Sprintf("[%s] is a %s (lead interpretation) entry marked %s, and its decision/question line records neither confirm nor descope after ' -- '", escShort(rec.Header), id, rec.Status), nil
	}
	var t escTimed
	for _, word := range words {
		t = ask(rec.Timed, word, id)
		if t.Outcome == record.DecAnswered {
			if escReplyChooses(t.Reply, id, words) {
				return true, "", "", nil
			}
			_, rule, text, _ := refusal(t)
			return false, rule, text + "; the operator's typed reply holds no line that is exactly " + escWant(id, words), nil
		}
		if !strings.HasPrefix(t.Line, steer.TimedUnbound) {
			break
		}
	}
	if t.released() {
		return true, "", "", lateNotes(t)
	}
	return refusal(t)
}

// escFirst judges one entry up to its citation check. corpus says whether a readable corpus was named.
func escFirst(rec escRecord, ask escAsk, corpus bool) escVerdict {
	short := escShort(rec.Header)
	if rec.Timed != "" {
		ok, rule, text, notes := escTimedEntry(rec, ask)
		return escVerdict{Released: ok, Rule: rule, Text: text, Notes: notes}
	}
	if rec.Auth == "" {
		return escVerdict{Rule: escRuleUncited, Text: fmt.Sprintf("[%s] is %s and carries no operator authorization: cite the operator's own words with the time they were sent, or name the timed decision the operator let pass", short, rec.Status)}
	}
	quote, n := escQuote(rec.Auth)
	if n < steer.CiteFloor {
		return escVerdict{Rule: escRuleShort, Text: fmt.Sprintf("[%s] operator authorization quotes %q, %d character(s) once white space is collapsed, under the floor of %d", short, quote, n, steer.CiteFloor)}
	}
	if id, disposition := escInterpretation(rec.Question); id != "" {
		words := escDispositionWords(disposition)
		if words == nil {
			return escVerdict{Rule: escRuleInterpretation, Text: fmt.Sprintf("[%s] is a %s (lead interpretation) entry marked %s, and its decision/question line records neither confirm nor descope after ' -- '", short, id, rec.Status)}
		}
		if !escOptionBody(quote, id, words) {
			return escVerdict{Rule: escRuleInterpretation, Text: fmt.Sprintf("[%s] is a %s (lead interpretation) entry marked %s, and its operator authorization quotes %q, which is not the exact answer body %s (with or without%s)", short, id, rec.Status, quote, escWant(id, words), escRecommended)}
		}
	}
	if !corpus {
		return escVerdict{Rule: escRuleNoCorpus, Text: fmt.Sprintf("[%s] is %s and cites an operator, and no readable transcript was named to check it against", short, rec.Status)}
	}
	return escVerdict{Cite: true, Quote: quote, At: steer.AuthRowTime(rec.Auth)}
}

// escCited closes a verdict that waited on the citation check. given is false when the check gave this
// entry no answer of its own.
func escCited(rec escRecord, v escVerdict, ans steer.CiteAnswer, given bool) escVerdict {
	short := escShort(rec.Header)
	v.Cite = false
	switch {
	case !given || ans.Exit == 2 || ans.Exit != 0 && ans.Exit != 1:
		v.Rule = escRuleUnverifiable
		v.Text = fmt.Sprintf("[%s] operator authorization could not be checked", short)
		if len(ans.Notes) > 0 {
			v.Text += ": " + strings.Join(ans.Notes, "; ")
		}
	case ans.Exit == 1:
		v.Rule = escRuleUnsaid
		if ans.Answer == steer.CiteShort {
			v.Rule = escRuleShort
		}
		at := "with no time bound, since the citation states no readable time"
		if v.At != "" {
			at = "around the cited time " + v.At
		}
		v.Text = fmt.Sprintf("[%s] operator authorization quotes %q, which no genuine operator message carries %s (%s)", short, v.Quote, at, ans.Answer)
		if len(ans.Notes) > 0 {
			v.Text += ": " + strings.Join(ans.Notes, "; ")
		}
		v.Report = ans.Report
	default:
		v.Report = ans.Report
	}
	return v
}

// escGateExit is the gate's exit from its verdicts: 1 when an entry is refused or a hard block was
// relabelled; 2 when the only thing wrong is that something could not be checked; else 0.
func escGateExit(verdicts []escVerdict, relabelled int) int {
	unverifiable := false
	for _, v := range verdicts {
		switch v.Rule {
		case "":
		case escRuleUnverifiable:
			unverifiable = true
		default:
			return 1
		}
	}
	switch {
	case relabelled > 0:
		return 1
	case unverifiable:
		return 2
	}
	return 0
}

// EscAnswer is what the resolution rule says when asked whether the operator authorized something.
type EscAnswer struct {
	Accepted bool
	First    string   // the accepting entry's heading without its marker, cut to 72 characters
	Lines    []string // the answer, then one line per timed decision read and refused
	Exit     int      // 0 yes, 1 no, 2 the question could not be answered
}

// escFirstOf is a heading as an answer names it.
func escFirstOf(header string) string { return escCutRunes(escNoMarker(header), 72) }

// escAuthorized answers for a list of RESOLVED and OVERRIDDEN entries, in order. With a kind, an entry that
// names a timed decision and carries no authorization text is put to the timed-decision check, and the first
// release answers yes at once. With quoted true, an entry whose authorization text has the shape of a
// citation answers yes once every entry has been read; with it false only a timed release does.
func escAuthorized(recs []escRecord, where string, quoted bool, kind string, targets []string, ask escAsk) (ans EscAnswer, terminal, shaped int, decision string, notes []string) {
	var refused []string
	couldNot, asked := 0, 0
	aim := make([]string, len(targets))
	for i, t := range targets {
		aim[i] = base.ShownName(t)
	}
	first := ""
	for _, rec := range recs {
		terminal++
		if rec.Timed != "" && kind != "" {
			t := ask(rec.Timed, kind, targets...)
			asked++
			if t.released() {
				for _, l := range t.Late {
					notes = append(notes, "NOTE: "+rec.Timed+": "+l)
				}
				head := escFirstOf(rec.Header)
				return EscAnswer{Accepted: true, First: head, Lines: []string{
					fmt.Sprintf("AUTHORIZED: timed decision %s, shown to the operator and not answered, releases %s %s", rec.Timed, kind, strings.Join(aim, " ")),
					"  " + base.ShownName(t.Line),
					"First: " + base.ShownLine(head),
				}}, terminal, shaped, rec.Timed, notes
			}
			if t.Exit == 2 {
				couldNot++
			}
			refused = append(refused, "  "+rec.Timed+": "+base.ShownName(t.Line))
		}
		if quoted && escShaped(rec.Auth) {
			shaped++
			if first == "" {
				first = escFirstOf(rec.Header)
			}
		}
	}
	if shaped > 0 {
		return EscAnswer{Accepted: true, First: first, Lines: []string{
			fmt.Sprintf("AUTHORIZED: %d of %d RESOLVED or OVERRIDDEN entr(ies) in %s carry an operator authorization with the shape of a citation", shaped, terminal, where),
			"First: " + base.ShownLine(first),
		}}, terminal, shaped, "", notes
	}
	ans.Exit = 1
	if asked > 0 && couldNot == asked {
		ans.Exit = 2
	}
	what := "an operator authorization that opens its line and quotes at least 12 characters"
	if !quoted {
		what = "a timed decision that releases " + kind + " " + strings.Join(aim, " ")
	}
	ans.Lines = append([]string{fmt.Sprintf("NONE: %d RESOLVED or OVERRIDDEN entr(ies) in %s, none carrying %s", terminal, where, what)}, refused...)
	return ans, terminal, shaped, "", notes
}
