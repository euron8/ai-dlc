package record

import (
	"strings"
	"time"
)

// agentDefSnapSuffix ends the name of an agent definition, in .claude/agents and in a session's copy.
const agentDefSnapSuffix = ".md"

// agentDefSnapName says whether a session id may be one name in the copy's path: not empty, and
// ASCII letters, digits, "_" and "-" only, so that it never leads out of the directory it is looked up in.
func agentDefSnapName(name string) bool {
	for i := 0; i < len(name); i++ {
		switch c := name[i]; {
		case 'a' <= c && c <= 'z', 'A' <= c && c <= 'Z', '0' <= c && c <= '9', c == '_', c == '-':
		default:
			return false
		}
	}
	return name != ""
}

// agentDefSnapSource says whether a name in .claude/agents is a definition to copy. A hidden file is not.
func agentDefSnapSource(name string) bool {
	return strings.HasSuffix(name, agentDefSnapSuffix) && !strings.HasPrefix(name, ".")
}

// agentDefSnapOld says whether a session's copy is past its age. One exactly at the age is kept.
func agentDefSnapOld(modified, now time.Time) bool {
	return now.Sub(modified) > AgentDefSnapMaxAge
}
