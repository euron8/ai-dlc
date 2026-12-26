package state

import (
	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
)

// The two rules of package checks these verbs ask, one variable each: a test puts a stand-in here.
var (
	// sessionArtifactBudget is the artifact budget rule over one file of the state directory: exit 0 within
	// budget, 1 with what to trim, 2 when it could not judge.
	sessionArtifactBudget = func(w base.World, only string) base.Result {
		return checks.ArtifactBudget(w, []string{"--only", only})
	}
	// sessionArtifactPaths is the artifact path rule over the World's project: exit 0 when every path
	// conforms, 1 with Values["blocking"] the count that blocks, 2 when it could not judge.
	sessionArtifactPaths = func(w base.World) base.Result { return checks.ArtifactPaths(w, nil) }
)
