package state

import "fmt"

// deployUnrouteDecide says whether the snapshot's place is one that a route of sprint n to the next one leaves, whole or
// stopped on its way, and whether the snapshot is to be written. ahead is a status view that still holds the next sprint, and
// held the sprint's entry in the anchors file. why is any other place.
func deployUnrouteDecide(n, sprint, step string, ahead bool, held deployAnchor) (write bool, why string) {
	next := deployNextSprint(n)
	switch {
	case sprint != n && sprint != next:
		return false, fmt.Sprintf("the snapshot's sprint_id is %q, neither %s nor %s", sprint, n, next)
	case sprint == next && step != deployNextStep && step != deployBuildStep:
		return false, fmt.Sprintf("the snapshot stands at %q in sprint %s, which is not where the route leaves it", step, next)
	case sprint == n && step != deployStep && step != deployBuildStep:
		return false, fmt.Sprintf("the snapshot stands at %q in sprint %s, which is no route to the next sprint", step, n)
	case (sprint == next || ahead) && !held.phased():
		return false, fmt.Sprintf("%s holds %s for sprint %s, so it was not routed as a phase of a plan", retroAnchorsRel(), held.says(), n)
	}
	// At sprint n the implementation step is a route written before the sprint's number was.
	return sprint == next || step == deployBuildStep, ""
}
