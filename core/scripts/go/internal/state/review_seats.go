package state

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ReviewSeatsVerb is the verb's name.
const ReviewSeatsVerb = "review seats"

func init() {
	base.Register(base.Verb{Name: ReviewSeatsVerb, Usage: "<seat-dir> <seat-file>...", Run: ReviewSeats})
}

// ReviewSeats says which expected seats of a sprint review have finished. A seat is a file, looked for as named and
// then under the seat directory; it is joined only when it ends in the seat-complete marker line. Exit 0: every seat
// is joined; 1: at least one is to be dispatched again, named in Values["redispatch"]; 2: no directory or no seat, a name
// that opens with a hyphen, or a seat that cannot be looked at or read, and then no line is printed.
func ReviewSeats(w base.World, args []string) base.Result {
	dir, seats, problem := reviewSeatsArgs(args)
	if problem != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", ReviewSeatsVerb, problem)
		return base.Usage(w, ReviewSeatsVerb)
	}
	if st, err := w.FS.Stat(dir); err != nil || !st.IsDir {
		return storyRefuse(w, "%s: the seat directory %s is missing", ReviewSeatsVerb, base.ShownName(dir))
	}
	joined := make([]bool, len(seats))
	for i, s := range seats {
		data, err := reviewSeatsRead(w, dir, s)
		if err != nil {
			return storyRefuse(w, "%s: the seat %s cannot be read: %v", ReviewSeatsVerb, base.ShownName(s), err)
		}
		joined[i] = reviewSeatsJoined(data)
	}
	lines, redispatch := reviewSeatsReport(seats, joined)
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	if len(redispatch) == 0 {
		return base.Result{}
	}
	return base.Result{Exit: 1, Values: map[string]string{reviewSeatsRedispatchKey: strings.Join(redispatch, " ")}}
}

// reviewSeatsRead is a seat's file, as named or else under the seat directory; nothing when neither is a file. The
// first that is a file is the seat's, whatever it holds.
func reviewSeatsRead(w base.World, dir, seat string) ([]byte, error) {
	for _, p := range []string{seat, dir + "/" + seat} {
		st, err := w.FS.Stat(p)
		if err != nil && !base.NothingThere(err) {
			return nil, err
		}
		if err == nil && st.IsRegular {
			return w.FS.ReadFile(p)
		}
	}
	return nil, nil
}
