package checks

import (
	"math"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeAnchorsProblem is one thing wrong with an anchors file: Line is the entry's line, 0 for the file.
type closeAnchorsProblem struct {
	Line int
	Text string
}

// closeAnchorsRegionProblem judges the generated header region: it must be there, and it must be, byte for
// byte, a region this module renders or rendered, or the one rendered before it from the schema's header lines. Once
// the earlier renderer's opening marker stands in the file, only the stretch it opens is judged.
func closeAnchorsRegionProblem(doc record.CloseAnchorsDoc, schema record.CloseAnchorsSchema) (closeAnchorsProblem, bool) {
	edited := "the generated header region is not what " + base.Command(CloseAuditRenderVerb) + " prints: it was edited by hand; render it again"
	if doc.OpensBefore {
		// The opening marker of the renderer before this one, wherever it stands: what runs from it to the
		// closing marker after it must be that renderer's region, byte for byte.
		if !doc.HasBefore {
			return closeAnchorsProblem{Text: "the generated header region for " + strconv.Quote(schema.Label) + " is opened and never closed; render it again with " + base.Command(CloseAuditRenderVerb)}, true
		}
		if doc.Text[doc.BeforeStart:doc.BeforeEnd]+"\n" != record.CloseAnchorsRenderBefore(schema) {
			return closeAnchorsProblem{Line: 1 + strings.Count(doc.Text[:doc.BeforeStart], "\n"), Text: edited}, true
		}
		return closeAnchorsProblem{}, false
	}
	if !doc.HasRegion {
		return closeAnchorsProblem{Text: "no generated header region for " + strconv.Quote(schema.Label) + "; render one with " + base.Command(CloseAuditRenderVerb)}, true
	}
	if r := doc.Region(); r != record.CloseAnchorsRender(schema.Label) && r != record.CloseAnchorsRenderUnphased(schema.Label) {
		return closeAnchorsProblem{Line: 1 + strings.Count(doc.Text[:doc.RegionStart], "\n"), Text: edited}, true
	}
	return closeAnchorsProblem{}, false
}

// closeAnchorsEntryProblems judges every entry against the schema's fields, in the schema's order: a
// required field that is absent or empty, a value its pattern does not match, a value outside its closed
// set. A file with no entry is a problem of its own. patterns holds each field's pattern, made ready.
func closeAnchorsEntryProblems(entries []record.CloseAnchorsEntry, schema record.CloseAnchorsSchema, patterns map[string]record.CloseAnchorsPattern) []closeAnchorsProblem {
	if len(entries) == 0 {
		return []closeAnchorsProblem{{Text: "no entry below the header: at least the first sprint's entry is expected"}}
	}
	var out []closeAnchorsProblem
	for i, e := range entries {
		tag := "#" + strconv.Itoa(i)
		if e.Has("sprint") {
			tag = e.Get("sprint")
		}
		for _, f := range schema.Fields {
			val := e.Get(f.Name)
			if val == "" {
				if f.Required {
					out = append(out, closeAnchorsProblem{e.Line, "entry sprint=" + tag + ": required field " + strconv.Quote(f.Name) + " is absent or empty"})
				}
				continue
			}
			if p, ok := patterns[f.Name]; ok && !p.Match(val) {
				out = append(out, closeAnchorsProblem{e.Line, "entry sprint=" + tag + ": field " + strconv.Quote(f.Name) + " is " + strconv.Quote(val) + ", which does not match " + f.Pattern})
			}
			if len(f.Enum) > 0 && !closeAnchorsIn(f.Enum, val) {
				out = append(out, closeAnchorsProblem{e.Line, "entry sprint=" + tag + ": field " + strconv.Quote(f.Name) + " is " + strconv.Quote(val) + ", not one of " + strings.Join(f.Enum, ", ")})
			}
		}
	}
	return out
}

func closeAnchorsIn(set []string, v string) bool {
	for _, s := range set {
		if s == v {
			return true
		}
	}
	return false
}

// closeAnchorsHasPending reports whether a sha value is a placeholder: it holds PENDING in any letter
// case. A dotless small i counts as an I, as it does when the value is put in capitals.
func closeAnchorsHasPending(s string) bool {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z':
			b.WriteRune(r - 'a' + 'A')
		case r == 0x131:
			b.WriteByte('I')
		default:
			b.WriteRune(r)
		}
	}
	return strings.Contains(b.String(), "PENDING")
}

// closeAnchorsInt reads a sprint value as a whole number: an optional sign, then ASCII digits, a single
// underscore allowed between two digits. Anything else is not a number.
func closeAnchorsInt(s string) (int, bool) {
	body := s
	if body != "" && (body[0] == '+' || body[0] == '-') {
		body = body[1:]
	}
	if body == "" || body[0] == '_' || body[len(body)-1] == '_' || strings.Contains(body, "__") {
		return 0, false
	}
	digits := strings.ReplaceAll(body, "_", "")
	for i := 0; i < len(digits); i++ {
		if digits[i] < '0' || digits[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(digits)
	if err != nil {
		return 0, false
	}
	if s[0] == '-' {
		n = -n
	}
	return n, true
}

// closeAnchorsPrior is the decision on the prior sprint's anchor, before git is asked.
type closeAnchorsPrior struct {
	Fail        string   // why there is nothing to resolve; "" when Raw is to be resolved
	Raw         string   // the prior entry's sha as written
	CloseReason string   // its close reason, "" for a retro anchor
	Notes       []string // what a reader should know beside the answer
}

// closeAnchorsPriorDecide finds the entry of sprint current-1. With several, the last one written is taken
// and a note says so. No entries, no such entry, no sha, a sha that is a placeholder, and a sha that opens
// with a hyphen are each a failure with its own words.
func closeAnchorsPriorDecide(entries []record.CloseAnchorsEntry, current int) closeAnchorsPrior {
	prior := strconv.Itoa(current - 1)
	if len(entries) == 0 {
		return closeAnchorsPrior{Fail: "the file holds no entry, so there is nothing to resolve"}
	}
	var match *record.CloseAnchorsEntry
	n := 0
	for i := range entries {
		if entries[i].Get("sprint") == prior {
			match = &entries[i]
			n++
		}
	}
	if match == nil {
		var seen []string
		from := 0
		if len(entries) > 6 {
			from = len(entries) - 6
		}
		for _, e := range entries[from:] {
			if e.Has("sprint") {
				seen = append(seen, e.Get("sprint"))
			} else {
				seen = append(seen, "?")
			}
		}
		return closeAnchorsPrior{Fail: "no entry for sprint " + prior + " among the " + strconv.Itoa(len(entries)) + " read (last sprints seen: " + strings.Join(seen, ", ") + ")"}
	}
	var d closeAnchorsPrior
	if n > 1 {
		d.Notes = append(d.Notes, strconv.Itoa(n)+" entries declare sprint "+prior+"; the last one written is taken")
	}
	d.Raw = match.Get("sha")
	switch {
	case d.Raw == "":
		d.Fail = "the sprint " + prior + " entry has no sha"
	case closeAnchorsHasPending(d.Raw):
		d.Fail = "the sprint " + prior + " entry's sha is still the placeholder " + strconv.Quote(d.Raw) + ": the prior retro's merge has not been recorded"
	case d.Raw[0] == '-':
		d.Fail = "the sprint " + prior + " entry's sha " + strconv.Quote(d.Raw) + " opens with a hyphen and names no commit"
	}
	d.CloseReason = match.Get("close_reason")
	return d
}

// closeAnchorsGaps lists the sprints with no entry between a floor and the prior sprint. The floor is the
// lowest sprint the file holds below prior, or one past the archive's highest sprint when that is lower.
// count is how many are missing; shown holds the first twelve.
func closeAnchorsGaps(entries []record.CloseAnchorsEntry, prior int, archiveMax int, hasArchive bool) (floor, count int, shown []int) {
	present := map[int]bool{}
	for _, e := range entries {
		if n, ok := closeAnchorsInt(e.Get("sprint")); ok {
			present[n] = true
		}
	}
	floor = prior
	for n := range present {
		if n < floor {
			floor = n
		}
	}
	if hasArchive && archiveMax < floor-1 {
		floor = archiveMax + 1
	}
	inside := 0
	for n := range present {
		if n >= floor && n < prior {
			inside++
		}
	}
	if count = prior - floor - inside; count < 0 { // more than a number holds
		count = math.MaxInt
	}
	for n := floor; n < prior && len(shown) < 12 && len(shown) < count; n++ {
		if !present[n] {
			shown = append(shown, n)
		}
	}
	return floor, count, shown
}

// closeAnchorsFullSha reports whether s is one full commit id: 40 or 64 lower-case hex digits.
func closeAnchorsFullSha(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if !(s[i] >= '0' && s[i] <= '9' || s[i] >= 'a' && s[i] <= 'f') {
			return false
		}
	}
	return true
}

// closeAnchorsResolved reports whether git's answer names a commit: it said yes and printed one full commit id.
func closeAnchorsResolved(gitOK bool, printed string) bool {
	return gitOK && closeAnchorsFullSha(printed)
}

// closeAnchorsAllZero reports whether a full commit id is the one git writes for "no commit".
func closeAnchorsAllZero(s string) bool {
	return closeAnchorsFullSha(s) && strings.Trim(s, "0") == ""
}

// closeAnchorsSameSprint reports whether an entry's sprint value names the sprint n, written in digits:
// the same text, or the same number.
func closeAnchorsSameSprint(value, n string) bool {
	if value == n {
		return true
	}
	a, ok := closeAnchorsInt(value)
	b, ok2 := closeAnchorsInt(n)
	return ok && ok2 && a == b
}

// closeAnchorsCloseBefore decides a close record before git is asked: the schema must give a closed set of
// reasons, the reason must be in it, the sha must not open with a hyphen.
func closeAnchorsCloseBefore(schema record.CloseAnchorsSchema, reason, sha string) string {
	f, _ := schema.Field("close_reason")
	switch {
	case len(f.Enum) == 0:
		return "the schema declares no closed set of close reasons, so there is none to write against"
	case !closeAnchorsIn(f.Enum, reason):
		return "reason " + strconv.Quote(reason) + " is not one of " + strings.Join(f.Enum, ", ")
	case sha[0] == '-':
		return "sha " + strconv.Quote(sha) + " opens with a hyphen and names no commit"
	}
	return ""
}

// closeAnchorsCloseAfter decides a close record once git has answered: the sha must have resolved to one
// full commit id, must not be a placeholder, and the sprint must have no entry yet.
func closeAnchorsCloseAfter(entries []record.CloseAnchorsEntry, sprint, sha string, gitOK bool, resolved string) string {
	switch {
	case !closeAnchorsResolved(gitOK, resolved):
		return "sha " + strconv.Quote(sha) + " does not resolve to a commit here: a close record carries the commit the sprint stopped at"
	case closeAnchorsHasPending(sha):
		return "sha " + strconv.Quote(sha) + " is a placeholder: the sprint has stopped, so its commit is known"
	}
	for _, e := range entries {
		if closeAnchorsSameSprint(e.Get("sprint"), sprint) {
			return "sprint " + sprint + " already has an entry (line " + strconv.Itoa(e.Line) + "): a second one would give the sprint two anchors"
		}
	}
	return ""
}

// closeAnchorsWideFields splits a line at runs of the wide separator set.
func closeAnchorsWideFields(s string) []string {
	var out []string
	start := -1
	for i, r := range s {
		if record.CloseTextIsSpace(r) {
			if start >= 0 {
				out = append(out, s[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	if start >= 0 {
		out = append(out, s[start:])
	}
	return out
}

// closeAnchorsRef is one line git hands a pre-push hook that is about the trunk.
type closeAnchorsRef struct {
	Kind          string // "delete", "create", "range" or "malformed"
	Local, Remote string
}

// closeAnchorsRefs reads git's push lines (local ref, local id, remote ref, remote id). lines is how many
// non-blank lines there were; refs holds the ones whose remote ref is the trunk's. The three
// ids and names are taken from the end: a local ref is as typed and may hold blanks. A line with fewer than
// three fields is passed over. A trunk line whose two ids are not full commit ids is malformed.
func closeAnchorsRefs(stdin, trunk string) (lines int, refs []closeAnchorsRef) {
	for _, ln := range record.CloseTextSplitLines(stdin) {
		parts := closeAnchorsWideFields(ln)
		if len(parts) == 0 {
			continue
		}
		lines++
		if len(parts) < 3 {
			continue
		}
		parts = parts[len(parts)-3:]
		if parts[1] != "refs/heads/"+trunk {
			continue
		}
		r := closeAnchorsRef{Local: parts[0], Remote: parts[2]}
		switch {
		case !closeAnchorsFullSha(r.Local) || !closeAnchorsFullSha(r.Remote):
			r.Kind = "malformed"
		case closeAnchorsAllZero(r.Local):
			r.Kind = "delete"
		case closeAnchorsAllZero(r.Remote):
			r.Kind = "create"
		default:
			r.Kind = "range"
		}
		refs = append(refs, r)
	}
	return lines, refs
}

// closeAnchorsBackfill judges one commit pushed straight to the trunk. claims says its subject is the
// licensed backfill subject; paths are the files it changes; allowed is the complete set the licensed
// commit may change. A commit that claims the subject and changes any other set, and a commit that changes
// exactly the licensed set under another subject, are each a finding; every other commit is not this
// rule's business.
func closeAnchorsBackfill(claims bool, paths, allowed []string) (finding string, outside []string) {
	have, want := map[string]bool{}, map[string]bool{}
	for _, p := range paths {
		have[p] = true
	}
	for _, p := range allowed {
		want[p] = true
	}
	same := len(have) == len(want)
	for p := range have {
		if !want[p] {
			same = false
			outside = append(outside, p)
		}
	}
	sort.Strings(outside)
	switch {
	case claims && !same:
		return "claims", outside
	case same && !claims:
		return "unlicensed", nil
	}
	return "", nil
}
