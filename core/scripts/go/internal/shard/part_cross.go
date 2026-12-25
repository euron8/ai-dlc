package shard

import (
	"fmt"

	"ai-dlc/internal/base"
)

// The two verbs that answer about cross reviewers. Neither reads anything.
const (
	PartCrossGroupsVerb = "part cross-groups"
	PartCrossOwnerVerb  = "part cross-owner"
)

func init() {
	base.Register(base.Verb{Name: PartCrossGroupsVerb, Usage: "<K>", Run: partCrossGroupsRun})
	base.Register(base.Verb{Name: PartCrossOwnerVerb, Usage: "<K> <ordinal,ordinal,...>", Run: partCrossOwnerRun})
}

// PartCrossGroups is the cross groups over k parts, k at least 2.
func PartCrossGroups(k int) ([]PartCrossGroup, error) {
	if k < 2 {
		return nil, partDocUsage("K must be an integer >= 2 (got '%d')", k)
	}
	return partCrossGroups(k), nil
}

// PartCrossOwner is the one group that owns a finding citing these ordinals of k parts.
func PartCrossOwner(k int, cited []int) (int, error) {
	if k < 2 {
		return 0, partDocUsage("K must be an integer >= 2 (got '%d')", k)
	}
	g, bad := partCrossOwner(k, cited)
	if bad != nil {
		return 0, bad
	}
	return g, nil
}

func partCrossGroupsRun(w base.World, args []string) base.Result {
	if len(args) != 1 {
		return partDocEnd(w, partDocUsage("%s <K>", PartCrossGroupsVerb))
	}
	k, bad := partCrossK(args[0])
	if bad != nil {
		return partDocEnd(w, bad)
	}
	for _, g := range partCrossGroups(k) {
		fmt.Fprintln(w.Stdout, g.Line())
	}
	return base.Result{}
}

func partCrossOwnerRun(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return partDocEnd(w, partDocUsage("%s <K> <ordinal,ordinal,...>", PartCrossOwnerVerb))
	}
	k, bad := partCrossK(args[0])
	if bad != nil {
		return partDocEnd(w, bad)
	}
	cited, bad := partCrossCited(args[1], k)
	if bad != nil {
		return partDocEnd(w, bad)
	}
	g, bad := partCrossOwner(k, cited)
	if bad != nil {
		return partDocEnd(w, bad)
	}
	fmt.Fprintln(w.Stdout, g)
	return base.Result{}
}
