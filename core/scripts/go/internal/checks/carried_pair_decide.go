package checks

import (
	"fmt"
	"slices"
	"strings"
)

const carriedShaField = "reviewed-sha:"

// carriedAnswer is one `carried:` line of a review.
type carriedAnswer struct {
	State string // resolved or open; "" for a line that answers nothing
	Key   string // the finding it names, as it is compared
	Line  int
	Text  string // the whole line
	Below bool   // it stands below a fence that nothing closes: it answers nothing, and an open one still counts
}

// carriedAnswers reads a review's column-0 `carried: <finding> — resolved|open` lines.
func carriedAnswers(review []byte) (out []carriedAnswer) {
	for _, l := range carriedAll(review) {
		rest, ok := strings.CutPrefix(l.Text, "carried:")
		if !ok {
			continue
		}
		a := carriedAnswer{Line: l.N, Text: l.Text, Below: l.Below}
		s := carriedNorm(rest)
		for _, state := range []string{"resolved", "open"} {
			if name, ok := strings.CutSuffix(s, " \u2014 "+state); ok {
				if a.Key = carriedKey(name); a.Key != "" {
					a.State = state
				}
				break
			}
		}
		out = append(out, a)
	}
	return out
}

// carriedVerdicts is every distinct verdict value of a review, in the file's order: the line after `## Verdict`,
// `## Verdict: <VALUE>`, or `Verdict: <VALUE>` at column 0. One below a fence that nothing closes can contradict the
// others and is never the only one.
func carriedVerdicts(review []byte) []string {
	if out := carriedVerdictsIn(carriedOutside(review)); len(out) == 0 {
		return nil
	}
	return carriedVerdictsIn(carriedAll(review))
}

func carriedVerdictsIn(lines []carriedLine) (out []string) {
	add := func(s string) {
		v := carriedVerdict(s)
		if v == "" {
			return
		}
		for _, o := range out {
			if o == v {
				return
			}
		}
		out = append(out, v)
	}
	want := false
	for _, l := range lines {
		if t := carriedTrimLeft(l.Text); want && t != "" && !(l.Below && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"))) {
			want = l.Below // the lines after it may be the value as well: this one may be an example
			add(l.Text)
		}
		if rest, ok := strings.CutPrefix(l.Text, "## Verdict"); ok && carriedTrimLeft(rest) == "" {
			want = true
		} else if rest, ok := strings.CutPrefix(l.Text, "## Verdict:"); ok {
			add(rest)
		} else if rest, ok := strings.CutPrefix(l.Text, "Verdict:"); ok {
			add(rest)
		}
	}
	return out
}

// carriedVerdict is the value a verdict text opens with: after blanks and `*`, a run of capitals and underscores
// that ends at the line's end or at one of ` .,()*`; otherwise everything up to the first blank.
func carriedVerdict(s string) string {
	s = strings.TrimSuffix(strings.TrimLeft(s, " \t*"), "\r")
	i := 0
	for i < len(s) && (s[i] >= 'A' && s[i] <= 'Z' || s[i] == '_') {
		i++
	}
	if i > 0 && (i == len(s) || strings.IndexByte(" .,()*", s[i]) >= 0) {
		return s[:i]
	}
	if i = strings.IndexAny(s, " \t"); i >= 0 {
		return s[:i]
	}
	return s
}

// carriedSha is a review's reviewed sha; why says that it has none that can be used. One below a fence that
// nothing closes is none: carriedShasBelow reads those.
func carriedSha(review []byte) (sha, why string) {
	var all []string
	seen := map[string]bool{}
	for _, l := range carriedOutside(review) {
		if v, ok := strings.CutPrefix(l.Text, carriedShaField); ok {
			v = carriedShaTrim.Replace(v)
			if !seen[v] {
				seen[v] = true
				all = append(all, v)
			}
		}
	}
	for len(all) > 0 && all[len(all)-1] == "" {
		all = all[:len(all)-1]
	}
	switch {
	case len(all) == 0:
		return "", "it carries no column-0 " + carriedShaField + " line"
	case len(all) > 1:
		return "", "it carries more than one distinct " + carriedShaField + " value"
	case strings.Trim(all[0], "0123456789abcdef") != "":
		return "", fmt.Sprintf("its %s value '%s' is not a hex object name", carriedShaField, all[0])
	}
	return all[0], ""
}

var carriedShaTrim = strings.NewReplacer("`", "", "\r", "", " ", "", "\t", "")

// carriedShasBelow is every distinct hex value of a `reviewed-sha:` line below a fence that nothing closes.
func carriedShasBelow(review []byte) (out []string) {
	for _, l := range carriedAll(review) {
		if v, ok := strings.CutPrefix(l.Text, carriedShaField); ok && l.Below {
			if v = carriedShaTrim.Replace(v); v != "" && strings.Trim(v, "0123456789abcdef") == "" && !slices.Contains(out, v) {
				out = append(out, v)
			}
		}
	}
	return out
}

// carriedIsGate2 says whether a file is named as a second or later gate-2 pass: `*-qa-validation-p<digit>*.md`.
func carriedIsGate2(name string) bool {
	rest, ok := strings.CutSuffix(name, ".md")
	for ok {
		if _, rest, ok = strings.Cut(rest, "-qa-validation-p"); ok && rest != "" && carriedDigit(rest[0]) {
			return true
		}
	}
	return false
}

// carriedHasDuty says whether a role file carries the section that asks a pass for carried: lines.
func carriedHasDuty(role []byte) bool {
	for _, l := range strings.Split(strings.ReplaceAll(string(role), "\x00", ""), "\n") {
		if strings.HasPrefix(l, "## Carried Findings") {
			return true
		}
	}
	return false
}

// carriedLineOf is what is said about a prior thing that is not a carried finding, and whether it is a failure;
// "" for a finding.
func carriedLineOf(name string, p carriedPrior) (say string, fails bool) {
	switch p.Kind {
	case carriedNote:
		return fmt.Sprintf("NOTE: %s:%d: %s is a %s line of a prior not held to the heading form, neither a \"#### \" heading nor a bold label; not carried", name, p.Line, p.Text, p.Sev), false
	case carriedLeadIn:
		return fmt.Sprintf("NOTE: %s:%d: %s is lead-in prose in a %s container before its first \"#### \" heading; not a finding", name, p.Line, p.Text, p.Sev), false
	case carriedUnparsed:
		return fmt.Sprintf("FAIL: %s:%d: %s carries a %s finding that is not a \"#### \" heading, so it cannot be carried", name, p.Line, p.Text, p.Sev), true
	case carriedNameless:
		return fmt.Sprintf("FAIL: %s:%d: %s is a %s finding whose heading names nothing, so it cannot be carried", name, p.Line, p.Text, p.Sev), true
	}
	return "", false
}

// carriedRows is what the list and the classes print for a prior's findings, and what is said beside it.
func carriedRows(name string, priors []carriedPrior, classes bool) (rows, fails, notes []string) {
	for _, p := range priors {
		say, bad := carriedLineOf(name, p)
		switch {
		case bad:
			fails = append(fails, say)
		case say != "":
			notes = append(notes, say)
		case !classes:
			rows = append(rows, p.Text)
		case p.Kind == carriedLabel:
			rows = append(rows, "-\t"+p.Text+"\t-")
		case !p.HandOver:
			rows = append(rows, p.Class+"\t"+p.Text+"\t"+p.Files)
		}
	}
	return rows, fails, notes
}

// carriedPairAnswer is what the pair check found. Refused is "" when it could be asked.
type carriedPairAnswer struct {
	Refused      string
	Fails, Notes []string
	Pass         string
}

// carriedDecidePair asks whether the review cur answers every finding of the pass before it.
func carriedDecidePair(priorName, curName string, priors []carriedPrior, cur []byte) (a carriedPairAnswer) {
	fail := func(format string, v ...any) { a.Fails = append(a.Fails, "FAIL: "+fmt.Sprintf(format, v...)) }
	answered := map[string]bool{}
	resolved, open, carried := 0, 0, 0
	for _, c := range carriedAnswers(cur) {
		switch c.State {
		case "resolved":
			if !c.Below {
				resolved++
			}
		case "open":
			open++
		default:
			fail("%s:%d is a carried: line that does not end in \" \u2014 resolved\" or \" \u2014 open\": %s", curName, c.Line, c.Text)
			continue
		}
		if !c.Below {
			answered[c.Key] = true
		}
	}
	ids := carriedOneID(priors)
	for _, p := range priors {
		if say, bad := carriedLineOf(priorName, p); bad {
			a.Fails = append(a.Fails, say)
			continue
		} else if say != "" {
			a.Notes = append(a.Notes, say)
			continue
		}
		carried++
		if !answered[p.Key] && !(p.ID != "" && ids[p.ID] == 1 && answered[p.ID]) {
			fail("prior %s finding has no carried: line in %s: %s", p.Sev, curName, p.Text)
		}
	}
	verdict := "-"
	if open > 0 {
		switch all := carriedVerdicts(cur); {
		case len(all) > 1:
			a.Refused = fmt.Sprintf("%s carries %d open carried finding(s) and more than one verdict value: %s", curName, open, strings.Join(all, " "))
		case len(all) == 0:
			a.Refused = fmt.Sprintf("%s carries %d open carried finding(s) and no verdict that can be read (`## Verdict` and the value on the next line, `## Verdict: <VALUE>`, or a column-0 `Verdict: <VALUE>`)", curName, open)
		default:
			if verdict = all[0]; verdict != "NEEDS_REWORK" && verdict != "BLOCKED" {
				fail("%s carries %d open carried finding(s) under verdict %s; an open prior Critical/Important finding requires NEEDS_REWORK or BLOCKED", curName, open, verdict)
			}
		}
	}
	if n := len(a.Fails); n > 0 {
		fail("%d finding(s) in carrying %s into %s", n, priorName, curName)
	}
	a.Pass = checksLine("PASS: %d prior Critical/Important finding(s) carried into %s (%d resolved, %d open, verdict %s)", carried, curName, resolved, open, verdict)
	return a
}
