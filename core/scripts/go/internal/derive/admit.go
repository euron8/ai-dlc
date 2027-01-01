package derive

import (
	"errors"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
)

// The two bash starts of a derivation, and the judgement of a command's text that stands in front of them.
// Go scans the bytes and refuses everything bash could act on; bash then builds the words (quote removal,
// braces, globs and a tilde are bash's, and Go never imitates them); Go walks those words. Only a command
// that passed all of it is run.

// sentinel is the one line every derivation gets on its standard input. It reads back whole only when the
// command consumed none of it.
const sentinel = "AI-DLC-DERIVATION-STDIN-SENTINEL"

// localeTest is how both starts choose their character set: the three bytes of the euro sign are one
// character in UTF-8 and two or three in every other charset, C and a locale bash cannot load included.
// Unless the run reads UTF-8, where no byte of a longer character is an ASCII one, the whole run reads
// bytes; otherwise bash can take a backslash as the second half of a character and run quoted text.
const localeTest = `set -uo pipefail
unset POSIXLY_CORRECT
IFS=$' \t\n'
euro=$'\342\202\254'
`

// Both starts are `bash -p`: a shell started so reads no startup file, takes no exported function and ignores
// the shell options a caller exported, so the words judged and the words run come from the same shell.

// wordsScript builds the words of each segment: $1 the root, the rest one segment each. It prints, each
// ended by a NUL: U or C (the character set), then per segment S, the word count and the words, or F where
// bash could not split it, then E. Nothing in a segment runs: the scan refused every expansion that could.
const wordsScript = localeTest + `if [ "${#euro}" -eq 1 ]; then printf 'U\0'; else export LC_ALL=C; printf 'C\0'; fi
root="$1"; shift
for s in "$@"; do
  ( cd -P "$root" && set -- && eval "set -- $s" && printf 'S\0%s\0' "$#" && { [ "$#" -eq 0 ] || printf '%s\0' "$@"; } ) 2>/dev/null || printf 'F\0'
done
printf 'E\0'
`

// runScript runs one command: $1 the root, $2 the command, never pasted into the script. The sentinel is the
// script's own standard input, given by the starter, so no file is made and a run stopped at its deadline
// leaves none. The command gets the sentinel as its standard input; its standard error is discarded; its
// standard output is the script's. On the script's standard error: `status <n>` once the command returned
// (no such line: it never did), then whether the sentinel reads back whole.
//
// The width is pinned, so a verdict is a function of the tree and not of a terminal: git scales a --stat
// graph to COLUMNS. Four variables that add options or programs no derivation spells are unset. git is
// told never to discover a bare repository: a committed one carries its config, and so its diff.external.
const runScript = localeTest + `[ "${#euro}" -eq 1 ] || export LC_ALL=C
exec 3<&0 0</dev/null
( cd -P "$1" && unset GREP_OPTIONS RIPGREP_CONFIG_PATH GIT_EXTERNAL_DIFF GIT_PAGER \
    && export GIT_CONFIG_COUNT=1 GIT_CONFIG_KEY_0=safe.bareRepository GIT_CONFIG_VALUE_0=explicit \
    && export COLUMNS=80 && { eval "$2" <&3 3<&- 4>&-; printf 'status %s\n' "$?" >&4; } ) 4>&2 2>/dev/null
back=""
IFS= read -r back <&3 || back=""
exec 3<&-
if [ "$back" = '` + sentinel + `' ]; then printf 'sentinel whole\n' >&2; else printf 'sentinel read\n' >&2; fi
`

// bareExplicit is the environment of every git this package starts itself.
var bareExplicit = []string{"GIT_CONFIG_COUNT=1", "GIT_CONFIG_KEY_0=safe.bareRepository", "GIT_CONFIG_VALUE_0=explicit"}

// A starter starts what a run starts: against one root, under one deadline.
type starter struct {
	w        base.World
	root     string
	bad      string        // why the root cannot be resolved: nothing is started in it, and nothing is a verdict
	deadline time.Time     // zero: none
	late     bool          // the deadline passed, or a start ran into it: nothing after it is a verdict
	wait     time.Duration // how long one start may take; zero: no such limit
	waited   bool          // a start took all of wait, and nothing nearer would have ended it
	chars    bool          // the last word-building start read UTF-8; the run that follows it does too
}

func newStarter(w base.World, root string, deadline time.Time) *starter {
	if root == "" {
		root = w.Root
	}
	s := &starter{w: w, deadline: deadline}
	var err error
	if s.root, err = rootPath(w, root); err == nil {
		s.w, err = base.OwnGitWorld(w, s.root)
	}
	if err != nil {
		s.bad = err.Error()
	}
	return s
}

const lateWhy = "the deadline passed before it returned"

// start runs one command with what is left of the deadline. ok is false when nothing is left, and then
// nothing was started: a Timeout of zero would mean no limit at all. Every start drops the caller's git variables,
// bash's too: a derivation's own git runs under it, and its verdict is a function of the tree.
func (s *starter) start(c base.Cmd) (out base.Out, ok bool) {
	if s.late {
		return out, false
	}
	if !s.deadline.IsZero() {
		left := s.deadline.Sub(s.w.Now())
		if left <= 0 {
			s.late = true
			return out, false
		}
		c.Timeout = left
	}
	ours := s.wait > 0 && (c.Timeout == 0 || s.wait < c.Timeout)
	if ours {
		c.Timeout = s.wait
	}
	c.Unset = append(base.GitVars(), c.Unset...)
	out = s.w.Run(c)
	if errors.Is(out.Err, base.ErrTimeout) {
		s.late, s.waited = true, ours
		return out, false
	}
	return out, true
}

// A segment's words as bash built them. Parse: bash could not split it.
type segWords struct {
	Argv  []string
	Parse bool
}

// words asks bash for the words of each segment. why is set when no answer came that can be trusted: the
// start failed, or the list does not match its own counts. chars: the run reads UTF-8.
func (s *starter) words(segs []string) (words []segWords, chars bool, why string) {
	if s.bad != "" {
		return nil, false, s.bad
	}
	argv := append([]string{"bash", "-p", "-c", wordsScript, "bash", s.root}, segs...)
	out, ok := s.start(base.Cmd{Argv: argv})
	if !ok {
		return nil, false, lateWhy
	}
	if out.Err != nil {
		return nil, false, "bash could not be started to split it into words: " + out.Err.Error()
	}
	const cut = "the word list bash returned does not match its own count"
	if out.Exit != 0 {
		return nil, false, cut
	}
	tok := strings.Split(string(out.Stdout), "\x00")
	if len(tok) < 2 || tok[len(tok)-1] != "" {
		return nil, false, cut
	}
	tok = tok[:len(tok)-1]
	switch tok[0] {
	case "U":
		chars = true
	case "C":
		chars = false
	default:
		return nil, false, cut
	}
	i := 1
	for range segs {
		if i >= len(tok) {
			return nil, false, cut
		}
		if tok[i] == "F" {
			words = append(words, segWords{Parse: true})
			i++
			continue
		}
		if tok[i] != "S" || i+1 >= len(tok) {
			return nil, false, cut
		}
		n, err := strconv.Atoi(tok[i+1])
		if err != nil || n < 0 || strconv.Itoa(n) != tok[i+1] || i+2+n > len(tok) {
			return nil, false, cut
		}
		words = append(words, segWords{Argv: append([]string(nil), tok[i+2:i+2+n]...)})
		i += 2 + n
	}
	if i != len(tok)-1 || tok[i] != "E" {
		return nil, false, cut
	}
	s.chars = chars
	return words, chars, ""
}

// What one run of a command left.
type ran struct {
	Status int
	Stdout []byte
	Whole  bool // the sentinel read back whole: the command did not read its standard input
}

// run runs one command that has been admitted. why is set when it did not run to completion: no verdict
// may be read from it.
func (s *starter) run(command string) (r ran, why string) {
	if s.bad != "" {
		return r, s.bad
	}
	out, ok := s.start(base.Cmd{Argv: []string{"bash", "-p", "-c", runScript, "bash", s.root, command}, Stdin: []byte(sentinel + "\n")})
	if !ok {
		return r, lateWhy
	}
	if out.Err != nil {
		return r, "bash could not be started to run it: " + out.Err.Error()
	}
	status, back := "", ""
	for _, l := range strings.Split(string(out.Stderr), "\n") {
		if v, ok := strings.CutPrefix(l, "status "); ok {
			status = v
		}
		if v, ok := strings.CutPrefix(l, "sentinel "); ok {
			back = v
		}
	}
	n, err := strconv.Atoi(status)
	if status == "" || err != nil || n < 0 {
		return r, "no exit status was recorded -- the subshell died before the command returned"
	}
	if n == 137 || n == 143 {
		return r, "the command exited " + status + ", the status of a kill signal, which a tool can also return on its own, so no verdict is read from it"
	}
	if back != "whole" && back != "read" {
		return r, "no exit status was recorded -- the subshell died before the command returned"
	}
	return ran{Status: n, Stdout: out.Stdout, Whole: back == "whole"}, ""
}

func (s *starter) isDir(p string) bool {
	st, err := s.w.FS.Stat(p)
	return err == nil && st.IsDir
}

// commonDir is the common directory git reports from dir, "" when it reports none.
func (s *starter) commonDir(dir string) string {
	out, ok := s.start(base.Cmd{
		Argv: []string{"git", "-C", dir, "rev-parse", "--path-format=absolute", "--git-common-dir"},
		Env:  bareExplicit,
	})
	if !ok || out.Err != nil || out.Exit != 0 {
		return ""
	}
	return strings.TrimRight(string(out.Stdout), "\n")
}

// sameRepo says whether a `git -C <dir>` directory is this repository's own. A relative one must resolve,
// links followed before any `..` as chdir does, to the physical root or below it, and by stored names
// alone: one asked for by another name is not taken to be under the root. An absolute one need
// not sit under the root: a fence recorded in a linked worktree spells that worktree's path. Either way
// git there must report the root's own common directory, which excludes a nested repository, a foreign
// one, a submodule and a bare one.
func (s *starter) sameRepo(gdir string) bool {
	groot, err := base.PhysicalPath(s.w.FS, s.w.Cwd, s.root)
	if err != nil || !s.isDir(groot) {
		return false
	}
	var gres string
	if strings.HasPrefix(gdir, "/") {
		gres, err = base.PhysicalPath(s.w.FS, s.w.Cwd, gdir)
	} else {
		var held bool
		gres, held, err = base.PhysicalPathHeld(s.w.FS, s.w.Cwd, s.root+"/"+gdir)
		if err == nil && (!held || gres != groot && !strings.HasPrefix(gres, groot+"/")) {
			return false
		}
	}
	if err != nil || !s.isDir(gres) {
		return false
	}
	a := s.commonDir(groot)
	return a != "" && a == s.commonDir(gres)
}

// What the judgement of one command's text came to.
type admission struct {
	Refused string    // why it is refused, "" when admitted
	Class   int       // the scan's class when the scan refused it
	Unrun   string    // why it could not be judged at all
	Chars   bool      // the run reads UTF-8
	Walks   []segWalk // the segments walked, in order
}

// admit judges a command's text and runs nothing of it. With all false it stops at the first refusal; with
// all true every segment is walked whatever an earlier one decided.
func (s *starter) admit(command string, all bool) admission {
	segs, class := scanCommand(command)
	if class != scanClean {
		return admission{Refused: scanRefusal(class), Class: class}
	}
	words, chars, why := s.words(segs)
	if why != "" {
		return admission{Unrun: why}
	}
	a := admission{Chars: chars}
	kind, what := "", ""
	for i, seg := range segs {
		wk := segWalk{Seg: seg, Kind: kindParse, Why: seg}
		if !words[i].Parse {
			wk = walkSegment(seg, words[i].Argv, all, s.sameRepo)
		}
		if s.late {
			return admission{Unrun: lateWhy}
		}
		a.Walks = append(a.Walks, wk)
		if wk.Kind != "" {
			if kind == "" {
				kind, what = wk.Kind, wk.Why
			}
			if !all {
				break
			}
		}
	}
	if kind != "" {
		a.Refused = segRefusal(kind, what)
	}
	return a
}

// A Word is what the checker read one word of a command as.
type Word struct {
	Class string // operand, opt, val, end, num, never, unlisted
	Token string // the option it is, or is the value of; "" for an operand
	Word  string // the word; for a val, the value
}

// A Segment is one stage of a command: its words as bash built them, and what each was read as.
type Segment struct {
	Cmd, Sub string // the command and, for git, its subcommand
	Argv     []string
	Words    []Word
}

// An Admission is the checker's judgement of one command's text.
type Admission struct {
	Admitted bool
	Reason   string // why it is refused
	Unrun    string // why it could not be judged: neither admitted nor refused
	Segments []Segment
}

func segments(walks []segWalk) []Segment {
	var out []Segment
	for _, wk := range walks {
		sg := Segment{Cmd: wk.Cmd, Sub: wk.Sub, Argv: wk.Argv}
		for _, n := range wk.Notes {
			sg.Words = append(sg.Words, Word(n))
		}
		out = append(out, sg)
	}
	return out
}

// Admit says whether the checker would run a command, and why not. It runs nothing of the command. An
// empty root is the World's.
func Admit(w base.World, root, command string) Admission {
	a := newStarter(w, root, time.Time{}).admit(command, false)
	return Admission{Admitted: a.Refused == "" && a.Unrun == "", Reason: a.Refused, Unrun: a.Unrun, Segments: segments(a.Walks)}
}

// A Ran is what RunCommand did with one command.
type Ran struct {
	Refused string // why it was not run; with it nothing was started
	Unrun   string // why it did not run to completion; no verdict may be read from it
	Status  int    // the command's exit status
	Output  []byte // its standard output
}

// RunCommand runs one command the way a derivation runs: admitted first, at the root, on the sentinel, at
// the pinned width. A command that reads its standard input is refused after the fact. A zero deadline is
// none; an empty root is the World's.
func RunCommand(w base.World, root, command string, deadline time.Time) Ran {
	s := newStarter(w, root, deadline)
	a := s.admit(command, false)
	if a.Unrun != "" {
		return Ran{Unrun: a.Unrun}
	}
	if a.Refused != "" {
		return Ran{Refused: a.Refused}
	}
	r, why := s.run(command)
	if why != "" {
		return Ran{Unrun: why}
	}
	if !r.Whole {
		return Ran{Refused: "the command reads its standard input; name the file it reads as an operand"}
	}
	return Ran{Status: r.Status, Output: r.Stdout}
}
