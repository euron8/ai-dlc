package release

import (
	"fmt"
	"slices"
)

// commitFiles reads files of commits for one command, or for one claim. What a commit holds at a path does not change, so
// while it is held it is answered from here, and so are the bytes of a blob that a held file has. Only an answer under a
// commit's full name is held: a branch or HEAD can move. A read that failed is not held. Whether a commit is here is
// another question, which leadRepo.commit asks each time. The bytes are shared: nobody writes in them.
type commitFiles struct {
	leadRepo
	held map[string]map[string]commitFile // by the commit's full name, then by path
}

// commitFile is a file as a commit holds it; there is false when the commit has no such file.
type commitFile struct {
	data  []byte
	there bool
	blob  string // the full name of its bytes
}

// at reads a file of a commit; ok is false when the commit holds no such file.
func (f *commitFiles) at(rev, path string) (data []byte, ok bool, err error) {
	all, err := f.all(rev, path)
	if err != nil {
		return nil, false, err
	}
	return all[0].data, all[0].there, nil
}

// text is at for a file that is judged line by line.
func (f *commitFiles) text(rev, path string) (data []byte, ok bool, err error) {
	if data, ok, err = f.at(rev, path); err == nil {
		err = leadTextJudge(data, rev, path)
	}
	if err != nil {
		return nil, false, err
	}
	return data, ok, nil
}

// all reads several files of a commit, in the order of the paths: git lists those that are not held in one answer.
func (f *commitFiles) all(rev string, paths ...string) ([]commitFile, error) {
	out := make([]commitFile, len(paths))
	var ask []string
	for i, p := range paths {
		if h, done := f.held[rev][p]; done {
			out[i] = h
		} else {
			ask = append(ask, p)
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	ls := f.git(append([]string{"--literal-pathspecs", "ls-tree", "-z", "--full-tree", rev, "--"}, ask...)...)
	if ls.Err != nil || ls.Exit != 0 {
		return nil, fmt.Errorf("the files of commit %s cannot be listed: %s", rev, leadWhy(ls))
	}
	blobs, err := commitFilesListed(string(ls.Stdout), rev, ask)
	if err != nil {
		return nil, err
	}
	for i, p := range paths {
		if id, there := blobs[p]; there {
			if out[i], err = f.blob(id); err != nil {
				return nil, fmt.Errorf("%s cannot be read from commit %s: %v", p, rev, err)
			}
		}
		if !claimObjectNameRe.MatchString(rev) {
			continue
		}
		if f.held == nil {
			f.held = map[string]map[string]commitFile{}
		}
		if f.held[rev] == nil {
			f.held[rev] = map[string]commitFile{}
		}
		f.held[rev][p] = out[i]
	}
	return out, nil
}

// blob is the bytes of a blob: those of a held file that has the same, else git's.
func (f *commitFiles) blob(id string) (commitFile, error) {
	for _, files := range f.held {
		for _, h := range files {
			if h.blob == id {
				return h, nil
			}
		}
	}
	data, err := f.want("cat-file", "blob", id)
	return commitFile{slices.Clip(data), true, id}, err
}
