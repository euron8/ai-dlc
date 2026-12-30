package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// mergeReviewAdvisorRead is what a file's `advisor:` lines say.
type mergeReviewAdvisorRead struct {
	Count int    // column-0 `advisor:` lines outside fences
	Value string // the first one's value, blanks inside it read as "_"; "-" for none
	Bad   int    // the line of the first malformed one; 0 for none
}

var mergeReviewBadAdvisor = regexp.MustCompile("^[ \t>*_`+-]*([0-9]+\\.[ \t]*)?[ \t>*_`+-]*advisor[*_` \t]*:")

// mergeReviewAdvisorLines reads the advisor lines of a shard or of a serial review file.
func mergeReviewAdvisorLines(data []byte) mergeReviewAdvisorRead {
	r := mergeReviewAdvisorRead{Value: "-"}
	var fence mergeReviewFence
	for i, line := range mergeReviewLines(data) {
		if fence.Skip(line) {
			continue
		}
		if v, ok := strings.CutPrefix(line, "advisor:"); ok {
			if r.Count++; r.Count == 1 {
				r.Value = mergeReviewDash(mergeReviewSquash(strings.TrimRight(strings.TrimLeft(v, " \t"), " \t\r")))
			}
			continue
		}
		if r.Bad == 0 && mergeReviewBadAdvisor.MatchString(line) {
			r.Bad = i + 1
		}
	}
	return r
}

// How the role file a shard was briefed with stands to a line it may prescribe.
const (
	mergeReviewEraPresent    = "present"    // it prescribes the line
	mergeReviewEraDisk       = "disk"       // the copy on disk does, and the sha tracks none
	mergeReviewEraLegacy     = "legacy"     // it does not
	mergeReviewEraUnreadable = "unreadable" // it cannot be read: the line is owed
	mergeReviewEraIrregular  = "irregular"  // its place holds something that is no regular file: a refusal
)

// mergeReviewAdvisorEra is whether the advisor line is owed: only the legacy state acquits a file without one.
type mergeReviewAdvisorEra struct {
	State string
	Path  string // the role file read, as a message names it
	Why   string // what the refusal for a missing line says after it
	Err   error  // the role file could not be asked for, so nothing is known
}

// mergeReviewAdvisorGate holds a file to its one `advisor:` line. legacy is the line to print, once in a run,
// when a missing line is accepted.
func mergeReviewAdvisorGate(data []byte, path, owner string, era mergeReviewAdvisorEra) (legacy string, r *mergeReviewRefusal) {
	a := mergeReviewAdvisorLines(data)
	switch {
	case a.Count > 1:
		return "", mergeReviewRefuse(owner, fmt.Sprintf("%s carries %d 'advisor:' lines outside a fence; it carries exactly one column-0 'advisor: called' or 'advisor: unavailable'", path, a.Count))
	case a.Bad != 0:
		return "", mergeReviewRefuse(owner, fmt.Sprintf("%s:%d is a malformed advisor line (indented, bulleted or decorated); write it bare at column 0 as 'advisor: called' or 'advisor: unavailable' -- not the remediator's bulleted '- advisor: called'", path, a.Bad))
	case a.Count == 1 && a.Value != "called" && a.Value != "unavailable":
		return "", mergeReviewRefuse(owner, fmt.Sprintf("%s 'advisor: %s' is not called or unavailable; 'called' when an advisor call returned a result, 'unavailable' when the tool was absent or every call errored or was rate-limited", path, strings.ReplaceAll(a.Value, "_", " ")))
	case a.Count == 1:
		return "", nil
	case era.State == mergeReviewEraLegacy:
		return fmt.Sprintf("LEGACY: advisor: line not checked: %s prescribes no %s label", era.Path, mergeReviewAdvisorSentinel), nil
	}
	return "", mergeReviewRefuse(owner, path+" carries no column-0 'advisor:' line"+era.Why+": write 'advisor: called' when an advisor call returned a result, 'advisor: unavailable' when the tool was absent or every call errored or was rate-limited")
}

// mergeReviewFileEntry is one path a finding's `Files:` line names.
type mergeReviewFileEntry struct {
	Line int
	Path string
}

var (
	mergeReviewClassTop   = regexp.MustCompile(`^##? `)
	mergeReviewClassFinds = regexp.MustCompile(`^## [ \t]*[Ff]indings`)
	mergeReviewClassKinds = regexp.MustCompile(`^(critical|important)`)
	mergeReviewDotDot     = regexp.MustCompile(`(^|/)\.\.(/|$)`)
)

// mergeReviewBareEntry says whether one entry of a `Files:` line is spelled as a path from the repository's root.
func mergeReviewBareEntry(e string) bool {
	return e != "" && !strings.ContainsAny(e, "`:, \t") && !strings.HasPrefix(e, "/") &&
		!strings.HasPrefix(e, "./") && !mergeReviewDotDot.MatchString(e)
}

// mergeReviewClassGate holds the `Class:` and `Files:` lines of the Critical and Important findings to their
// form. classes is the role file's set; with none, neither line is checked. It returns the well-formed paths of
// the `Files:` lines, in file order, for the check that each one is known at the frozen sha.
func mergeReviewClassGate(data []byte, path, owner, role string, classes []string) ([]mergeReviewFileEntry, *mergeReviewRefusal) {
	if len(classes) == 0 {
		return nil, nil
	}
	var (
		entries                        []mergeReviewFileEntry
		fence                          mergeReviewFence
		findings, severe, in           bool
		classCount, filesCount         int
		class, files                   string
		filesLine, filesAgain, lineNow int
	)
	member := func(v string) bool {
		for _, c := range classes {
			if v == c {
				return true
			}
		}
		return false
	}
	refuse := func(line int, format string, a ...any) *mergeReviewRefusal {
		return mergeReviewRefuse(owner, fmt.Sprintf("%s:%d ", path, line)+fmt.Sprintf(format, a...))
	}
	set := strings.Join(classes, " ")
	closeFinding := func() *mergeReviewRefusal {
		defer func() { in, classCount, filesCount, class, files = false, 0, 0, "", "" }()
		switch {
		case !in || filesCount == 0:
			return nil
		case filesCount > 1:
			return refuse(filesAgain, "is a second 'Files:' line in one finding; a CODE or TEST finding carries one, its paths separated by ', '")
		case class != "CODE" && class != "TEST":
			shown := class
			if shown == "" {
				shown = "<none>"
			}
			return refuse(filesLine, "is a 'Files:' line on a Class %s finding; only a CODE or TEST finding names its files", shown)
		case files == "":
			return refuse(filesLine, "'Files:' names no path; write 'Files: <repo-relative path>[, <repo-relative path>...]', or no Files: line at all")
		}
		for _, e := range strings.Split(files, ", ") {
			if !mergeReviewBareEntry(e) {
				return refuse(filesLine, "'Files:' entry '%s' is not a bare repo-relative path (no backtick, ':', ',' or blank inside an entry, no leading '/' or './', no '..'); entries are separated by ', '", strings.Trim(e, "\t"))
			}
			entries = append(entries, mergeReviewFileEntry{Line: filesLine, Path: e})
		}
		return nil
	}
	value := func(rest string) string { return strings.TrimRight(strings.TrimLeft(rest, " \t"), " \t\r") }
	for i, line := range mergeReviewLines(data) {
		lineNow = i + 1
		if fence.Skip(line) {
			continue
		}
		switch {
		case mergeReviewClassTop.MatchString(line):
			if r := closeFinding(); r != nil {
				return nil, r
			}
			findings, severe = mergeReviewClassFinds.MatchString(line), false
		case strings.HasPrefix(line, "### "):
			if r := closeFinding(); r != nil {
				return nil, r
			}
			severe = findings && mergeReviewClassKinds.MatchString(strings.TrimLeft(base.LowerASCII(line[len("### "):]), " \t*"))
		case strings.HasPrefix(line, "#### "):
			if r := closeFinding(); r != nil {
				return nil, r
			}
			in = severe
		case in && strings.HasPrefix(line, "Class:"):
			v := value(line[len("Class:"):])
			if classCount++; classCount > 1 {
				return nil, refuse(lineNow, "is a second 'Class:' line in one finding; a Critical or Important finding carries one, a member of %s (%s's template)", set, role)
			}
			if class = v; !member(v) {
				return nil, refuse(lineNow, "'Class: %s' is not one of %s (%s's template); TEST is code-class, and a finding admitting any code fix is CODE", v, set, role)
			}
		case in && strings.HasPrefix(line, "Files:"):
			if filesCount++; filesCount == 1 {
				filesLine, files = lineNow, value(line[len("Files:"):])
			} else {
				filesAgain = lineNow
			}
		}
	}
	if r := closeFinding(); r != nil {
		return nil, r
	}
	return entries, nil
}

// mergeReviewKnownPaths is the set of paths two listings of git name, one to a line.
func mergeReviewKnownPaths(listings ...[]byte) map[string]bool {
	known := map[string]bool{}
	for _, l := range listings {
		for _, p := range mergeAdvLines(l) {
			known[p] = true
		}
	}
	return known
}

// mergeReviewShort is the first twelve characters of a sha.
func mergeReviewShort(sha string) string { return sha[:min(len(sha), 12)] }

// mergeReviewFilesKnown refuses the first entry that is no path of the set.
func mergeReviewFilesKnown(entries []mergeReviewFileEntry, known map[string]bool, path, owner string, at mergeReviewFrozen) *mergeReviewRefusal {
	for _, e := range entries {
		if !known[e.Path] {
			return mergeReviewRefuse(owner, fmt.Sprintf("%s:%d 'Files:' entry '%s' is neither tracked at the frozen sha %s nor a path the range %s..%s changes; write the full repo-relative path",
				path, e.Line, e.Path, at.Sha, mergeReviewShort(at.Base), mergeReviewShort(at.Sha)))
		}
	}
	return nil
}

// mergeReviewFilesUnknown is the refusal when git could not list the paths a `Files:` line may name.
func mergeReviewFilesUnknown(at mergeReviewFrozen) *mergeReviewRefusal {
	return mergeReviewCannot("lead", fmt.Sprintf("cannot list the files tracked at %s or changed in %s..%s in %s, so no Files: path can be checked",
		at.Sha, at.Base, at.Sha, at.Worktree))
}
