package hooks

import (
	"fmt"
	"sync"

	"ai-dlc/internal/base"
)

// frameKey names one row: a check on an event in a phase.
type frameKey struct {
	Check, Event string
	Phase        int
}

var (
	frameMu       sync.Mutex
	frameAttached = map[frameKey]func(w base.World, p Payload) Answer{}
)

// Attach gives a row of the table its function. Called from init() by the unit that owns the check. It
// panics when the table has no such row, when the row already has a function, or when f is nil: each is a
// mistake in the source, found the first time any hook runs.
func Attach(check, event string, phase int, f func(w base.World, p Payload) Answer) {
	if f == nil {
		panic(fmt.Sprintf("hooks.Attach: %s on %s phase %d has no function", check, event, phase))
	}
	k := frameKey{check, event, phase}
	if !frameHasRow(k) {
		panic(fmt.Sprintf("hooks.Attach: the table has no row for %s on %s phase %d", check, event, phase))
	}
	frameMu.Lock()
	defer frameMu.Unlock()
	if _, dup := frameAttached[k]; dup {
		panic(fmt.Sprintf("hooks.Attach: %s on %s phase %d attached twice", check, event, phase))
	}
	frameAttached[k] = f
}

func frameHasRow(k frameKey) bool {
	for _, r := range frameTable {
		if r.Check == k.Check && r.Event == k.Event && r.Phase == k.Phase {
			return true
		}
	}
	return false
}

// frameFuncOf is the function attached to a row, or nil: a row with nothing attached is skipped.
func frameFuncOf(r Row) func(w base.World, p Payload) Answer {
	frameMu.Lock()
	defer frameMu.Unlock()
	return frameAttached[frameKey{r.Check, r.Event, r.Phase}]
}

// FrameRows is a copy of the table, for the tests that hold the registrations and the template to it.
func FrameRows() []Row { return append([]Row(nil), frameTable...) }

// FrameUnattached lists the rows that have no function, as "check event phase".
func FrameUnattached() []string {
	var out []string
	for _, r := range frameTable {
		if frameFuncOf(r) == nil {
			out = append(out, fmt.Sprintf("%s %s %d", r.Check, r.Event, r.Phase))
		}
	}
	return out
}
