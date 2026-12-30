package hooks

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/checks"
	"ai-dlc/internal/record"
	"ai-dlc/internal/state"
)

func init() { Attach("precompact", evPreC, 1, lifePrecompact) }

const (
	lifeGitWait     = 5 * time.Second  // for each git command: three, and six at most
	lifeLookWait    = 30 * time.Second // for the look at the round
	lifeRoundMargin = 5 * time.Second  // kept back for writing what was read
)

// lifeRoundLook is the look at one review round's directory; a test puts its own here.
var lifeRoundLook = state.LookRoundDir

// lifePrecompact saves what the snapshot does not hold and tells the summarizer what to keep. Its context is
// printed as plain text and becomes the summarizer's instructions, so it carries no provenance marker.
func lifePrecompact(w base.World, p Payload) Answer {
	if p.AgentID != "" || !lifeRegular(w, record.SnapshotPath(w)) || lifeUpdater(w, p.TranscriptPath) {
		return Answer{}
	}
	say := func(what string, err error) { fmt.Fprintln(w.Stderr, "ai-dlc-precompact: "+what+": "+err.Error()) }
	path := record.OutputPath(w, lifeSidecarName)
	if err := w.FS.WriteFile(path, []byte(lifeSidecarRender(lifeSidecarRead(w, p.Trigger))), 0o644); err != nil {
		say("the state was not saved", err)
	} else if text, err := lifeRoundRead(w, p.Deadline); err != nil {
		say("the round in flight was not saved", err)
	} else if text != "" {
		if err := w.FS.Append(path, []byte(text), 0o644); err != nil {
			say("the round in flight was not saved", err)
		}
	}
	return Answer{Context: lifeCompactText(p.CustomInstructions)}
}

func lifeSidecarRead(w base.World, trigger string) lifeSidecar {
	run := func(args ...string) base.Out {
		return w.Run(base.Cmd{Dir: w.Root, Argv: append([]string{"git", "--no-optional-locks"}, args...), Env: []string{"LC_ALL=C"}, Timeout: lifeGitWait})
	}
	// none is written where git says that there is nothing to tell: in no repository, and for a commit where there is none
	// yet. A git that failed is written down as that.
	git := func(none string, args ...string) string {
		out := run(args...)
		if out.Err == nil && out.Exit == 0 {
			return string(out.Stdout)
		}
		if record.NoRepository(w, w.Root, out) {
			return none
		}
		if args[0] == "log" && out.Err == nil {
			if head := run("rev-parse", "--verify", "--quiet", "HEAD^{commit}"); head.Err == nil && head.Exit == 1 {
				if _, unread := record.RefUnread(run, "HEAD"); !unread {
					return none
				}
			}
		}
		return "(git did not answer" + base.GitSaid(out) + ")"
	}
	file := func(data []byte, err error) (string, bool) {
		if err != nil {
			return "(not readable: " + lifeOneLine(err.Error()) + ")", !base.NothingThere(err)
		}
		return string(data), true
	}
	s := lifeSidecar{
		At:      record.StatefileStampTime(w.Now()),
		Trigger: trigger,
		Branch:  strings.TrimSuffix(git("(not a git repo)", "branch", "--show-current"), "\n"),
		Commit:  strings.TrimSuffix(git("(none)", "log", "-1", "--oneline"), "\n"),
		Tree:    git("(not readable)", "status", "--short"),
	}
	view, there, err := record.SprintViewBytes(w, w.Root, record.SprintImplementation)
	s.Sprint, _ = file(view, err)
	s.HasSprint = there || err != nil
	s.GateLog, s.HasGateLog = file(w.FS.ReadFile(record.GatelogPath(w)))
	return s
}

// lifeRoundRead is the text for the newest round of the sprint, or "" when the sprint has none. With an error
// nothing is written: half a round must not read as the whole.
func lifeRoundRead(w base.World, deadline time.Time) (string, error) {
	sprint, err := record.SprintNext(w, w.Root)
	if err != nil {
		return "", err
	}
	slot := "planning-artifacts/s" + strconv.Itoa(sprint)
	rel := record.OutputName + "/" + slot + "/shards"
	rounds, err := lifeRounds(w, record.OutputPath(w, slot+"/shards"))
	if err != nil || len(rounds) == 0 {
		return "", err
	}
	name, next := lifeNewest(rounds)
	r := lifeRound{Slot: rel, Dir: rel + "/" + name, Next: next, Of: len(rounds), Pending: "docs/escalations/pending.md"}

	end := deadline.Add(-lifeRoundMargin)
	look := w.Now().Add(lifeLookWait)
	if look.After(end) {
		look = end
	}
	if err := lifeRoundPlace(w, slot, name); err != nil {
		return "", err
	}
	here := w
	here.Cwd = w.Root // the look falls back to the caller's directory, and that may be another project
	rows, answered := lifeRoundLook(here, r.Dir, false, look)
	if !answered {
		return "", errors.New("the look at " + base.ShownName(r.Dir) + " gave no whole answer")
	}
	r.Rows = rows

	beats, err := lifeBeats(w, record.OutputPath(w, slot), "shards/"+name+"/", end)
	if err != nil {
		r.BeatsErr = err.Error()
	} else if beat, _ := lifeNewest(beats); beat != "" {
		data, err := w.FS.ReadFile(w.Root + "/" + beat)
		if err != nil {
			r.BeatsErr = err.Error()
		}
		r.Beat, r.Beats, r.BeatText = beat, len(beats), string(data)
	}
	if !w.Now().Before(end) {
		r.EscErr = "no time was left to read it"
	} else {
		var judged base.Result
		if r.Esc, r.Counts, judged = checks.EscRows(w, w.Root+"/"+r.Pending); judged.Exit > 1 {
			r.EscErr = "it could not be judged; " + lifeRun(checks.EscOpenVerb) + " says why"
		} else if r.Counts.Total == 0 {
			r.EscErr = "it is not there or holds no entry"
		}
	}
	return lifeRoundRender(r), nil
}

// lifeRoundPlace refuses a round whose directory, or the directory of rounds, is a link or is stored under another
// name. The look goes by the place that is reached: it would name another round, or miss the merged record. A link at the
// sprint's directory or above it does neither.
func lifeRoundPlace(w base.World, slot, name string) error {
	at, err := base.PhysicalPath(w.FS, w.Root, record.OutputPath(w, slot))
	if err != nil {
		return err
	}
	dir, err := base.PhysicalPath(w.FS, w.Root, record.OutputPath(w, slot+"/shards/"+name))
	if err != nil {
		return err
	}
	if dir != at+"/shards/"+name {
		return errors.New("the round " + base.ShownName(name) + " is reached through a link or under another name, so its merged record cannot be found")
	}
	return nil
}

// lifeRounds are the round directories under dir, in name order; none when dir is not there.
func lifeRounds(w base.World, dir string) ([]lifeSidecarEntry, error) {
	names, err := w.FS.ReadDir(dir)
	if base.NothingThere(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var out []lifeSidecarEntry
	for _, n := range names {
		if strings.HasPrefix(n, ".") {
			continue
		}
		st, err := w.FS.Stat(dir + "/" + n)
		if err != nil && !base.NothingThere(err) {
			return nil, err
		}
		if err == nil && st.IsDir {
			out = append(out, lifeSidecarEntry{n, st.ModTime})
		}
	}
	return out, nil
}

// lifeBeats are the wait commands under dir that name the round, in path order, each by its path from the
// root. A link is not followed.
func lifeBeats(w base.World, dir, round string, end time.Time) ([]lifeSidecarEntry, error) {
	if !w.Now().Before(end) {
		return nil, errors.New("no time was left")
	}
	names, err := w.FS.ReadDir(dir)
	if err != nil {
		return nil, err
	}
	var out []lifeSidecarEntry
	for _, n := range names {
		path := dir + "/" + n
		st, err := w.FS.Lstat(path)
		if base.NothingThere(err) {
			continue
		}
		if err != nil {
			return nil, err
		}
		if st.IsDir {
			below, err := lifeBeats(w, path, round, end)
			if err != nil {
				return nil, err
			}
			out = append(out, below...)
		} else if n == "join.cmd" && st.IsRegular {
			data, err := w.FS.ReadFile(path)
			if err != nil {
				return nil, err
			}
			if strings.Contains(string(data), round) {
				out = append(out, lifeSidecarEntry{strings.TrimPrefix(path, w.Root+"/"), st.ModTime})
			}
		}
	}
	return out, nil
}
