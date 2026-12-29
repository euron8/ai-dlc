package base

// The rows of unit B1: the five scripts whose work package base took over.

const (
	libraryNote = "library; no command"
	patternNote = "now Go functions in package base; no command"
)

func init() {
	const scripts = "core/scripts/"
	cp := scripts + "core-paths" + ".sh"
	for _, r := range [][2]string{
		{"--is-core", "ai-dlc paths core"},
		{"--list", "ai-dlc paths core-list"},
		{"--audit-diff", "ai-dlc paths core-audit"},
	} {
		AddReplaced(Replacement{Old: cp, Form: r[0], Verb: r[1]})
	}
	apc := scripts + "artifact-path-config" + ".sh"
	for _, what := range []string{"scan-roots", "areas", "grammar-file", "consumer-file", "consumer-syntax", "not-sprint-ids"} {
		AddReplaced(Replacement{Old: apc, Form: "--" + what, Verb: "ai-dlc paths artifact " + what})
	}
	for _, re := range []string{"token-re", "token-re-prescribed", "slot-re", "slot-re-prescribed", "conceal-re-prescribed", "conceal-id-re-prescribed", "conceal-var-re-prescribed"} {
		AddReplaced(Replacement{Old: apc, Form: "--" + re, Note: patternNote})
	}
	AddReplaced(Replacement{Old: cp, Form: "--map", Note: patternNote})
	AddReplaced(Replacement{Old: scripts + "file-mtime" + ".sh", Verb: "ai-dlc paths mtime"})
	AddReplaced(Replacement{Old: scripts + "resolve-record" + ".sh", Note: libraryNote})
	AddReplaced(Replacement{Old: scripts + "era-token" + ".sh", Note: libraryNote})
}
