package checks

import (
	"bytes"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// CarriedVerb asks whether a re-review answers every Critical and Important finding of the pass before it, and
// lists those findings.
const CarriedVerb = "check carried-findings"

func init() {
	base.Register(base.Verb{
		Name:  CarriedVerb,
		Usage: "<pass M-1 review> <pass M review> | --list <pass M-1 review> | --classes <pass M-1 review>",
		Run:   Carried,
	})
}

// Carried is the verb, in its three forms.
//
// `--list` prints the carry string of every finding of a review, one a line, and nothing else on Stdout.
// `--classes` prints `<class>\t<carry string>\t<files>` for every finding that is not handed to another shard, and
// gives the same rows, joined by newlines, in Values["classes"]. Either answers exit 1 with Values["outcome"]
// "uncarryable" when a finding cannot be carried; `--classes` then prints no row and sets no "classes".
func Carried(w base.World, args []string) base.Result {
	if len(args) == 2 {
		switch args[0] {
		case "--list":
			return CarriedList(w, args[1:])
		case "--classes":
			return carriedClasses(w, args[1:])
		}
	}
	return CarriedPair(w, args)
}

// carriedReview is a review file as it was read.
type carriedReview struct {
	name string // as the caller wrote it
	path string // where it is, links in its directory followed
	data []byte
}

func carriedDir(file string) string {
	if i := strings.LastIndex(file, "/"); i > 0 {
		return file[:i]
	}
	return "/"
}

func carriedRead(w base.World, what, name string) (r carriedReview, refused string) {
	refused = what + " " + name + " is not a readable file"
	if st, err := w.FS.Stat(name); name == "" || err != nil || !st.IsRegular {
		return r, refused
	}
	path, err := checksAskedFile(w, w.Cwd, name)
	if err != nil {
		return r, refused
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return r, refused
	}
	return carriedReview{name, path, data}, ""
}

// carriedText refuses a review with a NUL byte: what follows one in a line is not read alike by every reader.
func (r carriedReview) carriedText() (refused string) {
	if bytes.IndexByte(r.data, 0) >= 0 {
		return r.name + " holds a NUL byte, so it is not a text file"
	}
	return ""
}

func carriedRefuse(w base.World, why string) base.Result { return checksRefuse(w, "REFUSED: %s", why) }

// carriedSay writes what is said on Stderr, the failures first.
func carriedSay(w base.World, fails, notes []string) {
	for _, l := range append(append([]string{}, fails...), notes...) {
		checksSay(w.Stderr, "%s", l)
	}
}

func (r carriedRepo) carriedNotes() []string {
	if r.loose == "" {
		return nil
	}
	return []string{fmt.Sprintf("NOTE: %s/%s is %s in %s, so no commit on HEAD adds it and there is no epoch; the rule binds", r.top, r.loose, r.why, r.top)}
}

// carriedFrom reads a prior's findings. The prior is held to the heading form when it carries a reviewed sha and
// was not added by a commit from before the rule. Only the older program's epoch lets a prior off: where the module
// alone brought the rule, every review with a reviewed sha is held. refused is why git does not say when it was added.
func carriedFrom(w base.World, repo carriedRepo, prior carriedReview) (priors []carriedPrior, refused string) {
	held := carriedMarked(prior.data)
	if held && repo.older {
		_, before, no := repo.carriedBefore(w, prior.path)
		if no != "" {
			return nil, no
		}
		held = !before
	}
	return carriedPriors(prior.data, held), ""
}

// CarriedPair checks a pair: args are the review of pass M-1 and the review of pass M. Exit 0 when every finding
// of the first is answered in the second, 1 when one is not, 2 when it could not be asked; SKIP `pre-adoption`
// for a pass from before the rule. On exit 1 the first line on Stderr is a failure, on exit 2 the refusal.
func CarriedPair(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return base.Usage(w, CarriedVerb)
	}
	prior, no := carriedRead(w, "prior review", args[0])
	if no != "" {
		return carriedRefuse(w, no)
	}
	cur, no := carriedRead(w, "review", args[1])
	if no != "" {
		return carriedRefuse(w, no)
	}
	repo, no := carriedLocate(w, cur.path)
	if no != "" {
		return carriedRefuse(w, no)
	}
	skip := base.Result{Status: "SKIP", Reason: "pre-adoption"}
	why, no := repo.carriedPending(w, cur.path)
	if no != "" {
		return carriedRefuse(w, no)
	}
	if why != "" {
		checksSay(w.Stdout, "PENDING: %s predates the carried-findings rule; %s\n", cur.name, why)
		return skip
	}
	for _, r := range []carriedReview{prior, cur} {
		if no := r.carriedText(); no != "" {
			return carriedRefuse(w, no)
		}
	}
	if carriedIsGate2(cur.name[strings.LastIndex(cur.name, "/")+1:]) {
		role, no := repo.carriedLegacy(w, cur.data)
		if no != "" {
			return carriedRefuse(w, no)
		}
		if role != "" {
			checksSay(w.Stdout, "LEGACY: %s is a gate-2 re-validation run against %s, which carries no \"## Carried Findings\" section; carried: lines are not checked\n", cur.name, role)
			return skip
		}
	}
	from, no := carriedFrom(w, repo, prior)
	if no != "" {
		return carriedRefuse(w, no)
	}
	a := carriedDecidePair(prior.name, cur.name, from, cur.data)
	a.Notes = append(repo.carriedNotes(), a.Notes...)
	if a.Refused != "" {
		res := carriedRefuse(w, a.Refused)
		carriedSay(w, a.Fails, a.Notes)
		return res
	}
	carriedSay(w, a.Fails, a.Notes)
	if len(a.Fails) > 0 {
		return base.Result{Exit: 1}
	}
	fmt.Fprintln(w.Stdout, a.Pass)
	return base.Result{}
}

// carriedAsk is the part the list and the classes share: the rows of one review.
func carriedAsk(w base.World, args []string, classes bool) (rows []string, res base.Result) {
	if len(args) != 1 {
		return nil, base.Usage(w, CarriedVerb)
	}
	prior, no := carriedRead(w, "prior review", args[0])
	if no != "" {
		return nil, carriedRefuse(w, no)
	}
	repo, no := carriedLocate(w, prior.path)
	if no == "" {
		no = prior.carriedText()
	}
	if no != "" {
		return nil, carriedRefuse(w, no)
	}
	from, no := carriedFrom(w, repo, prior)
	if no != "" {
		return nil, carriedRefuse(w, no)
	}
	rows, fails, notes := carriedRows(prior.name, from, classes)
	carriedSay(w, fails, append(repo.carriedNotes(), notes...))
	if len(fails) > 0 {
		return rows, base.Result{Exit: 1, Values: map[string]string{"outcome": "uncarryable"}}
	}
	return rows, base.Result{}
}

func carriedPrint(w base.World, rows []string) {
	for _, r := range rows {
		fmt.Fprintln(w.Stdout, r)
	}
}

// CarriedList prints the carry string of every finding of one review, in the file's order. On exit 1 the strings
// that can be carried are still printed.
func CarriedList(w base.World, args []string) base.Result {
	rows, res := carriedAsk(w, args, false)
	carriedPrint(w, rows)
	return res
}

func carriedClasses(w base.World, args []string) base.Result {
	rows, res := carriedAsk(w, args, true)
	if res.Exit != 0 {
		return res
	}
	carriedPrint(w, rows)
	res.Values = map[string]string{"classes": strings.Join(rows, "\n")}
	return res
}
