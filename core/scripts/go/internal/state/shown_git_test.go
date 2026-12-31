package state

import (
	"testing"

	"ai-dlc/internal/basetest"
)

// Git's words on standard error are quoted whole inside the error that carries them.
func TestGitWordsBeginNoLine(t *testing.T) {
	w, _ := basetest.World(t)
	_, err := sessionGit(w, "diff", "--no-index", "--", pathlineName, "/dev/null")
	if err == nil {
		t.Fatal("git compared a file that is not there")
	}
	pathlineHeld(t, "git stderr", err.Error())
}
