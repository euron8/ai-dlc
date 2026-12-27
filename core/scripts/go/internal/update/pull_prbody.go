package update

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
)

// pullRecordReader is ReportRecordRead's shape.
type pullRecordReader func(base.World) (ReportRecord, bool, error)

// pullBodyRead reads what the body is made of, the deliver notes apart.
func pullBodyRead(w base.World, approved pullRecordReader) (in pullBodyIn, err error) {
	p, gitDir, err := pullProject(w)
	if err != nil {
		return in, err
	}
	if in.Notes, err = pullNoteLines(w, gitDir); err != nil {
		return in, err
	}
	if in.Decisions, _, err = p.Read(KeyDecisionsRel); err != nil {
		return in, err
	}
	if in.Report, in.ReportFound, err = p.Read(ReportRel); err != nil {
		return in, err
	}
	rec, found, err := approved(w)
	if err != nil {
		return in, fmt.Errorf("the record of the approved region could not be read: %w", err)
	}
	if found {
		in.Approved = rec.Region
	}
	return in, nil
}

// pullPRBody is the body of the pull request. deliver gives the lines it printed for the body. The 60000-byte
// limit of a body is deliver's to hold.
func pullPRBody(w base.World, deliverNotes ...string) ([]byte, error) {
	in, err := pullBodyRead(w, ReportRecordRead)
	if err != nil {
		return nil, err
	}
	in.DeliverNotes = deliverNotes
	return pullBodyRender(in)
}

// PullPRBody prints the body. Exit 1: the rows that must be relayed whole do not fit. Exit 2: a usage error,
// or something could not be read.
func PullPRBody(w base.World, args []string) base.Result {
	if len(args) != 0 {
		fmt.Fprintf(w.Stderr, "usage: %s (it takes no argument)\n", NextStep(PullPRBodyVerb))
		return base.Result{Exit: 2}
	}
	return pullBodyAnswer(w, func() ([]byte, error) { return pullPRBody(w) })
}

func pullBodyAnswer(w base.World, body func() ([]byte, error)) base.Result {
	text, err := body()
	var full *pullBodyFull
	switch {
	case errors.As(err, &full):
		fmt.Fprintf(w.Stderr, "pull: %v\n", full)
		return base.Result{Exit: 1, Values: map[string]string{"outcome": "refused", "refused": "pr-body-oversize"}}
	case err != nil:
		fmt.Fprintf(w.Stderr, "%s: %v\n", PullPRBodyVerb, err)
		return base.Result{Exit: 2}
	}
	if _, err := w.Stdout.Write(text); err != nil {
		fmt.Fprintf(w.Stderr, "%s: the body could not be written: %v\n", PullPRBodyVerb, err)
		return base.Result{Exit: 2}
	}
	return base.Result{Values: map[string]string{"outcome": "printed"}}
}
