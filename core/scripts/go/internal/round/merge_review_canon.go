package round

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/shard"
)

// mergeReviewCanonConventions reads a repository's conventions file; path is "" when none is there, or a directory
// is. The error: one that is there could not be read.
func mergeReviewCanonConventions(w base.World, repo string) (conv shard.PartRoConventions, path string, err error) {
	path = repo + "/" + mergeReviewCanonConv
	st, there, err := mergeStat(w, path)
	if err == nil && there && !st.IsDir {
		conv.Text, err = w.FS.ReadFile(path)
		conv.Readable = err == nil
	}
	if err != nil {
		return conv, "", fmt.Errorf("the conventions file %s cannot be read: %v", path, err)
	}
	if !conv.Readable {
		path = ""
	}
	return conv, path, nil
}

// mergeReviewCanonGate holds a passing QA review to its canonical run. Any other verdict passes. A claim that no run
// was owed is accepted only by a waiver at a base the lead wrote, or over a range that changes record paths only;
// the story it is decided over is bound to the review's own index. A run is bound to the lead's record of it, and a
// line whose invocation that record holds is a run whatever the grammar says of it.
func mergeReviewCanonGate(w base.World, say *mergeReviewShardSay, a mergeReviewCanonAsk) *mergeReviewRefusal {
	if a.Verdict != "PASS" {
		return nil
	}
	recorded := false
	var read *mergeReviewBindReading
	span, ask := mergeReviewCanonUnshaped(a)
	if ask {
		var bad *mergeReviewRefusal
		if read, bad = mergeReviewBindRead(w, a.Run); bad != nil {
			return bad
		}
		recorded = mergeReviewCanonRecorded(read.data, span)
	}
	run, claim, bad := mergeReviewCanonClaim(a, recorded)
	if bad != nil {
		return mergeReviewCanonQueued(w, a, func(a mergeReviewCanonAsk) *mergeReviewRefusal {
			_, _, bad := mergeReviewCanonClaim(a, recorded)
			return bad
		})
	}
	if claim || a.Story != "" && a.Frozen != "" {
		b, bad := mergeReviewBindStory(w, a)
		if bad != nil {
			return bad
		}
		a.Story, b.ask.Story = b.Story, b.Story
		if claim {
			return mergeReviewCanonExempt(w, a, b, run)
		}
	}
	result, bad := mergeReviewCanonResult(a, run)
	if bad != nil {
		return bad
	}
	return mergeReviewBindRecord(w, say, a, run, result, read)
}

// mergeReviewCanonQueued is refuse's refusal, made with what a recording command takes: this program's own place and the
// sprint. They are looked for only when there is a refusal, since a review that passes prints no command. Where the place
// cannot be read, a refusal that prints the command gives way to that, with exit 2: the command would name a guess.
func mergeReviewCanonQueued(w base.World, a mergeReviewCanonAsk, refuse func(mergeReviewCanonAsk) *mergeReviewRefusal) *mergeReviewRefusal {
	plain := refuse(a)
	if plain == nil {
		return nil
	}
	engine, err := mergeEngineDir(w)
	a.Run.Engine, a.Run.Sprint = engine, a.Sprint
	full := refuse(a)
	if err != nil && full.Reason != plain.Reason {
		return mergeReviewCannot("lead", a.File+" is refused for want of a recorded canonical run, and the command that records one cannot be printed: "+err.Error())
	}
	return full
}

// mergeReviewCanonExempt decides a claim that no canonical run was owed.
func mergeReviewCanonExempt(w base.World, a mergeReviewCanonAsk, b *mergeReviewBind, run string) *mergeReviewRefusal {
	if a.serial() {
		is, _, err := mergeGitPast(w, a.Repo, a.Base, a.Frozen)
		if err != nil {
			return mergeReviewCannot(a.Owner, err.Error())
		}
		if bad := mergeReviewCanonOrder(a, is); bad != nil {
			return bad
		}
		if bad := mergeReviewCanonGateOne(a, shard.PartStoryBase(w, a.Repo, a.Story, a.Base, a.Frozen)); bad != nil {
			return bad
		}
	}
	if bad := mergeReviewBindRange(w, b); bad != nil {
		return bad
	}
	waived, bad := mergeReviewCanonWaived(a, run, shard.PartWaiver(w, a.Repo, a.Story, a.Base, run))
	if waived || bad != nil {
		return bad
	}
	return mergeReviewCanonRecordOnly(a, run, shard.PartRecordPaths(w, a.Repo, a.Story, a.Base, a.Frozen))
}
