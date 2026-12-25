package jointest

import (
	"regexp"
	"strings"

	"ai-dlc/internal/base"
)

// goTree is where the entry files are, from the root of a project with AI/DLC installed. Built from its
// parts so that this file does not itself name a command.
var goTree = strings.Join([]string{"scripts", "ai-dlc", "go"}, "/") + "/"

// Programs are the five programs; VerbPrograms are the three whose words are verbs.
var (
	Programs     = []string{"ai-dlc", "ai-dlc-hook", "ai-dlc-push", "ai-dlc-update", "ai-dlc-release"}
	VerbPrograms = []string{"ai-dlc", "ai-dlc-update", "ai-dlc-release"}
)

// commandRE finds one entry-file path and the rest of its line: the program name is everything up to the
// first character that cannot be part of a file name.
var commandRE = regexp.MustCompile(regexp.QuoteMeta(goTree) + `([A-Za-z0-9_-]+)`)

var wordRE = regexp.MustCompile(`^[a-z][a-z0-9-]*$`)

// Command is one place a file names an entry file.
type Command struct {
	Line    int
	Program string
	Words   []string // the plain words that follow, up to the first that is not a plain word
	Bad     string   // the first thing after the program when it is neither a plain word nor left unjudged
}

// FindCommands lists every place the text names an entry file.
//   - A shell line that ends in a backslash goes on in the next line: the two are one command, at the first
//     line's number.
//   - The path may be quoted: its closing quote is not part of what follows.
//   - A word ends at white space. A word in quotes is the word inside. Closing punctuation and quote marks at
//     a word's end are dropped and end the command, so prose that ends a sentence on a command reads as the
//     command.
//   - The first thing after the program is left unjudged when it is a placeholder (`<verb>`) or a shell
//     variable (`"$@"`): neither says which verb runs. Anything else that is not a plain word (a flag, a
//     capital, an underscore, a shell operator) is kept in Bad: a command, not a verb.
func FindCommands(text string) []Command {
	var out []Command
	lines := strings.Split(text, "\n")
	for i := 0; i < len(lines); i++ {
		first, line := i, lines[i]
		for strings.HasSuffix(line, `\`) && i+1 < len(lines) {
			i++
			line = strings.TrimSuffix(line, `\`) + " " + lines[i]
		}
		locs := commandRE.FindAllStringSubmatchIndex(line, -1)
		for k, m := range locs {
			c := Command{Line: first + 1, Program: line[m[2]:m[3]]}
			end := len(line)
			if k+1 < len(locs) {
				end = locs[k+1][0] // the next command on the line starts its own words
			}
			rest := line[m[1]:end]
			if rest != "" && (rest[0] == '"' || rest[0] == '\'') {
				rest = rest[1:]
			}
			if rest != "" && rest[0] != ' ' && rest[0] != '\t' {
				rest = "" // the name ran straight into something else: no words follow
			}
			for n, w := range base.FieldsAwk(rest) {
				w = unquoted(w)
				plain := strings.TrimRight(w, "`'\".,;:)]}")
				if !wordRE.MatchString(plain) {
					if n == 0 && !unjudged(w) {
						c.Bad = w
					}
					break
				}
				c.Words = append(c.Words, plain)
				if plain != w {
					break // punctuation closed the command
				}
			}
			out = append(out, c)
		}
	}
	return out
}

// unquoted is a word without the one pair of quote marks around it, if it has one.
func unquoted(w string) string {
	if len(w) >= 2 && (w[0] == '"' || w[0] == '\'') && w[len(w)-1] == w[0] {
		return w[1 : len(w)-1]
	}
	return w
}

// unjudged: a placeholder or a shell variable stands for a word this reader cannot know.
func unjudged(w string) bool {
	w = strings.TrimLeft(w, `"'`)
	return strings.HasPrefix(w, "<") || strings.HasPrefix(w, "$")
}

// Judge says what is wrong with one command, or "" for nothing. registry holds each verb program's names;
// starts reports whether words begin with one of names. A program that takes no verb (the hook and push
// programs) is read against the pipeline program's list: the three link the same packages, so the list is
// the same. `launch` is followed by a program's name.
func Judge(c Command, registry map[string][]string, starts func(names, words []string) bool) string {
	if c.Program == "launch" {
		if len(c.Words) == 0 {
			if c.Bad != "" && c.Bad != "--build" {
				return "launch is followed by `" + c.Bad + "`, which is no program"
			}
			return ""
		}
		for _, p := range Programs {
			if c.Words[0] == p {
				return ""
			}
		}
		return "launch is followed by `" + c.Words[0] + "`, which is no program"
	}
	known := false
	for _, p := range Programs {
		known = known || p == c.Program
	}
	if !known {
		if !strings.HasPrefix(c.Program, "ai-dlc") {
			return "" // another file or directory of the Go tree (go.mod, internal/, cmd/): not a command
		}
		return "`" + c.Program + "` is no program of ours"
	}
	if c.Bad != "" {
		for _, p := range VerbPrograms {
			if p == c.Program {
				return "`" + c.Program + "` is followed by `" + c.Bad + "`, which is no verb"
			}
		}
	}
	if len(c.Words) == 0 {
		return "" // the entry file is named, not run with a verb
	}
	names, ok := registry[c.Program]
	if !ok {
		names = registry["ai-dlc"]
	}
	if !starts(names, c.Words) {
		return "`" + c.Program + " " + strings.Join(c.Words, " ") + "` starts with no verb of that program"
	}
	return ""
}

// leftAlone reports whether a tracked path is one of the records the cutover leaves alone: history that
// nobody rewords. A plan is left alone when it is archived or its head says it is closed (closedPlan).
func leftAlone(path string) bool {
	if path == "CHANGELOG.md" || path == "docs/"+"backlog.archive.md" {
		return true
	}
	for _, d := range []string{"docs/analysis/", "docs/reviews/", "docs/poc/", "docs/plans/archive/"} {
		if strings.HasPrefix(path, d) {
			return true
		}
	}
	// The old version notes: docs/v<digit>....md
	if rest, ok := strings.CutPrefix(path, "docs/v"); ok && rest != "" && rest[0] >= '0' && rest[0] <= '9' && !strings.Contains(rest, "/") {
		return true
	}
	return false
}

var closedRE = regexp.MustCompile(`\b(DISCHARGED|SPENT|CLOSED|SUPERSEDED|DO NOT EXECUTE)\b`)

// closedPlan reports whether a plan's head carries a closed banner: one of the words above in its first
// twelve lines.
func closedPlan(path, text string) bool {
	if !strings.HasPrefix(path, "docs/plans/") {
		return false
	}
	lines := strings.SplitN(text, "\n", 13)
	if len(lines) > 12 {
		lines = lines[:12]
	}
	return closedRE.MatchString(strings.Join(lines, "\n"))
}
