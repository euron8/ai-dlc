package round

import (
	"errors"
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// mergeReviewBindWorld is the World the sprint's view is read in: the project the entry file is installed in decides
// the schema, never a root the caller's environment names. With no entry file known the root stays as it is. The
// error: a place the project is looked for in could not be asked.
func mergeReviewBindWorld(w base.World) (base.World, error) {
	entry := w.Env("AI_DLC_ENTRY_DIR")
	if entry == "" {
		return w, nil
	}
	var unread error
	has := func(p string) (exists, isDir bool) {
		st, there, err := mergeStat(w, p)
		if unread == nil && err != nil {
			unread = fmt.Errorf("the project of %s cannot be told: %w", entry, err)
		}
		return there, there && st.IsDir
	}
	if root := base.ResolveRoot(base.RootInputs{EntryDir: entry, Cwd: w.Cwd, Has: has}); root != "" {
		w.Root, w.Layout = root, base.LayoutOf(root, has)
	}
	return w, unread
}

// mergeReviewBindStory binds the story a review was given to the review's own index and sprint, by the
// implementation view at the frozen sha.
func mergeReviewBindStory(w base.World, a mergeReviewCanonAsk) (*mergeReviewBind, *mergeReviewRefusal) {
	b, bad := mergeReviewBindOpen(a)
	if bad != nil {
		return nil, bad
	}
	if bad := b.inside(shard.PartStoryRel(w, a.Repo, a.Story)); bad != nil {
		return nil, bad
	}
	view, err := mergeReviewBindWorld(w)
	if err != nil {
		return nil, mergeReviewCannot("lead", err.Error())
	}
	at, err := record.SprintStoryStatusAt(view, a.Repo, a.Frozen, b.Story)
	declared, bad := b.index(at, err)
	if bad != nil {
		return nil, bad
	}
	if declared {
		frozen, err := record.SprintStoriesAt(view, a.Repo, a.Frozen)
		if bad := b.declaredRow(frozen, err); bad != nil {
			return nil, bad
		}
		from, err := record.SprintStoriesAt(view, a.Repo, a.Base)
		if bad := b.declaredAlone(from, err, frozen); bad != nil {
			return nil, bad
		}
	}
	if bad := b.listed(at, err); bad != nil {
		return nil, bad
	}
	return b, nil
}

// mergeReviewBindRange holds the view, over the whole range and back to the sprint's first story, to no other story
// under the index.
func mergeReviewBindRange(w base.World, b *mergeReviewBind) *mergeReviewRefusal {
	a := b.ask
	view, err := mergeReviewBindWorld(w)
	if err != nil {
		return mergeReviewCannot("lead", err.Error())
	}
	for _, ref := range []string{a.Base, a.Frozen} {
		rows, err := record.SprintStoriesAt(view, a.Repo, ref)
		if bad := b.alone(ref, rows, err); bad != nil {
			return bad
		}
	}
	return b.history(record.SprintViewHistory(view, a.Repo, a.Frozen, a.Base, b.Sprint, b.Story, true))
}

// mergeReviewBindRecord holds a passing review to the lead's record of its canonical run: at the frozen sha, or an
// earlier one when only record paths changed since. ran and reported are the review's own two values.
func mergeReviewBindRecord(w base.World, say *mergeReviewShardSay, a mergeReviewCanonAsk, ran, reported string) *mergeReviewRefusal {
	r := a.Run
	if r.Era == mergeEraLegacy {
		say.Line(r.legacy())
		return nil
	}
	if r.Name == "" || r.Sha == "" || r.Repo == "" {
		return mergeReviewBindNoRecord(a)
	}
	lead := r.Lead
	if lead.said == "" {
		lead.at = r.Repo
	}
	path, err := lead.path(w, r.Name)
	if errors.Is(err, record.ErrMergeLeadName) {
		return mergeReviewBindNoRecord(a)
	}
	var data []byte
	if err == nil {
		data, err = record.MergeLeadRead(w, path)
	}
	if err != nil && (path == "" || !mergePathGone(err)) {
		return mergeReviewCannot("lead", "the lead record "+r.Name+" cannot be read: "+err.Error())
	}
	runs := mergeReviewBindRuns(data)
	if len(runs) == 0 {
		return mergeReviewBindNoRun(a, path)
	}
	key, found := mergeReviewBindOwn(r, runs)
	if !found {
		if a.Story == "" {
			return mergeReviewBindNoStory(a, runs)
		}
		why, unread := "", shard.PartRo{Answer: shard.PartRoNo}
		for _, x := range runs {
			ans := shard.PartRecordPaths(w, r.Worktree, a.Story, x.Sha, r.Sha)
			if ans.Answer == shard.PartRoYes {
				key, found = x.Key, true
				break
			}
			if ans.Answer == shard.PartRoUnevaluable {
				unread = ans
			}
			why += mergeReviewBindNotReused(r, x, ans)
		}
		if !found {
			return mergeReviewBindNoReuse(a, unread, why)
		}
	}
	run := mergeReviewBindRecorded{Key: key}
	for _, x := range runs {
		if x.Key == key {
			run.Sha = x.Sha
			break
		}
	}
	result, _ := record.MergeLeadTextGet(data, "run."+key+".result")
	invocation, _ := record.MergeLeadTextGet(data, "run."+key+".invocation")
	return mergeReviewBindSame(a, path, run, invocation, result, ran, reported)
}
