package checks

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// What the trunk audit answers in Values["outcome"].
const (
	closeTrunkPass        = "pass"
	closeTrunkWorklist    = "worklist"
	closeTrunkEmptyRange  = "empty-range"
	closeTrunkFindings    = "findings"
	closeTrunkBadTaxonomy = "bad-taxonomy"
	closeTrunkNotJudged   = "not-judged"
)

// What a commit's own tree says about re-running this program's lines on it.
const (
	closeTrunkTreeJudge   = "judge"   // the Go entry file and no shell file: the lines are re-run
	closeTrunkTreeBoth    = "both"    // both files
	closeTrunkTreeShell   = "shell"   // the shell file only
	closeTrunkTreeNeither = "neither" // neither
)

// closeTrunkEntryFiles and closeTrunkShellFiles are where the two marker files stand, installed tree first.
func closeTrunkEntryFiles() []string {
	return []string{closeTrunkEntry, "core/" + "scripts/go/" + "ai-dlc"}
}

func closeTrunkShellFiles() []string {
	name := "validate-cycle-commits" + closeShell
	return []string{"scripts/" + "ai-dlc/" + name, "core/" + "scripts/" + name}
}

// closeTrunkMarker reads the paths of a commit's tree. shellFile is the shell file found, "" for none.
func closeTrunkMarker(paths []string) (tree, shellFile string) {
	has := map[string]bool{}
	for _, p := range paths {
		has[p] = true
	}
	entry := false
	for _, p := range closeTrunkEntryFiles() {
		entry = entry || has[p]
	}
	for _, p := range closeTrunkShellFiles() {
		if shellFile == "" && has[p] {
			shellFile = p
		}
	}
	switch {
	case entry && shellFile != "":
		return closeTrunkTreeBoth, shellFile
	case entry:
		return closeTrunkTreeJudge, ""
	case shellFile != "":
		return closeTrunkTreeShell, shellFile
	}
	return closeTrunkTreeNeither, ""
}

// closeTrunkBlobs is the paths of the files in a tree listing whose entries end in NUL.
func closeTrunkBlobs(listing string) []string {
	var out []string
	for _, e := range strings.Split(listing, "\x00") {
		head, p, ok := strings.Cut(e, "\t")
		if f := base.FieldsAwk(head); ok && len(f) == 3 && f[1] == "blob" {
			out = append(out, p)
		}
	}
	return out
}

// closeTrunkSplit puts a class's lines in two lists, this program's own and the project's; `none`
// is in neither.
func closeTrunkSplit(lines []string) (ours, theirs []string) {
	for _, l := range lines {
		switch {
		case l == "none":
		case closeTrunkOurs(l):
			ours = append(ours, l)
		default:
			theirs = append(theirs, l)
		}
	}
	return ours, theirs
}

// closeTrunkOwed is the lines to run on a commit whose tree reads as marker, in the order written: every line of
// the project's, and this program's own only where the tree lets them run.
func closeTrunkOwed(lines []string, marker string) []string {
	var out []string
	for _, l := range lines {
		if l != "none" && (marker == closeTrunkTreeJudge || !closeTrunkOurs(l)) {
			out = append(out, l)
		}
	}
	return out
}

// closeTrunkVerbOf finds the verb a line of this program's own names, and its arguments.
func closeTrunkVerbOf(names []string, line string) (name string, args []string, why string) {
	words := base.FieldsAwk(line)[1:]
	for _, n := range names {
		w := base.FieldsAwk(n)
		if len(w) == 0 || len(w) > len(words) || strings.Join(words[:len(w)], " ") != n {
			continue
		}
		if n == CloseTrunkCommitsVerb || n == CloseTrunkAuditVerb {
			return "", nil, "'" + line + "' names the trunk audit itself, which no class can owe"
		}
		return n, words[len(w):], ""
	}
	return "", nil, "'" + line + "' names no verb of this program"
}

// closeTrunkFirstLine is the first line of the first text that holds anything.
func closeTrunkFirstLine(texts ...string) string {
	for _, t := range texts {
		for _, l := range record.CloseTextLines(t) {
			if base.TrimSpaceC(l) != "" {
				return base.ShownName(l)
			}
		}
	}
	return "(it printed nothing)"
}

func closeTrunkFailed(line, said string) string {
	return fmt.Sprintf("'%s' exits non-zero against this commit's own tree, so this change reached the trunk without satisfying its class -- it said: %s", line, said)
}

func closeTrunkAbsent(file string) string {
	return fmt.Sprintf("declared validator '%s' does not exist in this commit's own tree, so the class's obligation could not be re-run against it. Either the validator postdates this commit -- move the genesis forward past it -- or this commit is what removed it", file)
}

// closeTrunkFile is the path a line's first word names, "" when it is looked up as a command.
func closeTrunkFile(line string) string {
	if f := base.FieldsAwk(line); len(f) > 0 && strings.Contains(f[0], "/") {
		return f[0]
	}
	return ""
}

const (
	closeTrunkClean   = "CLEAN"
	closeTrunkFail    = "FAIL"
	closeTrunkUnjudge = "NOT-JUDGED"
)

// closeTrunkJudge is one commit's verdict: a reason is a failure whichever line gave it; with none, a commit
// whose class has lines of this program's own that its tree does not let run is not judged.
func closeTrunkJudge(whys []string, ours bool, tree string) string {
	switch {
	case len(whys) > 0:
		return closeTrunkFail
	case ours && tree != closeTrunkTreeJudge:
		return closeTrunkUnjudge
	}
	return closeTrunkClean
}

// closeTrunkTally is what a walk has found so far.
type closeTrunkTally struct {
	Of, Clean, Findings  int
	Both, Shell, Neither int
	Judged               int // commits a line of this program's own was run on
	Kept, FailedSha      string
	Passed               string // the last commit walked past; "" before the first
}

// add counts one commit; stop is true when the walk ends there.
func (t *closeTrunkTally) add(sha, verdict string, ours bool, tree, shellFile string) (stop bool) {
	if ours && tree == closeTrunkTreeJudge {
		t.Judged++
	}
	if ours && tree == closeTrunkTreeBoth {
		t.Kept = shellFile
	}
	switch verdict {
	case closeTrunkClean:
		t.Clean++
	case closeTrunkUnjudge:
		switch tree {
		case closeTrunkTreeBoth:
			t.Both++
		case closeTrunkTreeShell:
			t.Shell++
		default:
			t.Neither++
		}
	default:
		t.Findings++
		t.FailedSha = sha
		return true
	}
	t.Passed = sha
	return false
}

func (t closeTrunkTally) unjudged() int { return t.Both + t.Shell + t.Neither }

func (t closeTrunkTally) outcome() string {
	switch {
	case t.Findings > 0:
		return closeTrunkFindings
	case t.Of == 0:
		return closeTrunkEmptyRange
	case t.unjudged() > 0 && t.Judged == 0:
		return closeTrunkNotJudged
	}
	return closeTrunkPass
}

func (t closeTrunkTally) exit() int {
	if t.Findings > 0 {
		return 1
	}
	return 0
}

func (t closeTrunkTally) values() map[string]string {
	v := map[string]string{
		"outcome":          t.outcome(),
		"unjudged":         strconv.Itoa(t.unjudged()),
		"unjudged_both":    strconv.Itoa(t.Both),
		"unjudged_shell":   strconv.Itoa(t.Shell),
		"unjudged_neither": strconv.Itoa(t.Neither),
		"judged":           strconv.Itoa(t.Judged),
	}
	if t.Kept != "" {
		v["kept_file"] = t.Kept
	}
	if t.FailedSha != "" {
		v["failed_sha"] = t.FailedSha
	}
	return v
}

// mark is the commit to record as audited up to, "" to leave the record as it is: the last commit walked
// past, which stands before the failing one.
func (t closeTrunkTally) mark() string { return t.Passed }

// summary is the walk's last line. audited does not count the commits that were not judged.
func (t closeTrunkTally) summary(classes int, genesis string) string {
	at := t.Passed
	if at == "" {
		at = genesis
	}
	return fmt.Sprintf("AUDIT-TRUNK: audited=%d of=%d clean=%d findings=%d not-judged=%d classes=%d watermark=%s",
		t.Clean+t.Findings, t.Of, t.Clean, t.Findings, t.unjudged(), classes, at)
}

// closeTrunkCommitLine is what is printed about one commit. A class, a reason or a file name that would not print
// on one line is quoted, so the line still opens with its verdict.
func closeTrunkCommitLine(sha, class, verdict string, whys []string, tree, shellFile string) string {
	class, shellFile = base.ShownName(class), base.ShownName(shellFile)
	shown := make([]string, len(whys))
	for i, why := range whys {
		shown[i] = base.ShownName(why)
	}
	switch verdict {
	case closeTrunkClean:
		return fmt.Sprintf("  CLEAN   %s (%s)", sha, class)
	case closeTrunkUnjudge:
		why := "its tree holds neither this program nor " + "the shell file it replaces"
		switch tree {
		case closeTrunkTreeBoth:
			why = "its tree still holds " + shellFile + " beside this program"
		case closeTrunkTreeShell:
			why = "its tree holds " + shellFile + " and not this program"
		}
		return fmt.Sprintf("  NOT-JUDGED %s (%s): this program's own lines were not re-run: %s", sha, class, why)
	}
	return fmt.Sprintf("  FAIL    %s (%s): %s;", sha, class, strings.Join(shown, "; "))
}

// closeTrunkIsSha says whether s is one whole commit id.
func closeTrunkIsSha(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for i := 0; i < len(s); i++ {
		if (s[i] < '0' || s[i] > '9') && (s[i] < 'a' || s[i] > 'f') {
			return false
		}
	}
	return true
}

// closeTrunkShas is a list of commit ids, one a line; ok is false when a line is anything else.
func closeTrunkShas(out string) (shas []string, ok bool) {
	shas = record.CloseTextLines(out)
	for _, s := range shas {
		if !closeTrunkIsSha(s) {
			return nil, false
		}
	}
	return shas, true
}

// closeTrunkGenesis is the commit name a walk starts after: the argument, else the watermark's.
func closeTrunkGenesis(args []string, mark record.CloseWatermark) string {
	if len(args) == 1 {
		return args[0]
	}
	return mark.Ref
}

// closeTrunkArgsOK: one argument at most, which is no option and not empty.
func closeTrunkArgsOK(args []string) bool {
	return len(args) == 0 || len(args) == 1 && args[0] != "" && args[0][0] != '-'
}

// closeTrunkTemp opens the name of an audit's temporary directory.
const closeTrunkTemp = "ai-dlc-" + "audit."

// closeTrunkTempOK says whether path is one whole path whose last name is an audit's temporary directory's:
// only such a path is ever taken away.
func closeTrunkTempOK(path string) bool {
	at := strings.LastIndexByte(path, '/')
	return strings.HasPrefix(path, "/") && strings.IndexByte(path, '\n') < 0 &&
		strings.HasPrefix(path[at+1:], closeTrunkTemp) && len(path) > at+1+len(closeTrunkTemp)
}

// closeTrunkAbove is dir and every directory above it.
func closeTrunkAbove(dir string) []string {
	out := []string{dir}
	for i := len(dir) - 1; i > 0; i-- {
		if dir[i] == '/' {
			out = append(out, dir[:i])
		}
	}
	return append(out, "/")
}

// closeTrunkKeepOut is the directories no temporary directory may stand in: the project, git's directory,
// and the main checkout that directory belongs to.
func closeTrunkKeepOut(root, common string) []string {
	out := []string{root, common}
	if main := strings.TrimSuffix(common, "/.git"); main != common && main != "" {
		out = append(out, main)
	}
	return out
}
