package update

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// Deliver's commit. It is built on an index file of its own, so nothing the operator has staged is swept in, and
// the project's index is not written until the commit is there. A path is always taken exactly: git matches a pathspec
// that names a directory with everything below it, the operator's files too.

// pullStaged is a commit that is ready to be made.
type pullStaged struct {
	Index   string // the index file it is made from
	Head    string // the commit it goes on
	Tree    string
	Changed map[string]bool // the paths it changes
	Gone    []string        // those of them that it takes away
	paths   []string
	apart   map[string]bool // taken apart by pullMerge
	old     map[string]pullEntry
}

// pullStage makes the index in runDir: HEAD, each selected path as the project's index holds it, then as the work
// tree does unless it is index-current, then the merged entries. The caller stages nothing itself. A repository inside
// the project ("name/") is not staged: git passes that name over.
func pullStage(p Proj, runDir string, take []pullStatusRow, merged []pullEntry) (pullStaged, error) {
	s := pullStaged{Index: runDir + "/deliver.index", Changed: map[string]bool{}, apart: map[string]bool{}}
	for _, e := range merged {
		s.apart[e.Path] = true
	}
	var err error
	if s.Head, err = pullHeadCommit(p); err != nil {
		return pullStaged{}, err
	}
	if s.old, err = pullTree(p, s.Head); err != nil {
		return pullStaged{}, err
	}
	real, err := pullIndex(p)
	if err != nil {
		return pullStaged{}, err
	}
	var first []pullEntry
	var add strings.Builder
	seen := map[string]bool{}
	for _, r := range take {
		if real.unmerged[r.Path] {
			return pullStaged{}, fmt.Errorf("%s is not merged in the index", base.ShownName(r.Path))
		}
		if !seen[r.Path] {
			seen[r.Path] = true
			s.paths = append(s.paths, r.Path)
			e := real.at[r.Path]
			e.Path = r.Path
			first = append(first, e)
		}
		if !strings.HasSuffix(r.Pair, "o") && r.XY[1] != ' ' {
			add.WriteString(r.Path + "\x00")
		}
	}
	if err := p.w.FS.Remove(s.Index); err != nil {
		return pullStaged{}, err
	}
	for _, step := range []struct {
		what  string
		stdin []byte
		args  []string
		skip  bool
	}{
		{"start an index at HEAD", nil, []string{"read-tree", s.Head}, false},
		{"take the staged versions", pullIndexInfo(first), []string{"update-index", "-z", "--index-info"}, len(first) == 0},
		{"stage the pull's files", []byte(add.String()), []string{"update-index", "--add", "--remove", "-z", "--stdin"}, add.Len() == 0},
		{"stage the merged files", pullIndexInfo(merged), []string{"update-index", "-z", "--index-info"}, len(merged) == 0},
	} {
		if step.skip {
			continue
		}
		if out := s.git(p, step.stdin, step.args...); out.Err != nil || out.Exit != 0 {
			return pullStaged{}, fmt.Errorf("git could not %s%s", step.what, distSaid(out))
		}
	}
	if s.Tree, err = ovrID(s.git(p, nil, "write-tree"), "write the commit's files"); err != nil {
		return pullStaged{}, err
	}
	changed, gone, err := pullDifferGone(p, s.Head, s.Tree)
	if err != nil {
		return pullStaged{}, err
	}
	s.Changed, s.Gone = pullSet(changed), gone
	for _, path := range changed {
		if !seen[path] { // a file that took the place of its directory
			return pullStaged{}, fmt.Errorf("the commit would also change %s, which is not the pull's", base.ShownName(path))
		}
	}
	return s, nil
}

// git runs git on the commit's own index.
func (s pullStaged) git(p Proj, stdin []byte, args ...string) base.Out {
	return p.Run(base.Cmd{Argv: append([]string{"git"}, args...), Stdin: stdin, Env: []string{"GIT_INDEX_FILE=" + s.Index}})
}

// pullCommitted is what pullCommit did. An error beside a Commit: the commit is made, and the index is not settled.
type pullCommitted struct {
	Commit  string   // "": there was nothing to commit
	LeftOut []string // files that a commit hook of the project took out of the commit, or left in it as they were before
	Notes   []string // staged versions that were kept
	Said    string   // all that git and its hooks wrote
	Unsure  bool     // git was asked to commit, and whether HEAD moved could not be read
}

// pullCommit makes the commit (again is the deliver that a refusal names), then puts the selected paths of the project's index at the new HEAD. A file that was
// taken apart keeps the version, the mode or the removal the operator had staged, the commit's change merged in.
func pullCommit(p Proj, s pullStaged, message []byte, again string) (pullCommitted, error) {
	var done pullCommitted
	head, err := pullHeadCommit(p)
	if err != nil {
		return done, err
	}
	if head != s.Head {
		return done, fmt.Errorf("HEAD moved while the commit was being made ready; run %s", again)
	}
	var failed error
	if len(s.Changed) > 0 {
		out := s.git(p, message, "commit", "-q", "-F", "-")
		done.Said = string(out.Stdout) + string(out.Stderr)
		if out.Err != nil || out.Exit != 0 {
			failed = fmt.Errorf("git did not commit%s", distSaid(out))
		}
		now, err := pullHeadCommit(p)
		if err != nil {
			done.Unsure = true
			if failed != nil {
				failed = fmt.Errorf("git failed at the commit, and whether it was made is not known%s", distSaid(out))
			}
			return done, errors.Join(failed, err)
		}
		if now == s.Head {
			if failed == nil {
				failed = errors.New("git said it committed, and HEAD did not move")
			}
			return done, failed
		}
		// Git can fail after HEAD has moved: the index is settled all the same.
		done.Commit = now
		if failed != nil {
			failed = fmt.Errorf("git made the commit and then failed%s", distSaid(out))
		}
		if done.LeftOut, err = pullLeftOut(p, s, now); err != nil {
			failed = errors.Join(failed, err)
		}
	}
	done.Notes, err = pullSettleIndex(p, s, done.Commit)
	return done, errors.Join(failed, err)
}

// pullLeftOut is where the commit that was made of s holds less than s: a file it does not have, and a change it does not make.
func pullLeftOut(p Proj, s pullStaged, commit string) ([]string, error) {
	differ, gone, err := pullDifferGone(p, s.Tree, commit)
	if err != nil || len(differ) == 0 {
		return nil, err
	}
	changed, err := pullDiffer(p, s.Head, commit)
	if err != nil {
		return nil, err
	}
	lacks, makes := pullSet(gone), pullSet(changed)
	return slices.DeleteFunc(differ, func(path string) bool { return !lacks[path] && makes[path] }), nil
}

// pullSettleIndex writes the selected paths' entries in one call. commit is "" when none was made. Of a file taken apart the index gets
// what deliver made of it, not what a hook of the project then added: that is the operator's, and may be taken back.
func pullSettleIndex(p Proj, s pullStaged, commit string) (notes []string, err error) {
	now := s.old
	if commit != "" {
		if now, err = pullTree(p, commit); err != nil {
			return nil, err
		}
	}
	made := now // what deliver handed over, before a hook
	if commit != "" && s.Tree != "" {
		if made, err = pullTree(p, s.Tree); err != nil {
			return nil, err
		}
	}
	real, err := pullIndex(p)
	if err != nil {
		return nil, err
	}
	var set []pullEntry
	var failed error
	for _, path := range s.paths {
		if real.unmerged[path] {
			failed = errors.Join(failed, fmt.Errorf("%s is not merged in the index and stays as it is", base.ShownName(path)))
			continue
		}
		staged, is := real.at[path], now[path]
		if s.apart[path] {
			is = made[path]
		}
		want, merge, kept := pullSettle(s.apart[path], staged, s.old[path], is)
		if merge {
			blob, how, err := pullMerge3(p, staged.Blob, s.old[path].Blob, is.Blob)
			if err != nil {
				failed = errors.Join(failed, fmt.Errorf("%s: %w", base.ShownName(path), err))
			}
			if want.Blob = blob; how != pullMergeClean {
				want, kept = staged, true
			}
		}
		if kept {
			notes = append(notes, pullKeptNote(path))
		}
		if !s.apart[path] && staged.Blob != "" && staged.Blob != projBlobID(nil) && // empty, or `git add -N`: nothing is lost
			staged.Blob != s.old[path].Blob && staged.Blob != is.Blob && staged.Blob != made[path].Blob && !pullStagedRenamed(path, staged.Blob, s.old, s.Gone) {
			notes = append(notes, pullReplacedNote(path, staged.Blob))
		}
		if want != staged {
			want.Path = path
			set = append(set, want)
		}
	}
	if len(set) == 0 {
		return notes, failed
	}
	if out := p.Git(pullIndexInfo(set), "update-index", "-z", "--index-info"); out.Err != nil || out.Exit != 0 {
		return notes, errors.Join(failed, fmt.Errorf("git could not settle the index%s", distSaid(out)))
	}
	// The entries just written know nothing of the files' times. A hook that asks without refreshing would call them
	// changed. Exit 1 is a file that is changed; the entries are right either way.
	p.Git(nil, "update-index", "-q", "--refresh")
	return notes, failed
}

type pullIndexed struct {
	at       map[string]pullEntry
	unmerged map[string]bool
}

// pullIndex is the project's own index.
func pullIndex(p Proj) (pullIndexed, error) {
	out := p.Git(nil, "ls-files", "-s", "-z")
	if out.Err != nil || out.Exit != 0 {
		return pullIndexed{}, fmt.Errorf("the index could not be listed%s", distSaid(out))
	}
	at, unmerged, err := pullEntries(out.Stdout, false)
	if err != nil {
		return pullIndexed{}, fmt.Errorf("the list of the index: %w", err)
	}
	return pullIndexed{at, unmerged}, nil
}

func pullHeadCommit(p Proj) (string, error) {
	return ovrID(p.Git(nil, "rev-parse", "-q", "--verify", "HEAD^{commit}"), "name the project's last commit")
}

// pullDiffer is the paths at which two trees differ.
func pullDiffer(p Proj, a, b string) ([]string, error) {
	paths, _, err := pullDifferGone(p, a, b)
	return paths, err
}

// pullDifferGone also gives those of them that b no longer holds.
func pullDifferGone(p Proj, a, b string) (paths, gone []string, err error) {
	out := p.Git(nil, "diff-tree", "-r", "-z", "--name-status", "--no-renames", a, b)
	if out.Err != nil || out.Exit != 0 {
		return nil, nil, fmt.Errorf("two versions of the project could not be compared%s", distSaid(out))
	}
	said, err := pullZeroSplit(out.Stdout)
	if err != nil || len(said)%2 != 0 {
		return nil, nil, errors.Join(errors.New("what differs between two versions of the project could not be read"), err)
	}
	for i := 0; i < len(said); i += 2 {
		if paths = append(paths, said[i+1]); said[i] == "D" {
			gone = append(gone, said[i+1])
		}
	}
	return paths, gone, nil
}

// pullStageModes gives the files of s the release's mode where the disk has it and the commit would not: git does not look at the disk's
// where core.fileMode is false. The file's text is the release's on both sides, and the operator has staged nothing of it. It gives the paths.
func pullStageModes(p Proj, s *pullStaged, ships map[string]applySide) (set []string, err error) {
	tree, err := pullTree(p, s.Tree)
	if err != nil {
		return nil, err
	}
	_, other, _ := pullAgainstRelease(ships, s.old, tree)
	var real pullIndexed
	var entries []pullEntry
	taken := pullSet(s.paths)
	for _, path := range other {
		is := tree[path]
		if !is.plain() || is.Blob != ships[path].Blob || s.apart[path] {
			continue
		}
		if same, err := pullAsShipped(p, ships, path); err != nil {
			return nil, err
		} else if !same {
			continue
		}
		if real.at == nil {
			if real, err = pullIndex(p); err != nil {
				return nil, err
			}
		}
		if !taken[path] && real.at[path] != s.old[path] {
			continue
		}
		is.Mode = "100" + ships[path].Mode
		is.Path = path
		entries, set = append(entries, is), append(set, path)
		if !taken[path] {
			s.paths = append(s.paths, path)
		}
	}
	if len(set) == 0 {
		return nil, nil
	}
	if out := s.git(p, pullIndexInfo(entries), "update-index", "-z", "--index-info"); out.Err != nil || out.Exit != 0 {
		return nil, fmt.Errorf("git could not stage the release's modes%s", distSaid(out))
	}
	if s.Tree, err = ovrID(s.git(p, nil, "write-tree"), "write the commit's files"); err != nil {
		return nil, err
	}
	changed, gone, err := pullDifferGone(p, s.Head, s.Tree)
	s.Changed, s.Gone = pullSet(changed), gone
	return set, err
}
