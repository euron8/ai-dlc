package hooks

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() { Attach("driver-signal", evStop, 1, lifeDriverSignal) }

// lifeDriverSignal tells a driver outside the session that the lead has stopped and may be typed to. Only a
// paused pipeline is idle; a flag that cannot be read, or is no regular file, is no pause. It says nothing, whatever happens: without
// the signal the driver goes on waiting.
func lifeDriverSignal(w base.World, _ Payload) Answer {
	if up, err := record.HandoffPaused(w); err == nil && up {
		_ = record.HandoffDriverSignal(w, record.HandoffDriverIdle)
	}
	return Answer{}
}
