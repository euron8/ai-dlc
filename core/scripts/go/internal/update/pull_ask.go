package update

import (
	"bytes"
	"fmt"

	"ai-dlc/internal/base"
)

// pullAskPrint prints each question, and beside one of short that its answer does not count.
func pullAskPrint(w base.World, p Proj, asks, short []ApplyAsk) error {
	for _, a := range asks {
		line, err := pullAskLine(a, pullAskPremise(p, a.Path))
		if err != nil {
			return err
		}
		fmt.Fprintln(w.Stdout, line)
		for _, s := range short {
			if s == a {
				fmt.Fprintf(w.Stdout, "NOTE ask-short-cite %s the answer is recorded but its question cited a short digest; re-ask quoting the full 64-hex digest %s\n", base.ShownName(a.Path), a.Digest)
			}
		}
	}
	return nil
}

// pullAskPremise is a file and a line: the conflict in the file asked about, else the report's first line that names it,
// else the file, else the report. It is a pointer for a reader, so a file that cannot be read is passed over.
func pullAskPremise(p Proj, path string) string {
	file, marks := "", []byte("<<<<<<< ")
	for _, at := range pullAskPlaces(path) {
		info, there, err := p.Lstat(at)
		if err != nil || !there || !info.IsRegular {
			continue
		}
		file = at
		if text, _, err := p.Read(at); err == nil {
			if n := pullLineOf(text, func(l []byte) bool { return bytes.HasPrefix(l, marks) }); n > 0 {
				return fmt.Sprintf("%s:%d", base.ShownName(at), n)
			}
		}
		break
	}
	if text, there, err := p.Read(ReportRel); err == nil && there {
		if n := pullLineOf(text, func(l []byte) bool { return bytes.Contains(l, []byte(path)) }); n > 0 {
			return fmt.Sprintf("%s:%d", ReportRel, n)
		}
	}
	if file != "" {
		return base.ShownName(file) + ":1"
	}
	return ReportRel + ":1"
}

// pullDecide adds rows to the decisions file of the project, whole or not at all.
func pullDecide(r *pullRun, add []ApplyDecision) error {
	if len(add) == 0 {
		return nil
	}
	text, _, err := r.Proj.Read(KeyDecisionsRel)
	if err == nil {
		text, err = pullDecisionsAdd(text, add)
	}
	if err == nil {
		err = pullPut(r.Proj, KeyDecisionsRel, text)
	}
	if err != nil {
		return fmt.Errorf("%s: %w", KeyDecisionsRel, err)
	}
	return nil
}

// pullPending ends a step that did its part and now waits.
func pullPending(w base.World, form, outcome string) base.Result {
	fmt.Fprintf(w.Stdout, "PENDING %s %s\n", form, outcome)
	return base.Result{Exit: 1, Values: map[string]string{"outcome": outcome}}
}
