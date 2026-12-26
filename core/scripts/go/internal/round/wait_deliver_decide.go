package round

import (
	"math"
	"strconv"
)

// What counts as delivered. A file is judged on its size, on when it was last written and, for a call that
// asks for a closing line, on that line. Where two answers cannot be told apart the file is not delivered: a
// wait too long is seen, a file consumed too early is not.

// waitDeliverSettleSecs is how long the content of a file whose closing line carries no sha= must stay the
// same before the line is taken as its writer's last word. The variable can lengthen it, never shorten it.
const (
	waitDeliverSettleSecs = 180
	waitDeliverSettleEnv  = "AI_DLC_WAIT_SETTLE_SECS"
)

// Why a path is not delivered.
const (
	waitDeliverUnarmed    = "unarmed"        // no join is armed on it and no instant was given
	waitDeliverAbsent     = "absent"         // missing or empty
	waitDeliverUnreadable = "unreadable"     // there, but no plain file that can be read
	waitDeliverUnchanged  = "unchanged"      // last written before the join armed
	waitDeliverUnfinished = "unfinished"     // no closing line of the kind the call asks for
	waitDeliverHeader     = "header refused" // closed, and the merge would refuse its header
	waitDeliverSealBroken = "seal broken"    // changed after it was marked
	waitDeliverRefused    = "marker refused" // its marker is not admitted
	waitDeliverUnsettled  = "unsettled"      // its marker carries no sha= and its content is not yet still
)

// waitDeliverWindow is the settle window in seconds for a value of the variable.
func waitDeliverWindow(value string) int64 {
	if !waitDigits(value) {
		return waitDeliverSettleSecs
	}
	n, err := strconv.ParseInt(value, 10, 64)
	if err != nil {
		return math.MaxInt64 // more seconds than can be counted
	}
	if n < waitDeliverSettleSecs {
		return waitDeliverSettleSecs
	}
	return n
}

// waitJoinNever is an instant no file is written after: a stored instant too large to count reads so.
const waitJoinNever = math.MaxInt64

// waitJoinStored reads a stored instant. ok is false for a record that holds none.
func waitJoinStored(text string) (at int64, ok bool) {
	if !waitDigits(text) {
		return 0, false
	}
	at, err := strconv.ParseInt(text, 10, 64)
	if err != nil {
		return waitJoinNever, true
	}
	return at, true
}

// waitJoinTime is an instant that may not be given.
type waitJoinTime struct {
	At    int64
	Given bool
}

// waitJoinSince is the instant a call gives its joins: the caller's own, or the earliest dispatch when the
// caller gives none. late is how many seconds the caller's instant is after the earliest dispatch: with any,
// the call is refused, because what was written in between would read as older than the join.
func waitJoinSince(since waitJoinTime, dispatches []int64) (at waitJoinTime, late int64) {
	if len(dispatches) == 0 {
		return since, 0
	}
	first := dispatches[0]
	for _, d := range dispatches[1:] {
		if d < first {
			first = d
		}
	}
	if !since.Given {
		return waitJoinTime{At: first, Given: true}, 0
	}
	if since.At > first {
		return since, since.At - first
	}
	return since, 0
}

// waitJoinInstant is the instant a join counts from. An instant the caller gives moves a stored one only
// earlier, and one that has not come yet is taken as now. With neither there is no join.
func waitJoinInstant(stored, since waitJoinTime, now int64) waitJoinTime {
	at := stored
	switch {
	case stored.Given && stored.At == waitJoinNever:
		return stored
	case !stored.Given:
		at = since
	case since.Given && since.At < stored.At:
		at = since
	}
	if at.Given && at.At > now {
		at.At = now
	}
	return at
}

// waitDeliverOnTime judges a file by its size and by when it was last written: "" when it holds something
// written at the join's instant or after it, and otherwise the reason it is not delivered.
func waitDeliverOnTime(size, mtime, instant int64) string {
	switch {
	case size <= 0:
		return waitDeliverAbsent
	case mtime < instant:
		return waitDeliverUnchanged
	}
	return ""
}

// waitDeliverClosing is what is known of a file's closing line. A fact not asked for is left empty.
type waitDeliverClosing struct {
	Marked  bool   // the last line that is not blank is this call's marker
	Header  string // why the merge refuses the file's header
	Seal    string // one of the waitSeal words
	Refusal string // why the marker is not admitted
	Settled bool   // for a marker with no sha=: its content has been still for longer than the window
}

// waitDeliverClose judges a file that is on time by its closing line.
func waitDeliverClose(f waitDeliverClosing) (class, reason string) {
	switch {
	case !f.Marked:
		return WaitClassUnfinished, waitDeliverUnfinished
	case f.Header != "":
		return WaitClassUnfinished, waitDeliverHeader
	case f.Seal != waitSealSealed && f.Seal != waitSealLegacy:
		return WaitClassUnfinished, waitDeliverSealBroken
	case f.Refusal != "":
		return WaitClassUnfinished, waitDeliverRefused
	case f.Seal == waitSealLegacy && !f.Settled:
		return WaitClassUnsettled, waitDeliverUnsettled
	}
	return WaitClassDelivered, ""
}

// waitDeliverSettle judges a settle record, `<hash> <seconds>`, against the content seen now. settled says the
// same content has been seen for more than window seconds: both instants are whole seconds, so a difference
// equal to the window can be less than the window. fresh says the record does not stand for this content and
// a new one opens at now; revised says there was a record, so the content changed after its marker was seen. A
// record of this content whose digits are no plain number of seconds is never settled, and none opens in its place.
func waitDeliverSettle(record, hash string, now, window int64) (settled, fresh, revised bool) {
	seen, at := record, record
	if i := waitIndex(record, " "); i >= 0 {
		seen, at = record[:i], record[i+1:]
	}
	first, err := strconv.ParseInt(at, 10, 64)
	if hash != "" && seen == hash && waitDigits(at) {
		plain := err == nil && (len(at) == 1 || at[0] != '0')
		return plain && now-first > window, false, false
	}
	return false, true, seen != ""
}

// waitDeliverCount reads a count record; anything but digits is none, and a count past
// the largest number is that number.
func waitDeliverCount(text string) int {
	if !waitDigits(text) {
		return 0
	}
	n, err := strconv.Atoi(text)
	if err != nil {
		return math.MaxInt
	}
	return n
}
