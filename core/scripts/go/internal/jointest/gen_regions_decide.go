package jointest

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// A region the taught-schema sync renders opens with a line that gives the schema's name, a profile and the schema's
// installed path, and closes with a line that repeats the schema's name. A region rendered another way is judged:
// the cutover renders it again.
var (
	regionBeginRE = regexp.MustCompile(`^<!-- BEGIN GENERATED: ([a-z0-9-]+)/[a-z0-9-]+ — source: \.claude/schemas/([a-z0-9-]+)\.json; do not edit by hand -->$`)
	regionAnyRE   = regexp.MustCompile(`^<!-- (?:BEGIN|END) GENERATED: `)
)

// fromKeptSchema returns the lines, counted from 1, that stand between the two marker lines of a region
// whose source is a schema kept byte for byte, so nobody can reword them before the schema changes. The marker
// lines are not among them. source reports whether a path from the distribution's root is a schema that is
// there. A region with no closing line of its own name before the next marker line gives no line.
func fromKeptSchema(text string, source func(path string) bool) map[int]bool {
	in := map[int]bool{}
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		m := regionBeginRE.FindStringSubmatch(base.TrimBlank(lines[i]))
		if m == nil || m[1] != m[2] || !source("core/schemas/"+m[2]+".json") {
			continue
		}
		end := i + 1
		for end < len(lines) && !regionAnyRE.MatchString(base.TrimBlank(lines[end])) {
			end++
		}
		if end == len(lines) || base.TrimBlank(lines[end]) != "<!-- END GENERATED: "+m[1]+" -->" {
			continue
		}
		for k := i + 1; k < end; k++ {
			in[k+1] = true
		}
		i = end
	}
	return in
}
