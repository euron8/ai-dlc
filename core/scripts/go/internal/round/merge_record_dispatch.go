package round

import (
	"errors"
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: MergeRecordDispatchVerb, Usage: "s<N>-<story-index> <sha>", Run: MergeRecordDispatch})
}

// mergeRecordRefuse prints a refusal of the lead's to mend.
func mergeRecordRefuse(w base.World, exit int, format string, a ...any) base.Result {
	mergeSay(w.Stdout, "REFUSED: %s [owner: lead]", fmt.Sprintf(format, a...))
	return base.Result{Exit: exit}
}

// mergeRecordRefuseBreak refuses an argument a record's line cannot take, a record's line being one line. It names a
// line break when line feeds, carriage returns and tabs are all the argument holds that does not print.
func mergeRecordRefuseBreak(w base.World, verb, argument string) base.Result {
	holds := "a line break"
	if rest := strings.ReplaceAll(mergeRecordRunFlat.Replace(argument), "\r", " "); base.ShownName(rest) != rest {
		holds = "a character that does not print on one line"
	}
	return mergeRecordRefuse(w, 1, "%s: the argument %q holds %s; the lead record keeps one line per key", verb, argument, holds)
}

func mergeRecordRefuseErr(w base.World, err error) base.Result {
	return mergeRecordRefuse(w, mergePathExit(err), "%s", err)
}

// MergeRecordDispatch writes the commit a story's dev worktree was cut from into the story's lead record, once: a
// second call keeps the first commit and says so. It is run from the lead checkout.
func MergeRecordDispatch(w base.World, args []string) base.Result {
	if len(args) != 2 || args[0] == "" || args[1] == "" {
		return base.Usage(w, MergeRecordDispatchVerb)
	}
	if s, broken := mergeRecordBreak(args...); broken {
		return mergeRecordRefuseBreak(w, MergeRecordDispatchVerb, s)
	}
	name, given := args[0], args[1]
	sha, err := mergeGitCommit(w, w.Cwd, given)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: %v", MergeRecordDispatchVerb, err)
	}
	if sha == "" {
		return mergeRecordRefuse(w, 1, "%s: %s is not a commit in %s; pass the commit the dev worktree was cut from: the sprint-branch HEAD, or the predecessor story's dev-branch tip (a branch name or sha) when this story depends on its content",
			MergeRecordDispatchVerb, given, w.Cwd)
	}
	path, err := record.MergeLeadPath(w, w.Cwd, name)
	if err != nil {
		exit := 2
		if errors.Is(err, record.ErrMergeLeadName) {
			exit = 1
		}
		return mergeRecordRefuse(w, exit, "%s: '%s' is not s<N>-<story-index> (the index joins its parts with '-', never '.': story 3.1 of sprint 323 is s323-3-1), or %s is not in a git repository",
			MergeRecordDispatchVerb, name, w.Cwd)
	}
	has, kept, err := record.MergeLeadPutFirst(w, path, "dispatch", sha)
	if err != nil {
		return mergeRecordRefuse(w, 2, "%s: cannot write %s: %v", MergeRecordDispatchVerb, path, err)
	}
	word, result := "RECORDED", "recorded"
	if kept {
		word, result = "RECORD-KEPT", "kept"
	}
	mergeSay(w.Stdout, "%s: %s dispatch: %s", word, path, has)
	return base.Result{Values: map[string]string{"record": path, "dispatch": has, "result": result}}
}
