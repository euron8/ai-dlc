package release

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/record"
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
	ids, err := commitFilesListed(string(ls.Stdout), rev, ask)
	if err != nil {
		return nil, err
	}
	blobs, err := f.blobs(rev, ask, ids)
	if err != nil {
		return nil, err
	}
	for i, p := range paths {
		if id, there := ids[p]; there {
			out[i] = blobs[id]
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

// blobs is the bytes of the blobs that a listing names, by their names: those of a held file that has the same, else git's,
// which one start reads for all of them.
func (f *commitFiles) blobs(rev string, ask []string, ids map[string]string) (map[string]commitFile, error) {
	read := map[string]commitFile{}
	var want []string
	for _, p := range ask {
		id, there := ids[p]
		if _, done := read[id]; !there || done {
			continue
		}
		h, held := f.blob(id)
		if read[id] = h; !held {
			want = append(want, id)
		}
	}
	if len(want) == 0 {
		return read, nil
	}
	unread := want
	var data [][]byte
	out, err := f.wantIn([]byte(strings.Join(want, "\n")+"\n"), "cat-file", "--batch")
	if err == nil {
		if data, err = record.GitBatchBlobs(out, want); err != nil {
			at := min(len(data), len(want)-1) // the one that failed; the last when git wrote more than was asked
			unread = want[at : at+1]
		}
	}
	if err != nil {
		var paths []string
		for _, p := range ask {
			if slices.Contains(unread, ids[p]) {
				paths = append(paths, p)
			}
		}
		return nil, fmt.Errorf("%s cannot be read from commit %s: %v", strings.Join(paths, ", "), rev, err)
	}
	for i, id := range want {
		read[id] = commitFile{slices.Clip(data[i]), true, id}
	}
	return read, nil
}

// blob is a held file that has these bytes.
func (f *commitFiles) blob(id string) (commitFile, bool) {
	for _, files := range f.held {
		for _, h := range files {
			if h.blob == id {
				return h, true
			}
		}
	}
	return commitFile{}, false
}
