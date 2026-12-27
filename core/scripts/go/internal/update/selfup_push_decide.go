package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// selfupNote is what the push keeps in the git directory from before the tree moves until it has ended: enough
// for a second call to go on, or to put everything back, when the first was killed.
type selfupNote struct {
	Old, Branch, Commit string // the branch the project was on, the self-update's own, and its commit
	Record              string // the gate record's place in the project
	Again               string // the whole command that goes on from here
	Whole               string // the git commands that make the Go tree whole, for when Again cannot be built
	Marker              string // the content id of an unfinished apply's marker when the push began; selfupNoMarker for none
}

// A later release reads this note: after a push was cut short, the program is built from the release that was coming in.
// So a note that begins with this line is read for ever as it is here.
const (
	selfupNoteHead = "ai-dlc-self-update 1"
	selfupNoMarker = "none"
)

func selfupNoteText(n selfupNote) ([]byte, error) {
	for _, v := range []string{n.Old, n.Branch, n.Commit, n.Record, n.Again, n.Whole, n.Marker} {
		if v == "" || strings.ContainsAny(v, "\n\x00") {
			return nil, fmt.Errorf("%s cannot be kept on one line", base.ShownName(v))
		}
	}
	return []byte(strings.Join([]string{selfupNoteHead, n.Old, n.Branch, n.Commit, n.Record, n.Again, n.Whole, n.Marker}, "\n") + "\n"), nil
}

func selfupNoteParse(text []byte) (selfupNote, error) {
	l := strings.Split(string(text), "\n")
	if len(l) != 9 || l[0] != selfupNoteHead || l[1] == "" || l[2] == "" || !selfupFullCommit(l[3]) || l[4] == "" || l[5] == "" || l[6] == "" || l[7] == "" || l[8] != "" {
		return selfupNote{}, errors.New("it is not a note of an unfinished self-update")
	}
	return selfupNote{l[1], l[2], l[3], l[4], l[5], l[6], l[7]}, nil
}

// selfupRemoteSha is the commit of the branch in the answer of `git ls-remote`; "" when the remote lacks it. The
// pattern git was given also matches longer names, so the whole name is compared.
func selfupRemoteSha(answer []byte, branch string) (string, error) {
	for _, l := range strings.Split(strings.TrimSuffix(string(answer), "\n"), "\n") {
		if l == "" {
			continue
		}
		id, name, ok := strings.Cut(l, "\t")
		if !ok || !selfupFullCommit(id) {
			return "", fmt.Errorf("the remote's answer has a line that is no commit and name: %s", base.ShownName(l))
		}
		if name == "refs/heads/"+branch {
			return id, nil
		}
	}
	return "", nil
}

// selfupRefLine is the line git gives the pre-push file; nothing when the remote has the commit already.
func selfupRefLine(branch, commit, remote string) []byte {
	if remote == commit {
		return nil
	}
	if remote == "" {
		remote = strings.Repeat("0", len(commit))
	}
	ref := "refs/heads/" + branch
	return []byte(ref + " " + commit + " " + ref + " " + remote + "\n")
}

// selfupDirty is the paths `git status --porcelain -z --no-renames` names.
func selfupDirty(status []byte) []string {
	var out []string
	for _, l := range strings.Split(string(status), "\x00") {
		if len(l) > 3 {
			out = append(out, l[3:])
		}
	}
	return out
}
