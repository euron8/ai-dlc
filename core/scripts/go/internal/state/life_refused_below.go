package state

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// LifeRefusedBelow is the push hook's answer a handoff goes by: head, the answer for HEAD itself, or the one for the
// commit below when sessionRefusedBelow answers that HEAD goes by that one, and said, what SessionHandoffBlocked printed
// when it ran, says so. That verb pauses on the same and says stop.
func LifeRefusedBelow(w base.World, head record.PrepushAnswer, said string) (record.PrepushAnswer, error) {
	below, why, err := sessionRefusedBelow(w, head)
	if err != nil || why == "" || !strings.Contains(said, why) {
		return head, err
	}
	return below, nil
}
