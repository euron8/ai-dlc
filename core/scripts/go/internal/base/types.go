package base

import (
	"errors"
	"io"
	"time"
)

// Layout says which of the two trees a project root is.
type Layout int

const (
	// Distribution is this repo: core/skills/ai-dlc exists under the root and no installed skill file does.
	Distribution Layout = iota
	// Installed is a project with AI/DLC installed into it: .claude/skills/ai-dlc/SKILL.md exists under the
	// root, or neither marker does.
	Installed
)

// World is the one value through which code touches anything outside the program.
type World struct {
	Root   string // project root, resolved once
	Layout Layout
	Cwd    string // where the caller stands: the directory the program was started in
	Pid    int    // this process
	Ppid   int    // its parent, fixed when the World is made; 0 when it cannot be read
	FS     FS
	Run    func(c Cmd) Out // start a command that is not ours and wait for it
	Lock   func(l LockSpec) (unlock func(), err error)
	Env    func(name string) string
	HasEnv func(name string) bool // the variable is there, be it empty; nil: ask EnvSet, which then goes by Env
	Random func(b []byte) error   // fill b with random bytes; nil: the system's, which RandomBytes asks
	Now    func() time.Time
	Sleep  func(d time.Duration)
	// AtExit adds a function the runner runs when the verb returns or panics, and when the process gets INT,
	// TERM or HUP: every function once, the last added first. The function is handed a World of its own,
	// whose Run, Lock and Sleep work during the shutdown, and must use that one: once a signal has come the
	// verb's own World stops for good at its next Run, Lock or Sleep, while a command the function starts
	// through its own World runs as any command does. A lock taken through Lock and still held is released
	// after every function has run, so a function works under its verb's locks and cannot take one of them:
	// asking for a lock this process holds is an immediate error. A write the verb makes directly through
	// FS has no such stop: a verb whose exit function puts a file back must not be able to write that file
	// again after a signal (write it through a command, or as the verb's last act before it returns). A
	// verb ends every goroutine it started before it returns: one that still uses the verb's World while an
	// exit function runs panics, and ends the process. An exit function does not call the unlock its verb
	// got: after a signal that does nothing, and the lock stays the verb's until every exit function ended.
	// The undoing does not run when the process is ended by a signal other than the three, or by a panic
	// outside the verb's own goroutine.
	AtExit func(f func(w World))
	Alive  func(pid int) (started time.Time, ok bool)
	Stdin  io.Reader
	Stdout io.Writer
	Stderr io.Writer

	exits *Exits // what AtExit adds to; set by WithExits
}

// Cmd is one command to start. An empty Dir runs it in World.Cwd.
type Cmd struct {
	Dir     string
	Argv    []string
	Stdin   []byte
	Env     []string      // added to the program's own, after Unset
	Unset   []string      // names dropped from the program's own environment before Env is added
	Timeout time.Duration // 0: none. When it passes, the command's process group gets TERM, then KILL
	// Idle 0: none. When the command has written no new byte of output for that long, Alive is called if it
	// is set, and true starts the idle time again; otherwise the group gets TERM, the same grace, then KILL,
	// and Out.Err is ErrIdle. Alive is called by Run itself, on the goroutine that called Run, and Run does
	// nothing else until it answers: it must be quick, and it must not call the World's Run, Lock or Sleep
	// (after a signal those never return, and the end of the process waits for Alive; so does Timeout). A
	// command that wrote while Alive was being asked, or whose end was collected meanwhile, is not stopped.
	// An end is collected at once, except when something the command left still holds its output: then up
	// to the grace later, and until then the command counts as running, for Idle as for Timeout. If Alive
	// panics or ends its goroutine, the command's group is killed first.
	//
	// With an OutputFile the file's size is looked at each time the idle time has passed, and another size than at the
	// look before starts it again. A silent command is so stopped between one and two idle times after its last
	// byte, and one that writes its file again in place at the same size counts as silent.
	Idle  time.Duration
	Alive func() bool
	// IdleQuit, with Idle: a command that is stopped for its silence gets QUIT first, and TERM only when it has not ended this long after it. A
	// Go program then writes the stack of every goroutine, which is in Out. 0: no QUIT.
	IdleQuit time.Duration
	// Stdout, Stderr: nil keeps the command's output in Out; set, the output goes there as it is written and
	// Out holds none of it. A command given this process's own terminal is in front there while it runs, if this
	// process is in front and has the terminal as its own standard output: it can read the terminal and change its
	// settings, and it gets the keys. One that dies of INT, QUIT or HUP ends the process as that signal does, and so
	// does a quit key or a hangup it survives, once it has ended; one that is stopped stops this process's group too,
	// also when this process is in the background and the command needs the terminal, and gets it when this process is
	// continued in front. One with an Idle is never in front.
	//
	// A command that is given no terminal so, while this process has one, runs in this process's own group, as under a shell script: it
	// can ask on /dev/tty and through a stream that is the terminal, and it shares the keyboard with a pager that reads
	// this process's output. A signal to that group, the keys' too, ends this process once the command has ended, but an INT with
	// GroupShared only as said there, while the command itself runs. With a Timeout, an Idle or OwnGroup, or started by an exit function, it is kept from the
	// terminal instead: opening /dev/tty fails. Do not give such a command the terminal as a stream: it could still read it and
	// change its settings, and the limit would leave them so.
	Stdout, Stderr io.Writer
	// OutputFile "": none. Set, the file of that name is made, or emptied, and the command writes both its
	// streams straight into it, in the order written; its input is empty and Out holds no output. Run returns
	// when the command itself has ended: a child it left may still write to the file. The name is taken as it
	// is given, a relative one against World.Cwd. A file that cannot be opened is Out.Err, and so is
	// OutputFile together with Stdin, Stdout or Stderr; the command is not started then.
	OutputFile string
	// ToOutputEnd false: once the command itself has ended, what a child it left still writes is read for the grace
	// and no longer. True: Run returns when everything that holds the command's output has closed it, however late,
	// and Out has all that was written, as with `command | cat`; Exit is still the command's own. Timeout bounds that
	// wait too, also after the command has ended: the group is stopped, Out.Err is ErrTimeout, and a child that has
	// left the group and still holds the output is read until twice the grace after the Timeout, then left running.
	// With no Timeout such a child holds Run without end, as it holds that pipeline; a signal still ends the process.
	// Only the output is waited for: what is left of Stdin when the command ends is given for the grace, as without
	// the field. A stream that is this process's own is not read by Run, so nobody's hold on it is waited for, and a
	// command given the terminal gives it back when nothing is left of its group, or its other output is closed. Not
	// with OutputFile or Idle.
	ToOutputEnd bool
	// Group says what a signal that the command, or something it started, sends to the command's whole group does to
	// this process. With Idle only beside an OutputFile.
	// Apart from it, and with every value: a command that has the terminal and dies of INT, QUIT or HUP ends this process by
	// that signal, also when it was sent to the command alone.
	Group GroupSignals
	// Outlast true: where the command is in this process's own group, a TERM or an INT to this process does not stop it. The process
	// waits for the command's own end, however late, before its exit functions run and it ends as that signal does; after an INT, as
	// a signal that kills does, if the group got one too by then.
	Outlast bool
	// OwnGroup true: with a terminal it is not lent, the command is started as one with a limit is, in a group of its own and kept from
	// the terminal, so that a signal to this process ends everything in that group, and a question fails at once.
	OwnGroup bool
	// EndsOwn true: the command, or a child of it, ends commands of its own when it is signalled, as a test program does. When a signal ends this process
	// what is left of the command's group gets time for that, until lateKill, also when the command itself has ended; without it the KILL comes
	// after the grace, and at once when the command has ended. A Timeout or an Idle that passes stops it as any other. At a Stop what is left of its group has the
	// grace for that, also when the command itself has ended. It is read for a command in a group of its own: OwnGroup makes sure of one.
	EndsOwn bool
	// Started nil: none. Set, it gets the number of the command's process once the command has started: of the command itself, not of a
	// group that may have another number. It is sent without waiting, so the channel has room for one.
	Started chan<- int
	// Stop nil: none. The first value on it stops the command as a Timeout does, TERM, the grace, then KILL, and Out.Err is ErrStopped. The value is
	// further process groups, which get the same: those that the command's children made for themselves, which the command's own group does not hold. The
	// sender vouches that each is the command's at that moment. One that is empty once is left alone from then on, and no number below 2 and not this
	// process's own group is ever signalled. Each has the whole grace, also when the command has ended before. The sender does not wait, so the
	// channel has room for one. A command that has ended is not stopped, and neither is one that a signal to this process is ending already. A
	// closed channel stops nothing. With either field the command is in a group of its own.
	Stop <-chan []int
}

// GroupSignals is Cmd.Group. A shell script is in the group of the commands it runs, so a command that signals its group
// ends the script too, before that has said how the command ended.
type GroupSignals int

const (
	// GroupApart: this process hears nothing of it, and Out says how the command ended.
	GroupApart GroupSignals = iota
	// GroupShared: such a signal ends this process as it ends a shell script that waits for the command, once the
	// command has ended: every signal that ends a process by default, INT only when the command died of it. Until
	// then is until the command itself has ended, and with ToOutputEnd until its output has. INT, for a command in this
	// process's own group, is judged when the command itself ends: a later one ends this process at once. A signal
	// sent to the command alone, to a group it made for itself (timeout does), and the TERM and KILL of a Timeout or an Idle, are none.
	GroupShared
	// GroupSharedINT: as GroupShared, and INT also when the command survives it. So does
	// a script that waits for the command's output, or that has a trap for INT which ends it.
	GroupSharedINT
)

// Out is what a command left. Err: it could not be started, ErrTimeout, ErrIdle or ErrStopped.
type Out struct {
	Stdout, Stderr []byte
	Exit           int
	Err            error
	// User and System are the processor time of the command and of every process under it that was waited for, also when the command was
	// stopped. Zero for one that did not start.
	User, System time.Duration
}

// ErrTimeout is Out.Err for a command stopped because its Timeout passed.
var ErrTimeout = errors.New("command timed out")

// ErrIdle is Out.Err for a command stopped because it wrote nothing for its Idle time and its Alive, if it
// had one, did not say otherwise.
var ErrIdle = errors.New("command wrote nothing for its idle time")

// ErrStopped is Out.Err for a command stopped because its Stop said so.
var ErrStopped = errors.New("command stopped by its caller")

// Info is what Stat and Lstat say about a path.
type Info struct {
	Size          int64
	ModTime       time.Time
	AccessTime    time.Time // when the file was last read; the zero time where the system does not say
	ChangeTime    time.Time // when its content, its mode or its names last changed; no program can set it back
	IsDir, IsLink bool
	// IsRegular: a plain file, whose bytes can be read to an end. False for a directory, for a link seen by
	// Lstat, and for a fifo, a socket or a device: reading one of those can wait for ever.
	IsRegular bool
	Mode      uint32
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
	SameFile(a, b string) (bool, error) // both names lead to one file, links followed; a missing one is an error
}

// LockSpec names a lock: the directory Dir, inside it the file `pid` holding the holder's pid alone on one line and
// the file `start` holding the second its process started; a holder with no start file is judged on its pid
// alone. A holder that is no longer alive is broken after re-reading its pid.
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
