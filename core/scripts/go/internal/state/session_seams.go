package state

import "ai-dlc/internal/base"

// The calls into units that are not in this module yet, one variable each. Until the unit is here the
// answer is the refusing one and names it. A test puts a stand-in here.
var (
	// sessionArtifactBudget is the artifact budget rule over one file of the state directory: exit 0 within
	// budget, 1 with what to trim, 2 when it could not judge.
	sessionArtifactBudget = func(w base.World, only string) base.Result {
		return base.Refuse(w, "the artifact budget rule (unit C5) is not built, so %s was not measured", only)
	}
	// sessionArtifactPaths is the artifact path rule over the World's project: exit 0 when every path
	// conforms, 1 with Values["blocking"] the count that blocks, 2 when it could not judge.
	sessionArtifactPaths = func(w base.World) base.Result {
		return base.Refuse(w, "the artifact path rule (unit C6) is not built")
	}
)
