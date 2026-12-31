package state

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/seal"
)

// The words `requirements seal` opens a file's line with.
const (
	RequirementsSealDone  = "SEALED"
	RequirementsSealMoved = "MOVED"
	RequirementsSealNot   = "NOT-SEALED"
)

// requirementsSealAnswer is the line one file gets and the exit it asks for. Only an appended row is sealed.
func requirementsSealAnswer(file, sha string, rec seal.Recorded, err error) (line string, exit int) {
	switch {
	case err != nil:
		return fmt.Sprintf("%s %s %v", RequirementsSealNot, base.ShownName(file), base.ShownName(err.Error())), 2
	case rec.Status == seal.RecordAppended:
		return fmt.Sprintf("%s %s %s", RequirementsSealDone, base.ShownName(file), sha), 0
	case rec.Status == seal.RecordMoved:
		now := rec.Have + " on disk"
		if rec.Have == "" {
			now = "no longer a file there"
		}
		return fmt.Sprintf("%s %s was %s when it was read and is %s; no row was recorded", RequirementsSealMoved, base.ShownName(file), sha, now), 1
	}
	return fmt.Sprintf("%s %s %s", RequirementsSealNot, base.ShownName(file), base.ShownName(rec.Reason)), 2
}
