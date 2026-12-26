package hooks

// The rows of unit H2: the roster poll, the ended teammate's record and the undelivered message.
func init() {
	Attach("listagents-poll", evPre, 1, agentPollRow)
	Attach("subagent-probe", evSub, 1, agentProbeRow)
	Attach("escalation-delivery", evPost, 1, agentDeliveryRow)
}
