package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Arm R: the repair-introduced count and keys of a pass are the ones derived from the bytes on disk.

// convRiJudge judges a pass's own repair-introduced digits and its repair_introduced_keys value against the
// derivation. Keys are compared in order, however they are spaced. "" when both agree.
func convRiJudge(name, digits, keys string, got mergeAdvRepairOut) string {
	keys = strings.Join(base.FieldsAwk(keys), " ")
	n, derived := strconv.Itoa(got.Introduced), strings.Join(got.Keys, " ")
	if digits == n && keys == derived {
		return ""
	}
	return fmt.Sprintf("%s declares findings_major_repair_introduced=%s with keys {%s}, but its own bytes and the snapshots derive %s with keys {%s} (`%s`). Fix: merge the pass again from its shards with `%s`, or restore the block the merge wrote.",
		name, digits, keys, n, derived, base.Command(MergeRepairIntroducedVerb, base.ShellWord(name)), base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>"))
}
