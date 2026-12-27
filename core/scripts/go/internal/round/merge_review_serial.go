package round

import (
	"errors"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeCheckSerialVerb, Usage: mergeReviewArgsSerial, Run: MergeCheckSerial})
}

// mergeReviewSerial is one serial review being checked.
type mergeReviewSerial struct {
	w       base.World
	say     *mergeReviewShardSay
	a       mergeReviewArgs
	file    string
	data    []byte
	lifts   mergeReviewLifts
	verdict string
}

// MergeCheckSerial checks one serial review file as the gate will read it: one verdict of the gate's set, the lines
// its role file prescribes and, for QA, its FAIL rows, its reviewed sha and its canonical run.
//
// Exit 0: the line `SERIAL-OK: <file> verdict=<VERDICT>`, Values["verdict"]. Exit 1: a refusal whose owner is
// `serial`, or `lead`. Exit 2: something the check reads could not be read, with --transcript-dir a plan of the
// sprint among them, and then nothing is committed.
func MergeCheckSerial(w base.World, args []string) base.Result {
	a, file, ok := mergeReviewArgsOneFile(args)
	if !ok {
		return base.Usage(w, MergeCheckSerialVerb)
	}
	w = mergeReviewMainWorld(w)
	c := &mergeReviewSerial{w: w, say: &mergeReviewShardSay{w: w}, a: a, file: file}
	if bad := c.read(); bad != nil {
		return c.say.Refused(bad)
	}
	if a.Gate == "qa" {
		if bad := c.validated(); bad != nil {
			return c.say.Refused(bad)
		}
	}
	if a.Transcript != "" {
		if bad := mergeGate3Ready(w, file); bad != nil {
			return c.say.Refused(bad)
		}
	}
	c.say.Line(mergeReviewSerialOK(file, c.verdict))
	values := map[string]string{"result": "ok", "record": file, "verdict": c.verdict, "persist": "none", "gate3": "none"}
	if a.Transcript != "" {
		values["persist"], values["gate3"] = mergeGate3PersistStart(w, file, a.Transcript)
	} else {
		mergeGate3NextLines(w, file)
	}
	return base.Result{Values: values}
}

// read takes the file and holds it to the rules both gates have.
func (c *mergeReviewSerial) read() *mergeReviewRefusal {
	is, err := mergeAdvPlaceIsFile(c.w, c.file)
	if err != nil {
		return mergeReviewShardUnread(mergeReviewSerialOwner, c.file)
	}
	if !is {
		return mergeReviewSerialAbsent(c.file)
	}
	if bad := mergeReviewArgsGate(c.a, mergeReviewSerialOwner, MergeCheckSerialVerb+" "+mergeReviewArgsSerial); bad != nil {
		return bad
	}
	if c.a.Gate == "qa" {
		if err := mergePathOneSprint(c.w, c.spelled()); err != nil {
			return mergeReviewMainPath(mergeReviewSerialOwner, err)
		}
	}
	var bad *mergeReviewRefusal
	if c.lifts, bad = mergeReviewLoad(c.w, c.a.Gate, mergeReviewSerialOwner); bad != nil {
		return bad
	}
	if c.lifts.Legacy != "" {
		c.say.Line(c.lifts.Legacy)
	}
	if c.data, err = c.w.FS.ReadFile(c.file); err != nil {
		return mergeReviewShardUnread(mergeReviewSerialOwner, c.file)
	}
	if c.verdict, bad = mergeReviewSerialVerdict(c.lifts, c.data, c.file); bad != nil {
		return bad
	}
	legacy, bad := mergeReviewAdvisorGate(c.data, c.file, mergeReviewSerialOwner, mergeReviewAdvisorInstalled(c.lifts))
	if bad != nil {
		return bad
	}
	if legacy != "" {
		c.say.Line(legacy)
	}
	_, bad = mergeReviewClassGate(c.data, c.file, mergeReviewSerialOwner, c.lifts.Gate.RoleName, c.lifts.Classes)
	return bad
}

// spelled is the review's directory as it was given, from the root.
func (c *mergeReviewSerial) spelled() string {
	return mergePathSpelled(c.w.Cwd, mergePathDirname(c.file))
}

// commit is the commit a ref names in the review's repository, "" for none.
func (c *mergeReviewSerial) commit(repo, ref string) (string, *mergeReviewRefusal) {
	if repo == "" || ref == "" {
		return "", nil
	}
	sha, err := mergeGitCommit(c.w, repo, ref)
	if err != nil {
		return "", mergeReviewCannot("lead", err.Error())
	}
	return sha, nil
}

// validated holds a QA review to its FAIL rows, the sha it reviewed and its canonical run.
func (c *mergeReviewSerial) validated() *mergeReviewRefusal {
	if bad := mergeReviewSerialPass(c.file); bad != nil {
		return bad
	}
	if bad := mergeReviewFailGate(c.data, c.file, mergeReviewSerialOwner, c.verdict, c.lifts.Critical, c.lifts.Important, [][]byte{c.data}); bad != nil {
		return bad
	}
	dir := mergePathDirname(c.file)
	out := mergeGitPlain(c.w, dir, "rev-parse", "--show-toplevel")
	if out.Err != nil || out.Exit != 0 && convEraHasGit(c.w, dir) {
		return mergeReviewCannot("lead", mergeGitFailed(dir, out).Error())
	}
	r := mergeReviewSerialRange{Repo: mergeGitLine(out)}
	var bad *mergeReviewRefusal
	if r.Frozen, bad = c.commit(r.Repo, c.a.Frozen); bad != nil {
		return bad
	}
	from := c.a.Base
	if c.a.Lead {
		r.Lead, r.Seat = true, c.a.Base
		if bad := c.dispatched(&r); bad != nil {
			return bad
		}
		from = r.Base
	} else if r.Base, bad = c.commit(r.Repo, c.a.Base); bad != nil {
		return bad
	}
	at, err := mergeEraQAAt(c.w, r.Repo, r.Base, c.lifts.Gate.RoleName)
	if err != nil {
		return mergeReviewCannot("lead", err.Error())
	}
	if r.Lead {
		legacy, bad := mergeReviewSerialSha(c.file, c.lifts, mergeReviewParse(c.data, c.lifts.Critical, c.lifts.Important), at, r)
		if bad != nil {
			return bad
		}
		if legacy != "" {
			c.say.Line(legacy)
		}
	}
	era := mergeReviewSerialEraOf(c.lifts, at, r)
	if !era.Held {
		c.say.Line(era.Legacy)
		return nil
	}
	if from != "" && r.Repo == "" {
		return mergeReviewSerialNowhere(c.file)
	}
	return c.canonical(r, era, from)
}

// dispatched finds the lead's record of the story and takes the base from it. A story with no dispatch record is
// checked over the base the seat gave, and a line says so.
func (c *mergeReviewSerial) dispatched(r *mergeReviewSerialRange) *mergeReviewRefusal {
	if r.Repo == "" {
		return mergeReviewSerialNoRepo(c.file)
	}
	var err error
	r.At, err = mergePathLeadCheckout(c.w, r.Repo, "--lead-range: the review's repository")
	if err != nil {
		return mergeReviewMainPath("lead", err)
	}
	if r.Frozen == "" {
		return mergeReviewSerialNoSignal(c.a.Frozen, r.Repo)
	}
	places := [2]string{}
	for i, dir := range []string{mergePathDirname(c.file), r.Repo} {
		at, err := mergePathDir(c.w, dir)
		if mergePathExitOf(err) != 1 {
			return mergeReviewCannot("lead", err.Error())
		}
		places[i] = at
	}
	physical, top := places[0], places[1]
	sprint, bad := mergeReviewSerialSlot(c.file, r.Repo, mergePathDirname(c.file), physical, top)
	if bad != nil {
		return bad
	}
	idx := mergeRecordFileIndex(mergePathBase(c.file))
	name, ok := record.MergeLeadName(sprint, idx)
	if !ok {
		return mergeReviewSerialNoName(c.file, sprint, idx)
	}
	r.Name = name
	path, err := r.At.path(c.w, name)
	if errors.Is(err, record.ErrMergeLeadName) {
		return mergeReviewSerialNoName(c.file, sprint, idx)
	}
	if err != nil {
		return mergeReviewCannot("lead", "the lead record "+name+" cannot be found: "+err.Error())
	}
	sent, _, err := record.MergeLeadGet(c.w, path, "dispatch")
	if err != nil {
		return mergeReviewCannot("lead", "the lead record cannot be read: "+err.Error())
	}
	if r.Base, bad = c.commit(r.Repo, sent); bad != nil {
		return bad
	}
	if r.Base != "" {
		is, _, err := mergeGitPast(c.w, r.Repo, r.Base, r.Frozen)
		if err != nil {
			return mergeReviewCannot("lead", err.Error())
		}
		if !is {
			return mergeReviewSerialStray(c.file, path, *r)
		}
		r.Recorded = true
		return nil
	}
	if r.Seat != "-" {
		if r.Base, bad = c.commit(r.Repo, r.Seat); bad != nil {
			return bad
		}
	}
	c.say.Line(mergeReviewSerialUnrecorded(path, *r))
	return nil
}

func (c *mergeReviewSerial) canonical(r mergeReviewSerialRange, era mergeReviewSerialEra, from string) *mergeReviewRefusal {
	a := mergeReviewCanonAsk{File: c.file, Owner: mergeReviewSerialOwner, Data: c.data, Verdict: c.verdict,
		Suffix: c.lifts.Gate.Suffix, Repo: r.Repo, Base: from, Frozen: c.a.Frozen,
		Index: mergeRecordFileIndex(mergePathBase(c.file)), LeadBase: r.Recorded, Story: c.a.Story, Note: era.Note}
	if r.Repo != "" {
		var err error
		if a.Conv, a.ConvPath, err = mergeReviewCanonConventions(c.w, r.Repo); err != nil {
			return mergeReviewCannot("lead", err.Error())
		}
	}
	a.Sprint, _ = mergePathReviewSprint(c.spelled())
	a.Run = mergeReviewBindRun{Era: era.Run, At: era.RunAt, Repo: r.Repo, Lead: r.At, Key: mergeRecordRunKey(mergePathBase(c.file)),
		Sha: r.Frozen, Worktree: r.Repo, Arg: c.file, Frozen: mergePathOr(r.Frozen, "<the full go-signal sha>")}
	if a.Run.Sha == "" {
		var bad *mergeReviewRefusal
		if a.Run.Sha, bad = c.commit(r.Repo, "HEAD"); bad != nil {
			return bad
		}
	}
	if a.Sprint != "" && a.Index != "" {
		a.Run.Name = "s" + a.Sprint + "-" + a.Index
	}
	return mergeReviewCanonGate(c.w, c.say, a)
}
