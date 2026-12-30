package record

import "strings"

// StoryIndex is the index a story file's base name gives: the leading run of all-digit components after `story-`,
// ended by `-` or `.md`. "" for a name with no such run.
func StoryIndex(name string) string {
	m := sprintSetIndexRE.FindStringSubmatch(name)
	if m == nil {
		return ""
	}
	return m[1]
}

// StoryDotted is an index of several components written with dots, "" for an index of one number: a bare number
// is no name of a story.
func StoryDotted(index string) string {
	if !strings.Contains(index, "-") {
		return ""
	}
	return strings.ReplaceAll(index, "-", ".")
}
