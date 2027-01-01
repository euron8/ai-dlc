package update

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
)

// ReportRender renders the region of the project at w.Root. A detector that refused is named in Refused and is no
// error; an error means there is no region at all.
func ReportRender(w base.World, r ReportRefs) (ReportRegion, error) {
	f, err := reportGather(w, r)
	if err != nil {
		return ReportRegion{}, err
	}
	return reportRendered(f), nil
}

// reportGather asks every detector once.
func reportGather(w base.World, r ReportRefs) (reportFacts, error) {
	f := reportFacts{Refs: r}
	c, err := classifyOpen(w, r.rel, r.proj, r.Dist, r.Base, r.Theirs, w.Root)
	if err != nil {
		return f, err
	}
	if _, err := c.Proj.OwnGit(); err != nil {
		return f, err
	}
	f.Project, f.Refs.Dist = c.Proj.Root(), c.Dist.Dir()
	reportHead(&f, c)

	f.Files = ClassifyBuckets(w, c)
	// The report that stands now, when it is of this pull: a copy it left unprinted stays unprinted once it is committed.
	was, _, err := c.Proj.Read(ReportRel)
	if err != nil {
		return f, err
	}
	stood := reportStanding(c, was)
	seen := map[string]bool{}
	for _, file := range f.Files.Rows {
		if reportToMerge(file) && !seen[file.Core+"\x00"+file.Project] {
			seen[file.Core+"\x00"+file.Project] = true
			o, err := reportStood(c, file, stood, reportOrient(w, c, file))
			if err != nil {
				return f, err
			}
			f.Oriented = append(f.Oriented, o)
		}
	}
	f.Templates = ClassifyTemplates(w, c)
	f.Hooks, f.HooksUnread = reportHookCheck(w, c)
	f.Drift = ClassifyCoreDrift(w, c, &f.Files)
	f.Layers = ClassifyLayers(w, c)
	for _, l := range f.Layers.Rows {
		f.LayerKeys = append(f.LayerKeys, l.Key())
	}
	f.Blockers = ClassifyBlockers(w, c, ClassifyBlockersInput{Layers: &f.Layers, Core: &f.Drift})
	f.Hits = ClassifyCollisions(w, c, ClassifySides{Installed: true, Theirs: true})
	if f.Ledger, err = LedgerReverify(w, LedgerRefs{Dist: r.Dist, Base: r.Base, Theirs: r.Theirs, rel: c.Dist, proj: c.Proj}, ""); err != nil {
		f.LedgerErr = err.Error()
	}
	f.Predicates = ClassifyPredicates(w, c)
	f.Tests = ClassifyRetiredTests(w, c)
	f.Contract = ClassifyRetiredContract(w, c)
	f.Passages = ClassifyRetiredPassage(w, c)
	f.Names = ClassifyRetiredNames(w, c)
	return f, nil
}

// reportHead reads what the region's first lines say.
func reportHead(f *reportFacts, c ClassifyRefs) {
	unread := func(what string, err error) { f.Unread = append(f.Unread, what+" could not be read: "+err.Error()) }
	if s, there, err := StampRead(c.Proj); err != nil {
		unread("the project's stamp", err)
	} else if there && s.Commit.Value != "" && s.Commit.Value != f.Refs.Base {
		// Two spellings of one commit are one commit; a stamp that names none is told, like one that moved.
		if at, err := c.Dist.Commit(s.Commit.Value); err != nil || at != c.Base {
			f.Stamp = s.Commit.Value
		}
	}
	// The tree and the version, not the commit: a release that changed neither leaves the report as it was.
	out := c.Dist.Git(nil, "rev-parse", "-q", "--verify", c.Theirs+":core")
	if out.Err != nil {
		unread("the release's core/ tree", out.Err)
	} else if out.Exit == 0 {
		f.Core = strings.TrimSuffix(string(out.Stdout), "\n")
	}
	v, _, err := c.Dist.Show(c.Theirs, "VERSION")
	if err != nil {
		unread("the release's VERSION", err)
	}
	f.Version = strings.Join(base.FieldsAwk(string(v)), "")
}

func reportOrient(w base.World, c ClassifyRefs, file ClassifyFile) reportOriented {
	o := reportOriented{Core: file.Core, Project: file.Project}
	var err error
	if o.Theirs, o.HasTheirs, err = c.Dist.Show(c.Theirs, file.Core); err != nil {
		o.TheirsErr = err.Error()
		return o
	}
	if file.Project == "" {
		return o
	}
	if o.Ours, o.HasOurs, err = c.Proj.Read(file.Project); err != nil {
		o.OursErr = err.Error()
	}
	if !o.HasTheirs || !o.HasOurs {
		return o
	}
	at := "" // the installed place
	if applyKeptCopy(file.Bucket) {
		at = file.Project
	}
	if o.Blocks, err = ClassifyBlocks(w, o.Theirs, o.Ours); err != nil {
		o.BlocksErr = err.Error()
	}
	o.Names = classifyRetiredNamesAt(w, c, file.Core, at)
	return o
}

// reportStanding is the region of the report on disk when it names this pull's two releases, and nothing otherwise: what
// an earlier pull's report left unprinted says nothing of this one.
func reportStanding(c ClassifyRefs, report []byte) []byte {
	region, has := ReportRegionOf(report)
	if !has {
		return nil
	}
	from, to, told := ReportPairOf(region)
	if !told {
		return nil
	}
	b, errB := c.Dist.Commit(from)
	t, errT := c.Dist.Commit(to)
	if errB != nil || errT != nil || b != c.Base || t != c.Theirs {
		return nil
	}
	return []byte(region)
}

// reportStood marks a kept copy whose lines the report does not print: no commit holds it as it is, or the report on
// disk left this copy's lines unprinted, which to print once it is committed would render it otherwise.
func reportStood(c ClassifyRefs, file ClassifyFile, stood []byte, o reportOriented) (reportOriented, error) {
	if !applyKeptCopy(file.Bucket) || !o.HasTheirs || !o.HasOurs {
		return o, nil
	}
	_, block, _ := strings.Cut(string(stood), "\n    OURS   "+base.ShownName(file.Project)+" (")
	block, _, _ = strings.Cut(block, "\n\n")
	if o.Unheld = strings.Contains(block, reportUnheldWords); o.Unheld {
		return o, nil
	}
	held, err := reportHeld(c.Proj, file.Project)
	o.Unheld = !held
	return o, err
}

// reportHeld is whether the project's commit holds the file as it is. Where that cannot be told, it is an error: the
// report says of an unheld file that no commit holds it.
func reportHeld(p Proj, rel string) (bool, error) {
	cannot := func(why any) error {
		return fmt.Errorf("whether the project's commit holds %s could not be told: %v", base.ShownName(rel), why)
	}
	stored, err := keptStored(p, rel)
	if err != nil {
		return false, cannot(err)
	}
	id, there, err := p.Hash(stored)
	if err != nil {
		return false, cannot(err)
	}
	if !there {
		return false, cannot("it is no longer there")
	}
	out := p.Git(nil, "--literal-pathspecs", "ls-tree", "HEAD", "--", stored)
	if out.Err == nil && out.Exit == 0 {
		return strings.Contains(string(out.Stdout), " blob "+id+"\t"), nil
	}
	// A branch with no commit yet holds nothing. Any other failure is no answer. rev-parse also exits 1 on a branch
	// whose file git cannot read: only the branch with no commit has no ref.
	if head := p.Git(nil, "rev-parse", "-q", "--verify", "HEAD"); head.Err == nil && head.Exit == 1 {
		if ref := p.Git(nil, "symbolic-ref", "-q", "HEAD"); ref.Err == nil && ref.Exit == 0 {
			exists := p.Git(nil, "show-ref", "--exists", strings.TrimRight(string(ref.Stdout), "\n"))
			if exists.Err == nil && exists.Exit == 2 {
				return false, nil
			}
		}
	}
	return false, cannot("git ls-tree failed" + distSaid(out))
}

// reportHookCheck runs the incoming release's own check on the project as it stands: the running program knows only
// the hooks of its own release. said is what the check printed; unread is why it did not judge.
func reportHookCheck(w base.World, c ClassifyRefs) (said, unread string) {
	defer c.Proj.moved()
	in, err := IncomingBuild(w, c.Dist, c.Theirs)
	var broken *IncomingBuildError
	switch {
	case errors.Is(err, IncomingNoTree):
		return "", "the incoming release has no Go programs to ask"
	case errors.As(err, &broken):
		return "", "the incoming release does not build"
	case err != nil:
		return "", "the incoming release could not be built"
	}
	root := c.Proj.Root()
	return reportHookSaid(w.Run(in.Command(root, "ai-dlc", "check", "hook-registration", "--root", root)), root, in.Dir)
}

// reportArgs reads the arguments both verbs share after n leading ones: <base> <theirs> [--dist <repo>].
func reportArgs(w base.World, args []string, n int) (lead []string, r ReportRefs, refused string) {
	var words []string
	for i := 0; i < len(args); i++ {
		switch a := args[i]; {
		case a == "--dist":
			if i++; i == len(args) || args[i] == "" {
				return nil, r, "--dist needs a repository"
			}
			r.Dist = args[i]
		case strings.HasPrefix(a, "-"):
			return nil, r, "unknown option " + base.ShownName(a)
		case a == "":
			return nil, r, "an argument is empty"
		default:
			words = append(words, a)
		}
	}
	if len(words) != n+2 {
		return nil, r, "wrong number of arguments"
	}
	r.Base, r.Theirs = words[n], words[n+1]
	if !reportRef(r.Base) || !reportRef(r.Theirs) {
		return nil, r, "a ref holds a blank or a backquote"
	}
	if r.Dist != "" {
		at, err := base.PhysicalPath(w.FS, w.Cwd, r.Dist)
		if err != nil {
			return nil, r, "--dist: " + err.Error()
		}
		r.Dist = at
		return words[:n], r, ""
	}
	r.proj, _ = ProjOpen(w, w.Root) // for the opening that follows; one that does not open: cloneFind says why
	at, there, err := cloneFind(w, r.proj, w.Root)
	if err != nil {
		return nil, r, "the project's clone of the distribution: " + err.Error()
	}
	if !there {
		return nil, r, "the project has no clone of the distribution yet; run `" + NextStep("pull resolve") + "`, or give --dist"
	}
	r.Dist = at
	return words[:n], r, ""
}

func reportRenderVerb(w base.World, args []string) base.Result {
	_, r, refused := reportArgs(w, args, 0)
	if refused != "" {
		return base.Refuse(w, "%s: %s", ReportRenderVerb, refused)
	}
	got, err := ReportRender(w, r)
	if err != nil {
		return base.Refuse(w, "%s: %v", ReportRenderVerb, err)
	}
	fmt.Fprint(w.Stdout, got.Text)
	res := base.Result{Values: map[string]string{"outcome": "rendered", "refused": strings.Join(got.Refused, "\n")}}
	if len(got.Refused) > 0 {
		res.Values["outcome"], res.Exit = "refused", 2
		fmt.Fprintf(w.Stderr, "%s: did not run to the end: %s\n", ReportRenderVerb, strings.Join(got.Refused, ", "))
	}
	return res
}

func reportVerifyVerb(w base.World, args []string) base.Result {
	lead, r, refused := reportArgs(w, args, 1)
	if refused != "" {
		return base.Refuse(w, "%s: %s", ReportVerifyVerb, refused)
	}
	v, err := ReportVerify(w, r, ReportVerifyOptions{Report: lead[0]})
	res := base.Result{Values: map[string]string{"outcome": v.Outcome, "record": v.Record, "refused": strings.Join(v.Refused, "\n"),
		"digest": v.Digest}}
	if v.Digest != "" {
		res.Values["unseen"] = fmt.Sprint(v.Unseen)
	}
	switch {
	case err != nil:
		res.Exit = 2
		fmt.Fprintf(w.Stderr, "%s: %v\n", ReportVerifyVerb, err)
	case v.Outcome == ReportCurrent && len(v.Refused) > 0:
		fmt.Fprintf(w.Stdout, "%s: the report's mechanical region is present and current, not complete: it says what could not be told (%s)\n", ReportVerifyVerb, strings.Join(v.Refused, ", "))
	case v.Outcome == ReportCurrent:
		fmt.Fprintf(w.Stdout, "%s: the report's mechanical region is present, current and complete\n", ReportVerifyVerb)
	default:
		res.Exit = 1
		fmt.Fprintf(w.Stdout, "%s: %s: the report's mechanical region is not what the detectors render now\n", ReportVerifyVerb, v.Outcome)
	}
	if v.Record == ReportRecordNotTopLevel {
		v.Cause += "  no record of this approval is kept: the project is not the top of a git repository\n"
	}
	fmt.Fprint(w.Stdout, v.Cause)
	return res
}
