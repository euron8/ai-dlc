package round

// convN is what arm N keeps between its steps and for the parts after it.
type convN struct {
	era     ConvEra // set by the core: ERA_STATE / ERA_STAMP / ERA_ROOT
	eraDone bool    // set by the core: era has been resolved for this series
}
