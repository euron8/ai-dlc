package hooks

import "time"

const (
	// frameLimitSlack is added to an event's rows' waits to give the registration's time limit.
	frameLimitSlack = 30 * time.Second
	// frameClockMargin is how long before the registration's limit the frame answers with what it has: the
	// harness drops the whole answer of a hook it cuts off (on PreToolUse the call is then refused where the
	// registration says onFailure block, and runs where it does not).
	frameClockMargin = 5 * time.Second
)

// frameLargestWait is the largest Wait among rows.
func frameLargestWait(rows []Row) time.Duration {
	var most time.Duration
	for _, r := range rows {
		if r.Wait > most {
			most = r.Wait
		}
	}
	return most
}

// frameLimitOf is the time limit of an event's one registration: the larger of the event's floor and the
// waits its rows may take plus the slack. First-phase rows run one after another, so their waits add up.
// Second-phase rows share ONE wait, the largest among them: two checks that each hold a call are together
// bounded as one of them is.
func frameLimitOf(rows []Row, floor map[string]time.Duration, event string) time.Duration {
	sum := frameLimitSlack
	var second []Row
	for _, r := range rows {
		switch {
		case r.Event != event:
		case r.Phase == 2:
			second = append(second, r)
		default:
			sum += r.Wait
		}
	}
	sum += frameLargestWait(second)
	if f := floor[event]; f > sum {
		return f
	}
	return sum
}

// FrameLimit is the time limit, in whole seconds, the registration of an event carries.
func FrameLimit(event string) int {
	return int(frameLimitOf(frameTable, frameFloor, event) / time.Second)
}

// frameClockOf is how long the whole process may take for an event before it answers with what it has.
func frameClockOf(rows []Row, floor map[string]time.Duration, event string) time.Duration {
	return frameLimitOf(rows, floor, event) - frameClockMargin
}

// frameDeadline is the latest time for one row's answer: the start of the row plus its own Wait when it has
// one; for a second-phase row never later than shared, the start of the second phase plus the largest Wait
// among its rows (a zero shared is no bound); and never later than the end of the process clock.
func frameDeadline(now, end, shared time.Time, wait time.Duration) time.Time {
	d := end
	if wait > 0 {
		if own := now.Add(wait); own.Before(d) {
			d = own
		}
	}
	if !shared.IsZero() && shared.Before(d) {
		d = shared
	}
	return d
}
