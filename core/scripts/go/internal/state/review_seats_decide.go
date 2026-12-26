package state

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The words a seat's line and the closing line open with.
const (
	reviewSeatsJoinedWord     = "JOINED"
	reviewSeatsRedispatchWord = "REDISPATCH"
	reviewSeatsTotalWord      = "SEATS"
)

// reviewSeatsRedispatchKey is the Value that names the seats to dispatch again, a space between two.
const reviewSeatsRedispatchKey = "redispatch"

// reviewHyphen is what is wrong with the first name of a review verb's call that opens with a hyphen, "" when none
// does. A hyphen further in, as in ./-a.md, is part of a name like any other.
func reviewHyphen(names []string) string {
	for _, n := range names {
		if strings.HasPrefix(n, "-") {
			return fmt.Sprintf("%q opens with a hyphen; name it with ./ before it", n)
		}
	}
	return ""
}

// reviewSeatsArgs reads a call: the seat directory, then every expected seat. problem says what is wrong with it.
func reviewSeatsArgs(args []string) (dir string, seats []string, problem string) {
	if len(args) == 0 || args[0] == "" {
		return "", nil, "no seat directory given"
	}
	if problem = reviewHyphen(args); problem != "" {
		return "", nil, problem
	}
	if len(args) == 1 {
		return "", nil, "no expected seat listed"
	}
	for _, s := range args[1:] {
		if s == "" {
			return "", nil, "a seat's name is empty"
		}
		if strings.ContainsAny(s, "\r\n") {
			return "", nil, fmt.Sprintf("the seat name %q holds a line break", s)
		}
	}
	return args[0], args[1:], ""
}

// reviewSeatsJoined says whether a seat's file is finished: it ends in the marker line. A file that holds a NUL
// byte is not the text a seat writes.
func reviewSeatsJoined(data []byte) bool {
	if bytes.IndexByte(data, 0) >= 0 {
		return false
	}
	_, ok := record.MergeMarkerLast(data)
	return ok
}

// reviewSeatsReport is what the call prints, a line for each seat in the order given and the totals, and the seats
// that are not joined.
func reviewSeatsReport(seats []string, joined []bool) (lines, redispatch []string) {
	for i, s := range seats {
		if joined[i] {
			lines = append(lines, reviewSeatsJoinedWord+" "+base.ShownName(s))
			continue
		}
		lines = append(lines, reviewSeatsRedispatchWord+" "+base.ShownName(s))
		redispatch = append(redispatch, s)
	}
	total := fmt.Sprintf("%s examined=%d joined=%d redispatch=%d", reviewSeatsTotalWord, len(seats), len(seats)-len(redispatch), len(redispatch))
	return append(lines, total), redispatch
}
