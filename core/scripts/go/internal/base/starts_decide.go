package base

import "strings"

// Starts is what a starts file says (StartsFileEnv): how many commands were started, those of git among them, and what reached into the
// tree that is tested past the test's own reads. The file begins with a line that names the tree. After it, a byte stands for each
// command, a g for git, and a line that begins with ! for each reach.
type Starts struct {
	All, Git int
	Reaches  []string
}

const startsHead = "tree "

// StartsHead is what a starts file holds before its first command.
func StartsHead(tree string) []byte { return []byte(startsHead + tree + "\n") }

// startsTree is the tree that the head of a starts file names; "" for a file with no such head.
func startsTree(head string) string {
	tree, whole := strings.CutSuffix(head, "\n")
	tree, named := strings.CutPrefix(tree, startsHead)
	if !whole || !named || !strings.HasPrefix(tree, "/") {
		return ""
	}
	return tree
}

// ReadStarts reads a starts file; ok is false for one that is not whole.
func ReadStarts(text []byte) (s Starts, ok bool) {
	head, rest, whole := strings.Cut(string(text), "\n")
	if !whole || startsTree(head+"\n") == "" {
		return Starts{}, false
	}
	for rest != "" {
		switch rest[0] {
		case 'g':
			s.Git++
			s.All++
		case '.':
			s.All++
		case '!':
			reach, after, whole := strings.Cut(rest[1:], "\n")
			if !whole {
				return Starts{}, false
			}
			s.Reaches = append(s.Reaches, reach)
			rest = after
			continue
		default:
			return Starts{}, false
		}
		rest = rest[1:]
	}
	return s, true
}

// namesIn is what may name a file in one word of a command, or in the value of a variable: the word whole, and each piece of it that
// holds a slash. A word that begins with a dash may be a flag with its value joined on.
func namesIn(word string) []string {
	names := []string{word}
	for _, piece := range strings.FieldsFunc(word, func(r rune) bool { return strings.ContainsRune(" \t\r\n\"'`=:;,()[]{}<>|&$", r) }) {
		at := strings.Index(piece, "/")
		if at < 0 || piece == word {
			continue
		}
		names = append(names, piece)
	}
	if at := strings.Index(word, "/"); at > 1 && word[0] == '-' {
		names = append(names, word[2:], word[at:]) // -Ia/b and --flag/a/b
	}
	return names
}
