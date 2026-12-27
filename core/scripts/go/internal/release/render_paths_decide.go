package release

import (
	"strings"

	"ai-dlc/internal/base"
)

const (
	renderPathHeading = "## Path mapping (core/ → consumer)"
	renderPathBegin   = "<!-- BEGIN GENERATED: path-mapping — source: the install table of the release program -->"
	renderPathEnd     = "<!-- END GENERATED: path-mapping -->"
)

// renderPathRegion is the path table for the directories that stand under core/. unplaced is every one the
// install table has no row for: with any, or with no directory at all, there is no region.
func renderPathRegion(dirs []string) (region string, unplaced []string) {
	var b strings.Builder
	b.WriteString(renderPathHeading + "\n\n" + renderPathBegin + "\n" +
		"DERIVED from the install table. Do not hand-edit: run `ai-dlc-release " + RenderVerbPaths + "`.\n\n" +
		"| core path | consumer destination |\n|-----------|----------------------|\n")
	const leaf = "X"
	for _, d := range dirs {
		to, ok := base.MapToInstalled("core/" + d + "/" + leaf)
		if !ok {
			unplaced = append(unplaced, d)
			continue
		}
		b.WriteString("| `core/" + d + "/<x>` | `" + strings.TrimSuffix(to, leaf) + "<x>` |\n")
	}
	if len(unplaced) > 0 || len(dirs) == 0 {
		return "", unplaced
	}
	b.WriteString("\nA path outside `core/` keeps its place. A path under `core/` with no row here has none in a consumer.\n" +
		renderPathEnd + "\n")
	return b.String(), nil
}
