package record

import (
	"errors"
	"path/filepath"
	"strings"

	"ai-dlc/internal/base"
)

// TranscriptProjectsDir is where the harness keeps every project's transcripts, under the home directory.
func TranscriptProjectsDir(w base.World) string {
	home := w.Env("HOME")
	if home == "" {
		home = "/nonexistent"
	}
	return filepath.Join(home, ".claude", "projects")
}

// TranscriptLocate finds the transcript file of a session of THIS project from the session's id. It answers
// only when exactly one readable transcript carries the id and that transcript's directory is named for the
// project's root, the root's real path, or the main checkout the root is a linked worktree of. Another
// project's session, two files with one id, and an id that is not letters, digits and hyphens are all an
// error that says which. So is a GIT_DIR in the caller's environment that is not the root's.
func TranscriptLocate(w base.World, sessionID string) (string, error) {
	return TranscriptLocateAgain(w, sessionID, new(string))
}

// TranscriptLocateAgain is TranscriptLocate for a caller that looks until the transcript is there. common holds the
// directory the project's worktrees share, "" until git has named it: that is asked once, for it does not change
// while a command runs. All else is looked at each time.
func TranscriptLocateAgain(w base.World, sessionID string, common *string) (string, error) {
	if !transcriptSessionOK(sessionID) {
		return "", errors.New("no session id, so this session's transcript cannot be found")
	}
	w, err := base.OwnGitWorld(w, w.Root)
	if err != nil {
		return "", err
	}
	matches, err := w.FS.Glob(filepath.Join(TranscriptProjectsDir(w), "*", sessionID+".jsonl"))
	if err != nil {
		return "", err
	}
	var readable []string
	for _, m := range matches {
		if st, err := w.FS.Stat(m); err != nil || !st.IsRegular {
			continue
		}
		if _, err := w.FS.ReadTail(m, 0); err != nil {
			continue
		}
		readable = append(readable, m)
	}
	dirs := []string{w.Root}
	// Asked for by another name, the root does not vouch for the stored name: its real path is then no candidate.
	if real, held, err := base.PhysicalPathHeld(w.FS, w.Cwd, w.Root); err == nil && held {
		dirs = append(dirs, real)
	}
	if *common == "" {
		if *common, err = GitCommonDir(w, w.Root); err != nil {
			*common = "" // asked again at the next look
		}
	}
	if main := strings.TrimSuffix(*common, "/.git"); main != *common {
		dirs = append(dirs, main)
	}
	file, why := transcriptPick(readable, dirs)
	if why != "" {
		return "", errors.New(why)
	}
	return file, nil
}
