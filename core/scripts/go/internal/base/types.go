package base

import (
	"errors"
	"io"
	"time"
)

// Layout says which of the two trees a project root is.
type Layout int

const (
	// Distribution is this repo: core/skills/ai-dlc exists under the root.
	Distribution Layout = iota
	// Installed is a project with AI/DLC installed into it.
	Installed
)

// World is the one value through which code touches anything outside the program.
type World struct {
	Root   string // project root, resolved once
	Layout Layout
	Cwd    string // where the caller stands: the directory the program was started in
	Pid    int    // this process
	FS     FS
	Run    func(c Cmd) Out // start a command that is not ours and wait for it
	Lock   func(l LockSpec) (unlock func(), err error)
	Env    func(name string) string
	Now    func() time.Time
	Sleep  func(d time.Duration)
	Alive  func(pid int) (started time.Time, ok bool)
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer
}

// Cmd is one command to start. An empty Dir runs it in World.Cwd.
type Cmd struct {
	Dir     string
	Argv    []string
	Stdin   []byte
	Env     []string      // added to the program's own, after Unset
	Unset   []string      // names dropped from the program's own environment before Env is added
	Timeout time.Duration // 0: none. When it passes, the command's process group gets TERM, then KILL
}

// Out is what a command left. Err: it could not be started, or ErrTimeout.
type Out struct {
	Stdout, Stderr []byte
	Exit           int
	Err            error
}

// ErrTimeout is Out.Err for a command stopped because its Timeout passed.
var ErrTimeout = errors.New("command timed out")

// Info is what Stat and Lstat say about a path.
type Info struct {
	Size          int64
	ModTime       time.Time
	IsDir, IsLink bool
	Mode          uint32
}

// FS is every file operation. A relative path is taken against World.Cwd.
type FS interface {
	ReadFile(path string) ([]byte, error)                  // a missing file: an error wrapping fs.ErrNotExist
	ReadTail(path string, max int64) ([]byte, error)       // the last max bytes, from the first whole line; a shorter file whole
	Stat(path string) (Info, error)                        // follows a link
	Lstat(path string) (Info, error)                       // does not; IsLink is set for a link
	Readlink(path string) (string, error)                  //
	ReadDir(path string) ([]string, error)                 // names, sorted
	Glob(pattern string) ([]string, error)                 // sorted
	WriteFile(path string, data []byte, mode uint32) error // temporary file in the same directory, then rename
	Append(path string, data []byte, mode uint32) error    // one write call on a file opened for append
	Remove(path string) error                              // a missing file is not an error
	Mkdir(path string, mode uint32) error                  // parents included
	Rename(from, to string) error
}

// LockSpec names a lock: mkdir Dir, a pid file inside; a holder that is no longer alive is broken after
// re-reading its pid.
type LockSpec struct {
	Dir  string
	Wait time.Duration
}

// Finding is one thing a rule reports, printed "<Rule>: <Path>:<Line>: <Text>".
type Finding struct {
	Rule, Path string
	Line       int
	Text       string
}

// Result is what a verb returns.
type Result struct {
	Findings            []Finding         // the runner prints the top verb's; Call returns a called verb's
	Values              map[string]string // what a caller of Call reads; nil for most verbs
	Printed, PrintedErr []byte            // set by Call only: what the called verb wrote to Stdout and Stderr
	Exit                int               // 0 done or pass; 1 refused or findings; 2 could not run
	Status              string            // "" (Exit says it all) or "SKIP"; only with Exit 0
	Reason              string            // with SKIP: one word from the rule's card
}

// Verb is one thing a program does, selected by the words after the program's name.
type Verb struct {
	Name  string                              // "sprint status"
	Usage string                              // one line: the arguments it takes
	Run   func(w World, args []string) Result // prints any other answer on w.Stdout itself
	Group string                              // "" or "release-push": run by `ai-dlc-release check`
}
