package checks

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
)

// A review named in another case is not the one a commit from before the rule added, so the rule binds it.
func TestCarriedReviewCase(t *testing.T) {
	basetest.Beside(t)
	b := carriedSeed(t)
	b.commit(carriedP1, carriedOne, carriedP2, "x\n")
	b.commit(carriedOldPaths[0], "x\n")
	b.want("as it is stored", 0, "pre-adoption", "PENDING: ", carriedP1, carriedP2)
	root := b.w.Root + "/"
	other := func(p string) string { return strings.TrimPrefix(checksOtherCase(t, b.w, root+p, "reviews"), root) }
	b.want("in another case", 1, "", "has no carried: line", other(carriedP1), other(carriedP2))
	b.want("the later pass alone", 1, "", "has no carried: line", carriedP1, other(carriedP2))
}
