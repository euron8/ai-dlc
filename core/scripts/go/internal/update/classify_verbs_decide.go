package update

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// classifyParse reads a verb's arguments: options with a value, options without one, and exactly operands plain words.
// why is what is wrong with them.
func classifyParse(args []string, valued, plain []string, operands int) (set map[string]string, rest []string, why string) {
	set = map[string]string{}
	for i := 0; i < len(args); i++ {
		a := args[i]
		_, twice := set[a]
		switch {
		case twice:
			return nil, nil, a + " is given twice"
		case slices.Contains(plain, a):
			set[a] = "yes"
		case slices.Contains(valued, a):
			if i++; i == len(args) || args[i] == "" {
				return nil, nil, a + " needs a value"
			}
			set[a] = args[i]
		case strings.HasPrefix(a, "-"):
			return nil, nil, fmt.Sprintf("unknown option %q", a)
		default:
			rest = append(rest, a)
		}
	}
	for _, need := range []string{"--base", "--theirs"} {
		if set[need] == "" {
			return nil, nil, need + " <ref> is required"
		}
	}
	if len(rest) != operands {
		return nil, nil, fmt.Sprintf("%d words that are no option were given, %d wanted", len(rest), operands)
	}
	return set, rest, ""
}

// classifyRow is one printed row: its fields between tabs, each on one line and with no tab of its own.
func classifyRow(fields ...string) string {
	flat := strings.NewReplacer("\t", " ", "\r", " ", "\n", " ")
	for i, f := range fields {
		fields[i] = flat.Replace(f)
	}
	return strings.Join(fields, "\t")
}

// classifyAt is a path, and its line when there is one, as a row's field.
func classifyAt(p string, line int) string {
	if p = base.ShownName(p); line > 0 {
		p = fmt.Sprintf("%s:%d", p, line)
	}
	return p
}

func (f ClassifyFile) printed() string {
	fields := []string{string(rune(f.Git)), base.ShownName(f.Core), base.ShownName(f.Project)}
	if f.Now != "" {
		fields = append(fields, base.ShownName(f.Now))
	}
	return classifyRow(append(fields, f.Bucket)...)
}

func (t ClassifyTemplate) printed() string {
	return classifyRow(base.ShownName(t.Template), base.ShownName(t.Project), t.Bucket)
}

func (s ClassifySite) printed() string {
	return classifyRow(s.Status, classifyAt(s.Project, s.Line), s.Site, s.Detail)
}

func (d ClassifyDrift) printed() string {
	return classifyRow(d.Status, base.ShownName(d.Project), d.Detail)
}

func (l ClassifyLayer) printed() string {
	detail := l.Detail
	if key := l.Key(); key != "" {
		detail += " " + key
	}
	return classifyRow(l.Status, base.ShownName(l.Entry), base.ShownName(l.Target), detail)
}

func (s ClassifySubject) printed() string {
	digest, verdicts := s.Digest, strings.Join(s.Verdicts, ",")
	if digest == "" {
		digest = "unkeyable"
	}
	if s.NotClearing != "" {
		verdicts += " (recorded, not clearing: " + s.NotClearing + ")"
	}
	return classifyRow(base.ShownName(s.Entry), base.ShownName(s.Target), digest, verdicts, strings.Join(s.Clauses, ","))
}

func (h ClassifyHit) printed() string {
	yes := func(word string, is bool) string {
		if !is {
			return "not-" + word
		}
		return word
	}
	return classifyRow("COLLISION", classifyAt(h.Entry, h.Line), h.Space+" "+h.Number, h.Heading, h.CoreHeading, h.Relabelled,
		yes("same-title", h.SameTitle), yes("labelled", h.Labelled), yes("new", h.NewThisPull))
}

func (f ClassifyFinding) printed() string {
	return classifyRow(f.Status, classifyAt(f.Path, f.Line), f.Detail)
}

func (p ClassifyPredicate) printed() string {
	return classifyRow(p.Status, base.ShownName(p.Subject), p.Population, p.Counts, p.Detail)
}

func (d ClassifyDerivation) printed() string {
	text := "base=" + d.Before + " consumer=" + d.After
	if d.Command != "" {
		text += "  $ " + d.Command
	}
	if d.Status == ClassifyDerivedFailing {
		text += "  recorded: " + d.Recorded + "  actual: " + d.Actual
	}
	return classifyRow(d.Status, classifyAt(d.File, d.Line), text)
}

// printed is the report as the verb prints it: the rows, what else was seen, and the verdict last.
func (r ClassifyDiffReport) printed() []string {
	var out []string
	for _, d := range r.Rows {
		out = append(out, d.printed())
	}
	for _, n := range r.Notes {
		if n.Subject == "" {
			out = append(out, classifyRow("INFO", n.Reason, n.Text))
		} else {
			out = append(out, classifyRow("NOTE", base.ShownName(n.Subject), n.Reason+": "+n.Text))
		}
	}
	if r.Outcome == ClassifyDiffRefused {
		return append(out, classifyRow("REFUSED", r.Cause, r.Text))
	}
	return append(out, classifyRow("VERDICT", r.Outcome, r.Text))
}

// classifyOmitted is the blockers whose path, as the report prints it, a report does not hold: the person who accepts
// the pull never saw them. One with no path can be seen in no report.
func classifyOmitted(rows []ClassifyBlocker, report string) (out []ClassifyBlocker) {
	for _, b := range rows {
		if b.Path == "" || !strings.Contains(report, base.ShownName(b.Path)) {
			out = append(out, b)
		}
	}
	return out
}
