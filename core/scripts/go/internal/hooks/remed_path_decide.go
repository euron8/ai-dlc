package hooks

import (
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/record"
)

// The names the path tests are built from. A test is made on text: a payload spells a path from any root.
const (
	remedState    = record.OutputName + "/"
	remedPlanning = "planning-artifacts/"
	remedGateDir  = "gate-adjudication/"
	remedDocs     = "docs/"
	remedEsc      = remedDocs + "escalations/"
	remedPending  = remedEsc + "pending" + ".md"
)

// remedUnder says whether a path lies under a directory named dir ("a/b/"), at its start or after any slash.
func remedUnder(p, dir string) bool {
	return strings.HasPrefix(p, dir) || strings.Contains(p, "/"+dir)
}

// remedIs says whether a path names the file f ("a/b"), whole or after any slash.
func remedIs(p, f string) bool { return p == f || strings.HasSuffix(p, "/"+f) }

// remedPermitted says whether the lead may edit the path itself while a gate fails.
func remedPermitted(p string) bool {
	for _, f := range []string{"pipeline-snapshot", "pipeline-snapshot-history", "validation-cycle-log", "pipeline-continuation-log"} {
		if remedIs(p, f+".md") {
			return true
		}
	}
	return remedIs(p, "sprint-status.yaml") || remedUnder(p, remedEsc) ||
		remedResolution(p) || remedUnder(p, remedState+"ai-dlc-update/")
}

// remedResolution says whether a path is a resolution record: *-resolution-p*.md.
func remedResolution(p string) bool {
	rest, ok := strings.CutSuffix(p, ".md")
	return ok && strings.Contains(rest, "-resolution-p")
}

// remedGuarded says whether a path is in what a failing gate holds: the artifacts, the documents, and the
// records a verdict is bound and lifted by.
func remedGuarded(p string) bool {
	for _, d := range []string{remedState + remedPlanning, remedState + "implementation-artifacts/", remedState + remedGateDir, remedDocs} {
		if remedUnder(p, d) {
			return true
		}
	}
	return remedIs(p, remedState+"spawn-ledger.jsonl") || remedIs(p, remedState+"subagent-context.jsonl")
}

// remedForm is one absolute path with no link in it: Asked spells its names as they were asked for, Held as their
// directories hold them. Both have the same number of names.
type remedForm struct{ Asked, Held string }

// under is the form with names after it: rest is "" or opens with a slash.
func (f remedForm) under(rest string) remedForm {
	if rest == "" {
		return f
	}
	return remedForm{Asked: strings.TrimSuffix(f.Asked, "/") + rest, Held: strings.TrimSuffix(f.Held, "/") + rest}
}

// within is the path inside a directory, its names as they were asked for; ok is false outside it.
func (f remedForm) within(dir string) (rel string, ok bool) {
	return remedTail(f.Asked, f.Held, dir)
}

// remedPlace is one edit's path in every form it is judged by. Raw is the payload's text and Lex that text
// with "." and ".." cut out. Named is the file the path names, the directories above it resolved and a link in its
// own place left as it is. Leads is where the system would write, no link left.
type remedPlace struct {
	Raw, Lex     string
	Named, Leads []remedForm
}

// remedHolds says whether a failing gate holds the edit. A form under a guarded root holds it, whichever form
// it is; the edit goes free only when the path as asked is permitted and leads to no guarded file that is not.
// root is the project's as the World gives it and heldRoot as its directory holds it; a form inside it is judged
// from there on.
func remedHolds(p remedPlace, root, heldRoot string) bool {
	lex := p.Lex
	if rest, ok := strings.CutPrefix(lex, strings.TrimSuffix(root, "/")+"/"); ok {
		lex = rest
	}
	asked, held := []string{lex}, []string{}
	for _, f := range p.Leads {
		a, h := f.Asked, f.Held
		if rel, ok := f.within(heldRoot); ok {
			a, h = rel, strings.TrimPrefix(h, strings.TrimSuffix(heldRoot, "/")+"/")
		}
		asked, held = append(asked, a), append(held, h)
	}
	guarded := remedGuarded(p.Raw)
	permitted := remedPermitted(p.Raw)
	for _, a := range asked {
		g := remedGuarded(a)
		guarded = guarded || g
		permitted = permitted && (!g || remedPermitted(a))
	}
	for _, h := range held {
		guarded = guarded || remedGuarded(h)
	}
	return guarded && !permitted
}

// remedPendingNamed says whether any form of the path names the escalation record.
func remedPendingNamed(p remedPlace) bool {
	named := remedIs(p.Lex, remedPending)
	for _, f := range p.Leads {
		named = named || remedIs(f.Asked, remedPending) || remedIs(f.Held, remedPending)
	}
	return named
}

// remedCollapse cuts ".", ".." and empty names out of an absolute path as text. The system does not take ".."
// that way after a link; a caller judges both.
func remedCollapse(p string) string {
	var out []string
	for _, seg := range strings.Split(p, "/") {
		switch seg {
		case "", ".":
		case "..":
			if len(out) > 0 {
				out = out[:len(out)-1]
			}
		default:
			out = append(out, seg)
		}
	}
	return "/" + strings.Join(out, "/")
}

// remedTail is the last names of asked, as many as held has after root: the path inside the tree, its names
// spelled as asked. ok is false when held is not inside root.
func remedTail(asked, held, root string) (rel string, ok bool) {
	in, ok := strings.CutPrefix(held, strings.TrimSuffix(root, "/")+"/")
	if !ok || in == "" {
		return "", false
	}
	names := strings.Split(asked, "/")
	n := strings.Count(in, "/") + 1
	if n > len(names) {
		return in, true
	}
	return strings.Join(names[len(names)-n:], "/"), true
}

// remedOwnTree says whether a tree-relative path is under one of the pipeline's own directories, for which no
// other tree need be looked for.
func remedOwnTree(rel string) bool {
	return strings.HasPrefix(rel, remedState) || strings.HasPrefix(rel, remedDocs)
}

// remedMayBeProduct says whether a tree-relative path may be product code: not the pipeline's own directories,
// not a dotfile or an agent instruction file at the root of the tree.
func remedMayBeProduct(rel string) bool {
	if rel == "" || remedOwnTree(rel) || strings.HasPrefix(rel, ".claude/") {
		return false
	}
	if strings.Contains(rel, "/") {
		return true
	}
	return rel[0] != '.' && rel != "CLAUDE.md" && rel != "CLAUDE.local.md" && rel != "AGENTS.md"
}

// remedInRoots says whether a tree-relative path is one of the roots or under one.
func remedInRoots(rel string, roots []string) bool {
	for _, r := range roots {
		r = strings.TrimSuffix(r, "/")
		if r != "" && (rel == r || strings.HasPrefix(rel, r+"/")) {
			return true
		}
	}
	return false
}

// remedLongest is the longest of the trees that holds the path.
func remedLongest(held string, trees []string) string {
	best := ""
	for _, t := range trees {
		if t != "/" && len(t) > len(best) && strings.HasPrefix(held, t+"/") {
			best = t
		}
	}
	return best
}

// remedWorktrees is the directories `git worktree list --porcelain` names; the first seen of them stand before any
// other line that is not UTF-8 text.
func remedWorktrees(out string) (dirs []string, seen int) {
	sound := true
	for _, l := range strings.Split(out, "\n") {
		d, ok := strings.CutPrefix(l, "worktree ")
		sound = sound && (ok || utf8.ValidString(l))
		if ok && d != "" {
			dirs = append(dirs, d)
			if sound {
				seen++
			}
		}
	}
	return dirs, seen
}

// remedConflict says whether a file's bytes hold the opening line of a merge conflict. A line whose label opens with a
// byte that is no character is not one: readers disagree on it, and it would free the edit.
func remedConflict(data []byte) bool {
	for _, l := range strings.Split(string(data), "\n") {
		if label, ok := strings.CutPrefix(l, "<<<<<<< "); ok {
			if r, n := utf8.DecodeRuneInString(label); r != utf8.RuneError || n != 1 {
				return true
			}
		}
	}
	return false
}
