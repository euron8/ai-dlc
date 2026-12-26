package round

// convJ2 is what arm J2 keeps between its steps and for the parts after it.
type convJ2 struct {
	// stamp dates the first commit that installed a release or a later one, as convH's does.
	stamp func(release string) (stamp, state string) // set by the core: stamp_log and k_stamp_parse
}
