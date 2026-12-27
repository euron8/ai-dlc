package state

import (
	"sync/atomic"

	"ai-dlc/internal/base"
)

// whenCut has say called when a signal ends the program before over is called: the verb does not go on then, and
// what the caller has to do is not printed by it. say is handed the World of the exit side. The step may have been
// done to its end when the signal came, so say does not claim that it was not.
func whenCut(w base.World, say func(w base.World)) (over func()) {
	var done atomic.Bool
	w.AtExit(func(w base.World) {
		if !done.Load() {
			say(w)
		}
	})
	return func() { done.Store(true) }
}
