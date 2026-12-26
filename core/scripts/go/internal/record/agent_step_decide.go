package record

import "ai-dlc/internal/base"

// AgentStepNames is the step file a snapshot names, as the dispatch check reads it with the spaces of the C locale and
// with those of a UTF-8 locale: the one name its counted position bullets give. Each is "" when they give none or
// several. The two are not merged, because a name that one of them cuts short may be whole in the other.
func AgentStepNames(d SnapshotDoc) (inC, inUTF8 string) {
	one := func(lead string, value func(line string) string) string {
		var bullets []string
		for _, l := range snapshotSectionLines(d, SnapshotSectionPosition) {
			if snapshotCountedPos(l, lead) {
				bullets = append(bullets, l)
			}
		}
		if names := snapshotPosNames(bullets, value); len(names) == 1 {
			return names[0]
		}
		return ""
	}
	return one(base.SpacesC, snapshotPosValue), one(snapshotLeadEither, snapshotPosValueEither)
}
