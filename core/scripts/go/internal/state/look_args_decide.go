package state

import "strings"

// lookArgs is the arguments of a verb: the flags it was given, each once, and the other words.
type lookArgs struct {
	Value map[string]string
	Many  map[string][]string // the values of a flag that may be given again
	Words []string
}

func (a lookArgs) has(flag string) bool { _, ok := a.Value[flag]; return ok }

// The kinds of a flag.
const (
	lookFlagOnly  = iota // takes no value
	lookFlagValue        // takes one, which is not empty
	lookFlagMany         // the same, and may be given again
)

// Flags every look-up takes.
const (
	lookRootFlag   = "--root"
	lookSprintFlag = "--sprint"
)

// lookArgsRead reads a verb's arguments. ok is false for a flag the verb has not, one with no value, and one
// given twice. After `--` every word is a word.
func lookArgsRead(args []string, flags map[string]int) (a lookArgs, ok bool) {
	a = lookArgs{Value: map[string]string{}, Many: map[string][]string{}}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			a.Words = append(a.Words, args[i+1:]...)
			return a, true
		}
		if !strings.HasPrefix(arg, "-") {
			a.Words = append(a.Words, arg)
			continue
		}
		kind, known := flags[arg]
		if !known {
			return a, false
		}
		value := ""
		if kind != lookFlagOnly {
			if i++; i >= len(args) || args[i] == "" {
				return a, false
			}
			value = args[i]
		}
		if kind == lookFlagMany {
			a.Many[arg] = append(a.Many[arg], value)
			continue
		}
		if a.has(arg) {
			return a, false
		}
		a.Value[arg] = value
	}
	return a, true
}

// lookPlainName says whether a word can be a file's name with something put before or after it.
func lookPlainName(s string) bool {
	return s != "" && s != "." && s != ".." && !strings.ContainsAny(s, "/\n\x00")
}
