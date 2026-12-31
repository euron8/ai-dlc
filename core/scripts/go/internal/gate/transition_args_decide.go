package gate

import (
	"fmt"
	"slices"
	"strings"

	"ai-dlc/internal/base"
)

// transitionAsk is one gate of one story, as the command line names it.
type transitionAsk struct {
	Index, Gate, Pass, Sprint string // name the plan
	Worktree, Base, Story     string
	Transcripts               string
	Repaired                  []string // gate 3 alone: the core checks repaired for this story, each once
}

// The gates of a transition.
const (
	transitionOne   = "1"
	transitionTwo   = "2"
	transitionThree = "3"
	transitionClose = "close"
)

// transitionParse reads the command line. named says that every word is understood and the index, gate, pass and
// sprint are whole, so that the caller named the plan at that path; fault is what is wrong, there or in the rest.
func transitionParse(args []string) (a transitionAsk, named bool, fault string) {
	into := map[string]*string{"--pass": &a.Pass, "-C": &a.Worktree, "--base": &a.Base, "--sprint": &a.Sprint,
		"--story-file": &a.Story, "--transcript-dir": &a.Transcripts}
	given := map[string]bool{}
	unclear := false // whether the caller meant this plan
	say := func(format string, v ...any) {
		if fault == "" {
			fault = fmt.Sprintf(format, v...)
		}
	}
	var words []string
	for i := 0; i < len(args); i++ {
		at, flag := into[args[i]]
		switch {
		case args[i] == armsRepairedFlag && i+1 == len(args):
			say("%s needs a value", args[i])
			unclear = true
		case args[i] == armsRepairedFlag:
			i++
			if args[i] == "" || strings.ContainsAny(args[i], "\n\x00") {
				say("%s takes a check id", armsRepairedFlag)
			} else if !slices.Contains(a.Repaired, args[i]) {
				a.Repaired = append(a.Repaired, args[i])
			}
		case !flag && strings.HasPrefix(args[i], "-"):
			say("unknown flag %s", args[i])
			unclear = true
		case !flag:
			words = append(words, args[i])
		case i+1 == len(args):
			say("%s needs a value", args[i])
			unclear = true
		case given[args[i]]:
			say("%s is given twice", args[i])
			unclear = unclear || args[i] == "--pass" || args[i] == "--sprint"
			i++
		default:
			given[args[i]] = true
			i++
			*at = args[i]
		}
	}
	if len(words) > 2 {
		say("unexpected argument %s", words[2])
		unclear = true
	}
	words = append(words, "", "")
	a.Index, a.Gate = words[0], words[1]
	if !given["--pass"] {
		a.Pass = "1"
	}
	if why := transitionNameFault(a); why != "" {
		return a, false, why
	}
	if unclear {
		return a, false, fault
	}
	if fault == "" {
		fault = transitionRestFault(a)
	}
	return a, true, fault
}

// transitionNameFault is what is wrong with the four values that name a plan. A pass or a sprint with a zero in
// front, and an index that opens with a dot, would name a plan no reader finds.
func transitionNameFault(a transitionAsk) string {
	switch {
	case !contains([]string{transitionOne, transitionTwo, transitionThree, transitionClose}, a.Gate):
		return fmt.Sprintf("the gate must be 1, 2, 3 or close, not '%s'", a.Gate)
	case !transitionIndexOK(a.Index):
		return fmt.Sprintf("story index '%s' is not one path component of letters, digits, '.', '_' and '-' that opens with a letter, a digit or '_'", a.Index)
	case !isDigits(a.Pass) || a.Pass[0] == '0' || len(a.Pass) > 9:
		return fmt.Sprintf("--pass takes a positive number, not '%s'", a.Pass)
	case !isDigits(a.Sprint) || a.Sprint[0] == '0' && a.Sprint != "0" || len(a.Sprint) > 9:
		return fmt.Sprintf("--sprint takes the sprint number, not '%s'", a.Sprint)
	}
	return ""
}

func transitionIndexOK(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		letter := c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '_'
		if !letter && (i == 0 || c != '.' && c != '-') {
			return false
		}
	}
	return s != ""
}

// transitionRestFault is what is wrong with the other values.
func transitionRestFault(a transitionAsk) string {
	for _, v := range [][2]string{{"-C", a.Worktree}, {"--base", a.Base}, {"--story-file", a.Story}, {"--transcript-dir", a.Transcripts}} {
		if v[1] == "" && v[0] != "--transcript-dir" {
			return v[0] + " is required"
		}
		if strings.ContainsAny(v[1], "\n\x00") {
			return v[0] + " holds a line end or a NUL"
		}
	}
	switch {
	case !valueOK("BASE", a.Base):
		return fmt.Sprintf("--base '%s' is no name of a commit", a.Base)
	case !transitionStoryOK(a.Story):
		return fmt.Sprintf("--story-file '%s' is no path below the worktree's top", base.ShownName(a.Story))
	case strings.ContainsAny(a.Story[strings.LastIndexByte(a.Story, '/')+1:], `|[\`):
		return fmt.Sprintf("--story-file '%s': a story file's name holds no '|', '[' or '\\', for a review that names it could not be told from another's; rename the file", base.ShownName(a.Story))
	case a.Gate == transitionThree && a.Transcripts == "":
		return "gate 3 needs --transcript-dir: Check 2a holds the operator citations against that corpus"
	case a.Gate != transitionThree && len(a.Repaired) > 0:
		return armsRepairedFlag + " is taken at gate 3 alone"
	}
	return ""
}

// transitionStoryOK says whether a story file is named by plain steps down from the top: the same words name the
// file at a commit, in the worktree and in the project's root.
func transitionStoryOK(s string) bool {
	for _, step := range strings.Split(s, "/") {
		if step == "" || step == "." || step == ".." {
			return false
		}
	}
	return s[0] != '-'
}

// transitionNextLine is the command for another gate of the same story. pass goes in as it is, a number or the
// words for one the lead has to find; "" names none. A gate 3 with no transcript directory to name shows where it
// goes, as the merges' own line for a gate 3 does.
func transitionNextLine(a transitionAsk, gate, pass, worktree string) string {
	words := []string{a.Index, gate}
	if pass != "" {
		words = append(words, "--pass", pass)
	}
	words = append(words, "-C", ShellWord(worktree), "--base", ShellWord(a.Base), "--sprint", a.Sprint, "--story-file", ShellWord(a.Story))
	switch {
	case a.Transcripts != "":
		words = append(words, "--transcript-dir", ShellWord(a.Transcripts))
	case gate == transitionThree:
		words = append(words, "--transcript-dir", "<transcript dir>")
	}
	if gate == transitionThree {
		words = append(words, repairedWords(a.Repaired)...)
	}
	return Command(TransitionVerb, words...)
}
