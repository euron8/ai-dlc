package state

import (
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// LifeRefusedBelow is the push hook's answer a handoff goes by: head, the answer for HEAD itself, or the one for the
// commit below when HEAD is the handoff commit a remedy made on top of it, the refusal of that one stands, and said,
// what SessionHandoffBlocked printed when it ran, says so. HEAD's own
// answer, GREEN included, does not lift it. That verb pauses on the same and says stop.
func LifeRefusedBelow(w base.World, head record.PrepushAnswer, said string) (record.PrepushAnswer, error) {
	below, marker, err := sessionRefusedBelow(w, head)
	if err != nil || !strings.Contains(said, sessionBelowText(below.Head, marker)) {
		return head, err
	}
	return below, nil
}
