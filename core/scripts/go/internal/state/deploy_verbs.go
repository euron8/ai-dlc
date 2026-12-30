package state

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// The verbs of a deploy validation that write no route.
const (
	DeployEnterVerb       = "deploy enter"
	DeployRecordMergeVerb = "deploy record-merge"
	DeployFreshnessVerb   = "deploy freshness"
	DeploySmokeVerb       = "deploy smoke"
	DeployQuietVerb       = "deploy quiet"
	DeployLiteralsVerb    = "deploy literals"
	DeployPreRollVerb     = "deploy pre-roll"
)

func init() {
	for _, v := range []base.Verb{
		{Name: DeployEnterVerb, Usage: "(no arguments)", Run: DeployEnter},
		{Name: DeployRecordMergeVerb, Usage: "<N> <pr-number> <pr-head> <squash>", Run: DeployRecordMerge},
		{Name: DeployFreshnessVerb, Usage: "<unit> <built-digest> <running-digest> <rollout-epoch> <merge-epoch>", Run: DeployFreshness},
		{Name: DeploySmokeVerb, Usage: "<N> <first.xml> [<retry.xml> | --in-run-retry <ids-file>] [--no-action] [--attribution <text>]", Run: DeploySmoke},
		{Name: DeployQuietVerb, Usage: "<attempts> <event-id|none>", Run: DeployQuiet},
		{Name: DeployLiteralsVerb, Usage: "<deployed-sha> <literal>...", Run: DeployLiterals},
		{Name: DeployPreRollVerb, Usage: "<N>", Run: DeployPreRoll},
	} {
		base.Register(v)
	}
}

const (
	deployStep      = "deploy-validate.md"
	deployNextStep  = "stories-test-strategy.md" // where a sprint of a split plan begins
	deployBuildStep = "implementation.md"        // where a route left the snapshot before it cut a branch
	deployBranchKey = "branch"
	deployPosition  = "Pipeline Position"
	deployStepKey   = "current_step_file"
	deployLastKey   = "last_completed_step_file"
)

// deployPosit writes position fields of the snapshot. pairs is a key and its value, and so on.
func deployPosit(w base.World, pairs ...string) base.Result {
	var fields []deployField
	for i := 0; i+1 < len(pairs); i += 2 {
		fields = append(fields, deployField{pairs[i], pairs[i+1], deployPosition})
	}
	return deploySet(w, fields...)
}

// deployField is one field of the snapshot, the value it gets and the section it stands in.
type deployField struct{ key, value, section string }

// deploySprintID is the snapshot's field for the sprint, with that value.
func deploySprintID(n string) deployField {
	return deployField{"sprint_id", n, "Sprint Context"}
}

// deploySet writes fields of the snapshot, all in one call: every one is written or none is.
func deploySet(w base.World, fields ...deployField) base.Result {
	var args []string
	for _, f := range fields {
		args = append(args, "--set", f.key, f.value, f.section)
	}
	r := retroCall(w, record.SnapshotUpdate, args...)
	if r.Exit == 0 {
		if says := r.Values[record.SnapshotUnrecordedKey]; says != "" {
			fmt.Fprintln(w.Stderr, says)
		}
		for _, f := range fields {
			fmt.Fprintf(w.Stdout, "RECORD: %s: %s\n", f.key, f.value)
		}
	}
	return r
}

// DeployEnter records in the snapshot that the pipeline stands in the deploy validation step.
func DeployEnter(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, DeployEnterVerb)
	}
	w = retroWorld(w)
	if r := deployPosit(w, deployStepKey, deployStep); r.Exit != 0 {
		retroShow(w, r)
		return retroAnswer(r.Exit, "refused")
	}
	return retroAnswer(0, "written")
}

// DeployFreshness says whether the running build is the built one and newer than the merge.
func DeployFreshness(w base.World, args []string) base.Result {
	if len(args) != 5 {
		return base.Usage(w, DeployFreshnessVerb)
	}
	line, fresh, bad := deployFreshness(args[0], args[1], args[2], args[3], args[4])
	if bad != "" {
		return retroCannot(w, DeployFreshnessVerb, errors.New(bad))
	}
	fmt.Fprintln(w.Stdout, line)
	if !fresh {
		return retroAnswer(1, "stale")
	}
	return retroAnswer(0, "fresh")
}

// DeployQuiet says what a window of observation shows: without a controlled event it never passes.
func DeployQuiet(w base.World, args []string) base.Result {
	if len(args) != 2 {
		return base.Usage(w, DeployQuietVerb)
	}
	line, outcome, bad := deployQuiet(args[0], args[1])
	if bad != "" {
		return retroCannot(w, DeployQuietVerb, errors.New(bad))
	}
	fmt.Fprintln(w.Stdout, line)
	if outcome != deployQuietPass {
		return retroAnswer(1, outcome)
	}
	return retroAnswer(0, outcome)
}

// DeployLiterals says of each literal whether the deployed commit carries it. The state directory and the
// review records quote every literal, so a match there is not the deployed code carrying it.
func DeployLiterals(w base.World, args []string) base.Result {
	if len(args) < 2 {
		return base.Usage(w, DeployLiteralsVerb)
	}
	w, no := retroOwn(w, DeployLiteralsVerb)
	if no != nil {
		return *no
	}
	for _, lit := range args[1:] {
		if bad := deployLiteralBad(lit); bad != "" {
			return retroCannot(w, DeployLiteralsVerb, errors.New(bad))
		}
	}
	kind, err := retroObjectType(w, args[0]+"^{commit}")
	if err != nil || kind != "commit" {
		return base.Refuse(w, "%s: deployed sha '%s' is not a local commit", DeployLiteralsVerb, args[0])
	}
	sha, err := retroGitLine(w, "rev-parse", "--verify", "-q", "--end-of-options", args[0]+"^{commit}")
	if err != nil {
		return retroCannot(w, DeployLiteralsVerb, err)
	}
	fmt.Fprintf(w.Stdout, "deployed_sha: %s\n", args[0])
	missing := 0
	for _, lit := range args[1:] {
		found, err := retroGitAsk(w, "grep", "-qF", "-e", lit, sha, "--", ".",
			":(exclude)"+record.OutputName, ":(exclude)docs/reviews")
		if err != nil {
			return base.Refuse(w, "%s: '%s' could not be looked for at %s (%v): an error is not a missing literal", DeployLiteralsVerb, lit, args[0], retroSaid(err))
		}
		if !found {
			missing++
		}
		fmt.Fprintln(w.Stdout, deployLiteralLine(lit, found))
	}
	if missing > 0 {
		return retroAnswer(1, "missing")
	}
	return retroAnswer(0, "present")
}

// DeployPreRoll prints one line to fill in for each criterion a story marks as needing a read before the roll.
func DeployPreRoll(w base.World, args []string) base.Result {
	if len(args) != 1 || !retroSprintOK(args[0]) {
		return base.Usage(w, DeployPreRollVerb)
	}
	w = retroWorld(w)
	rel, err := record.SprintStoriesDir(w, retroAtoi(args[0]))
	if err != nil {
		return retroCannot(w, DeployPreRollVerb, err)
	}
	dir := rel
	if !strings.HasPrefix(dir, "/") {
		dir = retroAt(w, rel)
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return retroCannot(w, DeployPreRollVerb, fmt.Errorf("the stories directory of sprint %s cannot be listed: %w", args[0], err))
	}
	var lines []string
	files := 0
	for _, name := range names {
		if !strings.HasPrefix(name, "story-") || !strings.HasSuffix(name, ".md") {
			continue
		}
		if isDir, err := retroIsDir(w, dir+"/"+name); err == nil && isDir {
			continue
		}
		data, found, err := retroReadText(w, dir+"/"+name)
		if err == nil && !found {
			err = errors.New("it went away while it was read")
		}
		if err != nil {
			return retroCannot(w, DeployPreRollVerb, fmt.Errorf("%s/%s: %w", rel, base.ShownName(name), err))
		}
		files++
		lines = append(lines, deployPreRollArms(base.ShownName(strings.TrimSuffix(name, ".md")), string(data))...)
	}
	if files == 0 {
		return base.Refuse(w, "%s: no story file under %s (examined 0)", DeployPreRollVerb, rel)
	}
	for _, l := range lines {
		fmt.Fprintln(w.Stdout, l)
	}
	fmt.Fprintf(w.Stdout, "PRE-ROLL: %d marked arm(s) in %d story file(s); an unmarked arm whose result needs a read before the roll is not listed\n", len(lines), files)
	return retroAnswer(0, "listed")
}

// deploySmokeArgs is the command line of deploy smoke, read.
type deploySmokeArgs struct {
	n, first, retry, inRun, attribution string
	noAction                            bool
}

func deploySmokeParse(args []string) (a deploySmokeArgs, ok bool) {
	if len(args) < 2 || !retroSprintOK(args[0]) || args[1] == "" || strings.HasPrefix(args[1], "--") {
		return a, false
	}
	a.n, a.first, a.attribution = args[0], args[1], "none"
	for i := 2; i < len(args); i++ {
		switch arg := args[i]; {
		case arg == "--no-action":
			a.noAction = true
		case arg == "--attribution" || arg == "--in-run-retry":
			if i++; i >= len(args) || args[i] == "" {
				return a, false
			}
			if arg == "--attribution" {
				a.attribution = args[i]
			} else {
				a.inRun = args[i]
			}
		case a.retry != "" || arg == "" || strings.HasPrefix(arg, "--"):
			return a, false
		default:
			a.retry = arg
		}
	}
	return a, retroOneLine(a.first, a.retry, a.attribution)
}

// DeploySmoke records what a smoke run showed. A failure of the first run is transient only when a second run
// passed it and nothing was done between the two, or when the harness itself says it passed on its own second
// try; every other one is persistent.
func DeploySmoke(w base.World, args []string) base.Result {
	a, ok := deploySmokeParse(args)
	if !ok {
		return base.Usage(w, DeploySmokeVerb)
	}
	if a.retry != "" && a.inRun != "" {
		return base.Refuse(w, "%s: --in-run-retry and a second report are two retry sources for one record: one retry source per record, the rest are persistent; record a second run as its own smoke record", DeploySmokeVerb)
	}
	w = retroWorld(w)
	read := func(what, name string) (string, error) {
		data, found, err := retroRead(w, retroAbs(w, name))
		if err == nil && !found {
			err = errors.New("it is not there")
		}
		if err != nil {
			return "", fmt.Errorf("%s '%s' is not readable: %w", what, base.ShownName(name), err)
		}
		return string(data), nil
	}
	report := func(what, name string) (deployJunit, error) {
		text, err := read(what, name)
		if err != nil {
			return deployJunit{}, err
		}
		j, err := deployJunitParse(text)
		if err != nil {
			return j, fmt.Errorf("%s '%s' %w", what, base.ShownName(name), err)
		}
		return j, nil
	}
	first, err := report("first-run junit", a.first)
	if err != nil {
		return retroCannot(w, DeploySmokeVerb, err)
	}
	cleared, how := map[string]bool{}, a.retry
	if a.retry != "" {
		second, err := report("retry junit", a.retry)
		if err != nil {
			return retroCannot(w, DeploySmokeVerb, err)
		}
		if a.noAction {
			cleared = deployRetried(first.Failed, second)
		}
	}
	if a.inRun != "" {
		list, err := read("in-run-retry ids file", a.inRun)
		if err != nil {
			return retroCannot(w, DeploySmokeVerb, err)
		}
		bad := ""
		if cleared, bad = deployInRun(list, first.Failed); bad != "" {
			return base.Refuse(w, "%s: in-run-retry id '%s' is not a first-run failure of %s", DeploySmokeVerb, bad, base.ShownName(a.first))
		}
		how = "in-run retry, same output"
	}
	lines, persistent := deploySmokeRecord(first.Failed, cleared, how, a.retry, a.attribution)
	text := strings.Join(lines, "\n") + "\n"
	rel := deploySmokeRel(a.n)
	if err := retroWrite(w, retroAt(w, rel), []byte(text)); err != nil {
		return retroCannot(w, DeploySmokeVerb, fmt.Errorf("cannot write %s: %w", rel, err))
	}
	fmt.Fprintf(w.Stdout, "%sRECORD: %s\nSMOKE: examined %d testcase(s) in %s\n", text, rel, first.Cases, base.ShownName(a.first))
	if persistent > 0 {
		fmt.Fprintf(w.Stdout, "RED smoke: %d persistent failure(s) enter the fix loop\n", persistent)
		return retroAnswer(1, "red")
	}
	return retroAnswer(0, "green")
}

// The records a deploy validation keeps in its sprint's directory.
func deploySmokeRel(n string) string { return retroStateRel(retroImpl, "s"+n, "smoke-record"+".txt") }
func deployMergeRel(n string) string {
	return retroStateRel(retroImpl, "s"+n, "sprint-pr-merge"+".txt")
}

// deployMerge is what the record of a sprint's merge says.
type deployMerge struct{ PR, Head, Squash string }

// deployMergeRead reads the record DeployRecordMerge writes. why says that it is absent or malformed; an error is
// a record that could not be read.
func deployMergeRead(w base.World, n string) (m deployMerge, why string, err error) {
	rel := deployMergeRel(n)
	text, found, err := retroReadText(w, retroAt(w, rel))
	if err != nil {
		return m, "", err
	}
	if !found {
		return m, fmt.Sprintf("%s is absent; run `%s` first", rel, base.Command(DeployRecordMergeVerb, base.ShellWord(n), "<pr-number>", "<pr-head>", "<squash>")), nil
	}
	m, ok := deployMergeParse(string(text))
	if !ok {
		return m, fmt.Sprintf("%s is not one line of a pull request's number, its head and its squash, each a full commit name; run `%s` again", rel, base.Command(DeployRecordMergeVerb, base.ShellWord(n), "<pr-number>", "<pr-head>", "<squash>")), nil
	}
	return m, "", nil
}

// DeployRecordMerge commits the record of a sprint's merge: the pull request, its head and the squash commit.
// The record is made only when the squash is on the trunk and landed exactly that head.
func DeployRecordMerge(w base.World, args []string) base.Result {
	if len(args) != 4 || !retroSprintOK(args[0]) {
		return base.Usage(w, DeployRecordMergeVerb)
	}
	w, no := retroOwn(w, DeployRecordMergeVerb)
	if no != nil {
		return *no
	}
	n, pr, head, squash := args[0], args[1], args[2], args[3]
	block := func(outcome, why string) base.Result {
		fmt.Fprintf(w.Stdout, "RECORD: HARD_BLOCK %s — %s\n", outcome, why)
		return retroAnswer(1, outcome)
	}
	fail := func(err error) base.Result { return retroCannot(w, DeployRecordMergeVerb, err) }
	if !retroDigits(pr) || !retroHex40Re.MatchString(head) || !retroHex40Re.MatchString(squash) {
		return block("malformed", "want one line: PR number, 40-hex PR head, 40-hex squash commit")
	}
	if _, err := retroGit(w, "fetch", "-q", "origin", "main"); err != nil {
		return fail(err)
	}
	have, err := retroIsCommit(w, squash)
	if err != nil {
		return fail(err)
	}
	if have {
		if have, err = retroGitAsk(w, "merge-base", "--is-ancestor", squash, "refs/remotes/origin/main"); err != nil {
			return fail(err)
		}
	}
	if !have {
		return block("squash", squash+" is not on origin/main")
	}
	if have, err = retroIsCommit(w, head); err != nil {
		return fail(err)
	} else if !have {
		return block("head", "PR head "+head+" is not a local commit")
	}
	// The squash landed the head's content when merging the head into the squash's parent gives its very tree.
	want, err := retroGitLine(w, "rev-parse", "--verify", "-q", squash+"^{tree}")
	if err != nil {
		return fail(err)
	}
	margs := []string{"merge-tree", "--write-tree", squash + "^1", head}
	out := base.Git(w, w.Root, margs...)
	if out.Err != nil || out.Exit != 0 && out.Exit != 1 {
		return fail(fmt.Errorf("the record is not checked (it needs git 2.38 or later): %w", retroGitError(margs, out)))
	}
	got, _, _ := strings.Cut(string(out.Stdout), "\n")
	if out.Exit != 0 || got != want {
		return block("content", fmt.Sprintf("merging PR head %s into %s^1 gives tree %s (merge-tree exit %d), the squash %s has tree %s: the squash did not land this head",
			head, squash, got, out.Exit, squash, want))
	}
	rel := deployMergeRel(n)
	row := pr + " " + head + " " + squash
	said := fmt.Sprintf("RECORD: PR #%s head %s squash %s", pr, head, squash)
	data, _, err := retroRead(w, retroAt(w, rel))
	if err != nil {
		return fail(err)
	}
	if string(data) != row+"\n" {
		if err := retroWrite(w, retroAt(w, rel), []byte(row+"\n")); err != nil {
			return fail(err)
		}
	}
	if _, err := retroGit(w, "add", "-f", "--", rel); err != nil {
		return block("write", rel+" was not committed: "+retroSaid(err))
	}
	same, err := retroGitAsk(w, "diff", "--cached", "--quiet", "HEAD", "--", rel)
	if err != nil {
		return fail(err)
	}
	if same {
		fmt.Fprintf(w.Stdout, "%s already committed at %s\n", said, rel)
		return retroAnswer(0, "already")
	}
	if _, err := retroGit(w, "commit", "-q", "-m", "deploy-validate: sprint-merge record, PR #"+pr+" squash "+squash, "--", rel); err != nil {
		return block("write", rel+" was not committed: "+retroSaid(err))
	}
	fmt.Fprintf(w.Stdout, "%s committed at %s\n", said, rel)
	return retroAnswer(0, "recorded")
}
