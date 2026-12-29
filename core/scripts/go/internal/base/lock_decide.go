package base

import "time"

type lockMove int

const (
	lockWait  lockMove = iota // a live holder, or one of an older release still writing its pid: look again later
	lockBreak                 // a holder that is gone: take its lock away (after the pid is read again)
)

// lockNoPidGrace is how old a lock directory with no readable pid must be before it counts as left behind.
// Only a program of an older release leaves one: it writes its pid right after its mkdir, and removes it before the
// directory. One still there after this long counts as having no holder.
const lockNoPidGrace = 10 * time.Second

// lockAction decides what a waiter does about a lock it found taken. pid is 0 when the lock names no
// holder; alive is whether that pid is a running process; age is how old the lock directory is.
func lockAction(pid int, alive bool, age time.Duration) lockMove {
	if pid == 0 {
		if age >= lockNoPidGrace {
			return lockBreak
		}
		return lockWait
	}
	if alive {
		return lockWait
	}
	return lockBreak
}

// SameProcess says whether a running process is the one a lock recorded. running is whether a process
// with the holder's pid exists; recorded is the second the holder said it started (0: it could not tell);
// started is when the running process started (the zero time: unknown). A process that started more than
// a second away from the recorded time is a later one that was given the same pid.
func SameProcess(running bool, recorded int64, started time.Time) bool {
	if !running {
		return false
	}
	if recorded == 0 || started.IsZero() {
		return true
	}
	d := started.Unix() - recorded
	return d >= -1 && d <= 1
}
