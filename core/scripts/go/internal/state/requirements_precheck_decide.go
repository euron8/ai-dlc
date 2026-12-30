package state

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/derive"
)

// The words requirements precheck prints. A finding is `PRECHECK <class> <file>:<line> <text>`.
const (
	requirementsPrecheckWord     = "PRECHECK"
	requirementsPrecheckClean    = requirementsPrecheckWord + " clean"
	requirementsPrecheckSkip     = requirementsPrecheckWord + " SKIP " + requirementsPrecheckMirror
	requirementsPrecheckFence    = "FENCE"
	requirementsPrecheckMirror   = "MIRROR"
	requirementsPrecheckCap      = "CAP"
	requirementsPrecheckLocator  = "LOCATOR"
	requirementsPrecheckQuote    = "QUOTE"
	requirementsPrecheckAttrib   = "ATTRIB"
	requirementsPrecheckAnswered = "ANSWERED"
)

// requirementsPrecheckDoc is a document that was read.
type requirementsPrecheckDoc struct {
	Path  string // where it is
	Rel   string // from the project root, as it is printed
	Text  string
	Lines []string
}

// requirementsPrecheckFinding is one finding of a class.
type requirementsPrecheckFinding struct {
	Class, File string
	Line        int
	Text        string
}

func (f requirementsPrecheckFinding) String() string {
	return fmt.Sprintf("%s %s %s:%d %s", requirementsPrecheckWord, f.Class, base.ShownName(f.File), f.Line, f.Text)
}

// requirementsPrecheckLines is a text as its lines. A line ends at LF alone; a last line needs none.
func requirementsPrecheckLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// requirementsPrecheckSprint reads the one argument, a sprint's number in digits. It stays text: it names a
// directory and opens ids as it was given.
func requirementsPrecheckSprint(args []string) (sprint string, ok bool) {
	if len(args) != 1 || args[0] == "" || strings.Trim(args[0], "0123456789") != "" {
		return "", false
	}
	return args[0], true
}

// requirementsPrecheckFences are the stale derivations of a document. unrun is why the check has no verdict on
// it, "" when it has one; a check without a verdict has no findings either.
func requirementsPrecheckFences(rel string, rep derive.Report) (out []requirementsPrecheckFinding, unrun string) {
	if rep.Refused != "" {
		return nil, rep.Refused
	}
	for _, d := range rep.Derivations {
		switch d.Kind {
		case derive.KindUnrun:
			return nil, fmt.Sprintf("line %d did not run to completion (%s)", d.Line, d.Why)
		case derive.KindStale:
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckFence, rel, d.Line, "derived fence records an output its command no longer produces"})
		}
	}
	if rep.Outcome == derive.OutcomeUnrun {
		return nil, "the check has no verdict"
	}
	return out, ""
}

// requirementsPrecheckMirrors are the slot's locked bullets the PRD lacks or words differently. skip is true
// when the PRD holds no bullet of the sprint at all, which is no finding.
func requirementsPrecheckMirrors(sprint string, slot, prd requirementsPrecheckDoc) (out []requirementsPrecheckFinding, skip bool) {
	plan := requirementsMirrorCompare(sprint, slot.Lines, prd.Lines)
	if !plan.Sprinted {
		return nil, true
	}
	for _, c := range plan.Changes {
		if c.PRDLine != 0 {
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckMirror, prd.Rel, c.PRDLine, c.ID + " differs from the slot's bullet"})
		} else {
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckMirror, slot.Rel, c.SlotLine, c.ID + " is absent from the PRD block"})
		}
	}
	for _, c := range plan.Clashes {
		out = append(out, requirementsPrecheckFinding{requirementsPrecheckMirror, slot.Rel, c.Line, fmt.Sprintf("%s is written again with other text than line %d", c.ID, c.First)})
	}
	for _, c := range plan.Twice {
		out = append(out, requirementsPrecheckFinding{requirementsPrecheckMirror, prd.Rel, c.Line, fmt.Sprintf("%s is written again with other text than line %d", c.ID, c.First)})
	}
	for _, p := range plan.Pairs {
		doc := slot.Rel
		if p.InPRD {
			doc = prd.Rel
		}
		out = append(out, requirementsPrecheckFinding{requirementsPrecheckMirror, doc, p.Line, p.Text()})
	}
	return out, false
}

// requirementsPrecheckCaps are the sprint's functional requirements in the PRD that cite no capability, or one the SPEC
// does not declare. A SPEC whose capabilities cannot be told is one finding, in its own first line, when there is such
// a requirement.
func requirementsPrecheckCaps(sprint string, prd, spec requirementsPrecheckDoc) (out []requirementsPrecheckFinding) {
	caps, refusal := checks.SpecJoinCaps(base.ShownName(spec.Rel), spec.Text)
	declared := map[string]bool{}
	for _, c := range caps {
		declared[c] = true
	}
	fr := regexp.MustCompile(`^- \*\*FR-S` + sprint + `-[0-9]+`)
	for i, l := range prd.Lines {
		if !fr.MatchString(l) {
			continue
		}
		if refusal != "" {
			first, _, _ := strings.Cut(refusal, "\n")
			return []requirementsPrecheckFinding{{requirementsPrecheckCap, spec.Rel, 1, first}}
		}
		ids, cited := checks.SpecJoinCapWords(l), false
		for _, c := range ids {
			cited = cited || strings.Contains(l, "("+c+")")
		}
		if !cited {
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckCap, prd.Rel, i + 1, "FR carries no (CAP-m) citation"})
			continue
		}
		for _, c := range ids {
			if !declared[c] {
				out = append(out, requirementsPrecheckFinding{requirementsPrecheckCap, prd.Rel, i + 1, "cites " + c + ", which the SPEC does not declare"})
			}
		}
	}
	return out
}

// requirementsPrecheckCite is a `<path>.md:<line>` in the PRD.
type requirementsPrecheckCite struct {
	Line     int // where it is written
	Path, At string
}

var requirementsPrecheckCiteForm = regexp.MustCompile(`([A-Za-z0-9_./-]+\.md):([0-9]+)`)

func requirementsPrecheckCites(lines []string) (out []requirementsPrecheckCite) {
	for i, l := range lines {
		for _, m := range requirementsPrecheckCiteForm.FindAllStringSubmatch(l, -1) {
			out = append(out, requirementsPrecheckCite{i + 1, m[1], m[2]})
		}
	}
	return out
}

// requirementsPrecheckPast says whether a line number, in digits of any length, is past a file of n lines.
func requirementsPrecheckPast(at string, n int) bool {
	at = strings.TrimLeft(at, "0")
	last := strconv.Itoa(n)
	if at == "" || len(at) != len(last) {
		return len(at) > len(last)
	}
	return at > last
}

// requirementsPrecheckLocators are the cites past the end of the file they name. lengths holds the files that
// are there, by the cite's path; a cite to any other says nothing.
func requirementsPrecheckLocators(rel string, cites []requirementsPrecheckCite, lengths map[string]int) (out []requirementsPrecheckFinding) {
	for _, c := range cites {
		if n, there := lengths[c.Path]; there && requirementsPrecheckPast(c.At, n) {
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckLocator, rel, c.Line, fmt.Sprintf("%s:%s exceeds the file (%d lines)", c.Path, c.At, n)})
		}
	}
	return out
}

// A decision's id is `D-<n>` or `D-S<k>-<n>`, read to its last digit.
var (
	requirementsPrecheckDecID   = regexp.MustCompile(`D-(?:S[0-9]+-)?[0-9]+`)
	requirementsPrecheckDecHead = regexp.MustCompile(`^(?:(?:- )?\*\*|#+ +)D-(?:S[0-9]+-)?[0-9]+`)
	requirementsPrecheckDecDone = regexp.MustCompile(`(?:^|[^A-Za-z])ANSWERED(?:[^A-Za-z]|$)`)
)

func requirementsPrecheckWordByte(c byte) bool {
	return c == '_' || c == '-' || base.IsAlnumC(c)
}

// requirementsPrecheckAnswers are the PRD's decision headings that do not say ANSWERED while a locked bullet of
// the sprint, in the PRD or the slot, names the decision. An id no heading carries is another series'.
func requirementsPrecheckAnswers(sprint string, prd, slot requirementsPrecheckDoc) (out []requirementsPrecheckFinding) {
	named := map[string]string{}
	for _, doc := range []requirementsPrecheckDoc{prd, slot} {
		for i, l := range doc.Lines {
			bullet := requirementsMirrorID(sprint, l)
			if bullet == "" {
				continue
			}
			for _, at := range requirementsPrecheckDecID.FindAllStringIndex(l, -1) {
				id := l[at[0]:at[1]]
				if _, had := named[id]; !had && !requirementsPrecheckWordByte(l[at[0]-1]) {
					named[id] = fmt.Sprintf("%s (%s:%d)", bullet, doc.Rel, i+1)
				}
			}
		}
	}
	for i, l := range prd.Lines {
		if !requirementsPrecheckDecHead.MatchString(l) || requirementsPrecheckDecDone.MatchString(l) {
			continue
		}
		id := requirementsPrecheckDecID.FindString(l)
		if by, ok := named[id]; ok {
			out = append(out, requirementsPrecheckFinding{requirementsPrecheckAnswered, prd.Rel, i + 1, id + " is named by " + by + " and its heading carries no ANSWERED"})
		}
	}
	return out
}

// requirementsPrecheckOrdered are the bytes of a SPEC directory's name for which the order of names is one
// order: digits, lower-case letters, hyphen and dot.
const requirementsPrecheckOrdered = "0123456789abcdefghijklmnopqrstuvwxyz-."

// requirementsPrecheckUnordered is the first of several SPEC paths, as paths under the sprint's directory, whose
// directory name holds a byte outside requirementsPrecheckOrdered; "" when there is one path or none, or every
// name is ordered.
func requirementsPrecheckUnordered(paths []string) string {
	if len(paths) < 2 {
		return ""
	}
	for _, p := range paths {
		name := p
		if i := strings.LastIndexByte(p, '/'); i >= 0 {
			name = p[:i]
		}
		if i := strings.LastIndexByte(name, '/'); i >= 0 {
			name = name[i+1:]
		}
		for i := 0; i < len(name); i++ {
			if strings.IndexByte(requirementsPrecheckOrdered, name[i]) < 0 {
				return p
			}
		}
	}
	return ""
}

// requirementsPrecheckLast is the last of the SPEC paths by the byte order of the whole path, the file's name
// included, so a directory sorts after every directory named as it is with a hyphen or a dot and more; "" for none.
func requirementsPrecheckLast(paths []string) string {
	last := ""
	for _, p := range paths {
		if p > last {
			last = p
		}
	}
	return last
}
