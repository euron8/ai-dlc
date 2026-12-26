package round

// convElic is what arm L keeps between its steps and for the parts after it.
type convElic struct {
	// stamp says when this project's history first records an install at a release or a later one, UTC. state
	// is one of the convElicStamp words; stamp is "" for every one but convElicStampOK.
	stamp func(release string) (stamp, state string) // set by the core: the version-history reader
}
