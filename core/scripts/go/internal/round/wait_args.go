package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// The arguments of a wait and of its status, read by one parser and judged by one set of rules.

// waitOptions is a wait or a status as it was asked for.
type waitOptions struct {
	Paths          []string
	Reset          bool
	Since          string
	Dispatch       []string
	ProgressPaths  []string
	OwnJob         bool
	Complete       bool
	CompleteRepair bool
	ShardHeader    string
}

// waitArgs reads the arguments of verb, WaitVerb or WaitStatusVerb. A non-empty refusal says why the call is
// not one the verb takes; the options are then not to be used. Whether a progress path exists, and whether it
// is a place the wait itself writes in, is not judged here: that needs the files.
func waitArgs(verb string, args []string) (o waitOptions, refusal string) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if verb == WaitStatusVerb && (a == WaitResetFlag || a == WaitProgressPathFlag || a == WaitOwnJobFlag) {
			return waitOptions{}, a + " is no option of " + verb + ": a status writes nothing and waits for nothing."
		}
		switch a {
		case WaitResetFlag:
			o.Reset = true
		case WaitOwnJobFlag:
			o.OwnJob = true
		case WaitCompleteFlag:
			o.Complete = true
		case WaitCompleteRepairFlag:
			o.CompleteRepair = true
		case WaitSinceFlag, WaitDispatchFlag, WaitProgressPathFlag, WaitShardHeaderFlag:
			i++
			if i >= len(args) || args[i] == "" || args[i][0] == '-' {
				return waitOptions{}, a + " needs a value."
			}
			v := args[i]
			switch a {
			case WaitDispatchFlag:
				o.Dispatch = append(o.Dispatch, v)
			case WaitProgressPathFlag:
				o.ProgressPaths = append(o.ProgressPaths, v)
			case WaitSinceFlag:
				if o.Since != "" {
					return waitOptions{}, a + " is given twice; a join has one instant."
				}
				o.Since = v
			case WaitShardHeaderFlag:
				if o.ShardHeader != "" {
					return waitOptions{}, a + " is given twice; a shard has one header."
				}
				o.ShardHeader = v
			}
		default:
			if a != "" && a[0] == '-' {
				return waitOptions{}, "unknown option: " + base.ShownName(a)
			}
			o.Paths = append(o.Paths, a)
		}
	}
	if refusal = waitOptionsRefused(o); refusal != "" {
		return waitOptions{}, refusal
	}
	return o, ""
}

// waitOptionsRefused judges options however they were made: "" when they can be asked, and otherwise why not.
func waitOptionsRefused(o waitOptions) string {
	if len(o.Paths) == 0 {
		return "pass at least one deliverable path."
	}
	for _, p := range o.Paths {
		if why := waitArgsBadPath(p); why != "" {
			return "a deliverable path " + why
		}
	}
	for _, p := range o.ProgressPaths {
		if why := waitArgsBadPath(p); why != "" {
			return "a " + WaitProgressPathFlag + " " + why
		}
	}
	for _, id := range o.Dispatch {
		if waitArgsBlank(id) || strings.ContainsAny(id, " \t\r\n") {
			return WaitDispatchFlag + " takes one id, without a blank in it; give the flag once for each dispatch."
		}
	}
	if o.Since != "" {
		if _, ok := waitEpoch(o.Since); !ok {
			return WaitSinceFlag + " value '" + base.ShownName(o.Since) + "' is neither seconds nor a stamp like 2006-01-02T15:04:05Z."
		}
	}
	switch {
	case o.Complete && o.CompleteRepair:
		return WaitCompleteFlag + " and " + WaitCompleteRepairFlag + " cannot go together: a call reads one closing line."
	case (o.Complete || o.CompleteRepair) && len(o.ProgressPaths) > 0:
		return "a wait for a closing line and " + WaitProgressPathFlag + " cannot go together: each target's own writes are its evidence of work."
	case o.ShardHeader == "":
		return ""
	case o.ShardHeader != WaitHeaderConvergence && o.ShardHeader != WaitHeaderElicitation:
		return WaitShardHeaderFlag + " takes " + WaitHeaderConvergence + " or " + WaitHeaderElicitation + ", not '" + base.ShownName(o.ShardHeader) + "'."
	case !o.Complete:
		return WaitShardHeaderFlag + " goes only with " + WaitCompleteFlag + "."
	}
	for _, p := range o.Paths {
		if dir := waitArgsDirWord(p); waitHasSuffix(dir, "-repair") || waitIndex(dir, "-repair-") >= 0 {
			return WaitShardHeaderFlag + " was given '" + base.ShownName(p) + "', which stands in the repair directory '" + base.ShownName(dir) +
				"'. A repair part carries no such header. Leave " + WaitShardHeaderFlag + " out."
		}
	}
	return ""
}

// waitArgsBadPath says why p can be no path here: it is blank, or it holds a separator of a list of paths.
func waitArgsBadPath(p string) string {
	switch {
	case waitArgsBlank(p):
		return "is empty or blank."
	case strings.ContainsAny(p, "|\n"):
		return "holds a line end or a '|', which separate paths in a list."
	}
	return ""
}

// waitArgsBlank says whether s holds nothing but space characters, the wide and the no-break ones included.
func waitArgsBlank(s string) bool {
	for _, r := range s {
		switch {
		case r == ' ' || r >= '\t' && r <= '\r' || r == 0x85 || r == 0xA0 || r == 0x1680:
		case r >= 0x2000 && r <= 0x200A || r == 0x2028 || r == 0x2029 || r == 0x202F || r == 0x205F || r == 0x3000:
		default:
			return false
		}
	}
	return true
}

// waitArgsDirWord is the name of the directory p stands in, as p spells it; "" when it spells none.
func waitArgsDirWord(p string) string {
	p = waitDirName(strings.TrimRight(p, "/"))
	return waitBaseName(strings.TrimRight(p, "/"))
}
