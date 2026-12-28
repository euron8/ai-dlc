package update

import (
	"fmt"
	"path/filepath"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// ApplyAnsweredTimed says whether a timed decision of the operator's released the ask.
func ApplyAnsweredTimed(w base.World, a ApplyAsk, label string) (bool, error) {
	by, err := applyAnsweredBy(w, a, label)
	return by != "", err
}

// applyAnsweredBy names what released the ask, for the row of the decision; "" when nothing did. A decision that
// could not be checked is an error. The words are "timed decision <id>", with ": <verb>" after it for a row, and
// "operator reply to <id>: <verb>" when the operator typed the answer, with a note before the colon where the lead had
// acted on the decision before that reply.
func applyAnsweredBy(w base.World, a ApplyAsk, label string) (string, error) {
	by, _, err := applyTimedAnswer(w, a, label)
	return by, err
}

// applyTimedAnswer is that, and the id of a timed decision whose Delete is not taken, because git could not give the file back.
func applyTimedAnswer(w base.World, a ApplyAsk, label string) (by, untaken string, err error) {
	row := label == ApplyAnyAnswer
	if !applyDigest(a.Digest) || label == "" || row && a.Family == "" {
		return "", "", nil
	}
	entries, err := record.DecEntriesRead(w, record.DecPendingPaths(w)[:1])
	if err != nil {
		return "", "", err
	}
	t, ok := applyTimedFind(entries, a.Digest)
	if !ok || row && !applyPullVerb(t.Verb) {
		return "", "", nil
	}
	ask := []string{t.ID, "--release", "DECLARE", label, a.Digest}
	if row {
		ask = []string{t.ID, "--release", "PULL", t.Verb, a.Digest}
	}
	res := base.Call(w, record.DecVerifyVerb, ask...)
	by, verb := "timed decision "+t.ID, t.Verb
	switch outcome := res.Values["outcome"]; {
	case outcome == record.DecReleased && res.Exit == 0:
		if !row {
			return by, "", nil
		}
	case outcome == record.DecAnswered:
		if verb, ok = applyTimedReply(res.Values["reply"]); !ok || !row {
			return "", "", nil
		}
		by = "operator reply to " + t.ID
		if act := res.Values["before"]; act != "" {
			by += " (a call that proceeds on it came before this reply, at " + act + ")"
		}
	case outcome == record.DecRefused:
		return "", "", nil
	default:
		said := res.Values["line"]
		if said == "" {
			said = base.TrimSpaceC(string(res.PrintedErr))
		}
		return "", "", fmt.Errorf("the timed decision %s could not be checked, so whether it released this ask cannot be told: %s", t.ID, base.ShownName(said))
	}
	if verb == applyPullDelete && !t.NoUndo {
		if back, err := applyGivenBack(w, a.place()); err != nil || !back {
			return "", t.ID, err
		}
	}
	return by + ": " + verb, "", nil
}

// applyGivenBack says whether git can give the file back once it is deleted: the project's HEAD holds it and it
// stands unchanged or is already gone, or it is gone and an earlier commit holds it.
func applyGivenBack(w base.World, rel string) (bool, error) {
	if applyPathFault(rel) != nil {
		return false, nil
	}
	asked := func(ok int, args ...string) (string, int, error) {
		o := applyGit(w, append([]string{"--literal-pathspecs"}, args...)...)
		if o.Err != nil || o.Exit != 0 && o.Exit != ok {
			return "", 0, fmt.Errorf("git could not say whether it can give %s back (%s, exit %d)", base.ShownName(rel), args[0], o.Exit)
		}
		return string(o.Stdout), o.Exit, nil
	}
	_, err := w.FS.Lstat(filepath.Join(w.Root, rel))
	gone := base.NothingThere(err)
	if err != nil && !gone {
		return false, fmt.Errorf("%s cannot be looked at: %w", base.ShownName(rel), err)
	}
	held, _, err := asked(0, "ls-tree", "HEAD", "--", rel)
	if err != nil {
		return false, err
	}
	switch {
	case held != "" && gone:
		return true, nil
	case held != "":
		_, differs, err := asked(1, "diff", "--quiet", "--no-ext-diff", "HEAD", "--", rel)
		return err == nil && differs == 0, err
	case !gone:
		return false, nil
	}
	before, _, err := asked(0, "rev-list", "-1", "HEAD", "--", rel)
	return before != "", err
}

// applyGit runs git in the project's root. The variables that would lead git to another repository are dropped.
func applyGit(w base.World, args ...string) base.Out {
	return w.Run(base.Cmd{
		Dir:   w.Root,
		Argv:  append([]string{"git", "--no-optional-locks"}, args...),
		Unset: DistGitVars(),
	})
}
