package checks

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/steer"
)

// escEntryCited is the form `entry "<header>" --dir <directory>`: did the operator say every word that one RESOLVED or
// SUPPRESSED entry cites. Each authorization line of the entry has to verify, and each citation on a line, by the quote
// directly after its bar and by its own time. Unlike the gate rule it takes an answer captured by the hooks when the
// transcript of its session is gone: a caller that accepts nothing on such an answer does not ask here. An entry with no
// authorization line is answered by the timed decision it names. It prints the route of each citation and the earliest of
// their times. What the entry is about, and whether that time is late enough, is the caller's to judge.
//
// Exit 0 the entry is verified, 1 it is not, 2 the question could not be answered.
func escEntryCited(w base.World, args []string) base.Result {
	if len(args) != 3 || args[1] != "--dir" || args[2] == "" || escCitedKey(args[0]) == "" {
		return base.Usage(w, EscResolutionVerb)
	}
	refuse := func(why any) base.Result {
		return base.Refuse(w, "%s: %v; nothing was judged", EscResolutionVerb, why)
	}
	key, dir := escCitedKey(args[0]), args[2]
	pending, err := escPendingPath(w)
	if err != nil {
		return refuse(err)
	}
	var found []escCitedEntry
	var files []string
	for _, file := range []string{pending, escArchiveBeside(pending)} {
		text, there, err := escRead(w, file)
		if err != nil {
			return refuse(err)
		}
		if !there {
			continue
		}
		files = append(files, file)
		doc, entries, err := escParse(file, text, file != pending)
		if err != nil {
			return refuse(err)
		}
		hits, err := escCitedFind(doc, entries, file, key)
		if err != nil {
			return refuse(checksErrorf("%s: %w", file, err))
		}
		found = append(found, hits...)
	}
	no := func(rule, path string, line int, format string, a ...any) base.Finding {
		return base.Finding{Rule: rule, Path: path, Line: line, Text: "[" + escShort(key) + "] " + fmt.Sprintf(format, a...)}
	}
	values := map[string]string{"citations": "0", "captured": "0", "decision": "", "earliest": ""}
	fail := func(exit int, findings ...base.Finding) base.Result {
		return base.Result{Exit: exit, Findings: findings, Values: values}
	}
	if len(found) != 1 {
		return fail(1, no(escRuleUncited, pending, 1, "is the heading of %d entries of the escalation file and its archive; exactly one must carry it", len(found)))
	}
	e := found[0]
	if e.Status != escResolved && e.Status != escSuppressed {
		return fail(1, no(escRuleUncited, e.File, e.Line, "has the status %q; only a RESOLVED or a SUPPRESSED entry accepts anything", e.Status))
	}
	corpus, named, err := escCorpus(w, "", dir)
	if err != nil {
		return refuse(err)
	}
	if !named {
		return fail(1, no(escRuleNoCorpus, e.File, e.Line, "cites an operator, and the directory named holds no readable transcript to check it against"))
	}
	if len(e.Lines) == 0 {
		if e.Timed == "" {
			return fail(1, no(escRuleUncited, e.File, e.Line, "carries no operator authorization and names no timed decision"))
		}
		return escCitedTimed(w, e, corpus, files, values, no)
	}

	quoting, err := record.DecQuotingProjects(w, files)
	if err != nil {
		return refuse(err)
	}
	var verdicts []escVerdict
	var findings []base.Finding
	bad := func(rule string, line int, format string, a ...any) {
		verdicts = append(verdicts, escVerdict{Rule: rule})
		findings = append(findings, no(rule, e.File, line, format, a...))
	}
	var earliest time.Time
	var verified []string
	captured := 0
	for _, l := range e.Lines {
		if why := escSlotTrouble(l); why != "" {
			bad(escRuleSlot, l.Line, "its operator authorization does not verify: %s", why)
			continue
		}
		for _, s := range l.Slots {
			a := steer.Cite(w, steer.CiteQuery{Corpus: corpus, Quote: s.Quote, AuthorizedAt: s.At, AcceptCaptured: true, Quoting: quoting})
			ms, read := steer.ParseTime(s.At, nil)
			switch {
			case a.Exit == 0 && read:
				if a.Route == steer.RouteCaptured {
					captured++
				}
				earliest = escEarlier(earliest, time.UnixMilli(ms).UTC())
				verified = append(verified, fmt.Sprintf("VERIFIED line %d, cited at %s: %s, by the %s", l.Line, s.At, a.Answer, a.Route))
			case a.Exit == 1 && a.Answer == steer.CiteShort:
				bad(escRuleShort, l.Line, "quotes %q at %s, under the floor of %d characters", s.Quote, s.At, steer.CiteFloor)
			case a.Exit == 1:
				bad(escRuleUnsaid, l.Line, "quotes %q, which no genuine operator message carries around the cited time %s (%s): %s", s.Quote, s.At, a.Answer, strings.Join(a.Notes, "; "))
			default:
				bad(escRuleUnverifiable, l.Line, "its citation at %s could not be checked: %s", s.At, strings.Join(a.Notes, "; "))
			}
		}
	}
	for _, v := range verified {
		fmt.Fprintln(w.Stdout, base.ShownName(v))
	}
	values["citations"], values["captured"] = strconv.Itoa(len(verified)), strconv.Itoa(captured)
	if exit := escGateExit(verdicts, 0); exit != 0 {
		return fail(exit, findings...)
	}
	values["earliest"] = earliest.Format(time.RFC3339Nano)
	fmt.Fprintf(w.Stdout, "PASS: every citation of the entry is the operator's (%d, %d of them by a captured answer)\nEARLIEST %s\n", len(verified), captured, values["earliest"])
	return base.Result{Values: values}
}

// escCitedTimed answers for an entry that names a timed decision in place of an authorization line. Its time is the one
// the decision proceeds at.
func escCitedTimed(w base.World, e escCitedEntry, corpus steer.Corpus, files []string, values map[string]string, no func(rule, path string, line int, format string, a ...any) base.Finding) base.Result {
	t := escVerify(w, corpus, files, e.Timed, "ENTRY", e.Header)
	at, read := time.Time{}, false
	if t.released() {
		all, err := record.DecEntriesRead(w, files)
		for _, d := range all {
			if err == nil && d.ID == e.Timed {
				ms, ok := steer.ParseTime(d.ProceedsAt, nil)
				at, read = time.UnixMilli(ms).UTC(), ok
			}
		}
	}
	switch {
	case t.Exit == 2 || t.Outcome == record.DecUnverifiable || t.released() && !read:
		return base.Result{Exit: 2, Values: values, Findings: []base.Finding{no(escRuleUnverifiable, e.File, e.Line, "names timed decision %s, which could not be checked: %s", e.Timed, t.Line)}}
	case !t.released():
		return base.Result{Exit: 1, Values: values, Findings: []base.Finding{no(escRuleTimed, e.File, e.Line, "names timed decision %s, which does not release it: %s", e.Timed, t.Line)}}
	}
	for _, l := range t.Late {
		fmt.Fprintln(w.Stdout, base.ShownName("NOTE: "+e.Timed+": "+l))
	}
	values["decision"], values["earliest"] = e.Timed, at.Format(time.RFC3339Nano)
	fmt.Fprintf(w.Stdout, "PASS: timed decision %s, shown to the operator and not answered, releases the entry\nEARLIEST %s\n", e.Timed, values["earliest"])
	return base.Result{Values: values}
}
