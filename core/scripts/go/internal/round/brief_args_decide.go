package round

import (
	"strings"

	"ai-dlc/internal/base"
)

// briefArgs is a verb's arguments: every one is a flag with a value. Of a flag given twice the last value
// counts, but for the flags a verb takes many of, which keep every value in order.
type briefArgs struct {
	one  map[string]string
	many map[string][]string
}

func (a briefArgs) get(flag string) string { return a.one[flag] }

func (a briefArgs) has(flag string) bool { _, ok := a.one[flag]; return ok }

// briefParse reads the arguments. single and repeat are the flags the verb takes. why is "" for arguments
// that can be taken.
func briefParse(args []string, single, repeat []string) (a briefArgs, why string) {
	a = briefArgs{one: map[string]string{}, many: map[string][]string{}}
	known := func(list []string, f string) bool {
		for _, k := range list {
			if k == f {
				return true
			}
		}
		return false
	}
	for i := 0; i < len(args); i += 2 {
		f := args[i]
		one, rep := known(single, f), known(repeat, f)
		if !one && !rep {
			return a, "unknown argument '" + base.ShownName(f) + "'"
		}
		if i+1 >= len(args) {
			return a, f + " needs a value"
		}
		v := args[i+1]
		if strings.IndexByte(v, 0) >= 0 {
			return a, f + " holds a NUL byte"
		}
		if strings.ContainsAny(v, "\n\r") && !known(briefOwnLines, f) {
			return a, f + " holds a line break; it takes one line"
		}
		if rep {
			a.many[f] = append(a.many[f], v)
		} else {
			a.one[f] = v
		}
	}
	return a, ""
}

// briefOwnLines is the flags whose own check refuses a line break, by its own word.
var briefOwnLines = []string{"--field", "--deliverable", "--shard"}

// The flags of the round verbs.
var (
	briefAdversaryFlags = []string{"--round", "--axis", "--sprint", "--artifact", "--pass", "--shard-dir", "--map", "--out-dir",
		"--focus", "--gated", "--subject-dir", "--doc", "--role-file", "--procedures-file", "--step-label"}
	briefAdversaryMany = []string{"--prior"}
	briefRepairFlags   = []string{"--axis", "--sprint", "--artifact", "--pass", "--shard-dir", "--map", "--findings-dir",
		"--out-dir", "--subject-dir", "--doc", "--gated", "--role-file"}
	briefCrossFlags  = append(append([]string{}, briefRepairFlags...), "--plan-file")
	briefSingleFlags = []string{"--sprint", "--artifact", "--pass", "--deliverable", "--findings", "--out-dir", "--role-file"}
	briefSingleMany  = []string{"--subject"}
	briefPartyFlags  = []string{"--axis", "--sprint", "--step", "--seats", "--map", "--out-dir", "--cited-paths", "--since",
		"--focus", "--subject-dir", "--doc"}
	briefDispatchFlags = []string{"--role", "--step", "--shard", "--deliverable", "--mark-step", "--plan", "--out"}
	briefDispatchMany  = []string{"--field"}
)

// The three axes a round is cut on.
const (
	briefAxisFiles    = "files"
	briefAxisSections = "sections"
	briefAxisSubject  = "subject"
)

func briefAxis(s string) bool {
	return s == briefAxisFiles || s == briefAxisSections || s == briefAxisSubject
}

// briefTrimDir drops the slashes that close a directory argument, keeping a lone one.
func briefTrimDir(d string) string {
	for len(d) > 1 && d[len(d)-1] == '/' {
		d = d[:len(d)-1]
	}
	return d
}

// briefShardDirOK says whether a shard directory, as it is shown, is one the merge and the join read:
// `[<above>/]<state>/planning-artifacts/s<sprint>/shards/<one name>`, with no `..` and no second
// `planning-artifacts/` above that one; a relative one opens with the state directory's own name.
func briefShardDirOK(dir, sprint, state string) bool {
	p := dir
	for strings.HasPrefix(p, "./") {
		p = p[2:]
	}
	name := briefBase(p)
	tail := "planning-artifacts/s" + sprint + "/shards/" + name
	if name == "" || name == "." || !strings.HasSuffix(p, tail) {
		return false
	}
	head := p[:len(p)-len(tail)]
	if strings.Contains("/"+p+"/", "/../") || strings.Contains("/"+head, "/planning-artifacts/") {
		return false
	}
	if strings.HasPrefix(p, "/") {
		return strings.HasSuffix(head, "/")
	}
	return strings.HasPrefix(p, state+"/planning-artifacts/")
}

// briefStateDir is the state directory a shard directory lies in: what stands before its last
// `/planning-artifacts/s`. ok is false for a directory with no such part.
func briefStateDir(shardDir string) (state string, ok bool) {
	at := strings.LastIndex(shardDir, "/planning-artifacts/s")
	if at < 0 {
		return "", false
	}
	if at == 0 {
		return "/", true
	}
	return shardDir[:at], true
}

// briefAreaSpelled says whether an out directory, as it is shown, is spelled as one inside the brief area:
// under the project root when absolute (the root as the run names it, or with no link in it), with no `..`,
// and below the area's own directory.
func briefAreaSpelled(shown, root, rootPhys string) bool {
	o := shown
	if strings.HasPrefix(o, "/") {
		switch {
		case strings.HasPrefix(o, root+"/"):
			o = o[len(root)+1:]
		case strings.HasPrefix(o, rootPhys+"/"):
			o = o[len(rootPhys)+1:]
		default:
			return false
		}
	}
	for strings.HasPrefix(o, "./") {
		o = o[2:]
	}
	if strings.Contains("/"+o+"/", "/../") {
		return false
	}
	return strings.HasPrefix(o, briefArea) && len(o) > len(briefArea)
}

// briefAreaPhysical says whether a directory's path with no link in it lies below the brief area of the root
// with no link in it.
func briefAreaPhysical(dirPhys, rootPhys string) bool {
	area := strings.TrimRight(rootPhys, "/") + "/" + briefArea
	return strings.HasPrefix(dirPhys+"/", area) && len(dirPhys+"/") > len(area)
}
