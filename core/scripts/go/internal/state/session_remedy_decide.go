package state

import (
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/record"
)

// The two files of the artifact-path remedy, beside the push record, which every work tree of the repository
// shares. The main work tree has these names, as the shell does; another one has its own. A marker is one line, the
// sha.
const (
	sessionRemedyMarkerName = "ai-dlc-handoff-remedy"
	sessionRemedyLogName    = "ai-dlc-handoff-remedy.log"
	sessionRemedyMarkerTree = "ai-dlc-handoff-remedy-tree."
	sessionRemedyLogTree    = "ai-dlc-handoff-remedy-log."
)

// sessionRemedyNames is the marker and the log of a work tree: tree is the last name of its git directory, "" for
// the main one.
func sessionRemedyNames(tree string) (marker, log string) {
	if tree == "" {
		return sessionRemedyMarkerName, sessionRemedyLogName
	}
	return sessionRemedyMarkerTree + tree, sessionRemedyLogTree + tree
}

// sessionRemedyMarkers is the work tree of each marker among names.
func sessionRemedyMarkers(names []string) []string {
	var trees []string
	for _, n := range names {
		if tree, ok := strings.CutPrefix(n, sessionRemedyMarkerTree); ok || n == sessionRemedyMarkerName {
			if !ok {
				tree = ""
			}
			trees = append(trees, tree)
		}
	}
	return trees
}

// sessionRemedyLogs is the log of each work tree among names.
func sessionRemedyLogs(names []string) []string {
	var logs []string
	for _, n := range names {
		if n == sessionRemedyLogName || strings.HasPrefix(n, sessionRemedyLogTree) {
			logs = append(logs, n)
		}
	}
	return logs
}

// sessionPair is one planned move, both paths relative to the project.
type sessionPair struct{ Src, Dest string }

const (
	sessionPairsOpen  = "== planned moves over "
	sessionPairsClose = "== end of planned moves: "
	sessionPairSrc    = "    "
	sessionPairDest   = "      -> "
)

// sessionPairsText is the moves as the remedy's log holds them, under the sha its marker names.
func sessionPairsText(sha string, pairs []sessionPair) string {
	var b strings.Builder
	b.WriteString(sessionPairsOpen + sha + "\n")
	for _, p := range pairs {
		b.WriteString(sessionPairSrc + p.Src + "\n" + sessionPairDest + p.Dest + "\n")
	}
	b.WriteString(sessionPairsClose + strconv.Itoa(len(pairs)) + "\n")
	return b.String()
}

// sessionPairsRead is the moves a log lists under sha: none when it lists none, lists them under another
// sha, or holds a list that is not whole.
func sessionPairsRead(log, sha string) []sessionPair {
	_, rest, found := strings.Cut("\n"+log, "\n"+sessionPairsOpen+sha+"\n")
	if !found {
		return nil
	}
	lines := strings.Split(rest, "\n")
	var pairs []sessionPair
	for i := 0; i < len(lines); i += 2 {
		if n, closes := strings.CutPrefix(lines[i], sessionPairsClose); closes {
			if n == strconv.Itoa(len(pairs)) {
				return pairs
			}
			return nil
		}
		if i+1 >= len(lines) {
			return nil
		}
		dest, isDest := strings.CutPrefix(lines[i+1], sessionPairDest)
		src, isSrc := strings.CutPrefix(lines[i], sessionPairSrc)
		if !isSrc || !isDest || !sessionInside(src) || !sessionInside(dest) {
			return nil
		}
		pairs = append(pairs, sessionPair{src, dest})
	}
	return nil
}

// sessionSwapped is the moves the other way round.
func sessionSwapped(pairs []sessionPair) []sessionPair {
	var out []sessionPair
	for _, p := range pairs {
		out = append(out, sessionPair{p.Dest, p.Src})
	}
	return out
}

// sessionLogOpen begins a remedy's log; the marker's sha follows.
const sessionLogOpen = "== remedy over "

// sessionLogOver is the line of a log whose moves were planned over the remedy's own commit of the state directory.
const sessionLogOver = "== over the remedy's own commit of the state directory\n"

// sessionNoMoves says whether a log is this package's own for that sha and stops before any move was
// planned, so that none was made. A log it did not write, or none at all, does not say so.
func sessionNoMoves(log, sha string) bool {
	return strings.HasPrefix(log, sessionLogOpen+sha+"\n") && !strings.Contains(log, "\n"+sessionPairsOpen+sha+"\n")
}

// sessionStateOnly says whether every path of a NUL-ended list, and there is one, lies in the project's
// state directory. prefix is the project's place in its repository.
func sessionStateOnly(list []byte, prefix string) bool {
	n := 0
	for _, p := range strings.Split(string(list), "\x00") {
		if p == "" {
			continue
		}
		if !strings.HasPrefix(p, prefix+record.OutputName+"/") {
			return false
		}
		n++
	}
	return n > 0
}

// sessionMovesHeld says whether a commit holds every listed move, and there is one: no source and each destination.
// held is the blob it has at each path; a path it does not hold is not in it. No file's name holds a NUL, so a list
// with one is not a list of moves that were made.
func sessionMovesHeld(pairs []sessionPair, held map[string]string) bool {
	for _, p := range pairs {
		if held[p.Src] != "" || held[p.Dest] == "" || strings.Contains(p.Src+p.Dest, "\x00") {
			return false
		}
	}
	return len(pairs) > 0
}

// sessionInside: a relative path that names something under the directory it is taken from, no part of it
// climbing or standing still.
func sessionInside(p string) bool {
	for _, part := range strings.Split(p, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

// sessionPlannedPairs is the moves a dry run planned, from what it answered. ok is false unless it planned
// exactly blocking moves, at least one, and named the two ends of each.
func sessionPlannedPairs(exit int, status string, values map[string]string, blocking string) (pairs []sessionPair, ok bool) {
	if exit != 0 || status != "" || values[sessionOutcome] != "planned" {
		return nil, false
	}
	n, err := strconv.Atoi(blocking)
	if m, merr := strconv.Atoi(values["planned"]); err != nil || merr != nil || n != m {
		return nil, false
	}
	src, dest := strings.Split(values["sources"], "\n"), strings.Split(values["destinations"], "\n")
	if len(src) != n || len(dest) != n {
		return nil, false
	}
	for i := range src {
		if !sessionInside(src[i]) || !sessionInside(dest[i]) {
			return nil, false
		}
		pairs = append(pairs, sessionPair{src[i], dest[i]})
	}
	return pairs, true
}

// How the commit checked out stands to the sha a marker names.
type sessionMarkerMode int

const (
	sessionMarkerStale  sessionMarkerMode = iota // the marker is of another commit: nothing to recover
	sessionMarkerSame                            // HEAD is that commit
	sessionMarkerCommit                          // HEAD is the one commit of the state directory made on top of it
	sessionMarkerPassed                          // HEAD is such a commit and somebody else's: it lacks a file the remedy was to move
	sessionMarkerLanded                          // HEAD is such a commit and a remote has it: it and the marker stay, and the files alone are restored
)

func sessionMarkerJudge(marker, head string, parents []string, subject string) sessionMarkerMode {
	switch {
	case marker == "" || head == "":
		return sessionMarkerStale
	case marker == head:
		return sessionMarkerSame
	case len(parents) == 1 && parents[0] == marker && subject == SessionHandoffSubject:
		return sessionMarkerCommit
	}
	return sessionMarkerStale
}

// sessionStatusPaths is the paths of `git status --porcelain -z --no-renames`, made relative to the project,
// whose own place in the repository is prefix ("" at its top). A path outside the project keeps its place in
// the repository behind ":/". ok is false for an entry of another shape.
func sessionStatusPaths(out []byte, prefix string) (paths []string, ok bool) {
	for _, e := range strings.Split(string(out), "\x00") {
		if e == "" {
			continue
		}
		if len(e) < 4 || e[2] != ' ' {
			return nil, false
		}
		p := e[3:]
		if rel, under := strings.CutPrefix(p, prefix); under {
			paths = append(paths, rel)
		} else {
			paths = append(paths, ":/"+p)
		}
	}
	return paths, true
}

// sessionOthers is the paths that are neither in the state directory nor an end of a listed move.
func sessionOthers(paths []string, pairs []sessionPair) []string {
	listed := map[string]bool{}
	for _, p := range pairs {
		listed[p.Src], listed[p.Dest] = true, true
	}
	var out []string
	for _, p := range paths {
		if p != record.OutputName && !strings.HasPrefix(p, record.OutputName+"/") && !listed[p] {
			out = append(out, p)
		}
	}
	return out
}

// sessionParents is every directory above the destinations, the deepest first.
func sessionParents(pairs []sessionPair) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range pairs {
		for d := p.Dest; ; {
			at := strings.LastIndex(d, "/")
			if at < 0 {
				break
			}
			if d = d[:at]; !seen[d] {
				seen[d] = true
				out = append(out, d)
			}
		}
	}
	// A directory's own parents are shorter than it is, so length orders children before parents.
	sort.SliceStable(out, func(i, j int) bool { return len(out[i]) > len(out[j]) })
	return out
}
