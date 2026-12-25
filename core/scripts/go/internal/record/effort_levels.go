package record

// EffortLevels is the closed list of effort levels a role may be given, lowest first. The list is new each
// call: a caller may keep or change what it got.
func EffortLevels() []string {
	return []string{"low", "medium", "high", "xhigh", "max"}
}
