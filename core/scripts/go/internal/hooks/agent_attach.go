package hooks

// The rows of unit H2: the dispatch of agents, the roster poll, the ended teammate's record and the undelivered
// message.
func init() {
	Attach("dispatch-guard", evPre, 1, agentDispatchJudgeRow)
	Attach("dispatch-guard", evPre, 2, agentDispatchApplyRow)
	Attach("inflight-row", evPost, 1, agentFlightLaunchRow)
	Attach("inflight-row", evSub, 1, agentFlightStopRow)
	Attach("listagents-poll", evPre, 1, agentPollRow)
	Attach("subagent-probe", evSub, 1, agentProbeRow)
	Attach("escalation-delivery", evPost, 1, agentDeliveryRow)
}
