package base

import (
	"path"
	"strconv"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

const (
	auditStamp      = ".claude/.ai-dlc-version"
	auditOverrides  = ".claude/skills/ai-dlc/overrides"
	auditExtensions = ".claude/skills/ai-dlc/extensions"
	auditReconcile  = "chore(ai-dlc-update):" // how the update's own commits begin
)

// auditManifests is the installed half of coreManifests: only a layered project is audited.
var auditManifests = []string{coreManifests[0], coreManifests[2]}

var auditShaForm = regexp.MustCompile(`^[0-9a-f]{40,64}$`)

// auditSha reads the one commit id a resolved ref gives; ok is false for anything else.
func auditSha(out string) (sha string, ok bool) {
	sha = strings.TrimSuffix(out, "\n")
	return sha, auditShaForm.MatchString(sha)
}

// auditEntry is what a commit holds at a path. The zero value is nothing.
type auditEntry struct{ Mode, Type, ID string }

var auditEntryForm = regexp.MustCompile(`^([0-7]{6}) (blob|tree|commit) ([0-9a-f]{40,64})$`)

// auditTree reads a NUL-ended tree listing and keeps the wanted paths. ok is false when any part of it does
// not parse: a path that could not be read back must never look absent.
func auditTree(listing string, want []string) (held map[string]auditEntry, ok bool) {
	wanted := map[string]bool{}
	for _, p := range want {
		wanted[p] = true
	}
	held = map[string]auditEntry{}
	if listing == "" {
		return held, true
	}
	body, ended := strings.CutSuffix(listing, "\x00")
	if !ended {
		return nil, false
	}
	for _, rec := range strings.Split(body, "\x00") {
		meta, p, tab := strings.Cut(rec, "\t")
		m := auditEntryForm.FindStringSubmatch(meta)
		if !tab || p == "" || m == nil {
			return nil, false
		}
		if wanted[p] {
			held[p] = auditEntry{Mode: m[1], Type: m[2], ID: m[3]}
		}
	}
	return held, true
}

// auditDormant says why the tree at the base is not a layered project, or "" when it is one.
func auditDormant(base map[string]auditEntry) string {
	if base[auditStamp].ID == "" {
		return "no " + auditStamp
	}
	for _, d := range []string{auditOverrides, auditExtensions} {
		if base[d].Type != "tree" {
			return "no directory " + d
		}
	}
	return ""
}

// auditHasManifest says whether the base holds a manifest at all, readable or not. Only when it holds none
// may the working tree's answer: that one could have been written by the range under audit.
func auditHasManifest(base map[string]auditEntry) bool {
	for _, m := range auditManifests {
		if base[m].ID != "" {
			return true
		}
	}
	return false
}

// auditClassify splits the changed paths. touched are the core ones, once each; quoted are the lines git
// still quoted whose real path is core, or cannot be worked out: no later step can look one of those up.
func auditClassify(changed string, globs []string) (touched, quoted []string) {
	seen := map[string]bool{}
	for _, line := range strings.Split(changed, "\n") {
		if line == "" || seen[line] {
			continue
		}
		seen[line] = true
		if strings.HasPrefix(line, `"`) {
			real, err := strconv.Unquote(line)
			if _, core := IsCore(globs, real); core || err != nil {
				quoted = append(quoted, line)
			}
			continue
		}
		if _, core := IsCore(globs, line); core {
			touched = append(touched, line)
		}
	}
	return touched, quoted
}

// auditCommit is one commit of a walk and the paths listed under it.
type auditCommit struct {
	ID, Subject string
	Paths       []string
}

// auditWalk reads a log whose commit lines are \x01, the id, a space and the subject, each followed by the
// commit's paths. No path line starts with \x01: git quotes a name that holds a control byte.
func auditWalk(out string) (commits []auditCommit, ok bool) {
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		if head, is := strings.CutPrefix(line, "\x01"); is {
			id, subject, _ := strings.Cut(head, " ")
			if !auditShaForm.MatchString(id) {
				return nil, false
			}
			commits = append(commits, auditCommit{ID: id, Subject: subject})
			continue
		}
		if len(commits) == 0 {
			return nil, false
		}
		last := &commits[len(commits)-1]
		last.Paths = append(last.Paths, line)
	}
	return commits, true
}

// auditIsReconcile: the update's own commit, the one author who may edit core in place.
func auditIsReconcile(subject string) bool { return strings.HasPrefix(subject, auditReconcile) }

// auditOffender is one core path touched by one commit that is not a reconcile.
type auditOffender struct{ Commit, Path, Subject string }

// auditUnlisted stands where a commit's subject would, for a touched core path that no commit of the range
// lists: a merge took the path's content from a side whose own commits are outside the range.
const auditUnlisted = "(no commit of the range lists this path: a merge took it from outside the range)"

// auditOffenders pairs the touched core paths with the commits that touched them, in the order of touched
// and then of the walk, each pair once. A touched path that NO commit of the walk lists, reconcile or not,
// is paired with head: its content there is judged like any other edit, so a merge cannot put an old
// file back unseen.
func auditOffenders(commits []auditCommit, touched []string, head string) []auditOffender {
	var out []auditOffender
	seen := map[auditOffender]bool{}
	for _, p := range touched {
		listed := false
		for _, c := range commits {
			for _, q := range c.Paths {
				listed = listed || q == p
			}
			if auditIsReconcile(c.Subject) {
				continue
			}
			for _, q := range c.Paths {
				o := auditOffender{Commit: c.ID, Path: p, Subject: c.Subject}
				if q == p && !seen[o] {
					seen[o] = true
					out = append(out, o)
				}
			}
		}
		if !listed {
			out = append(out, auditOffender{Commit: head, Path: p, Subject: auditUnlisted})
		}
	}
	return out
}

// auditReconciles is the reconcile commits among all that are not in the range: one inside it must not
// vouch for the range it sits in.
func auditReconciles(all, inRange []auditCommit) []string {
	in := map[string]bool{}
	for _, c := range inRange {
		in[c.ID] = true
	}
	var out []string
	for _, c := range all {
		if auditIsReconcile(c.Subject) && !in[c.ID] {
			out = append(out, c.ID)
		}
	}
	return out
}

// auditCommitsOf is the distinct commits of the offenders, in order.
func auditCommitsOf(offenders []auditOffender) []string {
	return auditDistinct(offenders, func(o auditOffender) string { return o.Commit })
}

// auditPathsOf is the distinct paths of the offenders, in order.
func auditPathsOf(offenders []auditOffender) []string {
	return auditDistinct(offenders, func(o auditOffender) string { return o.Path })
}

func auditDistinct(offenders []auditOffender, key func(auditOffender) string) []string {
	var out []string
	seen := map[string]bool{}
	for _, o := range offenders {
		if k := key(o); !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// auditHeld is what one commit holds at the wanted paths. OK is false when its listing failed or did not
// parse.
type auditHeld struct {
	At map[string]auditEntry
	OK bool
}

// auditEligible: a reconcile may vouch for a commit only when both carry the same installed stamp.
// Otherwise an old release's file put back under the current stamp would pass.
func auditEligible(commit, reconcile auditHeld) bool {
	s := commit.At[auditStamp]
	return commit.OK && reconcile.OK && s.Type == "blob" && s == reconcile.At[auditStamp]
}

// auditSameStamp keeps the reconciles that are eligible for at least one of the commits, in order.
func auditSameStamp(commits, reconciles map[string]auditHeld, order []string) []string {
	var out []string
	for _, r := range order {
		for _, c := range commits {
			if auditEligible(c, reconciles[r]) {
				out = append(out, r)
				break
			}
		}
	}
	return out
}

// auditAcquit is one offender whose content is exactly a reconcile's.
type auditAcquit struct {
	Offender  auditOffender
	Reconcile string
}

// auditContent drops every offender whose commit holds, at the path, the same mode and content as an
// eligible reconcile, or nothing where the reconcile holds nothing. unvouched is the commits that carry a
// stamp and have no eligible reconcile at all.
func auditContent(offenders []auditOffender, commits, reconciles map[string]auditHeld, order []string) (left []auditOffender, acquitted []auditAcquit, unvouched []string) {
	eligible := map[string][]string{}
	for _, c := range auditCommitsOf(offenders) {
		for _, r := range order {
			if auditEligible(commits[c], reconciles[r]) {
				eligible[c] = append(eligible[c], r)
			}
		}
		if len(eligible[c]) == 0 && commits[c].OK && commits[c].At[auditStamp].ID != "" {
			unvouched = append(unvouched, c)
		}
	}
	for _, o := range offenders {
		by := ""
		for _, r := range eligible[o.Commit] {
			if commits[o.Commit].At[o.Path] == reconciles[r].At[o.Path] {
				by = r
				break
			}
		}
		if by == "" {
			left = append(left, o)
		} else {
			acquitted = append(acquitted, auditAcquit{Offender: o, Reconcile: by})
		}
	}
	return left, acquitted, unvouched
}

// auditChainNames are the files that decide whether a citation or a timed decision is genuine.
var auditChainNames = map[string]bool{
	"timed-decision.sh":                 true,
	"validate-steering-budget.sh":       true,
	"validate-escalation-resolution.sh": true,
	"core-paths.sh":                     true,
}

// auditChainDirs hold the hooks and the Go tree, where the same decisions are made.
var auditChainDirs = []string{"core/hooks/", ".claude/hooks/", "scripts/ai-dlc/go/", "core/scripts/go/"}

// auditInChain: a path in the verifying chain is cleared only by the operator's own citation, never by a
// timed decision.
func auditInChain(p string) bool {
	if auditChainNames[path.Base(p)] {
		return true
	}
	for _, d := range auditChainDirs {
		if strings.HasPrefix(p, d) {
			return true
		}
	}
	return false
}

// auditAnswer is what a called verb said to a yes-or-no question.
type auditAnswer int

const (
	auditUnknown auditAnswer = iota // it could not say
	auditYes
	auditNo
)

// auditReply reads a called verb's result. A SKIP judged nothing, so it is no yes.
func auditReply(exit int, status string) auditAnswer {
	switch {
	case exit == 0 && status == "":
		return auditYes
	case exit == 1:
		return auditNo
	}
	return auditUnknown
}

// auditFacts is what the last decision is made on.
type auditFacts struct {
	Offenders int         // left after the content comparison
	Citation  auditAnswer // is there an accepted operator citation
	Cleared   int         // offending paths a timed decision names
	Left      int         // offending paths none does, the verifying chain included
	Unasked   bool        // a timed-decision question got no answer
}

// auditVerdict is the audit's answer.
type auditVerdict int

const (
	auditCannotSay auditVerdict = iota // exit 2
	auditPassContent
	auditPassCited
	auditPassTimed
	auditFail
)

// auditDecide makes the last decision. Only a yes, or a timed decision for every path, passes an offender.
func auditDecide(f auditFacts) auditVerdict {
	switch {
	case f.Offenders == 0:
		return auditPassContent
	case f.Citation == auditYes:
		return auditPassCited
	case f.Citation != auditNo || f.Unasked:
		return auditCannotSay
	case f.Cleared > 0 && f.Left == 0:
		return auditPassTimed
	}
	return auditFail
}
