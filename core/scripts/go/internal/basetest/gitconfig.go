package basetest

import (
	"os"
	"sync"
)

// quietGit is the configuration every git of a test runs under. git tidies a repository in a process of its own after
// a commit and on both sides of a push. That process costs a start, and it outlives the command: it changes .git while
// a test copies or lists it. A setting on the command line does not reach the receiving side of a push; a file does.
const quietGit = "[maintenance]\n\tauto = false\n"

// GitConfig is the file that holds quietGit, made once for a test process and kept as long
// as it runs, whichever test asks first. A copy of the program that a test starts
// uses the file it is given. Without a file git runs with no configuration, as a test must hold there too.
var GitConfig = sync.OnceValue(func() string {
	if given := os.Getenv("GIT_CONFIG_GLOBAL"); given != "" {
		if text, err := os.ReadFile(given); err == nil && string(text) == quietGit {
			return given
		}
	}
	f, err := os.CreateTemp(processTemp, "gitconfig")
	if err != nil {
		return os.DevNull
	}
	_, err = f.WriteString(quietGit)
	if end := f.Close(); err != nil || end != nil {
		return os.DevNull
	}
	return f.Name()
})
