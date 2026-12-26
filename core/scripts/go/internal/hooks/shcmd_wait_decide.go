package hooks

import "time"

// The wait for the incoming call's own transcript line. It ends when the line is seen, or at the earliest of
// the net and the time the row must answer by. The net is short while no other gate call of the session is
// pending: the harness then writes the line only after the hooks return, and waiting longer sees nothing.

const (
	shcmdAdvNet   = 300 * time.Second
	shcmdAdvAlone = 15 * time.Second
	shcmdAdvRoom  = 15 * time.Second // left before the row's deadline for the last reading of the transcript
)

// shcmdAdvWait is the wait so far.
type shcmdAdvWait struct {
	Start   time.Time
	Cut     time.Duration // the longest wait the row's deadline leaves; below 0 for no deadline
	Overlap bool          // another gate call of the session was pending at some look
	Looks   int
}

// shcmdAdvSight is what one look at the outside saw.
type shcmdAdvSight struct {
	Settled bool // the call's line is in the transcript, or what is there clears the call without it
	Overlap bool
}

// shcmdAdvAction is what to do next. Exactly one of Judge, Expired and a Sleep above 0 is set.
type shcmdAdvAction struct {
	Judge   bool
	Expired bool
	Seconds int           // with Expired: the whole seconds of the bound the wait ended at
	Sleep   time.Duration // then look again
}

func shcmdAdvWaitFrom(now, deadline time.Time) shcmdAdvWait {
	s := shcmdAdvWait{Start: now, Cut: -1}
	if !deadline.IsZero() {
		s.Cut = max(0, deadline.Sub(now)-shcmdAdvRoom)
	}
	return s
}

// shcmdAdvStep takes one look into the wait and says what to do next.
func shcmdAdvStep(s shcmdAdvWait, seen shcmdAdvSight, now time.Time) (shcmdAdvWait, shcmdAdvAction) {
	s.Overlap = s.Overlap || seen.Overlap
	if seen.Settled {
		return s, shcmdAdvAction{Judge: true}
	}
	bound := shcmdAdvAlone
	if s.Overlap {
		bound = shcmdAdvNet
	}
	if s.Cut >= 0 && s.Cut < bound {
		bound = s.Cut
	}
	left := bound - now.Sub(s.Start)
	if left <= 0 {
		return s, shcmdAdvAction{Expired: true, Seconds: int(bound / time.Second)}
	}
	pause := time.Second
	if s.Looks < 8 {
		pause = 250 * time.Millisecond
	}
	s.Looks++
	return s, shcmdAdvAction{Sleep: min(pause, left)}
}
