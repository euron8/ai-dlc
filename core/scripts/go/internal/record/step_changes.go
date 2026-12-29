package record

import "ai-dlc/internal/base"

// StepChangesName is the step change record, inside the state directory. The snapshot's writer adds to it, and
// nothing rotates it.
const StepChangesName = "step-changes.jsonl"

// StepChangesPath is the step change record of the World's project.
func StepChangesPath(w base.World) string { return OutputPath(w, StepChangesName) }
