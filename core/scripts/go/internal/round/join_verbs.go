package round

// The verbs of unit D3: joining the repair parts of one round into the round's record, the checks over
// records and one part, the read of one agent's writes, and the serial worklist.
const (
	JoinVerb            = "round join"
	JoinSourcesVerb     = "round join-sources"
	JoinEscalationsVerb = "round join-escalations"
	JoinPartVerb        = "round join-part"
	JoinWritesVerb      = "round join-writes"
	JoinWorklistVerb    = "round join-worklist"
)

// joinProgram is the name the join's own seal row is recorded under. It is data on disk.
const joinProgram = "join-remediator-shards"
