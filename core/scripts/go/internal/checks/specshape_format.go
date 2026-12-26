package checks

// SpecShapeBlockSentence is the one sentence that says where a capability block opens and ends. The
// write-format data points here.
const SpecShapeBlockSentence = "A capability block opens at `- **CAP-<n>[a-z]***` (the bold closing right after the id), only inside " +
	"`## Capabilities`, and runs to the next block or the next `#`/`##` heading."
