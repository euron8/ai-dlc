package prov

import "ai-dlc/internal/base"

// The rows of unit L2: the two scripts whose work this package took over.

const libraryNote = "library; no command"

func init() {
	const scripts = "core/scripts/"
	reader := scripts + "validate-provenance-block" + ".sh"
	base.AddReplaced(base.Replacement{Old: reader, Verb: "ai-dlc " + CheckVerb})
	base.AddReplaced(base.Replacement{Old: reader, Form: "--strays", Verb: "ai-dlc " + StraysVerb})
	base.AddReplaced(base.Replacement{Old: reader, Form: "--accepted-skills", Note: libraryNote})
	base.AddReplaced(base.Replacement{Old: reader, Form: "--accepts-at-pair", Note: libraryNote})
	writer := scripts + "stamp-story-provenance" + ".sh"
	base.AddReplaced(base.Replacement{Old: writer, Verb: "ai-dlc " + StampVerb})
	base.AddReplaced(base.Replacement{Old: writer, Form: "--print-schema", Note: libraryNote})
}
