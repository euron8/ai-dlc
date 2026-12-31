package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// applyDeriveRun has the incoming release compare the project's recorded derivations before and after the pull, and
// turns its answer into rows and decisions. It is called once every core file is written. A project without a state
// directory has none and gets no row. An error leaves the project unread; a comparison that failed is a row.
func applyDeriveRun(w base.World, r ClassifyRefs, in Incoming, joined ClassifyJoined, carried bool) (rows []ApplyRow, decisions []ApplyDecision, err error) {
	info, present, err := r.Proj.Stat(record.OutputName)
	if err != nil {
		return nil, nil, fmt.Errorf("%s cannot be looked at: %w", record.OutputName, err)
	}
	if !present || !info.IsDir {
		return nil, nil, nil
	}
	ask := applyDeriveAsk{Root: r.Proj.Root(), Base: r.Base, Theirs: r.Theirs, Carried: carried}
	if ask.Dist, err = base.PhysicalPath(w.FS, w.Cwd, r.Dist.Dir()); err != nil {
		return nil, nil, fmt.Errorf("the releases' directory cannot be named: %w", err)
	}
	if ask.Log, err = applyDeriveLogOf(w, ask); err != nil {
		return nil, nil, err
	}
	out := w.Run(in.Command(ask.Root, "ai-dlc-update", append(strings.Split(ClassifyDiffVerb, " "), applyDeriveWords(ask)...)...))
	r.Proj.moved() // it runs the derivations of the project
	said := applyDeriveSaid{Exit: out.Exit, Stdout: out.Stdout, Stderr: out.Stderr}
	if out.Err != nil {
		said.Failed = out.Err.Error()
	}
	lines, _ := applyDeriveLines(said.Stdout)
	ignored := map[string]string{}
	for _, l := range lines {
		if file := applyDeriveUnfilledFile(l); file != "" && ignored[file] == "" {
			ignored[file] = applyDeriveIgnored(r.Proj, file)
		}
	}
	rows, decisions = applyDeriveJudge(ask, joined, said, ignored)
	return rows, decisions, nil
}

// applyDeriveLogOf is the name of this pull's reconcile log: the one an earlier run of the pull recorded, or a new one.
func applyDeriveLogOf(w base.World, ask applyDeriveAsk) (string, error) {
	at := w
	at.Root = ask.Root
	text, err := record.OwedText(at, record.OwedPath(at))
	if err != nil && !errors.Is(err, record.ErrOwedAbsent) {
		return "", fmt.Errorf("the name of this pull's reconcile log is not known: %w", shownErr(err))
	}
	if name := applyDeriveLog(record.OwedParseLoose(text), ask.Base+".."+ask.Theirs); name != "" {
		return name, nil
	}
	return "reconcile-log-" + w.Now().UTC().Format("20060102T150405Z") + ".md", nil
}

// applyDeriveIgnored is the digest of a file that git ignores and does not track, "" for any other and for one git or
// the disk gives no answer about: its row then stays the session's to judge. A person's own ignore file does not count.
func applyDeriveIgnored(p Proj, file string) string {
	// Without --no-index git never calls a tracked file ignored. The leading ./ keeps a name that opens with a colon a name:
	// check-ignore refuses --literal-pathspecs.
	out := p.Git(nil, "--no-optional-locks", "-c", "core.excludesFile=", "check-ignore", "-q", "--", "./"+file)
	if out.Err != nil || out.Exit != 0 {
		return ""
	}
	digest, present, err := p.Hash(file)
	if err != nil || !present {
		return ""
	}
	return digest
}
