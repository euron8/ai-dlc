package round

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/seal"
)

// The checks of one shard's header. Each returns the refusal's text, "" for none; the order they are asked in
// decides which refusal is printed.

// The two axes a shard is checked on.
const (
	MergeAdvAxisConvergence = "convergence"
	MergeAdvAxisElicitation = "elicitation"
)

// mergeAdvHdrProgram is the name a merged pass gives its writer. The refusals name where a shard reads the grammar,
// and the rule that closes findings.
const (
	mergeAdvHdrProgram = "`" + MergeAdversarialVerb + "`"
	// mergeAdvHdrOldProgram is the name that passes merged by an older release hold on their writer line.
	mergeAdvHdrOldProgram = "merge-adversarial-shards" + ".sh"
	mergeAdvHdrJoinRule   = "`" + ConvergeVerb + "`"
	mergeAdvHdrGrammar    = "the brief that `" + BriefAdversaryVerb + "` writes"
)

// mergeAdvHdrMarker opens the line a finished shard ends in.
const mergeAdvHdrMarker = "seat-complete: "

// mergeAdvHdrCount is a count as the header declares it: its digits, and the number they read as. Fits is
// false for more digits than a number holds; such a count passes no comparison.
type mergeAdvHdrCount struct {
	Text string
	N    int64
	Fits bool
}

// mergeAdvHdrValues is what a sound header declares.
type mergeAdvHdrValues struct {
	Critical, Major       mergeAdvHdrCount
	PriorScope, Underived mergeAdvHdrCount // the defaults filled in: all criticals; none
	Minor                 mergeAdvHdrCount // the default filled in: none
	Verdict               string           // "" on the elicitation axis
	InvokedAt             string
	Divergent             bool // the shard itself declares the divergence
}

var (
	mergeAdvHdrISO    = regexp.MustCompile(`^[0-9]{4}-[0-9]{2}-[0-9]{2}T[0-9]{2}:[0-9]{2}:[0-9]{2}(\.[0-9]{1,9})?Z$`)
	mergeAdvHdrMarkN  = regexp.MustCompile(`findings=([0-9]+)[ \t]*$`)
	mergeAdvHdrDigits = regexp.MustCompile(`^[0-9]+$`)
)

// mergeAdvHdrNumber reads digits as a decimal number; anything else is a count with no text.
func mergeAdvHdrNumber(s string) mergeAdvHdrCount {
	if !mergeAdvHdrDigits.MatchString(s) {
		return mergeAdvHdrCount{}
	}
	n, err := strconv.ParseInt(s, 10, 64)
	return mergeAdvHdrCount{Text: s, N: n, Fits: err == nil}
}

// mergeAdvHdrVerdict is a verdict value with its letters upper-cased and every run of anything else one
// underscore, none at either end.
func mergeAdvHdrVerdict(v string) string {
	var b strings.Builder
	gap := false
	for i := 0; i < len(v); i++ {
		c := v[i]
		if c >= 'a' && c <= 'z' {
			c -= 'a' - 'A'
		}
		if c < 'A' || c > 'Z' {
			gap = true
			continue
		}
		if gap && b.Len() > 0 {
			b.WriteByte('_')
		}
		gap = false
		b.WriteByte(c)
	}
	return b.String()
}

// mergeAdvHdrOr is s, or alt when s is empty.
func mergeAdvHdrOr(s, alt string) string {
	if s == "" {
		return alt
	}
	return s
}

// mergeAdvHdrBlocks refuses a file that does not hold exactly one provenance block.
func mergeAdvHdrBlocks(p MergeAdvParsed, file string) string {
	if p.Starts == 1 && p.Ends == 1 {
		return ""
	}
	return fmt.Sprintf("%s carries %d provenance block opening(s) and %d closing(s); a shard carries exactly one block", file, p.Starts, p.Ends)
}

// mergeAdvHdrCore reads the block count, the counts and their bounds, the verdict (or that there is none)
// and the start time.
func mergeAdvHdrCore(p MergeAdvParsed, file, axis string) (v mergeAdvHdrValues, refusal string) {
	if refusal = mergeAdvHdrBlocks(p, file); refusal != "" {
		return v, refusal
	}
	count := func(key string) mergeAdvHdrCount {
		s, _ := p.Field(key)
		return mergeAdvHdrNumber(s)
	}
	v.Critical, v.Major = count("findings_critical"), count("findings_major")
	if v.Critical.Text == "" || v.Major.Text == "" {
		return v, file + " does not declare integer findings_critical and findings_major"
	}
	if refusal = mergeAdvHdrPlain(file, "findings_critical", v.Critical); refusal != "" {
		return v, refusal
	}
	if refusal = mergeAdvHdrPlain(file, "findings_major", v.Major); refusal != "" {
		return v, refusal
	}
	if v.PriorScope = count("findings_critical_prior_scope"); v.PriorScope.Text == "" {
		v.PriorScope = v.Critical
	}
	if refusal = mergeAdvHdrPlain(file, "findings_critical_prior_scope", v.PriorScope); refusal != "" {
		return v, refusal
	}
	if !mergeAdvHdrWithin(v.PriorScope, v.Critical) {
		return v, fmt.Sprintf("%s declares findings_critical_prior_scope=%s above findings_critical=%s", file, v.PriorScope.Text, v.Critical.Text)
	}
	if v.Underived = count("findings_major_underived"); v.Underived.Text == "" {
		v.Underived = mergeAdvHdrNumber("0")
	}
	if refusal = mergeAdvHdrPlain(file, "findings_major_underived", v.Underived); refusal != "" {
		return v, refusal
	}
	if !mergeAdvHdrWithin(v.Underived, v.Major) {
		return v, fmt.Sprintf("%s declares findings_major_underived=%s above findings_major=%s", file, v.Underived.Text, v.Major.Text)
	}
	if v.Minor = count("findings_minor"); v.Minor.Text == "" {
		v.Minor = mergeAdvHdrNumber("0")
	}
	if refusal = mergeAdvHdrPlain(file, "findings_minor", v.Minor); refusal != "" {
		return v, refusal
	}
	raw, _ := p.Field("verdict")
	if axis == MergeAdvAxisElicitation {
		if raw != "" {
			return v, file + " declares a verdict; an elicitation shard carries none"
		}
	} else {
		v.Verdict = mergeAdvHdrVerdict(raw)
		switch v.Verdict {
		case "EXIT_CONDITION_MET", "EXIT_CONDITION_NOT_MET":
		case "DIVERGENT_HARD_BLOCK":
			v.Divergent = true
		default:
			return v, fmt.Sprintf("%s declares verdict '%s', not one of EXIT_CONDITION_MET EXIT_CONDITION_NOT_MET DIVERGENT_HARD_BLOCK", file, mergeAdvHdrOr(v.Verdict, "<none>"))
		}
	}
	v.InvokedAt, _ = p.Field("invoked_at")
	if !mergeAdvHdrISO.MatchString(v.InvokedAt) {
		return v, fmt.Sprintf("%s invoked_at '%s' is not ISO 8601 UTC to the second (an optional .<fraction> before Z is accepted)", file, mergeAdvHdrOr(v.InvokedAt, "<none>"))
	}
	return v, ""
}

// mergeAdvHdrWithin: a is a number no larger than b.
func mergeAdvHdrWithin(a, b mergeAdvHdrCount) bool { return a.Fits && b.Fits && a.N <= b.N }

// mergeAdvHdrRole is the value of skill, mode or lead_role: present, no unfilled template placeholder, and on
// the elicitation axis the one skill that runs there. Whether shards agree on it is not asked here.
func mergeAdvHdrRole(p MergeAdvParsed, file, key, axis string) (value, refusal string) {
	value, _ = p.Field(key)
	if value == "" {
		return "", file + " declares no " + key
	}
	if prov.Unfilled(value) {
		return value, fmt.Sprintf("%s declares %s '%s', an unfilled template placeholder; the shard states the value it ran with", file, key, value)
	}
	if key == "skill" && axis == MergeAdvAxisElicitation && value != "bmad-advanced-elicitation" {
		return value, fmt.Sprintf("%s declares skill '%s'; an elicitation shard runs bmad-advanced-elicitation", file, value)
	}
	return value, ""
}

// mergeAdvHdrUnfilled refuses the two fields a merge copies into the pass and nothing else holds to a form, when one
// still holds its taught placeholder.
func mergeAdvHdrUnfilled(p MergeAdvParsed, file string) string {
	for _, f := range []struct{ key, fix string }{
		{"artifact", "write the path of what the shard reviewed"},
		{"resolves_divergence", "write the path of the resolution record, or delete the line when the pass verifies none"},
	} {
		if value, _ := p.Field(f.key); prov.Unfilled(value) {
			return fmt.Sprintf("%s declares %s '%s', an unfilled template placeholder; %s", file, f.key, value, f.fix)
		}
	}
	return ""
}

// mergeAdvHdrTwice refuses a shard whose header gives a key with two different values.
func mergeAdvHdrTwice(file string, twice []prov.Clash) string {
	if len(twice) == 0 {
		return ""
	}
	return file + ": " + twice[0].String() + "; the shard gives each key once"
}

// mergeAdvHdrRoleKeys are the fields every shard of a pass declares alike.
var mergeAdvHdrRoleKeys = []string{"skill", "mode", "lead_role"}

// mergeAdvHdrCounts holds the declared CRITICAL and MAJOR counts against the findings headed.
func mergeAdvHdrCounts(p MergeAdvParsed, file string, v mergeAdvHdrValues) string {
	c, m := mergeAdvCountsOf(p)
	if v.Critical.Fits && v.Major.Fits && v.Critical.N == int64(c) && v.Major.N == int64(m) {
		return ""
	}
	return fmt.Sprintf("%s declares %s CRITICAL / %s MAJOR but its ## Findings section heads %d CRITICAL / %d MAJOR findings", file, v.Critical.Text, v.Major.Text, c, m)
}

// mergeAdvHdrMarkerN is the count the file's completion marker declares, as written: "-" for a marker that
// declares none. marked is false when the file's last line that is not blank is no marker.
func mergeAdvHdrMarkerN(data []byte) (n string, marked bool) {
	last := seal.LastLine(mergeAdvHdrText(data))
	if !strings.HasPrefix(last, mergeAdvHdrMarker) {
		return "", false
	}
	if m := mergeAdvHdrMarkN.FindStringSubmatch(last); m != nil {
		return m[1], true
	}
	return "-", true
}

// mergeAdvHdrMarkerCount holds a marker's count, compared as written, against the findings read.
func mergeAdvHdrMarkerCount(p MergeAdvParsed, file, declared string) string {
	if declared == "" || declared == strconv.Itoa(len(p.Findings)) {
		return ""
	}
	return fmt.Sprintf("%s ends in 'seat-complete: ... findings=%s' but its ## Findings section heads %d finding(s); the marker is written once, last, counting the shard's findings", file, declared, len(p.Findings))
}

// mergeAdvHdrCheck is every check one shard answers for alone, in the merge's order.
func mergeAdvHdrCheck(p MergeAdvParsed, data []byte, file, axis string) string {
	v, refusal := mergeAdvHdrCore(p, file, axis)
	if refusal != "" {
		return refusal
	}
	for _, key := range mergeAdvHdrRoleKeys {
		if _, refusal := mergeAdvHdrRole(p, file, key, axis); refusal != "" {
			return refusal
		}
	}
	if refusal := mergeAdvHdrUnfilled(p, file); refusal != "" {
		return refusal
	}
	if refusal := mergeAdvHdrCounts(p, file, v); refusal != "" {
		return refusal
	}
	if refusal := mergeAdvKeysReserved(p, file); refusal != "" {
		return refusal
	}
	if refusal := mergeAdvKeysIDs(p, file, axis); refusal != "" {
		return refusal
	}
	if n, marked := mergeAdvHdrMarkerN(data); marked {
		return mergeAdvHdrMarkerCount(p, file, n)
	}
	return ""
}

// mergeAdvHdrZero refuses a shard that holds a zero byte anywhere: a completion marker hashes a shard as text.
func mergeAdvHdrZero(data []byte, file string) string {
	at := bytes.IndexByte(data, 0)
	if at < 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d holds a zero byte; a shard is text, so write it again without that byte", file, 1+bytes.Count(data[:at], []byte("\n")))
}

// mergeAdvHdrUnreadable is the line for a file that cannot be read.
func mergeAdvHdrUnreadable(path string) string {
	return "REFUSED: " + path + " is not a readable file; pass an existing shard or pass file"
}

// mergeAdvHdrText is the text the checks read: a line ends at its first NUL byte, and what follows it on the
// line is not read.
func mergeAdvHdrText(data []byte) []byte {
	if bytes.IndexByte(data, 0) < 0 {
		return data
	}
	lines := bytes.Split(data, []byte("\n"))
	for i, l := range lines {
		if at := bytes.IndexByte(l, 0); at >= 0 {
			lines[i] = l[:at]
		}
	}
	return bytes.Join(lines, []byte("\n"))
}

// mergeAdvHdrParse reads a findings file as the checks do.
func mergeAdvHdrParse(data []byte, cite, other string) MergeAdvParsed {
	return MergeAdvFindings(mergeAdvHdrText(data), cite, other)
}

// mergeAdvHdrPlain: a count of more than one digit does not open with a zero.
func mergeAdvHdrPlain(file, key string, c mergeAdvHdrCount) string {
	if len(c.Text) > 1 && c.Text[0] == '0' {
		return fmt.Sprintf("%s declares %s=%s; a count is written without leading zeros", file, key, c.Text)
	}
	return ""
}

// mergeAdvHdrWrongAxis: no finding cites by other, the label of the axis the pass is not on. p was read with
// that label.
func mergeAdvHdrWrongAxis(p MergeAdvParsed, file, other string) string {
	if p.WrongAxis == 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d carries a '%s:' line; a document merge cites sections only, and a finding citing both axes is never keyed on one of them", file, p.WrongAxis, other)
}

// mergeAdvHdrIDHeading: no `## ` heading opens with a finding's id; a finding is a `### ` heading.
func mergeAdvHdrIDHeading(p MergeAdvParsed, file string) string {
	if p.IDHeading == 0 {
		return ""
	}
	return fmt.Sprintf("%s:%d opens a finding with `## `; findings are `### ` headings inside `## Findings` (FINDING GRAMMAR in %s), each severity word UPPERCASE", file, p.IDHeading, mergeAdvHdrGrammar)
}
