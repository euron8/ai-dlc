package hooks

import "strconv"

// FrameHoldSentence is the clause the gates that wait for a transcript line share when the line never came:
// the advisor gate and the recover gate each write it on standard error, behind their own name and ahead of
// the transcript's path and their own ending, and exit 0. seconds is the bound the gate was set to wait,
// never the time it did wait; overlap says another gate call of the session was pending, which is what makes
// the long bound apply. The steering budget's reader finds a held call by the words "did not land within
// the <n>s safety net" in a hook's recorded standard error, so the clause keeps them with the number right
// before the "s".
func FrameHoldSentence(seconds int, overlap bool) string {
	s := "the incoming call's own transcript line did not land within the " + strconv.Itoa(seconds) + "s safety net"
	if !overlap {
		s += " (no other gate call of this session was pending)"
	}
	return s
}
