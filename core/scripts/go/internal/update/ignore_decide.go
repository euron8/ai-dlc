package update

import (
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"ai-dlc/internal/base"
)

// The words a path's state is told in. Only the first two leave it alone.
const (
	ignoreSeen   = "seen"   // git does not ignore it, or tracks it
	ignoreExact  = "exact"  // ignored by its own exact path: the project keeps it untracked on purpose
	ignoreHidden = "hidden" // ignored by any other pattern
)

// ignoreAlways is the files an install writes once beside those the contract declares.
func ignoreAlways() []string {
	const skill = ".claude/skills/ai-dlc/"
	return []string{skill + "extensions/README" + ".md", skill + "overrides/README" + ".md", "docs/ai-dlc-feedback" + ".md"}
}

// ignoreKey is one top-level `consumer_<word>_file:` key of the contract: a file made once and left to the project.
type ignoreKey struct{ Word, Path string }

// ignorePopulation is every file an install writes once and leaves to the project: those the contract names, then
// the three that are always written.
func ignorePopulation(contract []byte) ([]string, error) {
	keys, err := ignoreKeys(contract)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, k := range keys {
		out = append(out, k.Path)
	}
	return append(out, ignoreAlways()...), nil
}

// ignoreKeys reads those keys. A contract with none, or with one whose value is no plain path, is an error.
func ignoreKeys(contract []byte) ([]ignoreKey, error) {
	if strings.ContainsRune(string(contract), 0) || !utf8.Valid(contract) {
		return nil, errors.New("it is not UTF-8 text")
	}
	var out []ignoreKey
	for _, l := range strings.Split(string(contract), "\n") {
		key, v, ok := strings.Cut(l, ":")
		word, isKey := strings.CutPrefix(key, "consumer_")
		word, isFile := strings.CutSuffix(word, "_file")
		if !ok || !isKey || !isFile || strings.ContainsFunc(word, func(r rune) bool { return r > 0x7F || !base.IsAlnumC(byte(r)) && r != '_' }) {
			continue
		}
		v = base.TrimSpaceC(v)
		if err := applyPathFault(v); err != nil {
			return nil, fmt.Errorf("its key %s: %w", key, err)
		}
		if strings.ContainsAny(v, "\"'#") || strings.ContainsFunc(v, func(r rune) bool { return r > 0x7F && base.IsSpaceEither(r) }) {
			return nil, fmt.Errorf("its key %s holds more than a bare path: %q", key, v)
		}
		out = append(out, ignoreKey{Word: word, Path: v})
	}
	if len(out) == 0 {
		return nil, errors.New("it declares no consumer_<word>_file: key, so there is nothing to check")
	}
	return out, nil
}

// ignoreRule reads what `git check-ignore -v` prints for an ignored path: "<file>:<line>:<pattern>", a tab, the
// path. exact: the pattern is the path itself, or the path after a "/".
func ignoreRule(printed, rel string) (rule string, exact, ok bool) {
	rule, _, ok = strings.Cut(printed, "\t")
	if !ok || rule == "" {
		return "", false, false
	}
	parts := strings.SplitN(rule, ":", 3)
	if len(parts) < 3 {
		return "", false, false
	}
	return rule, parts[2] == rel || parts[2] == "/"+rel, true
}

// ignoreAdd stages one ignored file by its name: git reads no pattern and no sign of its own in it.
func ignoreAdd(rel string) string { return "git --literal-pathspecs add -f -- " + nextQuote(rel) }

// ignoreUnknown says how to find out about a file that git was not able to judge.
func ignoreUnknown(rel, cause string) string {
	return "whether git ignores it could not be told (" + cause + "): run `git --literal-pathspecs status --short --ignored -uall -- " + nextQuote(rel) +
		"`, and where that marks the file with !!, commit it with `" + ignoreAdd(rel) + "`"
}

// ignoreTreeFiles is the paths of one `git ls-files -z` list that the other does not hold.
func ignoreTreeFiles(listed, but string) (files []string) {
	left := pullSet(strings.Split(but, "\x00"))
	for _, path := range strings.Split(listed, "\x00") {
		if path != "" && !left[path] {
			files = append(files, path)
		}
	}
	return files
}

// ignoreTreeRemedy is of files of the Go tree that git ignores.
func ignoreTreeRemedy(files []string) string {
	return fmt.Sprintf("IGNORED HERE: %d file(s) of it, %s among them, so a commit leaves them out and no other checkout can build the programs. Put them in with `%s` and commit.",
		len(files), base.ShownName(files[0]), ignoreAdd(applyGoTreeRel))
}

// ignoreRemedy says what a hidden path means and the two ways out.
func ignoreRemedy(rel, rule string) string {
	s := "IGNORED HERE (" + base.ShownName(rule) + "): `git add -A` skips this path and a plain `git add` of it is refused, so no other checkout will have it. Commit it with `" +
		ignoreAdd(rel) + "`."
	if strings.ContainsAny(rel, `\*?[`) || strings.HasPrefix(rel, "!") || strings.HasPrefix(rel, "#") || strings.HasSuffix(rel, " ") || base.ShownName(rel) != rel {
		return s // git reads such a line as a pattern, or not at all, so there is no exact line for it
	}
	return s + " Or, to keep it untracked on purpose, ignore it by its exact path: the line `" + rel +
		"` after every other pattern of .gitignore that matches it, and no pattern that ignores a directory above it."
}
