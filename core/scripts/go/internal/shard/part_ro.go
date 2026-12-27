package shard

import (
	"strings"

	"ai-dlc/internal/base"
)

// The git half of the record-only library: a story path, and what a range or a base says about it. An answer that
// could not be decided is PartRoUnevaluable with its reason; a caller refuses on it and never takes it for a no.
// repo is the directory git is asked in ("" and "." are where the caller stands).

// partRoGit runs git with the history read as committed: a replace ref or a graft would rewrite what a base holds.
// ok is false when git could not run or answered non-zero. The output loses its final line breaks and any NUL.
func partRoGit(w base.World, repo string, args ...string) (out string, ok bool) {
	o := base.GitWorld(w).Run(base.Cmd{
		Argv: append([]string{"git", "-C", repo}, args...),
		Env:  []string{"LC_ALL=C", "GIT_NO_REPLACE_OBJECTS=1", "GIT_GRAFT_FILE=/dev/null/ai-dlc-no-grafts"},
	})
	return strings.TrimRight(strings.ReplaceAll(string(o.Stdout), "\x00", ""), "\n"), o.Err == nil && o.Exit == 0
}

func partRoCommit(w base.World, repo, ref string) bool {
	_, ok := partRoGit(w, repo, "rev-parse", "--verify", "--quiet", ref+"^{commit}")
	return ok
}

// partRoKind is the type of the object at a path of a ref, "" when there is none. git answers a missing path and
// a failure alike when it is asked for the object, so the tree is asked: only a listing that ran and is empty
// says that there is none. With ok false git gave no answer.
func partRoKind(w base.World, repo, ref, path string) (kind string, ok bool) {
	if kind, ok = partRoGit(w, repo, "cat-file", "-t", ref+":"+path); ok {
		return kind, kind != ""
	}
	listed, ok := partRoGit(w, repo, "--literal-pathspecs", "ls-tree", "--full-tree", "-z", ref, "--", path)
	return "", ok && listed == ""
}

func partRoNoKind(path, ref, repo string) PartRo {
	return partRoCannot("git cannot say whether " + ref + " holds " + path + " in " + repo)
}

// PartStoryRel is a story path relative to the repository's top (Text, with PartRoYes). A relative path is only
// normalised; an absolute one is resolved through every link and must lie inside the repository. Each question of this
// file asks this one, so here a caller's GIT_DIR of another repository is no answer.
func PartStoryRel(w base.World, repo, story string) PartRo {
	if _, err := base.OwnGitWorld(w, repo); err != nil {
		return partRoCannot(err.Error())
	}
	path, plain := partRoPlainPath(story)
	if !strings.HasPrefix(path, "/") {
		if !plain {
			return partRoCannot("story path is not a plain relative path: " + story)
		}
		return PartRo{PartRoYes, path}
	}
	name := partRoBaseName(path)
	if name == "" || name == "." || name == ".." {
		return partRoCannot("story path has no file name: " + story)
	}
	top, _ := partRoGit(w, repo, "rev-parse", "--show-toplevel")
	top, topHeld, ok := partRoDirectory(w, top)
	if !ok {
		return partRoCannot("repository top does not resolve: " + partRoRepo(repo))
	}
	dir, held, ok := partRoDirectory(w, strings.TrimSuffix(path, name))
	if !ok {
		return partRoCannot("story directory does not resolve: " + story)
	}
	if !topHeld || !held { // git knows a path by its stored names alone: under another name it is no path of the repository
		return partRoCannot("story path is outside the repository: " + story)
	}
	if dir == top {
		return PartRo{PartRoYes, name}
	}
	if under, ok := strings.CutPrefix(dir, top+"/"); ok {
		return PartRo{PartRoYes, under + "/" + name}
	}
	return partRoCannot("story path is outside the repository: " + story)
}

func partRoRepo(repo string) string {
	if repo == "" {
		return "."
	}
	return repo
}

// partRoDirectory is an existing directory's path with no link in it. held says that every name of it was asked
// for by its stored name.
func partRoDirectory(w base.World, dir string) (physical string, held, ok bool) {
	if dir == "" {
		return "", false, false
	}
	physical, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, dir)
	if err != nil {
		return "", false, false
	}
	st, err := w.FS.Stat(physical)
	return physical, held, err == nil && st.IsDir
}

// PartRecordPaths says whether every path that differs between two commits is a record path.
func PartRecordPaths(w base.World, repo, story, from, frozen string) PartRo {
	repo = partRoRepo(repo)
	rel := PartStoryRel(w, repo, story)
	if rel.Answer != PartRoYes {
		return rel
	}
	if !partRoCommit(w, repo, from) {
		return partRoCannot("base does not resolve: " + from)
	}
	if !partRoCommit(w, repo, frozen) {
		return partRoCannot("frozen does not resolve: " + frozen)
	}
	raw, ok := partRoGit(w, repo, "diff", "--raw", "--no-renames", from, frozen)
	if !ok {
		return partRoCannot("git diff " + from + " " + frozen + " failed in " + repo)
	}
	return partRoChanged(raw, rel.Text)
}

// PartStoryBase says whether a base is one a story's first gate could have used: the story is absent there and
// always was, or has never been in review. With frozen "" a path that is no file at the base is not told apart
// from a story created later; the exemption passes frozen, where such a story must be a file. Text is empty with
// PartRoYes.
func PartStoryBase(w base.World, repo, story, from, frozen string) PartRo {
	repo = partRoRepo(repo)
	if !partRoCommit(w, repo, from) {
		return partRoCannot("base does not resolve: " + from)
	}
	rel := PartStoryRel(w, repo, story)
	if rel.Answer != PartRoYes {
		return rel
	}
	path := rel.Text
	pathspec := ":(top,literal)" + path
	kind, ok := partRoKind(w, repo, from, path)
	if !ok {
		return partRoNoKind(path, from, repo)
	}
	present := kind != ""
	switch {
	case frozen == "" || kind == "blob":
	case kind == "":
		if later, ok := partRoKind(w, repo, frozen, path); !ok || later != "blob" {
			return partRoCannot("story is not a file at " + from + " or " + frozen + ": " + story)
		}
	default:
		return partRoCannot("story is not a file at " + from + ": " + story)
	}
	if !present {
		// Absent at the base is a new story only when no ancestor held the path, and a shallow repository
		// cannot show that. --full-history: the default walk skips the side of a merge that deleted it.
		shallow, ok := partRoGit(w, repo, "rev-parse", "--is-shallow-repository")
		if !ok {
			return partRoCannot("cannot tell whether " + repo + " is a shallow repository")
		}
		if shallow != "false" {
			return partRoCannot(repo + " is a shallow repository, so the story's history before " + from + " is not all present")
		}
		held, ok := partRoGit(w, repo, "rev-list", "-1", "--full-history", from, "--", pathspec)
		if !ok {
			return partRoCannot("git rev-list over " + path + "'s history before " + from + " failed in " + repo)
		}
		if held != "" {
			return PartRo{PartRoNo, "the story " + path + " existed before " + from + " and is absent at it (deleted, then re-added)"}
		}
		return PartRo{Answer: PartRoYes}
	}
	text, ok := partRoGit(w, repo, "show", from+":"+path)
	if !ok {
		return partRoCannot("git show of " + path + " at " + from + " failed in " + repo)
	}
	if refusal, ok := partRoBaseText(text, from); !ok {
		return PartRo{PartRoNo, refusal}
	}
	reviewed, ok := partRoGit(w, repo, "log", "--full-history", "--format=%H", "-G",
		"^status:[[:space:]]*(review|done)([[:space:]]|$)", from, "--", pathspec)
	if !ok {
		return partRoCannot("git log over " + path + "'s status history before " + from + " failed in " + repo)
	}
	if reviewed != "" {
		return PartRo{PartRoNo, "the story at " + from + " has already been status: review or done"}
	}
	return PartRo{Answer: PartRoYes}
}

// PartWaiver says whether a value claims a canonical-run waiver the story carries at ref. ref is the caller's
// base, never the frozen commit: an entry written inside the range is the judged party's own.
func PartWaiver(w base.World, repo, story, ref, value string) PartRo {
	repo = partRoRepo(repo)
	rel := PartStoryRel(w, repo, story)
	if rel.Answer != PartRoYes {
		return rel
	}
	id, ok := partRoWaiverID(value)
	if !ok {
		return PartRo{PartRoNo, "NOT-WAIVED: not a waiver spelling"}
	}
	if !partRoCommit(w, repo, ref) {
		return partRoCannot("ref does not resolve: " + ref)
	}
	kind, ok := partRoKind(w, repo, ref, rel.Text)
	if !ok {
		return partRoNoKind(rel.Text, ref, repo)
	}
	switch kind {
	case "blob":
	case "":
		return PartRo{PartRoNo, "NOT-WAIVED: story absent at " + ref}
	default:
		return partRoCannot("story is not a file at " + ref + ": " + story + " (" + kind + ")")
	}
	text, ok := partRoGit(w, repo, "cat-file", "blob", ref+":"+rel.Text)
	if !ok {
		return partRoCannot("git cat-file of " + rel.Text + " at " + ref + " failed in " + repo)
	}
	return partRoWaived(text, id, rel.Text, ref)
}
