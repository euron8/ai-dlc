package update

import (
	"errors"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// classifyRulebookManifest is the file whose `rulebook:` list says which core files are rules a layer entry can
// restate or stand in front of.
const classifyRulebookManifest = "core/skills/ai-dlc/core-manifest.md"

// classifyRulebookParse reads that list and gives each entry as a path pattern of the distribution. A list that is
// not there, or holds nothing, is an error: no rules and nothing retired would look the same.
func classifyRulebookParse(text string) (globs []string, err error) {
	in := false
	for _, line := range strings.Split(text, "\n") {
		line = base.TrimRightSpaceC(line)
		if line == "rulebook:" {
			in = true
			continue
		}
		if !in {
			continue
		}
		if key, _, is := strings.Cut(line, ":"); is && key != "" && strings.Trim(key, "abcdefghijklmnopqrstuvwxyz_") == "" {
			break
		}
		if item, is := strings.CutPrefix(line, "  - "); is && item != "" {
			if !strings.HasPrefix(item, "team-roles/") {
				item = "skills/ai-dlc/" + item
			}
			globs = append(globs, "core/"+item)
		}
	}
	if len(globs) == 0 {
		return nil, errors.New("its rulebook: list names no file")
	}
	return globs, nil
}

// classifyRulebookHas says whether a path is one of the list's files, a star standing for no slash.
func classifyRulebookHas(globs []string, path string) bool {
	return slices.ContainsFunc(globs, func(g string) bool {
		return strings.Count(g, "/") == strings.Count(path, "/") && classifyMatch(g, path)
	})
}
