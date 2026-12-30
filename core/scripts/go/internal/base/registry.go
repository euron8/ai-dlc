package base

import (
	"bytes"
	"fmt"
	"maps"
	"sort"
	"strings"
	"sync"
)

// VerbsWord is the runner's own word: `<program> verbs` prints every registered name. No verb may take it.
const VerbsWord = "verbs"

// GroupWord is the runner's other word: `<program> check`, with no more words, runs every registered verb
// whose Group is GroupReleasePush. No verb may be named it; a verb's name may start with it.
const (
	GroupWord        = "check"
	GroupReleasePush = "release-push"
)

var (
	regMu    sync.Mutex
	verbs    = map[string]Verb{}
	mainFunc = map[string]func(w World, args []string) int{}
)

// Register adds a verb. Called from init(); it panics on a duplicate Name, an empty one, the runner's word, or a
// Name that is the first words of another verb's (or has another's as its first words).
func Register(v Verb) {
	regMu.Lock()
	defer regMu.Unlock()
	name := strings.Join(FieldsAwk(v.Name), " ")
	if name == "" || name != v.Name {
		panic(fmt.Sprintf("base.Register: verb name %q is empty or not single-spaced words", v.Name))
	}
	if name == VerbsWord || strings.HasPrefix(name, VerbsWord+" ") {
		panic(fmt.Sprintf("base.Register: %q is the runner's own word", VerbsWord))
	}
	if name == GroupWord {
		panic(fmt.Sprintf("base.Register: %q alone is the runner's own word", GroupWord))
	}
	if v.Group != "" && v.Group != GroupReleasePush {
		panic(fmt.Sprintf("base.Register: verb %q: no group named %q", v.Name, v.Group))
	}
	if v.Run == nil {
		panic(fmt.Sprintf("base.Register: verb %q has no Run", v.Name))
	}
	if _, dup := verbs[name]; dup {
		panic(fmt.Sprintf("base.Register: verb %q registered twice", v.Name))
	}
	if other := prefixClash(name); other != "" {
		panic(fmt.Sprintf("base.Register: verb %q and verb %q: one name is the first words of the other", v.Name, other))
	}
	verbs[name] = v
}

// SetMain sets the function a program that takes no verb runs. Called from init(); args are the command line's.
func SetMain(program string, f func(w World, args []string) int) {
	regMu.Lock()
	defer regMu.Unlock()
	if _, dup := mainFunc[program]; dup {
		panic(fmt.Sprintf("base.SetMain: %q set twice", program))
	}
	mainFunc[program] = f
}

// Names returns every registered verb name, sorted.
func Names() []string {
	regMu.Lock()
	defer regMu.Unlock()
	out := make([]string, 0, len(verbs))
	for n := range verbs {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// Verbs returns every registered verb, in name order.
func Verbs() []Verb {
	names := Names()
	regMu.Lock()
	defer regMu.Unlock()
	out := make([]Verb, 0, len(names))
	for _, n := range names {
		out = append(out, verbs[n])
	}
	return out
}

// prefixClash returns a registered name that is the first words of name, or that name is the first words
// of; "" for none. The caller holds regMu. It runs once for each verb at every start of a program, so it neither
// sorts the names nor splits them.
func prefixClash(name string) string { return wordPrefixOf(name, maps.Keys(verbs)) }

func lookup(name string) (Verb, bool) {
	regMu.Lock()
	defer regMu.Unlock()
	v, ok := verbs[name]
	return v, ok
}

func lookupMain(program string) (func(w World, args []string) int, bool) {
	regMu.Lock()
	defer regMu.Unlock()
	f, ok := mainFunc[program]
	return f, ok
}

// Swap puts v in the registry in place of whatever holds its name and returns a function that puts the
// earlier state back. It exists for basetest.Stub and nothing else calls it.
func Swap(v Verb) (restore func()) {
	regMu.Lock()
	defer regMu.Unlock()
	if v.Name == "" || strings.Join(FieldsAwk(v.Name), " ") != v.Name {
		panic(fmt.Sprintf("base.Swap: verb name %q is empty or not single-spaced words", v.Name))
	}
	if other := prefixClash(v.Name); other != "" {
		panic(fmt.Sprintf("base.Swap: verb %q and verb %q: one name is the first words of the other", v.Name, other))
	}
	old, had := verbs[v.Name]
	verbs[v.Name] = v
	return func() {
		regMu.Lock()
		defer regMu.Unlock()
		if had {
			verbs[v.Name] = old
		} else {
			delete(verbs, v.Name)
		}
	}
}

// Call runs a verb of a HIGHER package by name, in this process, with the caller's World except that Stdout
// and Stderr are buffers. What the verb wrote comes back in Printed and PrintedErr. A name that is not
// registered answers exit 2 with "not built"; a panic in the verb answers exit 2.
func Call(w World, name string, args ...string) (res Result) {
	v, ok := lookup(name)
	if !ok {
		return Result{Exit: 2, PrintedErr: []byte(name + ": not built\n")}
	}
	// A World that came with no Exits (one built by hand) gets one for this call: what the verb adds runs
	// when it returns. Otherwise what it adds runs when the top verb ends.
	var out, errb bytes.Buffer
	w.Stdout, w.Stderr = &out, &errb
	w, own := ensureExits(w)
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(&errb, "%s: panic: %v\n", name, p)
			res = Result{Exit: 2}
		}
		if own && !atExit(w, name) {
			res.Exit, res.Status, res.Reason = 2, "", "" // what the verb found still comes back
		}
		res.Printed, res.PrintedErr = out.Bytes(), errb.Bytes()
	}()
	return checked(v.Run(w, args))
}

// checked holds a verb to the Result contract: a Status only with exit 0, and only "SKIP" with a Reason.
// A verb that breaks it could not be read as a pass, so the result becomes exit 2.
func checked(r Result) Result {
	if r.Exit < 0 || r.Exit > 2 {
		r.Exit = 2
	}
	if r.Status != "" && (r.Status != "SKIP" || r.Exit != 0 || r.Reason == "") {
		r.Exit, r.Status, r.Reason = 2, "", ""
	}
	return r
}
