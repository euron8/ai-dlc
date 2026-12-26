package round

import (
	"fmt"
	"strconv"
	"strings"
	"time"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// joinSpecCheck answers whether the sprint's SPEC was re-derived after its last decision, and whether each
// new Render line of its memlog has a whole-file write of the SPEC behind it.
func joinSpecCheck(w base.World, in joinSpecIn) joinSpecOut {
	var o joinSpecOut
	at, own := "", "" // the memlog's path on disk, and in the ledger's spelling
	stale := in.Stale
	if in.Join {
		sprint := ""
		if !in.Stale {
			sprint = strconv.Itoa(in.Sprint)
		}
		if own = joinSpecPick(in.Paths, sprint); own == "" {
			if stale {
				o.skip("-- the split gave the SPEC no part, so no SPEC was repaired in this join")
			}
			return o
		}
		at = w.Root + "/" + own
	} else {
		path, found, err := record.JoinMemlogOfSprint(w, in.Sprint)
		if err != nil {
			o.Fault = fmt.Sprintf("the specs directory of sprint %d could not be listed: %v", in.Sprint, err)
			return o
		}
		if stale && !joinSpecCites(in.Records, in.Sprint) {
			name := ""
			if len(in.Records) > 0 {
				name = in.Records[0].Path
			}
			o.skip(fmt.Sprintf("-- %s cites no specs/s%d/ file, so it repaired no SPEC", name, in.Sprint))
			stale = false
		}
		if path == "" {
			if stale {
				o.skip("-- " + joinSpecNoMemlog(w, in.Sprint, found))
			}
			return o
		}
		at = path
		own = record.OutputName + strings.TrimPrefix(path, record.OutputDir(w))
	}
	if joinOdd(at) {
		o.Fault = "the memory log " + at + " has a path no line can hold"
		return o
	}
	if is, err := joinIsFile(w, at); err != nil {
		o.State, o.Fault = "", joinUnlooked(at, err)
		return o
	} else if !is {
		if stale {
			o.skip("-- " + at + " does not exist")
		}
		return o
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		verdict := "render-write"
		if stale {
			verdict = "render"
		}
		o.State, o.Fault = "", at+": the memlog could not be read; no "+verdict+" verdict"
		return o
	}
	m := record.JoinMemlogParse(data)
	if stale {
		joinSpecStale(&o, at, m, in.Join)
	}
	if in.Write {
		joinSpecWrite(w, &o, in, at, own, m)
	}
	if len(o.Refusals) > 0 {
		o.State = ""
	}
	return o
}

// joinSpecNoMemlog says why a sprint gives no one memlog.
func joinSpecNoMemlog(w base.World, sprint, found int) string {
	if sprint <= 0 {
		return "no --sprint, so no spec memlog is named"
	}
	dir := record.OutputPath(w, "specs/s"+strconv.Itoa(sprint))
	if found == 0 {
		return "no " + dir + "/*/" + record.JoinMemlogName
	}
	return fmt.Sprintf("%d memlogs under %s/; the kernel is exactly one", found, dir)
}

// joinSpecWrite asks the write question of one memlog that was read.
func joinSpecWrite(w base.World, o *joinSpecOut, in joinSpecIn, at, own string, m record.JoinMemlog) {
	dir := strings.TrimSuffix(at, "/"+record.JoinMemlogName)
	fault := func(text string) { o.State, o.Fault = "", text }
	ledger := record.ArtifactLedgerPath(w)
	noLedger := "write -- no write ledger at " + ledger + ", so no Render line is joined to a SPEC.md Write"
	if is, err := joinIsFile(w, ledger); err != nil {
		fault(joinUnlooked(ledger, err))
		return
	} else if !is {
		o.skip(noLedger)
		return
	}
	mine, bad := joinSpecTop(w, dir)
	if bad != "" {
		fault(bad)
		return
	}
	if !mine {
		o.skip("write -- " + at + " is not in a repository whose top is the project root, so its last commit (the floor) cannot be read")
		return
	}
	ct, committed, bad := joinSpecCommitted(w, dir)
	if bad != "" {
		fault(bad)
		return
	}
	floor, line := "", m.FrontEnd
	if ct != "" {
		sec, err := strconv.ParseInt(ct, 10, 64)
		if err != nil {
			fault("the commit time of " + at + " could not be read (git printed '" + ct + "')")
			return
		}
		floor = time.Unix(sec, 0).UTC().Format("2006-01-02T15:04:05Z")
		ok := false
		if line, ok = joinSpecFloor(m, record.JoinMemlogParse(committed)); !ok {
			o.skip("write -- " + at + " does not extend its committed text (rewritten above its last commit), so the lines since that commit cannot be told")
			return
		}
	}
	led := record.ArtifactWrites(w)
	rows, ok := led.Rows, led.Answer == record.ArtifactOK
	switch led.Answer {
	case record.ArtifactAbsent:
		o.skip(noLedger)
		return
	case record.ArtifactUnreadable:
		fault(fmt.Sprintf("the write ledger %s cannot be read: %v", ledger, led.Err))
		return
	case record.ArtifactUnparseable:
		data, err := w.FS.ReadFile(ledger)
		if err != nil {
			fault(fmt.Sprintf("the write ledger %s cannot be read: %v", ledger, err))
			return
		}
		rows, ok = joinSpecRows(data)
	}
	if !ok {
		o.skip("write -- the write ledger " + ledger + " does not parse as JSON lines")
		return
	}
	spec := joinSpecOf(own)
	specs, memlogs := joinSpecWrites(rows, own, spec, floor, in.Since, in.Until)
	joinSpecUnwritten(o, joinSpecCount{
		Name: at, Spec: spec, Floor: floor, Renders: joinSpecUncorrected(m, line),
		Specs: specs, Memlogs: memlogs, Window: in.Since != "", Join: in.Join,
	})
}

// joinSpecTop: the top of the repository dir lies in is the project root, with every link resolved, by whatever
// name either was asked for: a yes is held to more than a no, and two paths equal as asked for are equal as stored.
// A dir in no repository is git's own no.
func joinSpecTop(w base.World, dir string) (mine bool, fault string) {
	o := mergeGitPlain(w, dir, "rev-parse", "--show-toplevel")
	if _, fault = joinGitTold(o, dir); fault != "" {
		if o.Err == nil {
			if none, why := joinNoRepository(w, dir); none || why != "" {
				return false, why
			}
		}
		return false, fault
	}
	a, err := base.PhysicalPath(w.FS, w.Cwd, mergeGitLine(o))
	if err != nil {
		return false, "the top git names for " + dir + " cannot be resolved: " + err.Error()
	}
	b, err := base.PhysicalPath(w.FS, w.Cwd, w.Root)
	if err != nil {
		return false, "the project root " + w.Root + " cannot be resolved: " + err.Error()
	}
	return a == b, ""
}

// joinSpecCommitted is when the memlog of dir was last committed, "" for never, and its committed text, empty
// when the commit asked about holds none.
func joinSpecCommitted(w base.World, dir string) (at string, text []byte, fault string) {
	git := func(args ...string) base.Out { return mergeGitPlain(w, dir, args...) }
	out, fault := joinGitTold(git("log", "-1", "--format=%at", "--", record.JoinMemlogName), dir)
	if fault != "" {
		// A branch with no commit yet fails the same way.
		if has, why := joinGitHistory(w, dir, false, git); why == "" && !has {
			fault = ""
		}
		return "", nil, fault
	}
	if at = strings.TrimRight(out, "\n"); at == "" {
		return "", nil, ""
	}
	out, fault = joinGitTold(git("show", "HEAD:./"+record.JoinMemlogName), dir)
	if fault != "" {
		// So does a commit that holds no memlog.
		if held, why := joinGitTold(git("ls-tree", "--name-only", "HEAD", "--", record.JoinMemlogName), dir); why == "" && held == "" {
			out, fault = "", ""
		}
	}
	return at, []byte(out), fault
}
