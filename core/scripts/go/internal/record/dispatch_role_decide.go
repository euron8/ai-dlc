package record

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// The two ways a dispatch's prompt names a role. The dispatch guard binds a dispatch by them, the lookup of a dispatch
// without a ledger row asks them whether the guard should have written one, and the Explore a paused lead may start
// is one whose prompt names no role.
var (
	// DispatchRolePathRE matches the path of a role's file. The directory alone names no role.
	DispatchRolePathRE = regexp.MustCompile(`team-roles/([a-z][a-z-]*)\.md`)
	// DispatchRoleLineRE matches a line that is `role: <name>` and nothing else.
	DispatchRoleLineRE = regexp.MustCompile(`^role: ([a-z][a-z-]*)[ \t\r]*$`)
)

// DispatchPromptRole is the role a prompt names and whether it names the role's file: the first role file in it, else
// the first line `role: <name>` outside a fence. "" is a prompt that names none.
func DispatchPromptRole(prompt string) (role string, cited bool) {
	if m := DispatchRolePathRE.FindStringSubmatch(prompt); m != nil {
		return m[1], true
	}
	DispatchUnfenced(prompt, func(l string) {
		if m := DispatchRoleLineRE.FindStringSubmatch(l); m != nil && role == "" {
			role = m[1]
		}
	})
	return role, false
}

// DispatchUnfenced calls f with each line of a brief that stands outside a fence of three backticks or tildes.
func DispatchUnfenced(text string, f func(line string)) {
	fence := false
	for _, l := range strings.Split(text, "\n") {
		if dispatchFence(l) {
			fence = !fence
		} else if !fence {
			f(l)
		}
	}
}

func dispatchFence(line string) bool {
	l := strings.TrimLeft(line, base.Blanks)
	return strings.HasPrefix(l, "```") || strings.HasPrefix(l, "~~~")
}

// DispatchPlain is a prompt as the guard reads it: without its NUL bytes and its closing line ends.
func DispatchPlain(s string) string {
	return strings.TrimRight(strings.ReplaceAll(s, "\x00", ""), "\n")
}
