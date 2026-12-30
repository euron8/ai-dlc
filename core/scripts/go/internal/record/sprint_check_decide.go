package record

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"ai-dlc/internal/base"
)

// SprintCheckRule is the rule name on every finding of `sprint check`.
const SprintCheckRule = "sprint-check"

// sprintStoryView is one view as check and derive read it; There is false when the view is not on disk.
type sprintStoryView struct {
	View, Path string
	There      bool
	File       SprintFile
}

// sprintStoryIO is what the two story verbs read beyond the views, handed in so the decision holds no file
// access of its own.
type sprintStoryIO struct {
	// Resolve finds an entry's story file: one path from the root of the tree, or every candidate.
	Resolve func(view string, e SprintEntry, sprint int) (one string, many []string)
	// Read gives a story file's text; ok false when it cannot be read.
	Read func(rel string) (text string, ok bool)
	// Defers lists the AC ids a story file marks as deferring, from the rule that owns that grammar; why is
	// set when the listing gave no answer.
	Defers func(rel string) (ids []string, why string)
	// Named says whether a resolved path and the sprint's story file that --story names are one file, as the
	// file system has it. Asked only for a --story that names a file.
	Named func(one string) bool
	// LeadKeys is the --story argument resolved on the lead checkout; asked is false when none was named.
	LeadKeys func() (keys []string, asked bool, tree string)
}

// sprintStoryAsk is what the caller asked for.
type sprintStoryAsk struct {
	Tree        string
	Sprint      int
	Story       string   // the --story argument, "" for every entry
	Selected    []string // the entry keys it selects
	RequireDone bool
	Closing     []sprintClosing // the closing statuses the tree declares; read only for RequireDone
}

// sprintVerdict is a story verb's answer before it is printed.
type sprintVerdict struct {
	Lines    []string
	Findings []base.Finding
	Outcome  string
	Exit     int
	Skip     bool
}

func (v *sprintVerdict) say(format string, a ...any) {
	v.Lines = append(v.Lines, fmt.Sprintf(format, a...))
}

func sprintEntries(n int) string { return sprintPlural(n, "y", "ies") }

// sprintMigrateName is the command that moves a flat story directory under its sprint, as an installed
// project types it.
func sprintMigrateName() string { return base.Command(SyncArtifactPathsName) }

// SyncArtifactPathsName is the verb of a higher package that moves a project's artifacts under their sprints.
const SyncArtifactPathsName = "sync artifact-paths"

// sprintAbsentDecide answers a --story that selects no entry in the tree. With a lead checkout whose views
// do carry the entry: the story was added to the sprint after this tree branched, which is a skip. Absent
// from both, or no lead checkout named: no skip; the caller goes on and compares nothing.
func sprintAbsentDecide(verb string, ask sprintStoryAsk, io sprintStoryIO, v *sprintVerdict) bool {
	there, asked, lead := io.LeadKeys()
	if !asked {
		return false
	}
	if len(there) == 0 {
		v.say("%s: --story %s selects no entry in %s nor in the lead checkout %s: the entry is absent from both, which is no SKIP.", verb, ask.Story, ask.Tree, lead)
		return false
	}
	v.say("%s: SKIPPED reason=story-absent: --story %s selects no entry in %s, and %s in the lead checkout %s: the entry is absent from the story worktree (a story added to the sprint after this tree branched). Nothing was compared here; the unfiltered run on the lead checkout compares it.",
		verb, ask.Story, ask.Tree, strings.Join(there, ", "), lead)
	v.Outcome, v.Skip = SprintOutcomeStoryAbsent, true
	return true
}

func sprintHeader(verb string, ask sprintStoryAsk, extra string) string {
	h := fmt.Sprintf("%s: sprint %d%s", verb, ask.Sprint, extra)
	if ask.Story != "" {
		keys := strings.Join(ask.Selected, ", ")
		if keys == "" {
			keys = "no entry"
		}
		h += fmt.Sprintf(", --story %s only (%s)", ask.Story, keys)
	}
	return h
}

func sprintIn(keys []string, key string) bool {
	for _, k := range keys {
		if k == key {
			return true
		}
	}
	return false
}

// sprintUnreadDecide ends a story verb, exit 2, on the first view that answers nothing (SprintFile.Unanswered): such a
// view is neither the asked sprint's nor another's.
func sprintUnreadDecide(verb string, views []sprintStoryView, v *sprintVerdict) bool {
	for _, vw := range views {
		if vw.File.Unanswered != nil {
			v.unread(verb, vw.Path, vw.File.Unanswered)
			return true
		}
	}
	return false
}

// unread makes the verdict a refusal: what was said and found before it stands for nothing.
func (v *sprintVerdict) unread(verb, at string, err error) {
	*v = sprintVerdict{Exit: 2}
	v.say("%s: %s: %v. Nothing was judged and nothing was written.", verb, base.ShownName(at), err)
}

// sprintCheckDecide compares every story entry of the sprint with the story file it names. A pass means at
// least one comparison was made; comparing nothing is its own answer, never a pass.
func sprintCheckDecide(s *SprintSchema, views []sprintStoryView, ask sprintStoryAsk, io sprintStoryIO) sprintVerdict {
	const verb = "sprint check"
	var v sprintVerdict
	find := func(p string, line int, format string, a ...any) {
		v.Findings = append(v.Findings, base.Finding{Rule: SprintCheckRule, Path: p, Line: line, Text: fmt.Sprintf(format, a...)})
	}
	if sprintUnreadDecide(verb, views, &v) {
		return v
	}
	v.say("%s", sprintHeader(verb, ask, ""))
	if ask.Story != "" && len(ask.Selected) == 0 && sprintAbsentDecide(verb, ask, io, &v) {
		return v
	}

	type owed struct {
		status string
		ids    []string
	}
	type report struct {
		n      int
		ids    []string
		why    string
		name   string
		status string
	}
	compared, entriesTotal, viewsThere := 0, 0, 0
	perView := map[string]map[string]string{}
	deferredView := map[string]map[string]string{}
	deferredOwed := map[string]owed{}
	forgot, unlisted, unread := map[string]report{}, map[string]report{}, map[string]report{}
	accepted := map[string]bool{}      // a line for each story closed by a declared status
	where := map[string]base.Finding{} // the first place each key was seen, for a finding about both views

	for _, vw := range views {
		label := vw.View + ":"
		if !vw.There {
			v.say("  %-15s no status file on disk", label)
			continue
		}
		viewsThere++
		if vw.File.HasSprint && vw.File.Sprint != ask.Sprint {
			v.say("  %-15s holds sprint %d, not %d: not compared", label, vw.File.Sprint, ask.Sprint)
			continue
		}
		switch vw.File.StoriesState {
		case SprintNoBlock:
			v.say("  %-15s no `stories:` key: nothing to compare", label)
			continue
		case SprintEmpty:
			v.say("  %-15s `stories:` present but empty (a freshly rolled sprint): nothing to compare", label)
			continue
		case SprintNoEntries:
			find(vw.Path, 0, "[%s] a `stories:` key whose block yields NO entry: the mapping is empty, mis-indented, or written in the `- id:` LIST form. A list matches no reader and reports a pass that compared nothing all sprint (the schema: a MAPPING keyed by story id, NOT a list).", vw.View)
			v.say("  %-15s `stories:` present, 0 entries parsed: FINDING", label)
			continue
		}
		// The filter runs before every per-entry finding, so a sibling entry's state reaches no finding.
		entries := vw.File.Entries
		if ask.Story != "" {
			entries = nil
			for _, e := range vw.File.Entries {
				if sprintIn(ask.Selected, e.Key) {
					entries = append(entries, e)
				}
			}
		}
		entriesTotal += len(entries)
		seen := map[string]int{}
		viewCompared := 0
		for _, e := range entries {
			key := e.Key
			if first, dup := seen[key]; dup {
				find(vw.Path, e.Line, "[%s/%s] duplicate story key (lines %d and %d). Two entries under one id: whichever a reader takes, the other one is unenforced.", vw.View, key, first, e.Line)
				continue
			}
			seen[key] = e.Line
			if _, ok := where[key]; !ok {
				where[key] = base.Finding{Path: vw.Path, Line: e.Line}
			}
			dstate, dids, dwhy := sprintDeferred(s, e)
			if dstate == sprintDeferMalformed {
				find(vw.Path, e.Line, "[%s/%s] `deferred_acs` is not one single-line inline list: %s (line %d). Read as empty it would report the deferral discharged. Replace it whole: `%s`, where <ids> is what the merged QA verdict defers, a comma between two ids, or `none`.", vw.View, key, dwhy, e.Line,
					sprintListCommand(key, ask.Sprint, true, ask.Tree))
			} else {
				ids := append([]string(nil), dids...)
				sort.Strings(ids)
				if deferredView[key] == nil {
					deferredView[key] = map[string]string{}
				}
				deferredView[key][vw.View] = strings.Join(ids, ", ")
				if len(ids) > 0 {
					deferredOwed[key] = owed{e.Fields["status"], ids}
				}
			}
			ystatus, has := e.Fields["status"]
			if !has {
				find(vw.Path, e.Line, "[%s/%s] entry carries no `status:` field (line %d).", vw.View, key, e.Line)
				continue
			}
			one, many := io.Resolve(vw.View, e, ask.Sprint)
			if one == "" && len(many) == 0 {
				declared, ok := e.Fields["file"]
				if !ok {
					declared = "<absent>"
				}
				sd, stem := s.StoriesDir(ask.Sprint), sprintKeyStem(key, ask.Sprint)
				find(vw.Path, e.Line, "[%s/%s] names no readable story file (declared `file: %s`; also looked for %s/%s.md and %s/%s-*.md). The story files live under the sprint's OWN directory; a tree still holding them in one flat directory shared across sprints has not been migrated: run `%s` (dry run), then `--apply`.",
					vw.View, key, declared, sd, stem, sd, stem, sprintMigrateName())
				continue
			}
			if one == "" {
				names := make([]string, len(many))
				for i, m := range many {
					names[i] = path.Base(m)
				}
				find(vw.Path, e.Line, "[%s/%s] resolves to %d story files (%s): ambiguous id.", vw.View, key, len(many), strings.Join(names, ", "))
				continue
			}
			name := path.Base(one)
			text, readable := io.Read(one)
			if !readable {
				find(vw.Path, e.Line, "[%s/%s] %s: cannot read the file", vw.View, key, name)
				continue
			}
			fstatus, how, ok := s.StoryFileStatus(text)
			if !ok {
				find(vw.Path, e.Line, "[%s/%s] %s: %s", vw.View, key, name, how)
				continue
			}
			compared++
			viewCompared++
			if perView[key] == nil {
				perView[key] = map[string]string{}
			}
			perView[key][vw.View] = ystatus
			if fstatus != ystatus {
				find(vw.Path, e.Line, "[%s/%s] STATUS MISMATCH: %s says `%s` (%s), %s says `%s` (line %d).", vw.View, key, name, fstatus, how, path.Base(vw.Path), ystatus, e.Line)
			}
			closed := ystatus == "done"
			if ask.RequireDone && !closed {
				wants := sprintClosingWants(ask.Closing)
				if by, ok := sprintClosingBy(ask.Closing, ystatus); ok {
					closed = true
					accepted[fmt.Sprintf("%s: ACCEPTED [%s] status `%s` counts as closed: %s declares it, and %s defines it", verb, key, ystatus, sprintClosingFile, by)] = true
				} else if ystatus == "review" {
					find(vw.Path, e.Line, "[%s/%s] NOT DONE: status `%s` (line %d) where --require-done wants %s. A story past gate 3 has not had its closing writes: dispatch its closing writer (implementation.md section 3, item 4) and re-run.", vw.View, key, ystatus, e.Line, wants)
				} else {
					find(vw.Path, e.Line, "[%s/%s] NOT DONE: status `%s` (line %d) where --require-done wants %s. Only a closed story deploys, and this check prescribes no remedy for `%s`: close the story under the step or extension that defines `%s`, then re-run.", vw.View, key, ystatus, e.Line, wants, ystatus, ystatus)
				}
			}
			if closed && dstate == sprintDeferAbsent {
				n, ok, err := sprintLayeredOwed(text)
				if err != nil {
					v.unread(verb, name, err)
					return v
				}
				if ok && n > 0 {
					forgot[key] = report{n: n, name: name, status: ystatus}
				}
			}
			if closed && dstate == sprintDeferOK {
				ids, why := io.Defers(one)
				if why != "" {
					unread[key] = report{why: why, name: name, status: ystatus}
				}
				var missing []string
				for _, id := range ids {
					if !sprintIn(dids, id) && !sprintIn(missing, id) {
						missing = append(missing, id)
					}
				}
				if missing != nil {
					unlisted[key] = report{ids: missing, name: name, status: ystatus}
				}
			}
		}
		v.say("  %-15s %d entr%s, %d comparison(s)", label, len(entries), sprintEntries(len(entries)), viewCompared)
	}

	// Both views are authoritative for a story entry. Disagreement between them is reported.
	disagree := func(vals map[string]string, quote func(string) string) (string, bool) {
		distinct := map[string]bool{}
		var parts []string
		for _, view := range sprintSortedKeysOf(vals) {
			distinct[vals[view]] = true
			parts = append(parts, view+"="+quote(vals[view]))
		}
		return strings.Join(parts, ", "), len(distinct) > 1
	}
	for _, key := range sprintSortedKeysOf(perView) {
		if text, differ := disagree(perView[key], func(x string) string { return "`" + x + "`" }); differ {
			find(where[key].Path, where[key].Line, "[%s] the two views disagree: %s", key, text)
		}
	}
	for _, key := range sprintSortedKeysOf(deferredView) {
		if text, differ := disagree(deferredView[key], func(x string) string { return "`[" + x + "]`" }); differ {
			find(where[key].Path, where[key].Line, "[%s] the two views disagree on `deferred_acs`: %s. Write one list into both: `%s`, where <ids> is what the merged QA verdict defers, a comma between two ids, or `none`.", key, text,
				sprintListCommand(key, ask.Sprint, true, ask.Tree))
		}
	}

	v.say("")
	// A state, not a finding: a story may close done at gate 3 with ACs owed to the deploy step.
	for _, key := range sprintSortedKeysOf(deferredOwed) {
		o := deferredOwed[key]
		v.say("%s: DEFERRED [%s] status `%s`, %d AC(s) still owed to deploy-validate §4b: %s", verb, key, o.status, len(o.ids), strings.Join(o.ids, ", "))
	}
	for _, line := range sprintSortedKeysOf(accepted) {
		v.say("%s", line)
	}
	// Reports, never findings: none moves the exit.
	for _, key := range sprintSortedKeysOf(forgot) {
		r := forgot[key]
		v.say("%s: REPORT [%s] `%s` with %d live_ops/manual_operator AC(s) in %s and no `deferred_acs` field: list the ids still owed to §4b, or write `deferred_acs: []`", verb, key, r.status, r.n, r.name)
	}
	for _, key := range sprintSortedKeysOf(unlisted) {
		r := unlisted[key]
		v.say("%s: REPORT [%s] `%s` with %d AC(s) carrying `defers_to` in %s that `deferred_acs` does not list: %s: list them if still owed to §4b", verb, key, r.status, len(r.ids), r.name, strings.Join(r.ids, ", "))
	}
	for _, key := range sprintSortedKeysOf(unread) {
		r := unread[key]
		v.say("%s: REPORT [%s] `%s` and the `defers_to` listing of %s failed, so no id was compared: %s", verb, key, r.status, r.name, r.why)
	}
	switch {
	case len(v.Findings) > 0:
		v.say("%s: FAIL: %d finding(s), %d comparison(s) over %d entr%s", verb, len(v.Findings), compared, entriesTotal, sprintEntries(entriesTotal))
		v.Outcome, v.Exit = SprintOutcomeFindings, 1
	case compared == 0:
		text := fmt.Sprintf("EXAMINED NOTHING, COMPARED NOTHING: %d status file%s on disk, %d story entr%s for sprint %d. This is not a pass. A gate fails on it once stories exist; before they do it is that gate's planning exemption.",
			viewsThere, sprintPlural(viewsThere, "", "s"), entriesTotal, sprintEntries(entriesTotal), ask.Sprint)
		v.say("%s: %s", verb, text)
		find(ask.Tree, 0, "%s", text)
		v.Outcome, v.Exit = SprintOutcomeComparedNothing, 1
	default:
		v.say("%s: PASS: %d comparison(s) over %d entr%s, 0 finding(s)", verb, compared, entriesTotal, sprintEntries(entriesTotal))
		v.Outcome = SprintOutcomePass
	}
	return v
}

// sprintSortedKeysOf lists a map's keys in order.
func sprintSortedKeysOf[V any](m map[string]V) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// sprintNoSprintVerdict is the answer when no view carries a sprint key and none was named: there is no
// sprint whose stories could be compared.
func sprintNoSprintVerdict(verb, rule, tree string) sprintVerdict {
	var v sprintVerdict
	text := "EXAMINED NOTHING, COMPARED NOTHING: no status file on disk carries a `sprint:` key, so there is no sprint whose stories could be compared."
	v.say("%s: %s", verb, text)
	v.Findings = []base.Finding{{Rule: rule, Path: tree, Text: text}}
	v.Outcome, v.Exit = SprintOutcomeComparedNothing, 1
	return v
}

// sprintDisagreeVerdict is the answer when the views hold different sprint numbers.
func sprintDisagreeVerdict(verb, rule, tree, text string) sprintVerdict {
	var v sprintVerdict
	v.say("%s: %s", verb, text)
	v.Findings = []base.Finding{{Rule: rule, Path: tree, Text: text}}
	v.Outcome, v.Exit = SprintOutcomeViewsDisagree, 1
	return v
}
