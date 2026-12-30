package checks

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// heldLead is the three values of a lead record that decide whether a content hold's branch is met; "" for a
// key the record does not carry.
type heldLead struct{ Dispatch, Worktree, Deliverable string }

// heldDeliverable is the deliverable's path below the recorded worktree. why is set when the record gives none.
func heldDeliverable(path string, r heldLead) (rel, why string) {
	if r.Deliverable == "" {
		return "", fmt.Sprintf("the dispatch record %s carries no deliverable: line; %s", base.ShownName(path), HeldRemedy)
	}
	if r.Worktree != "" {
		rel, _ = strings.CutPrefix(r.Deliverable, r.Worktree+"/")
		if rel == r.Deliverable || !heldPlainRel(rel) {
			rel = ""
		}
	}
	if rel == "" {
		wt := r.Worktree
		if wt == "" {
			wt = "none"
		}
		return "", fmt.Sprintf("the dispatch record %s deliverable: line (%s) is not below its worktree: line (%s); %s", base.ShownName(path), base.ShownName(r.Deliverable), base.ShownName(wt), HeldRemedy)
	}
	return rel, ""
}

// heldPlainRel says whether a path names one place below a directory, as text: no empty part, no `.`, no `..`.
func heldPlainRel(rel string) bool {
	if !utf8.ValidString(rel) || strings.ContainsAny(rel, "\x00\r") {
		return false
	}
	for _, part := range strings.Split(rel, "/") {
		if part == "" || part == "." || part == ".." {
			return false
		}
	}
	return true
}

var heldCommitRE = regexp.MustCompile(`^[0-9a-f]{7,64}$`)

// heldObject is what git says one name is.
type heldObject struct {
	There bool
	ID    string
	Type  string
	Empty bool
}

var heldObjectRE = regexp.MustCompile(`^([0-9a-f]{40,64}) ([a-z]+) ([0-9]+)$`)

// heldObjectOf reads git's answer to one name. An answer of another shape is an error.
func heldObjectOf(name, answer string) (heldObject, error) {
	line := strings.TrimSuffix(answer, "\n")
	if line == name+" missing" || line == name+" ambiguous" {
		return heldObject{}, nil
	}
	m := heldObjectRE.FindStringSubmatch(line)
	if m == nil {
		return heldObject{}, fmt.Errorf("git answered %q for %s", line, name)
	}
	return heldObject{There: true, ID: m[1], Type: m[2], Empty: strings.Trim(m[3], "0") == ""}, nil
}

// heldWorktree is one worktree with a branch checked out.
type heldWorktree struct{ Path, Branch string }

// heldWorktrees reads git's NUL-separated worktree list.
func heldWorktrees(list string) ([]heldWorktree, error) {
	var out []heldWorktree
	path := ""
	for _, l := range strings.Split(list, "\x00") {
		if p, is := strings.CutPrefix(l, "worktree "); is {
			path = p
		} else if b, is := strings.CutPrefix(l, "branch refs/heads/"); is {
			if path == "" {
				return nil, errors.New("git's worktree list names a branch with no worktree")
			}
			out = append(out, heldWorktree{Path: path, Branch: b})
		}
	}
	return out, nil
}

// heldOn is the worktrees that have a branch checked out. The name is compared without letter case: a worktree
// keeps a branch's name as it was asked for, and one more worktree looked at can only hold the story back.
func heldOn(all []heldWorktree, branch string) []string {
	var out []string
	for _, wt := range all {
		if base.EqualFoldASCII(wt.Branch, branch) {
			out = append(out, wt.Path)
		}
	}
	return out
}

func heldNotCommitted(rel string, worktree bool) string {
	why := "the predecessor's report " + base.ShownName(rel) + " is not committed at the branch tip (absent or empty there): wait for the predecessor dev's own commit; commit it yourself only when that dev has reported done and named the report as left uncommitted"
	if !worktree {
		why += "; no worktree is present for the branch: restore the report, or decide MET by hand"
	}
	return why
}
