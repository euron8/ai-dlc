package round

import (
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/shard"
)

// Where a shard directory stands, read from its path alone: `<planning>/s<N>/shards/<artifact>-p<M>/`.

// mergeAdvPlaceDir is the placement of one shard directory.
type mergeAdvPlaceDir struct {
	ShardDir  string // the directory as spelled
	Base      string // its own name
	SprintDir string // the s<N> directory above it
}

// mergeAdvPlaceRecords is where the harness records about a sprint's shards are.
type mergeAdvPlaceRecords struct {
	Planning, State        string
	Writes, Spawns, Probes string
	Prefix                 string // what the path of a write to a shard of the directory begins with
}

// mergeAdvPlaceSplit is the directory and the last name of a path, as dirname and basename give them:
// slashes at the end are not part of the name, a path with no slash is in ".", and the root is "/" in both.
func mergeAdvPlaceSplit(p string) (dir, name string) {
	if p == "" {
		return ".", ""
	}
	t := strings.TrimRight(p, "/")
	if t == "" {
		return "/", "/"
	}
	i := strings.LastIndex(t, "/")
	if i < 0 {
		return ".", t
	}
	if dir = strings.TrimRight(t[:i], "/"); dir == "" {
		dir = "/"
	}
	return dir, t[i+1:]
}

// mergeAdvPlaceSprintName: `s` and a digit open a sprint directory's name.
func mergeAdvPlaceSprintName(name string) bool {
	return len(name) >= 2 && name[0] == 's' && name[1] >= '0' && name[1] <= '9'
}

// mergeAdvPlacePlace reads the placement off the path string: no file is looked at.
func mergeAdvPlacePlace(shardDir string) (at mergeAdvPlaceDir, refusal string) {
	parent, base := mergeAdvPlaceSplit(shardDir)
	at = mergeAdvPlaceDir{ShardDir: shardDir, Base: base}
	sprint, parentName := mergeAdvPlaceSplit(parent)
	if parentName != "shards" {
		return at, shardDir + " is not under a shards/ directory (placement: s<N>/shards/<artifact>-p<M>/)"
	}
	at.SprintDir = sprint
	if _, name := mergeAdvPlaceSplit(sprint); !mergeAdvPlaceSprintName(name) {
		return at, sprint + " is not a sprint directory s<N>; pass a shard dir at <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/"
	}
	return at, ""
}

// mergeAdvPlaceRecPaths gives the three ledgers a merge reads and the prefix of the directory's write rows.
func mergeAdvPlaceRecPaths(at mergeAdvPlaceDir) (r mergeAdvPlaceRecords, refusal string) {
	plan, sprint := mergeAdvPlaceSplit(at.SprintDir)
	state, planName := mergeAdvPlaceSplit(plan)
	if planName != "planning-artifacts" {
		return r, at.SprintDir + " is not under a planning-artifacts/ directory; each shard's writer is read from <state>/planning-artifacts/.artifact-writes.jsonl, so the shard dir is <state>/planning-artifacts/s<N>/shards/<artifact>-p<M>/"
	}
	_, stateName := mergeAdvPlaceSplit(state)
	return mergeAdvPlaceRecords{
		Planning: plan,
		State:    state,
		Writes:   plan + "/.artifact-writes.jsonl",
		Spawns:   state + "/spawn-ledger.jsonl",
		Probes:   state + "/subagent-context.jsonl",
		Prefix:   stateName + "/planning-artifacts/" + sprint + "/shards/" + at.Base + "/",
	}, ""
}

var mergeAdvPlaceNameRE = regexp.MustCompile("^(.*[^-\n])-p([0-9]+)$")

// mergeAdvPlaceDerive splits a shard directory's name into its artifact and its pass, the pass as written;
// both are "" for a name that is not `<artifact>-p<M>`.
func mergeAdvPlaceDerive(base string) (artifact, pass string) {
	m := mergeAdvPlaceNameRE.FindStringSubmatch(base)
	if m == nil {
		return "", ""
	}
	return m[1], m[2]
}

// mergeAdvPlaceName is the artifact and the pass (its leading zeros dropped) a merge of the directory is
// for. A name with no pass, and one that names the series instead of the artifact, are refused.
func mergeAdvPlaceName(base string) (artifact, pass, refusal string) {
	artifact, pass = mergeAdvPlaceDerive(base)
	if artifact == "" {
		return "", "", "shard directory name " + base + " is not <artifact>-p<M>; pass a shard dir named <artifact>-p<M> (e.g. stories-p2)"
	}
	pass = mergeAdvNumber(pass)
	if strings.HasSuffix(artifact, "-adversarial") {
		return artifact, pass, "shard directory " + base + " names the series, not the artifact: the dir is s<N>/shards/<artifact>-p<M>/ and this would write " +
			artifact + "-adversarial-p" + pass + ".md (carry-over-evaluation.md: s<N>/shards/coe-p<M>/)"
	}
	return artifact, pass, ""
}

// mergeAdvPlaceAbsentText refuses a shard directory that is not there.
func mergeAdvPlaceAbsentText(dir string) string {
	return "shard directory " + dir + " does not exist; pass the directory " + mergeCommand(shard.PartDirVerb) + " printed (s<N>/shards/<artifact>-p<M>)"
}

// mergeAdvPlaceTail parts a path at its last "..": what comes up to and with it can only be read by asking
// the system, and what comes after is spelled as given. Names that say nothing ("" and ".") are left out of
// the tail.
func mergeAdvPlaceTail(p string) (head string, tail []string) {
	parts := strings.Split(p, "/")
	from := 0
	for i, c := range parts {
		if c == ".." {
			from = i + 1
		}
	}
	for _, c := range parts[from:] {
		if c != "" && c != "." {
			tail = append(tail, c)
		}
	}
	return strings.Join(parts[:from], "/"), tail
}
