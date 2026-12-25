package base

import "strings"

// pickVerb returns the registered name that the leading words of args spell, and how many words it took.
// The longest name wins, so "round wait" is found before a verb named "round". n is 0 for no verb.
func pickVerb(names []string, args []string) (name string, n int) {
	for _, cand := range names {
		words := strings.Fields(cand)
		if len(words) > len(args) || len(words) <= n {
			continue
		}
		ok := true
		for i, w := range words {
			if args[i] != w {
				ok = false
				break
			}
		}
		if ok {
			name, n = cand, len(words)
		}
	}
	return name, n
}

// StartsWithVerb says whether the words begin with one of the names: what the "a file names a verb" join
// asks of a command written in a step or role file.
func StartsWithVerb(names []string, words []string) bool {
	if len(words) == 1 && words[0] == VerbsWord {
		return true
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

func splitWords(s string) []string { return strings.Fields(s) }

// envWithout is an environment less every variable of the given names: what a command starts from when it
// must not inherit them. A name matches whole, never as a prefix of a longer name.
func envWithout(env, names []string) []string {
	if len(names) == 0 {
		return env
	}
	drop := map[string]bool{}
	for _, n := range names {
		drop[n] = true
	}
	var out []string
	for _, kv := range env {
		name := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			name = kv[:i]
		}
		if !drop[name] {
			out = append(out, kv)
		}
	}
	return out
}
