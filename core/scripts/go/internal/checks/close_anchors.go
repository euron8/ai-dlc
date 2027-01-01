package checks

import (
	"errors"
	"io"
	"io/fs"
	"sort"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// closeAnchorsFile is what every anchors verb that takes a file starts with.
type closeAnchorsFile struct {
	Path   string // as the caller gave it
	Schema record.CloseAnchorsSchema
	Doc    record.CloseAnchorsDoc
	Found  bool
}

// closeAnchorsOpen loads the schema and reads the file. A refusal comes back as a Result with ok false:
// no schema or a file that is there and cannot be read as text is "could not run".
func closeAnchorsOpen(w base.World, verb, path string) (f closeAnchorsFile, res base.Result, ok bool) {
	if path == "" || strings.HasPrefix(path, "-") {
		return f, base.Usage(w, verb), false
	}
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return f, base.Refuse(w, "%s: the anchors schema cannot be used: %v", verb, err), false
	}
	doc, found, err := record.CloseAnchorsRead(w, closeAbs(w, path), schema.Label)
	if err != nil {
		return f, base.Refuse(w, "%s: %s cannot be read: %v", verb, base.ShownName(path), err), false
	}
	return closeAnchorsFile{Path: path, Schema: schema, Doc: doc, Found: found}, base.Result{}, true
}

// closeAnchorsPatterns makes every field's pattern ready; one that cannot be held is "could not run".
func closeAnchorsPatterns(schema record.CloseAnchorsSchema) (map[string]record.CloseAnchorsPattern, error) {
	out := map[string]record.CloseAnchorsPattern{}
	for _, f := range schema.Fields {
		if f.Pattern == "" {
			continue
		}
		p, err := record.CloseAnchorsCompile(f.Pattern)
		if err != nil {
			return nil, errors.New("field " + f.Name + ": " + err.Error())
		}
		out[f.Name] = p
	}
	return out, nil
}

// closeAnchorsCheck is the body of the two checking verbs; region says whether the header region is judged.
func closeAnchorsCheck(w base.World, verb string, args []string, region bool) base.Result {
	if len(args) != 1 {
		return base.Usage(w, verb)
	}
	f, res, ok := closeAnchorsOpen(w, verb, args[0])
	if !ok {
		return res
	}
	if !f.Found {
		return base.Result{Exit: 1, Values: map[string]string{"examined": "0"},
			Findings: []base.Finding{{Rule: verb, Path: f.Path, Text: "there is no such file"}}}
	}
	patterns, err := closeAnchorsPatterns(f.Schema)
	if err != nil {
		return base.Refuse(w, "%s: the anchors schema cannot be used: %v", verb, err)
	}
	var problems []closeAnchorsProblem
	if region {
		if p, bad := closeAnchorsRegionProblem(f.Doc, f.Schema); bad {
			problems = append(problems, p)
		}
	}
	problems = append(problems, closeAnchorsEntryProblems(f.Doc.Entries, f.Schema, patterns)...)
	out := base.Result{Values: map[string]string{"examined": strconv.Itoa(len(f.Doc.Entries))}}
	if len(problems) > 0 {
		out.Exit = 1
		for _, p := range problems {
			out.Findings = append(out.Findings, base.Finding{Rule: verb, Path: f.Path, Line: p.Line, Text: p.Text})
		}
		return out
	}
	io.WriteString(w.Stdout, verb+": PASS: "+strconv.Itoa(len(f.Doc.Entries))+" "+closeAnchorsNoun(len(f.Doc.Entries))+" checked in "+base.ShownName(f.Path)+"\n")
	return out
}

func closeAnchorsNoun(n int) string {
	if n == 1 {
		return "entry"
	}
	return "entries"
}

// CloseAuditAnchors checks an anchors file whole: its generated header region and every entry.
func CloseAuditAnchors(w base.World, args []string) base.Result {
	return closeAnchorsCheck(w, CloseAuditAnchorsVerb, args, true)
}

// CloseAuditEntries checks an anchors file's entries and leaves its header region unjudged.
func CloseAuditEntries(w base.World, args []string) base.Result {
	return closeAnchorsCheck(w, CloseAuditEntriesVerb, args, false)
}

// CloseAuditRender prints the generated header region.
func CloseAuditRender(w base.World, args []string) base.Result {
	if len(args) != 0 {
		return base.Usage(w, CloseAuditRenderVerb)
	}
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return base.Refuse(w, "%s: the anchors schema cannot be used: %v", CloseAuditRenderVerb, err)
	}
	io.WriteString(w.Stdout, record.CloseAnchorsRender(schema.Label))
	return base.Result{}
}

// closeAnchorsResolve asks git, where the caller stands, for the commit a value names. An error is a git that
// could not answer, as it cannot outside a repository, or a caller whose GIT_DIR is not this repository's.
func closeAnchorsResolve(w base.World, value string) (resolved string, ok bool, err error) {
	if _, err := base.OwnGitDir(w, w.Cwd); err != nil {
		return "", false, err
	}
	out := closeGit(w, "", "rev-parse", "--verify", "-q", value+"^{commit}")
	if out.Err != nil || out.Exit > 1 {
		return "", false, errors.New("git could not answer" + base.GitSaid(out))
	}
	return record.CloseTextStrip(string(out.Stdout)), out.Exit == 0, nil
}

// closeAnchorsSprintArg reads a sprint argument: ASCII digits that fit a number.
func closeAnchorsSprintArg(s string) (int, bool) {
	if !record.CloseTextAllDigits(s) {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

// ClosePriorAnchor prints the commit the entry of the sprint before the given one is anchored at: the one
// full commit id on Stdout and in Values["sha"]. Exit 1 says the anchor did not resolve; a wrong argument
// is Exit 2. Sprints with no entry below the prior one are named on Stderr and change no answer.
func ClosePriorAnchor(w base.World, args []string) base.Result {
	verb := ClosePriorAnchorVerb
	if len(args) != 2 {
		return base.Usage(w, verb)
	}
	current, ok := closeAnchorsSprintArg(args[1])
	if !ok || current < 1 {
		return base.Usage(w, verb)
	}
	f, res, ok := closeAnchorsOpen(w, verb, args[0])
	if !ok {
		return res
	}
	prior := current - 1
	fail := func(msg string) base.Result {
		io.WriteString(w.Stderr, verb+": not resolved ("+base.ShownName(f.Path)+", sprint "+strconv.Itoa(current)+", prior "+strconv.Itoa(prior)+"): "+msg+"\n")
		return base.Result{Exit: 1}
	}
	if !f.Found {
		return fail("there is no such file")
	}
	d := closeAnchorsPriorDecide(f.Doc.Entries, current)
	for _, n := range d.Notes {
		io.WriteString(w.Stderr, verb+": NOTE: "+n+"\n")
	}
	if d.Fail != "" {
		return fail(d.Fail)
	}
	resolved, good, err := closeAnchorsResolve(w, d.Raw)
	if err != nil {
		return base.Refuse(w, "%s: %q was not resolved at %s: %v", verb, d.Raw, base.ShownName(w.Cwd), err)
	}
	if !closeAnchorsResolved(good, resolved) {
		return fail("the sprint " + strconv.Itoa(prior) + " entry's sha " + strconv.Quote(d.Raw) + " does not resolve to a commit in the repository at " + base.ShownName(w.Cwd))
	}
	archiveMax, hasArchive := 0, false
	arch := closeAbs(w, record.CloseAnchorsArchiveName(f.Path))
	look := &closeLook{w: w}
	in, there := look.at(arch, w.FS.Stat)
	if look.err != nil {
		return base.Refuse(w, "%s: the archive %s cannot be looked at: %v", verb, base.ShownName(arch), look.err)
	}
	if there && !in.IsDir {
		data, err := w.FS.ReadFile(arch)
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return base.Refuse(w, "%s: the archive %s cannot be read: %v", verb, base.ShownName(arch), err)
		}
		if err == nil {
			text, err := record.CloseAnchorsText(data)
			if err != nil {
				return base.Refuse(w, "%s: the archive %s cannot be read: %v", verb, base.ShownName(arch), err)
			}
			archiveMax, hasArchive = record.CloseAnchorsArchiveMax(text)
		}
	}
	if d.CloseReason != "" {
		io.WriteString(w.Stderr, verb+": NOTE: sprint "+strconv.Itoa(prior)+" was closed without a retro merge (close_reason: "+d.CloseReason+"); the answer is the commit that sprint stopped at\n")
	}
	if floor, count, shown := closeAnchorsGaps(f.Doc.Entries, prior, archiveMax, hasArchive); count > 0 {
		var names []string
		for _, n := range shown {
			names = append(names, strconv.Itoa(n))
		}
		more := ""
		if count > len(shown) {
			more = " …"
		}
		io.WriteString(w.Stderr, verb+": PENDING: no entry for "+strconv.Itoa(count)+" sprint(s) between "+strconv.Itoa(floor)+" and prior "+strconv.Itoa(prior)+": "+strings.Join(names, ", ")+more+". The prior anchor resolved and the answer stands; record each with "+base.Command(CloseAuditCloseVerb, "<file>", "<sprint>", "<reason>", "<sha>")+" if that sprint closed without a retro\n")
	}
	io.WriteString(w.Stderr, verb+": resolved: "+strconv.Itoa(len(f.Doc.Entries))+" "+closeAnchorsNoun(len(f.Doc.Entries))+" read, sprint "+strconv.Itoa(prior)+" is "+resolved+"\n")
	io.WriteString(w.Stdout, resolved+"\n")
	return base.Result{Values: map[string]string{"sha": resolved}}
}

// CloseAuditClose appends the anchor of a sprint that closed without a retro merge: the sprint, the commit
// it stopped at (resolved to its full id), and the reason. It writes nothing unless the reason is in the
// schema's closed set, the sha resolves here, and the sprint has no entry yet. The full id is printed on
// Stdout and returned in Values["sha"].
func CloseAuditClose(w base.World, args []string) base.Result {
	verb := CloseAuditCloseVerb
	if len(args) != 4 || args[2] == "" || args[3] == "" {
		return base.Usage(w, verb)
	}
	if _, ok := closeAnchorsSprintArg(args[1]); !ok {
		return base.Usage(w, verb)
	}
	sprint, reason, sha := args[1], args[2], args[3]
	f, res, ok := closeAnchorsOpen(w, verb, args[0])
	if !ok {
		return res
	}
	fail := func(msg string) base.Result {
		io.WriteString(w.Stderr, verb+": refused ("+base.ShownName(f.Path)+", sprint "+sprint+"): "+msg+"\n")
		return base.Result{Exit: 1}
	}
	if !f.Found {
		return fail("there is no such file; a close record is added to a file that exists and never starts one")
	}
	if msg := closeAnchorsCloseBefore(f.Schema, reason, sha); msg != "" {
		return fail(msg)
	}
	resolved, good, err := closeAnchorsResolve(w, sha)
	if err != nil {
		return base.Refuse(w, "%s: %q was not resolved at %s: %v", verb, sha, base.ShownName(w.Cwd), err)
	}
	if msg := closeAnchorsCloseAfter(f.Doc.Entries, sprint, sha, good, resolved); msg != "" {
		return fail(msg)
	}
	if err := record.CloseAnchorsAppend(w, closeAbs(w, f.Path), record.CloseAnchorsCloseRecord(sprint, resolved, reason)); err != nil {
		return base.Refuse(w, "%s: %s could not be written: %v", verb, base.ShownName(f.Path), err)
	}
	io.WriteString(w.Stderr, verb+": added sprint "+sprint+" ("+reason+") anchored at "+resolved+"\n")
	io.WriteString(w.Stdout, resolved+"\n")
	return base.Result{Values: map[string]string{"sha": resolved}}
}

// CloseAuditBackfill bounds the one commit that may be pushed straight to the trunk: the anchors backfill.
// It reads git's push lines on Stdin. With no line there is nothing to judge: SKIP empty.
func CloseAuditBackfill(w base.World, args []string) base.Result {
	verb := CloseAuditBackfillVerb
	if len(args) != 0 {
		return base.Usage(w, verb)
	}
	schema, err := record.CloseAnchorsLoadSchema(w)
	if err != nil {
		return base.Refuse(w, "%s: the anchors schema cannot be used: %v", verb, err)
	}
	if !schema.HasBackfill {
		return base.Refuse(w, "%s: the anchors schema gives no backfill commit (a subject pattern and its paths)", verb)
	}
	subject, err := record.CloseAnchorsCompile(schema.BackfillSubject)
	if err != nil {
		return base.Refuse(w, "%s: the anchors schema cannot be used: %v", verb, err)
	}
	var data []byte
	if w.Stdin != nil {
		if data, err = io.ReadAll(w.Stdin); err != nil {
			return base.Refuse(w, "%s: the push lines could not be read: %v", verb, err)
		}
	}
	if !record.CloseTextValid(data) {
		return base.Refuse(w, "%s: the push lines are not valid text", verb)
	}
	trunk := closeTrunk(w)
	lines, refs := closeAnchorsRefs(string(data), trunk)
	if lines == 0 {
		io.WriteString(w.Stdout, verb+": no push line on Stdin, so nothing was judged\n")
		return base.Result{Status: "SKIP", Reason: "empty"}
	}
	allowed := append([]string(nil), schema.BackfillPaths...)
	sort.Strings(allowed)
	judged := 0
	var notes []string
	var findings []base.Finding
	for _, r := range refs {
		switch r.Kind {
		case "malformed":
			return base.Refuse(w, "%s: a push line for %s does not carry two full commit ids", verb, base.ShownName(trunk))
		case "delete":
			notes = append(notes, base.ShownName(trunk)+": the branch is being deleted, so there is no commit to judge")
			continue
		case "create":
			notes = append(notes, base.ShownName(trunk)+": the remote branch is being created, so there is no earlier tip and no range to judge")
			continue
		}
		// Not `cat-file -e`: its exit is the same for a commit that is not here and for a git that failed.
		tip := r.Remote + "^{commit}"
		have := w.Run(base.Cmd{Dir: w.Cwd, Argv: []string{"git", "cat-file", "--batch-check=%(objecttype)"}, Stdin: []byte(tip + "\n"), Unset: closeGitUnset})
		if have.Err != nil {
			return base.Refuse(w, "%s: git could not be started: %v", verb, have.Err)
		}
		said := strings.TrimSuffix(string(have.Stdout), "\n")
		if have.Exit != 0 || said != "commit" && said != tip+" missing" {
			return base.Refuse(w, "%s: git did not say whether the remote tip %s is in this repository, so the range was not judged: %s", verb, r.Remote[:9], closeTrunkFirstLine(string(have.Stderr)))
		}
		if said != "commit" {
			notes = append(notes, base.ShownName(trunk)+": the remote tip "+r.Remote[:9]+" is not in this repository, so the range was not judged; fetch and push again")
			continue
		}
		walk := closeGit(w, "", "log", "--format=%H", r.Remote+".."+r.Local)
		if walk.Err != nil {
			return base.Refuse(w, "%s: git could not be started: %v", verb, walk.Err)
		}
		if walk.Exit != 0 {
			return base.Refuse(w, "%s: git cannot walk the range %s..%s, so it was not judged: %s", verb, r.Remote[:9], r.Local[:9], closeTrunkFirstLine(string(walk.Stderr)))
		}
		for _, sha := range closeAnchorsWideFields(string(walk.Stdout)) {
			if !closeAnchorsFullSha(sha) {
				return base.Refuse(w, "%s: git listed %q, which is not a commit id", verb, sha)
			}
			subj := closeGit(w, "", "log", "-1", "--format=%s", sha)
			names := closeGit(w, "", "diff-tree", "--no-commit-id", "--name-only", "-r", sha)
			if subj.Err != nil || subj.Exit != 0 || names.Err != nil || names.Exit != 0 {
				return base.Refuse(w, "%s: git could not describe commit %s", verb, sha)
			}
			if !record.CloseTextValid(subj.Stdout) || !record.CloseTextValid(names.Stdout) {
				return base.Refuse(w, "%s: commit %s has a subject or a path that is not valid text", verb, sha)
			}
			judged++
			var paths []string
			for _, p := range strings.Split(string(names.Stdout), "\n") {
				if record.CloseTextStrip(p) != "" {
					paths = append(paths, p)
				}
			}
			title := record.CloseTextStrip(string(subj.Stdout))
			switch kind, outside := closeAnchorsBackfill(subject.Match(title), paths, allowed); kind {
			case "claims":
				shown, more := outside, ""
				if len(shown) > 4 {
					shown, more = shown[:4], " …"
				}
				names := make([]string, len(shown))
				for i, p := range shown {
					names[i] = base.ShownName(p)
				}
				findings = append(findings, base.Finding{Rule: verb, Path: sha[:9], Text: "carries the backfill subject and changes " + strconv.Itoa(len(outside)) + " path(s) outside " + strings.Join(allowed, ", ") + ": " + strings.Join(names, ", ") + more})
			case "unlicensed":
				findings = append(findings, base.Finding{Rule: verb, Path: sha[:9], Text: "changes " + strings.Join(allowed, ", ") + " alone on a push straight to " + base.ShownName(trunk) + " under a subject that is not the backfill's: " + strconv.Quote(title)})
			}
		}
	}
	for _, n := range notes {
		io.WriteString(w.Stdout, verb+": "+n+"\n")
	}
	out := base.Result{Values: map[string]string{"examined": strconv.Itoa(judged)}}
	if len(findings) > 0 {
		io.WriteString(w.Stderr, verb+": the one commit that may go straight to "+base.ShownName(trunk)+" changes "+base.ShownName(strings.Join(allowed, ", "))+" and nothing else, under a subject like:\n    "+base.ShownName(schema.BackfillExample)+"\n  Everything else reaches "+base.ShownName(trunk)+" through a pull request.\n")
		out.Exit, out.Findings = 1, findings
		return out
	}
	if judged == 0 && len(notes) == 0 {
		io.WriteString(w.Stdout, verb+": PASS: this push does not target "+base.ShownName(trunk)+"\n")
	} else {
		io.WriteString(w.Stdout, verb+": PASS: "+strconv.Itoa(judged)+" commit(s) judged on the push to "+base.ShownName(trunk)+"\n")
	}
	return out
}
