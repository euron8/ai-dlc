package round

// convH is what arm H keeps between its steps and for the parts after it.
type convH struct {
	// stamp dates the first commit that installed a release or a later one: a UTC time to the second, "" unless
	// state is ok, and the state: ok, no-history, no-stamp or shallow.
	stamp func(release string) (stamp, state string) // set by the core: stamp_log and k_stamp_parse

	dated *convHDated // whether the exact name is owed, once asked
}
