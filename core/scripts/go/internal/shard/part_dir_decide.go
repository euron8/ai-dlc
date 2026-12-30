package shard

import (
	"fmt"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
	"ai-dlc/internal/record"
)

const partDirLast = 9999 // the highest pass number

// partDirAsk is what the pass-directory verb is asked, read from its arguments alone.
type partDirAsk struct {
	artifact string // as given
	path     string // the artifact, absolute, with no slash at the end
	at       string // path with no link above its last name; looked up on the disk, not read here
	slashed  bool   // it was given with a slash at the end: a directory
	name     string // the series: the artifact's name without .md, two of them shortened
	subject  bool   // the artifact is the requirements subject's manifest
	sprint   string
	state    string // the state directory the path itself names, "" when it names none
	pass     int
}

var partDirSprintAt = regexp.MustCompile(`/planning-artifacts/s[0-9]`)

// partDirRead reads the request. cwd is what a relative artifact path is taken against.
func partDirRead(artifact, pass, sprint, cwd string) (a partDirAsk, bad *PartDocRefusal) {
	a.artifact = artifact
	if !partDirNumber(pass) {
		return a, partDocUsage("pass must be a positive integer with no leading zero (got '%s')", pass)
	}
	if len(pass) > 4 {
		return a, partDocUsage("pass must be at most 4 digits (got '%s')", pass)
	}
	a.pass, _ = strconv.Atoi(pass)
	if sprint != "" && !partDirNumber(sprint) {
		return a, partDocUsage("--sprint must be a positive integer with no leading zero (got '%s')", sprint)
	}
	p := artifact
	for len(p) > 1 && strings.HasSuffix(p, "/") {
		p, a.slashed = p[:len(p)-1], true
	}
	name := strings.TrimSuffix(p[strings.LastIndex(p, "/")+1:], ".md")
	switch name {
	case "requirements-subject":
		name, a.subject = "requirements", true
	case "carry-over-evaluation":
		name = "coe"
	}
	switch {
	case name == "" || name == "." || name == "..":
		return a, partDocUsage("cannot derive an artifact name from '%s'", artifact)
	case strings.HasSuffix(name, "-adversarial"):
		return a, partDocCannot("'%s' derives the name '%s', which names the adversarial series and not an artifact; pass the artifact path", artifact, name)
	case strings.Contains(name, "-repair") || strings.Contains(name, "-elicitation") || strings.Contains(name, "-party"):
		return a, partDocCannot("'%s' derives the name '%s', which is a repair, elicitation or party round and not a review artifact; this mode creates review pass dirs only", artifact, name)
	}
	a.name = name
	if !strings.HasPrefix(p, "/") {
		p = strings.TrimSuffix(cwd, "/") + "/" + p
	}
	a.path = p
	own := ""
	if at := partDirSprintAt.FindStringIndex(p); at != nil && strings.Contains(p[at[1]:], "/") {
		a.state = p[:at[0]]
		_, rest, _ := strings.Cut(p, "/planning-artifacts/s")
		if own, _, _ = strings.Cut(rest, "/"); !record.PartDigits(own) {
			own = ""
		}
	}
	switch {
	case own != "" && sprint != "" && sprint != own:
		return a, partDocCannot("--sprint %s disagrees with the sprint s%s in '%s'", sprint, own, artifact)
	case own != "":
		a.sprint = own
	case sprint == "":
		return a, partDocUsage("'%s' is not under planning-artifacts/s<N>/; pass --sprint <N> (the route snapshot's sprint_id)", artifact)
	default:
		a.sprint = sprint
	}
	return a, nil
}

// owned refuses an artifact whose state directory is not the repository's own. parent holds that directory
// and top the repository's common git directory, both with no link in them. They are compared as they are
// spelled, also on a disk where another spelling opens the same directory: the ledger's rows and the records
// go by the path.
func (a partDirAsk) owned(parent, top string) *PartDocRefusal {
	if parent == top {
		return nil
	}
	return partDocState("'%s' sits under the state dir %s, whose parent is %s, but the write ledger for this repository is under %s; the artifact belongs to another checkout's state", a.artifact, a.state, parent, top)
}

// partDirNumber: a positive integer with no leading zero.
func partDirNumber(s string) bool { return record.PartDigits(s) && s[0] != '0' }

// partDirSeries is one series of passes: where its files are and how its rows are spelled in the ledger.
type partDirSeries struct {
	state        string // the state directory
	said         string // the same as the request spells it, for the refusals; "" when it is state
	sprint, name string
}

// as is a path under the state directory as a refusal names it.
func (s partDirSeries) as(p string) string {
	if rest, in := strings.CutPrefix(p, s.state); in && s.said != "" {
		return s.said + rest
	}
	return p
}

func (s partDirSeries) plan() string      { return s.state + "/planning-artifacts" }
func (s partDirSeries) sprintDir() string { return s.plan() + "/s" + s.sprint }

// dir is a pass's directory.
func (s partDirSeries) dir(pass int) string {
	return fmt.Sprintf("%s/shards/%s-p%d", s.sprintDir(), s.name, pass)
}

// file is a pass's record in the sprint directory: kind is "adversarial", "repair" or "serial-repair".
func (s partDirSeries) file(kind string, pass int) string {
	return fmt.Sprintf("%s/%s-%s-p%d.md", s.sprintDir(), s.name, kind, pass)
}

// rows is what the ledger path of every file in a pass's directory begins with.
func (s partDirSeries) rows(pass int) string {
	_, base := partDocDirBase(s.state)
	return fmt.Sprintf("%s/planning-artifacts/s%s/shards/%s-p%d/", base, s.sprint, s.name, pass)
}

// written: the ledger holds a row for a file in the pass's directory.
func (s partDirSeries) written(paths []string, pass int) bool {
	for _, p := range paths {
		if strings.HasPrefix(p, s.rows(pass)) {
			return true
		}
	}
	return false
}

// partDirFacts is what is on record of one pass.
type partDirFacts struct {
	written, merged, holds bool // ledger rows; a merged record; anything in its directory but .era and .map
}

// spent says why a pass cannot be opened, "" when it is free.
func (s partDirSeries) spent(pass int, f partDirFacts) string {
	switch {
	case f.written:
		return "the write ledger already holds rows under " + s.rows(pass)
	case f.merged:
		return fmt.Sprintf("the merged record s%s/%s-adversarial-p%d.md already exists", s.sprint, s.name, pass)
	case f.holds:
		return s.as(s.dir(pass)) + " is non-empty on disk"
	}
	return ""
}

// refuse is the refusal of a spent pass. next is the first free pass above it.
func (s partDirSeries) refuse(pass int, f partDirFacts, next int) *PartDocRefusal {
	why := s.spent(pass, f)
	if f.written && !f.merged {
		why += " (dispatched, unmerged: resume it with --existing)"
	}
	return partDocState("pass %d of %s in s%s is spent: %s; take pass %d (resume a dispatched pass with --existing)", pass, s.name, s.sprint, why, next)
}

// partDirHolds: a pass directory holds something of a pass. The era token and the map record are written when
// it is opened and are not content.
func partDirHolds(names []string) bool {
	for _, n := range names {
		if n != ".era" && n != record.PartMapName {
			return true
		}
	}
	return false
}

// partDirEra is the .era file of a pass that opens a cycle.
func partDirEra(token, restart string, pass int) []byte {
	s := token + "\n"
	if pass > 1 {
		s += restart + " " + strconv.Itoa(pass) + "\n"
	}
	return []byte(s)
}
