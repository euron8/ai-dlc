package state

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/round"
)

// strategyCall is a rule of another package, called with the arguments its verb takes.
type strategyCall func(w base.World, args []string) base.Result

// The rules the self-check runs, beside record.SprintCheck. A test puts a stand-in in their place.
var (
	strategyConverge     strategyCall = round.Converge
	strategySpecJoin     strategyCall = checks.SpecJoin
	strategyLockedAnchor strategyCall = checks.Anchor
	strategyFalsify      strategyCall = checks.Falsify
)
