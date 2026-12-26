package checks

// AgentIsPartySeat says whether a role file's text declares a party seat, by the rule SpawnPartySeats lists the
// seats with. The dispatch check asks it of one file at a time, so that a role file that cannot be read hides no
// other seat.
func AgentIsPartySeat(text string) bool { return spawnIsSeat(text) }
