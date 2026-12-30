package derive

import (
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// Which words of a command name files, and whether one of them is an upstream-owned file. The words come
// from the checker's own walk, never from a second parser.

// cdNorm normalises a relative path as text: . and empty components dropped, a/.. resolved. "" is the
// root. ok is false when it climbs above the root.
func cdNorm(p string) (string, bool) {
	var parts []string
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			if len(parts) == 0 {
				return "", false
			}
			parts = parts[:len(parts)-1]
		default:
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "/"), true
}

var plainWordRE = regexp.MustCompile(`^[A-Za-z0-9_./-]+$`)

// The first words that may change the directory or run another command: after one, nothing of a chain is
// explained, because every operand is read as if it were relative to the root.
var chainStops = base.FieldsAwk("cd pushd popd builtin command eval exec source . time if then elif else while until do for case select function coproc")

const spaceSet = " \t\n\v\f\r"

// firstWord is a segment's first blank-delimited token with its quote characters and backslashes deleted,
// read from the raw text and never evaluated.
func firstWord(trimmed string) string {
	w := trimmed
	if i := strings.IndexAny(w, spaceSet); i >= 0 {
		w = w[:i]
	}
	return strings.NewReplacer(`"`, "", "'", "", `\`, "").Replace(w)
}

// andOr is the and-or state the next `cd` reads after a segment that ended in op: kept by &&, broken by ||,
// reset at ; and & and the end.
func andOr(state bool, op string) bool {
	switch op {
	case "&&":
		return state
	case "||":
		return false
	}
	return true
}

// carriedDir is the directory a segment's `cd` moves to, under the prefix already carried: only where its
// raw text is exactly `cd <dir>`, the directory a plain relative path that does not climb above the root.
func carriedDir(prefix, trimmed string, argv []string) (string, bool) {
	if len(argv) != 2 || trimmed != "cd "+argv[1] {
		return "", false
	}
	d := argv[1]
	if strings.HasPrefix(d, "-") || strings.HasPrefix(d, "/") || !plainWordRE.MatchString(d) {
		return "", false
	}
	if prefix != "" {
		d = prefix + "/" + d
	}
	return cdNorm(d)
}

// prefixOperands rewrites a walk's operands as they read from the root when its command runs in the
// carried directory. An absolute word and a `-` (standard input) are left; option values are never touched.
func prefixOperands(wk *segWalk, prefix string) {
	for i, n := range wk.Notes {
		if n.Class != "operand" || n.Word == "-" || strings.HasPrefix(n.Word, "/") {
			continue
		}
		w := prefix + "/" + n.Word
		if norm, ok := cdNorm(w); ok {
			w = norm
			if w == "" {
				w = "."
			}
		}
		wk.Notes[i].Word = w
	}
}

// revPath is the path of a <rev>:<path> word: an index stage prefix :[0-3]: or a bare leading colon is
// dropped, else everything through the first colon. A word with no colon is itself.
func revPath(w string) string {
	if len(w) >= 3 && w[0] == ':' && w[1] >= '0' && w[1] <= '3' && w[2] == ':' {
		return w[3:]
	}
	if strings.HasPrefix(w, ":") {
		return w[1:]
	}
	if i := strings.IndexByte(w, ':'); i >= 0 {
		return w[i+1:]
	}
	return w
}

// collapseDots removes each seg/.. pair of a relative path as text. link is set when a removed segment is
// a symbolic link: git resolves .. physically, so past a linked segment the text can name the wrong file.
func collapseDots(p string, isLink func(rel string) bool) (string, bool) {
	if strings.HasPrefix(p, "/") || !strings.Contains(p, "..") {
		return p, false
	}
	var parts []string
	link := false
	for _, s := range strings.Split(p, "/") {
		switch s {
		case "", ".":
		case "..":
			if len(parts) > 0 && parts[len(parts)-1] != ".." {
				if isLink != nil && isLink(strings.Join(parts, "/")) {
					link = true
				}
				parts = parts[:len(parts)-1]
			} else {
				parts = append(parts, "..")
			}
		default:
			parts = append(parts, s)
		}
	}
	return strings.Join(parts, "/"), link
}

// askedWords is every word of a command that may name a file it reads: each operand, and the value of
// -f or --file. A `git -C <dir>` segment reads its operands relative to <dir>, so its words are taken from
// its argv instead: each -C value is joined (a later relative one under the earlier), the subcommand is
// skipped, and every later non-option word is asked with the directory in front. The directory itself is
// never asked: it is where a command runs, not what it reads. A <rev>:<path> word's path is resolved by
// git from the root, so it is asked without the directory unless it starts ./ or ../. forced is set when a
// collapsed seg/.. crossed a symbolic link: such a word is treated as naming an upstream-owned file.
func askedWords(segs []Segment, isLink func(rel string) bool) (words []string, forced bool) {
	for _, sg := range segs {
		a := sg.Argv
		if !(len(a) >= 3 && a[0] == "git" && a[1] == "-C") {
			for _, w := range sg.Words {
				if w.Class == "operand" || (w.Class == "val" && (w.Token == "-f" || w.Token == "--file")) {
					words = append(words, w.Word)
				}
			}
		}
		if len(a) < 2 || a[0] != "git" {
			continue
		}
		rest, dir := a[1:], ""
	opts:
		for len(rest) > 0 {
			switch {
			case rest[0] == "-C":
				if len(rest) < 2 {
					break opts
				}
				if strings.HasPrefix(rest[1], "/") || dir == "" {
					dir = rest[1]
				} else {
					dir = strings.TrimSuffix(dir, "/") + "/" + rest[1]
				}
				rest = rest[2:]
			case rest[0] == "-c":
				if len(rest) < 2 {
					break opts
				}
				rest = rest[2:]
			case strings.HasPrefix(rest[0], "-"):
				rest = rest[1:]
			default:
				break opts
			}
		}
		if dir == "" || len(rest) == 0 {
			continue
		}
		under := strings.TrimSuffix(dir, "/") + "/"
		for _, w := range rest[1:] {
			if w == "" || strings.HasPrefix(w, "-") {
				continue
			}
			p := under + w
			if strings.Contains(w, ":") {
				p = revPath(w)
				if rel, ok := strings.CutPrefix(p, "./"); ok {
					p = under + rel
				} else if strings.HasPrefix(p, "../") {
					p = under + p
				}
			}
			cp, link := collapseDots(p, isLink)
			forced = forced || link
			words = append(words, cp)
		}
	}
	return words, forced
}

// PathWords is every word of a command's segments that may name a file the command reads.
func PathWords(segs []Segment) []string {
	words, _ := askedWords(segs, nil)
	return words
}

var bracketClass = regexp.MustCompile(`\[[^]]*\]`)

// readsCore says whether one of the asked words names an upstream-owned file or directory. Text forms
// only: existence is never tested, because a pull deletes such files. A word with no slash is skipped only
// when every pattern of the set carries a slash outside a bracket class. A directory counts when
// `<word>/` opens a pattern. isCore is the membership test of the set.
func readsCore(words []string, root string, globs []string, isCore func(path string) bool) bool {
	slashless := true
	for _, g := range globs {
		if !strings.Contains(bracketClass.ReplaceAllString(g, ""), "/") {
			slashless = false
		}
	}
	for _, w := range words {
		for _, t := range []string{w, revPath(w)} {
			if t == "" || strings.HasPrefix(t, "-") {
				continue
			}
			t = strings.TrimPrefix(t, root+"/")
			bare := strings.TrimSuffix(t, "/")
			if !strings.Contains(bare, "/") && slashless {
				continue
			}
			for _, g := range globs {
				if strings.HasPrefix(g, bare+"/") {
					return true
				}
			}
			if isCore(t) || isCore(bare+"/") {
				return true
			}
		}
	}
	return false
}
