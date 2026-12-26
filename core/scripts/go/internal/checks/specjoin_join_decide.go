package checks

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The joins of `check spec-join`: locked requirement to capability, capability to functional requirement,
// story to both, and the two borrowed verdicts.

// SpecJoinEntry is one line of a spec's memlog: every line of the file, in order, each on its own (a wrapped
// entry is not joined). Type is the type word of an entry's tag where join (1) reads that type, `capability`
// for `- (capability) ...` and for `- (capability by <author>) ...`, and "" for any other line. Line is the
// line's bytes as they are.
type SpecJoinEntry struct {
	Type string
	Line string
}

// The tag's blanks are the six of the C locale. A tag set off by any other blank is no tag, and a requirement
// that rests on it is owed.
var specJoinTag = regexp.MustCompile(`^` + specJoinB + `*[-*]` + specJoinB + `*\((capability|capabilities|disposition|decision)(?:` + specJoinB + `[^)]*)?\)`)

// SpecJoinEntries reads a memlog's bytes into its lines, the frontmatter's among them.
func SpecJoinEntries(text string) (entries []SpecJoinEntry) {
	for _, l := range specJoinLines(text) {
		e := SpecJoinEntry{Line: l}
		if m := specJoinTag.FindStringSubmatch(l); m != nil {
			e.Type = m[1]
		}
		entries = append(entries, e)
	}
	return entries
}

// SpecJoinLine is one line the verb prints; Err sends it to standard error.
type SpecJoinLine struct {
	Err  bool
	Text string
}

// SpecJoinBook is a run's account: what it prints, what it found, and the baseline that excuses findings
// already on file. Refused stops the run: a join could not be made.
type SpecJoinBook struct {
	Lines   []SpecJoinLine
	Failed  bool
	Refused bool
	Notes   int

	baseline string // the baseline as the caller named it
	keys     []string
	hit      map[string]bool
}

// SpecJoinNewBook opens an account. path and text are the baseline's, "" for none: one key a line, `#` opens
// a comment.
func SpecJoinNewBook(path, text string) *SpecJoinBook {
	b := &SpecJoinBook{baseline: base.ShownName(path), hit: map[string]bool{}}
	for _, l := range specJoinLines(text) {
		if i := strings.IndexByte(l, '#'); i >= 0 {
			l = l[:i]
		}
		if l = base.TrimSpaceC(l); l != "" {
			b.keys = append(b.keys, l)
		}
	}
	return b
}

func (b *SpecJoinBook) say(format string, a ...any) {
	b.Lines = append(b.Lines, SpecJoinLine{Text: fmt.Sprintf(format, a...)})
}

func (b *SpecJoinBook) note(format string, a ...any) {
	b.say("  note  "+format, a...)
	b.Notes++
}

func (b *SpecJoinBook) fail(format string, a ...any) {
	b.Lines = append(b.Lines, SpecJoinLine{Err: true, Text: "FAIL: " + fmt.Sprintf(format, a...)})
	b.Failed = true
}

// Refuse records why the run could not be made.
func (b *SpecJoinBook) Refuse(format string, a ...any) {
	b.Lines = append(b.Lines, SpecJoinLine{Err: true, Text: SpecJoinVerb + ": " + fmt.Sprintf(format, a...)})
	b.Refused = true
}

// failJoin records a finding under its key, or that the baseline holds the key.
func (b *SpecJoinBook) failJoin(key, format string, a ...any) {
	for _, k := range b.keys {
		if k == key {
			b.say("  BASELINED  %s — pre-existing, suppressed by %s (still reproducing)", base.ShownName(key), b.baseline)
			b.hit[key] = true
			return
		}
	}
	b.fail(format, a...)
}

// Close judges the baseline itself, last: an entry whose finding did not come up is a finding. n is the
// number of entries.
func (b *SpecJoinBook) Close() (n int) {
	for _, k := range b.keys {
		if !b.hit[k] {
			b.fail("baseline entry '%s' in %s did NOT reproduce this run. The failure it was written to excuse is gone, so the entry now excuses nothing — and would silently suppress the next real instance of that same id. Delete the line. A baseline must not outlive its cause.", base.ShownName(k), b.baseline)
		}
	}
	return len(b.keys)
}

func specJoinTextLine(line string) bool {
	return utf8.ValidString(line) && strings.IndexByte(line, 0) < 0
}

var specJoinRun = regexp.MustCompile(`^((?:,[ \t]*(?:and[ \t]+)?|/|[ \t]+and[ \t]+))-([0-9]+[a-z]?)`)

// SpecJoinExpand writes a run of requirement ids out: `LR-S1-2, -8` as `LR-S1-2, LR-S1-8`. The short form
// stands directly after a full id and after `, `, `, and `, `/` or ` and `; a number that something else is
// written against (`-20%`, `-2.5`, `-2026-12`) is no id and ends the run.
func SpecJoinExpand(line string) string {
	var out strings.Builder
	s := line
	prev := byte(0) // the byte before s; 0 at the line's start
	for {
		at := specJoinFindReq(s)
		if at < 0 {
			break
		}
		id := specJoinReqID.FindString(s[at:])
		if at > 0 {
			prev = s[at-1]
		}
		inside := prev != 0 && (specJoinIDByte(prev) || prev == '_')
		out.WriteString(s[:at+len(id)])
		s = s[at+len(id):]
		prev = id[len(id)-1]
		if inside {
			continue
		}
		stem := id[:strings.LastIndexByte(id, '-')+1]
		for {
			m := specJoinRun.FindStringSubmatch(s)
			if m == nil {
				break
			}
			rest := s[len(m[0]):]
			if rest != "" && (specJoinIDByte(rest[0]) || rest[0] == '_' || rest[0] == '%' ||
				rest[0] == '.' && len(rest) > 1 && (specJoinDigit(rest[1]) || rest[1] == '.')) {
				break
			}
			out.WriteString(m[1] + stem + m[2])
			s, prev = rest, m[2][len(m[2])-1]
		}
	}
	return out.String() + s
}

func specJoinFindReq(s string) int {
	for from := 0; ; {
		i := strings.Index(s[from:], "LR-")
		if i < 0 {
			return -1
		}
		if specJoinReqID.MatchString(s[from+i:]) {
			return from + i
		}
		from += i + 1
	}
}

// specJoinMemlogView is what join (1) reads of a memlog.
type specJoinMemlogView struct {
	lines        []string // expanded
	capabilities []string // expanded, the entries that may map a requirement
	dispositions []string // as written, the entries that may dispose of one
}

func specJoinView(entries []SpecJoinEntry) specJoinMemlogView {
	var v specJoinMemlogView
	for _, e := range entries {
		full := SpecJoinExpand(e.Line)
		v.lines = append(v.lines, full)
		if !specJoinTextLine(e.Line) {
			continue // what cannot be read as text owes its requirements and proves nothing
		}
		switch e.Type {
		case "capability", "capabilities":
			v.capabilities = append(v.capabilities, full)
		case "disposition", "decision":
			v.dispositions = append(v.dispositions, e.Line)
		}
	}
	return v
}

var (
	specJoinDeclares = regexp.MustCompile(`^` + specJoinB + `*[-*]` + specJoinB + `+(?:\*\*|__)?(LR-[A-Za-z0-9]+-[0-9]+[a-z]?)`)
)

// SpecJoinDeclared lists the requirements a locked-requirements file declares: the ids that are the subject
// of a list item in its blocks. path is how a refusal names the file.
func SpecJoinDeclared(path string, blocks []string) (ids []string, refusal string) {
	text := strings.Join(blocks, "\n")
	if strings.Trim(text, "\n") == "" {
		return nil, fmt.Sprintf("DISARMED — EXAMINED NOTHING — %s yielded no LOCKED_REQUIREMENTS block CONTENT. Either the file carries no block at all, or every block it carries is empty. The block is what DECLARES join (1)'s population; with no content there is no population, and closing the join against an empty set prints the same PASS line as a spec that closes it for real. If this sprint genuinely ships no locked requirements, omit --locked-requirements and say so at the call site.", path)
	}
	mentioned := false
	for _, l := range strings.Split(text, "\n") {
		if !specJoinTextLine(l) {
			return nil, fmt.Sprintf("DISARMED — a LOCKED_REQUIREMENTS block of %s holds a line that is not text, so what it declares cannot be told.", path)
		}
		if specJoinDoubt(l, specJoinDeclares) {
			return nil, fmt.Sprintf("DISARMED — a LOCKED_REQUIREMENTS block of %s holds a list item whose marker is followed by a blank that is neither a space nor a tab, so it can be neither read as a declaration nor passed over. Write a plain space there: %s", path, specJoinCut(l, 120))
		}
		if m := specJoinDeclares.FindStringSubmatch(l); m != nil {
			ids = append(ids, m[1])
		}
		mentioned = mentioned || len(specJoinIDs(specJoinReqID, l, false)) > 0
	}
	switch {
	case len(ids) > 0:
		return specJoinSorted(ids), ""
	case mentioned:
		return nil, fmt.Sprintf("DISARMED — the LOCKED_REQUIREMENTS block of %s mentions LR-<...> identifiers but DECLARES none in the list-item shape this check reads — a bullet whose subject is the id, optionally emphasised: '- LR-<id>', '- **LR-<id>**', '- __LR-<id>__'. Either the file is malformed, or the declaration grammar has changed and this reader must change with it. It is not a sprint that locked zero requirements, and it must not be scored as one.", path)
	}
	return nil, fmt.Sprintf("DISARMED — EXAMINED NOTHING — the LOCKED_REQUIREMENTS block of %s declares no locked requirements at all. Join (1) would close against an empty set and print the same PASS line as a spec that closes it for real.", path)
}

// specJoinDisposed gives the reason a requirement is disposed of as mapping to no capability, "" when it is
// not: the token stands directly after its id, and a reason after the token.
func specJoinDisposed(lr string, dispositions []string) string {
	token := regexp.MustCompile(`(?:^|[^A-Za-z0-9-])` + lr + specJoinB + `+NO-CAPABILITY` + specJoinB)
	for _, l := range dispositions {
		if !token.MatchString(l) {
			continue
		}
		reason := base.TrimLeftSpaceC(l[strings.LastIndex(l, "NO-CAPABILITY")+len("NO-CAPABILITY"):])
		if SpecJoinIsReason(reason) {
			return reason
		}
		return ""
	}
	return ""
}

// Requirements is join (1): every locked requirement reaches a capability. declared is nil when no file
// declares the requirements; they are then every id in the memlog. n is how many there are.
func (b *SpecJoinBook) Requirements(memlog string, entries []SpecJoinEntry, locked string, declared []string) (n int) {
	v := specJoinView(entries)
	if len(v.capabilities) == 0 {
		b.Refuse("DISARMED — EXAMINED NOTHING — %s contains no '(capability)' entries. The LR->CAP join reads those entries and only those; with none present it would close against an empty set. An optional qualifier after the type — '(capability by <author>)' — is legal and is read here; a memlog with neither form has no capability entries at all. If bmad-spec's memlog entry TYPES change, this predicate must change with them rather than fall back to scanning every line.", memlog)
		return 0
	}
	ids, source := declared, locked+" (declared in its LOCKED_REQUIREMENTS block)"
	if declared == nil {
		source = memlog + " (every LR-<...> identifier appearing anywhere in it)"
		certain := 0
		for _, l := range v.lines {
			if specJoinTextLine(l) {
				certain += len(specJoinIDs(specJoinReqID, l, true))
			}
			ids = append(ids, specJoinIDs(specJoinReqID, l, false)...)
		}
		if certain == 0 {
			b.Refuse("DISARMED — EXAMINED NOTHING — no LR-<...> identifiers found in %s. Join (1) has nothing to check, which is not the same as closing.", memlog)
			return 0
		}
		ids = specJoinSorted(ids)
	}
	n = len(ids)
	b.say("join (1) reads %d locked requirement(s) from %s", n, source)
	checked := 0
	for _, lr := range ids {
		if declared != nil {
			named, certain := false, false
			for _, l := range v.lines {
				if specJoinNames(l, lr) {
					named = true
					certain = certain || specJoinTextLine(l)
				}
			}
			if !named {
				b.note("%s is declared in %s but appears nowhere in %s — the spec never journalled it, so this join has no evidence either way about whether it reaches a capability.", lr, locked, memlog)
				continue
			}
			if certain {
				checked++
			}
		}
		if reason := specJoinDisposed(lr, v.dispositions); reason != "" {
			b.note("%s is dispositioned NO-CAPABILITY in %s — %s", lr, memlog, reason)
			continue
		}
		mapped := false
		for _, l := range v.capabilities {
			if specJoinNames(l, lr) && len(specJoinIDs(specJoinCapID, l, true)) > 0 {
				mapped = true
				break
			}
		}
		if !mapped {
			b.failJoin("lr:"+lr, "%s appears in the memlog but no capability entry cites it alongside a CAP-<n>. A locked requirement that reaches no capability is dropped, and every artifact downstream stays internally consistent while it is missing. Either map it to a capability, record an explicit SUPERSEDED/AMENDED disposition for it, or — if it asserts no behaviour of its own and correctly maps to none — record '- (disposition) %s NO-CAPABILITY <reason>' in %s.", lr, lr, memlog)
		}
	}
	if declared != nil && checked == 0 {
		b.Refuse("DISARMED — EXAMINED NOTHING — all %d locked requirement(s) declared in %s are absent from %s, so join (1) checked NOTHING and would print the same PASS line as a spec that closes it for real. The usual cause is --locked-requirements naming a different sprint's file than --spec. Confirm the two name the same sprint.", n, locked, memlog)
	}
	return n
}

var specJoinFR = func() *regexp.Regexp {
	re := regexp.MustCompile(`(?:^|[^A-Za-z0-9-])N?FR-?[A-Za-z0-9]*-?[0-9]+`)
	re.Longest()
	return re
}()

// Plan is join (2): every capability is cited by a line of the PRD that names a functional requirement. ids
// are the functional requirements the PRD names.
func (b *SpecJoinBook) Plan(prd, text string, caps []string) (ids map[string]bool) {
	ids = map[string]bool{}
	var entries []string
	for _, l := range specJoinLines(text) {
		found := specJoinFR.FindAllString(l, -1)
		if len(found) == 0 {
			continue
		}
		entries = append(entries, l)
		for _, id := range found {
			if !specJoinIDByte(id[0]) {
				_, size := utf8.DecodeRuneInString(id)
				id = id[size:]
			}
			ids[id] = true
		}
	}
	if len(entries) == 0 {
		b.Refuse("DISARMED — EXAMINED NOTHING — %s contains no functional-requirement identifiers (nothing matching FR-<n> / FR-S<N>-<n>). Join (2) has nothing to read, which is not the same as closing.", prd)
		return nil
	}
	for _, c := range caps {
		if !specJoinAnyNames(entries, c) {
			b.failJoin("fr:"+c, "%s is defined in SPEC.md but no functional requirement in %s cites it. A capability with no FR behind it is specified and unplanned — it reaches no epic, no story and no test. Add the citation to the FR entry, in the form research-requirements.md mandates.", c, prd)
		}
	}
	return ids
}

func specJoinAnyNames(lines []string, id string) bool {
	for _, l := range lines {
		if specJoinNames(l, id) {
			return true
		}
	}
	return false
}

// specJoinField is a story's field: the value on the first line that opens with its name.
func specJoinField(lines []string, name string) (value string, there bool) {
	for _, l := range lines {
		if strings.HasPrefix(l, name+":") {
			return base.TrimLeftSpaceC(l[len(name)+1:]), true
		}
	}
	return "", false
}

// specJoinMembers splits a field's list; brackets and quotes are dropped, then commas and blanks divide.
func specJoinMembers(value string) []string {
	value = strings.NewReplacer("[", "", "]", "", `"`, "", "'", "").Replace(value)
	return strings.FieldsFunc(value, func(r rune) bool { return r == ' ' || r == '\t' || r == ',' })
}

func specJoinBase(path string) string { return path[strings.LastIndexByte(path, '/')+1:] }

// Story is join (3): each capability and each functional requirement a story names exists. kernel and prd
// are how a finding names the two files.
func (b *SpecJoinBook) Story(path, text, kernel, prd string, caps []string, frs map[string]bool) {
	lines, name := specJoinLines(text), specJoinBase(path)
	path = base.ShownName(path)

	value, _ := specJoinField(lines, "frs")
	refs := specJoinMembers(value)
	if base.TrimSpaceC(strings.Join(refs, "")) == "" {
		b.note("%s carries no 'frs:' ids, so its FR join is not checked", base.ShownName(name))
		refs = nil
	}
	for _, fr := range refs {
		if !frs[fr] {
			b.failJoin("story-fr:"+name+":"+fr, "%s cites '%s' in 'frs:' and %s carries no such functional-requirement id. Cite an FR id the PRD defines, or drop the stale one.", path, fr, prd)
		}
	}

	defined := map[string]bool{}
	for _, c := range caps {
		defined[c] = true
	}
	value, there := specJoinField(lines, "capabilities")
	named := false
	for _, c := range specJoinMembers(value) {
		if !strings.Contains(c, "CAP-") {
			continue
		}
		named = true
		if !defined[c] {
			b.failJoin("story-cap:"+name+":"+c, "%s cites '%s' and %s defines no such capability. A story pointing at an ID that does not exist is a story nobody can trace, and CAP-<n> is never renumbered — so this is a typo or a stale reference, not a renumbering.", path, c, kernel)
		}
	}
	if named {
		return
	}
	why, _ := specJoinField(lines, "capabilities_rationale")
	why = base.TrimSpaceC(why)
	switch {
	case !there:
		b.failJoin("story:"+name, "%s carries no 'capabilities:' frontmatter field at all. That field is the only mechanical link from a story to the spec; without it the story's place in the chain is prose. Add it — with the CAP-<n> ids this story implements, or empty plus a 'capabilities_rationale:' saying why it implements none.", path)
	case strings.Trim(specJoinTrimWide(why), `"'`) != "":
		b.note("%s declares no capability, with a rationale: %s", base.ShownName(name), why)
	case base.TrimSpaceC(strings.Join(specJoinMembers(value), "")) != "":
		b.failJoin("story:"+name, "%s declares 'capabilities:' as '%s', which names no CAP-<n> id, and gives no 'capabilities_rationale:'. Either name the CAP-<n> ids it implements, or state why it implements none: 'capabilities_rationale: <reason>'.", path, base.TrimSpaceC(value))
	default:
		b.failJoin("story:"+name, "%s declares 'capabilities:' EMPTY and gives no 'capabilities_rationale:'. The field IS present — this is not a missing field, it is an unexplained claim that this story implements none of the spec's capabilities. Either name the CAP-<n> ids it implements, or state why it implements none: 'capabilities_rationale: <reason>'.", path)
	}
}

// specJoinJSONText lists the text values a JSON file gives one key, in order; whole is false when the key
// also stands with a value of another kind.
func specJoinJSONText(text, key string) (values []string, whole bool) {
	at := regexp.MustCompile(`"` + key + `"` + specJoinW + `*:`)
	val := regexp.MustCompile(`"` + key + `"` + specJoinW + `*:` + specJoinW + `*"([^"]*)"`)
	for _, m := range val.FindAllStringSubmatch(text, -1) {
		values = append(values, m[1])
	}
	return values, len(at.FindAllString(text, -1)) == len(values)
}

var (
	specJoinTotal  = regexp.MustCompile(`"total_findings"` + specJoinB + `*:` + specJoinB + `*([0-9]+)`)
	specJoinDetail = regexp.MustCompile(`"(?:category|detail)"`)
)

// Lint reads the spine lint's own findings: any high one fails, low ones are recorded. A severity that is
// neither, or findings without one, cannot be judged.
func (b *SpecJoinBook) Lint(path, text string) {
	total, found := "", false
	for _, m := range specJoinTotal.FindAllStringSubmatch(text, -1) {
		if !found || strings.Trim(total, "0") == "" {
			total, found = m[1], true
		}
	}
	if !found {
		b.Refuse("DISARMED — %s carries no \"total_findings\" key, so it is not a lint_spine.py envelope. Exiting 2 rather than reporting a clean spine: a file this check cannot parse is not a file with no findings.", path)
		return
	}
	severities, whole := specJoinJSONText(text, "severity")
	high, odd := 0, ""
	for _, s := range severities {
		switch s {
		case "high":
			high++
		case "low":
		default:
			odd = "'" + s + "'"
		}
	}
	some := strings.Trim(total, "0") != ""
	switch {
	case high > 0:
		b.fail("lint_spine.py reported %d high-severity finding(s) in the architecture spine (%s total, %s). It exits 0 by design and leaves the decision to its caller; this is that decision. An AD missing Binds/Prevents/Rule binds nothing, a reused or non-monotonic AD id breaks the ID stability every downstream join depends on, and an unfilled placeholder is an unratified decision.", high, total, path)
		for _, l := range specJoinLines(text) {
			if specJoinDetail.MatchString(l) {
				b.Lines = append(b.Lines, SpecJoinLine{Err: true, Text: "    " + base.TrimLeftSpaceC(l)})
			}
		}
	case odd != "" || !whole || some && len(severities) == 0:
		if odd == "" {
			odd = "none"
		}
		b.Refuse("DISARMED — %s reports %s finding(s) with a severity that is neither high nor low (found %s), so whether they gate cannot be told.", path, total, odd)
	case some:
		b.note("lint_spine.py reported %s low-severity finding(s) in %s — recorded, not gating.", total, path)
	}
}

// Trace reads the traceability gate's own decision.
func (b *SpecJoinBook) Trace(path, text string) {
	values, whole := specJoinJSONText(text, "gate_status")
	values = specJoinUnique(values)
	for _, v := range values {
		if v == "FAIL" {
			b.fail("the traceability gate decision in %s is FAIL. Requirements are not covered by tests; the matrix names which.", path)
			return
		}
	}
	if whole && len(values) == 1 {
		switch v := values[0]; v {
		case "PASS":
			return
		case "CONCERNS", "WAIVED":
			b.note("traceability gate_status is %s — recorded, not dropped. Matrix: %s", v, path)
			return
		}
	}
	shown := strings.Join(values, ", ")
	if shown == "" {
		shown = "<none>"
	}
	b.Refuse("DISARMED — %s carries no readable \"gate_status\" (found '%s'). Either the gate was not evaluated or the key was renamed; both would otherwise be indistinguishable from a PASS.", path, shown)
}
