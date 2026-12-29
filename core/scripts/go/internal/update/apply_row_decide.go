package update

import (
	"errors"
	"fmt"
	"strings"
)

// The kinds of an ApplyRow.
const (
	ApplyResolved = "RESOLVED" // done
	ApplyWorklist = "WORKLIST" // the session owes work
	ApplyDecide   = "DECISION" // the operator owes an answer
	ApplyNote     = "NOTE"
)

// ApplyRow is one line of what the engine did or handed back. A path in a row that an apply function returns
// has been through base.ShownName, so ApplyRowLine takes it.
type ApplyRow struct {
	Kind, Code, Subject, Detail string
	Advisory                    bool // never holds the stamp; not in the printed line
}

// The two rows of a file to be classified; the second is of one that the release gives up and that stays. The subject is the file's
// name in core. A kept one may stand where an earlier layout had it, and the place its name has today is then another file.
const (
	applyMergeCode = "semantic-merge"
	applyKeptCode  = "kept-copy"
)

// ApplyRowLine is the row as printed, less the line end: the fields with a tab between them, the detail left
// out when empty. A row that ApplyRowParse would not read back is an error.
func ApplyRowLine(r ApplyRow) (string, error) {
	f := []string{r.Kind, r.Code, r.Subject}
	if r.Detail != "" {
		f = append(f, r.Detail)
	}
	if err := applyRowFault(f); err != nil {
		return "", err
	}
	return strings.Join(f, "\t"), nil
}

// ApplyRowParse reads a printed row. Advisory is not in the line, so it comes back false.
func ApplyRowParse(line string) (ApplyRow, bool) {
	f := strings.Split(line, "\t")
	if applyRowFault(f) != nil {
		return ApplyRow{}, false
	}
	r := ApplyRow{Kind: f[0], Code: f[1], Subject: f[2]}
	if len(f) == 4 {
		r.Detail = f[3]
	}
	return r, true
}

func applyRowFault(f []string) error {
	if len(f) < 3 || len(f) > 4 {
		return errors.New("a row has three fields or four")
	}
	switch f[0] {
	case ApplyResolved, ApplyWorklist, ApplyDecide, ApplyNote:
	default:
		return fmt.Errorf("a row of the kind %q is not known", f[0])
	}
	if f[1] == "" {
		return errors.New("a row with no code")
	}
	return applyFieldFault(f)
}

// ApplyDecision is one row of the pull's decisions.
type ApplyDecision struct{ Kind, Path, Digest, Decider, Verdict, Evidence string }

// ApplyDecisionHead is the first line of the tracked decisions file.
const ApplyDecisionHead = "kind\tpath\tdigest\tdecider\tverdict\tevidence"

// ApplyDecisionLine is the decision as one line, less the line end. One that ApplyDecisionParse would not read
// back is an error.
func ApplyDecisionLine(d ApplyDecision) (string, error) {
	f := []string{d.Kind, d.Path, d.Digest, d.Decider, d.Verdict, d.Evidence}
	if err := applyDecisionFault(f); err != nil {
		return "", err
	}
	return strings.Join(f, "\t"), nil
}

// ApplyDecisionParse reads one line. The head line is no decision.
func ApplyDecisionParse(line string) (ApplyDecision, bool) {
	f := strings.Split(line, "\t")
	if applyDecisionFault(f) != nil {
		return ApplyDecision{}, false
	}
	return ApplyDecision{f[0], f[1], f[2], f[3], f[4], f[5]}, true
}

func applyDecisionFault(f []string) error {
	if len(f) != 6 {
		return errors.New("a decision has six fields")
	}
	if f[0] == "" {
		return errors.New("a decision with no kind")
	}
	if strings.Join(f, "\t") == ApplyDecisionHead {
		return errors.New("the head line is no decision")
	}
	return applyFieldFault(f)
}

func applyFieldFault(fields []string) error {
	for i, f := range fields {
		if strings.ContainsAny(f, "\t\n\r\x00") {
			return fmt.Errorf("field %d holds a tab, a line end or a NUL: %q", i+1, f)
		}
	}
	return nil
}
