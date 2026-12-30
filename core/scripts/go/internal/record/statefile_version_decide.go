package record

import (
	"fmt"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// StatefileStamp is the installed version stamp. Version and Commit are the rulebook a project carries and the
// base of its next pull; SkillVersion and SkillCommit the update tool's own, which move apart from them and are
// "" in a stamp older than the fields. A commit is kept as written: an install from a changed tree ends it
// "-dirty".
type StatefileStamp struct {
	Version, Commit, SkillVersion, SkillCommit, InstalledAt, Upstream string
}

var (
	statefileStampRE = regexp.MustCompile(`^(version|commit|skill_version|skill_commit|installed_at|upstream):[[:space:]]*([^[:space:]]*)`)
	// The first stamps were one line, "X.Y.Z @ <sha>".
	statefileOldStampRE = regexp.MustCompile(`^[ \t]*([0-9]+\.[0-9]+\.[0-9]+)[ \t]+@[ \t]+([0-9A-Za-z-]+)[ \t\r]*$`)
)

// StatefileStampParse reads the stamp's bytes: the first line of each field counts, and its value ends at the
// first blank. A stamp with no version or no commit is malformed.
func StatefileStampParse(data []byte) (StatefileStamp, error) {
	got := map[string]string{}
	lines := splitLines(data)
	for _, l := range lines {
		if m := statefileStampRE.FindStringSubmatch(l); m != nil {
			if _, have := got[m[1]]; !have {
				got[m[1]] = m[2]
			}
		}
	}
	if len(got) == 0 && len(lines) > 0 {
		if m := statefileOldStampRE.FindStringSubmatch(lines[0]); m != nil {
			got["version"], got["commit"] = m[1], m[2]
		}
	}
	var missing []string
	for _, k := range []string{"version", "commit"} {
		if got[k] == "" {
			missing = append(missing, k)
		}
	}
	if len(missing) > 0 {
		return StatefileStamp{}, fmt.Errorf("%w: it holds no %s", StatefileMalformed, strings.Join(missing, " and no "))
	}
	return StatefileStamp{
		Version: got["version"], Commit: got["commit"],
		SkillVersion: got["skill_version"], SkillCommit: got["skill_commit"],
		InstalledAt: got["installed_at"], Upstream: got["upstream"],
	}, nil
}
