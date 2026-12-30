package base

import (
	"iter"
	"slices"
	"strings"
)

// pickVerb returns the registered name that the leading words of args spell, and how many words it took.
// A verb is matched by its exact name: no registered name is the first words of another (Register refuses
// that), so at most one name can match. A list in which two names match is not a registry's, and no verb
// is picked from it. n is 0 for no verb.
func pickVerb(names []string, args []string) (name string, n int) {
	for _, cand := range names {
		words := FieldsAwk(cand)
		if cand == GroupWord {
			continue // the runner's word, listed by `verbs` beside the names: no verb
		}
		if len(words) == 0 || len(words) > len(args) {
			continue
		}
		ok := true
		for i, w := range words {
			if args[i] != w {
				ok = false
				break
			}
		}
		if !ok {
			continue
		}
		if n != 0 && cand != name {
			return "", 0
		}
		name, n = cand, len(words)
	}
	return name, n
}

// wordPrefixOf returns the name that clashes with name: one is the other's first words, whole words, and the
// two are not the same name. Of several it is the first in the order of their bytes, in whatever order names
// gives them. "" for none. Every name is single-spaced words, as Register and Swap take no other.
func wordPrefixOf(name string, names iter.Seq[string]) string {
	clash := ""
	for other := range names {
		if (firstWordsOf(name, other) || firstWordsOf(other, name)) && (clash == "" || other < clash) {
			clash = other
		}
	}
	return clash
}

// firstWordsOf says whether short is the first words of long and not all of them.
func firstWordsOf(short, long string) bool {
	return short != "" && len(short) < len(long) && long[len(short)] == ' ' && long[:len(short)] == short
}

// StartsWithVerb says whether the words begin with one of the names: what the "a file names a verb" join
// asks of a command written in a step or role file.
func StartsWithVerb(names []string, words []string) bool {
	if len(words) == 1 && words[0] == VerbsWord {
		return true
	}
	if len(words) == 1 && words[0] == GroupWord {
		for _, n := range names {
			if n == GroupWord {
				return true // the program has verbs in the group: the word alone runs them
			}
		}
		return false
	}
	_, n := pickVerb(names, words)
	return n > 0
}

func noVerbText(program string, args []string) string {
	if len(args) == 0 {
		return program + ": no verb given; `" + program + " " + VerbsWord + "` lists them"
	}
	return program + ": no verb starts `" + strings.Join(args, " ") + "`; `" + program + " " + VerbsWord + "` lists them"
}

func splitWords(s string) []string { return FieldsAwk(s) }

// commandEnv is the environment a command starts with: env less every variable of the names in unset, then add.
// A name matches whole, never as a prefix of a longer name. It is a slice of its own, made once at its full size:
// env is not written to. It is never nil, which a start of a command would read as "inherit everything".
func commandEnv(env, unset, add []string) []string {
	out := make([]string, 0, len(env)+len(add))
	for _, kv := range env {
		name, _, _ := strings.Cut(kv, "=")
		if !slices.Contains(unset, name) {
			out = append(out, kv)
		}
	}
	return append(out, add...)
}

// holderFromFiles reads what a lock's two files say. pidText is the pid file (the pid alone on one line; an
// older two-line file is read by its first line), startText the start file ("" when there is none: the
// holder is then judged on its pid alone). pid is 0 when no pid can be read.
func holderFromFiles(pidText, startText string) (pid int, started int64) {
	first, _, _ := strings.Cut(TrimSpaceC(pidText), "\n")
	for _, r := range TrimSpaceC(first) {
		if r < '0' || r > '9' {
			return 0, 0
		}
		pid = pid*10 + int(r-'0')
		if pid > 1<<30 {
			return 0, 0
		}
	}
	if pid <= 0 {
		return 0, 0
	}
	for _, r := range TrimSpaceC(startText) {
		if r < '0' || r > '9' {
			return pid, 0
		}
		started = started*10 + int64(r-'0')
		if started > 1<<50 {
			return pid, 0
		}
	}
	return pid, started
}

// verbsLines is what `<program> verbs` prints: every registered name, and the runner's word `check` among
// them, in order, when the program has a verb in the group that word runs. names is sorted.
func verbsLines(names []string, group bool) []string {
	if !group {
		return names
	}
	out := make([]string, 0, len(names)+1)
	placed := false
	for _, n := range names {
		if !placed && n > GroupWord {
			out = append(out, GroupWord)
			placed = true
		}
		out = append(out, n)
	}
	if !placed {
		out = append(out, GroupWord)
	}
	return out
}
