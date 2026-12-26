package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

func init() {
	base.Register(base.Verb{Name: JoinPartVerb, Usage: "<part.md>", Run: JoinPart})
}

// JoinPartAnswer is what the check of one part came to.
type JoinPartAnswer struct {
	// Fault says what the check could not read or run: the part is not passed, and Refusals holds what the
	// arms that did run refused.
	Fault string
	// Refusals are the join's own, without the leading `REFUSED: `. A part with none and no Fault passes.
	Refusals []string
	// Lines is what the check prints beside them, in order: `NOTE: ` lines for an arm that was not run, the
	// `WARN: ` lines of the seat checks, `GAPFILL: ` lines, and last, on a pass, the `CHECK-PART: ` line.
	Lines    []string
	Warnings int // how many of Lines are warnings
}

// JoinPart checks one part file as the join will: Exit 0 with the `CHECK-PART:` line, Exit 1 with every
// refusal on Stderr (and a note when something the check reads could not be read), Exit 2 when the part could not
// be read or the check, with nothing refused, could not finish.
// Values["warnings"] is the number of warnings.
func JoinPart(w base.World, args []string) base.Result {
	if len(args) != 1 || args[0] == "" || joinHasPrefix(args[0], "-") {
		return base.Usage(w, JoinPartVerb)
	}
	path := args[0]
	if is, err := joinIsFile(w, path); err != nil {
		return joinRefuse(w, "REFUSED: the part %s", joinUnlooked(path, err))
	} else if !is {
		return joinRefuse(w, "REFUSED: %s needs an existing part file (got '%s')", JoinPartVerb, path)
	}
	data, err := w.FS.ReadFile(path)
	if err != nil {
		return joinRefuse(w, "REFUSED: the part %s cannot be read: %v", path, err)
	}
	a := JoinCheckPart(w, path, data)
	if a.Fault != "" && len(a.Refusals) == 0 {
		return joinRefuse(w, "REFUSED: %s", a.Fault)
	}
	for _, l := range a.Lines {
		fmt.Fprintln(w.Stdout, l)
	}
	for _, r := range a.Refusals {
		fmt.Fprintln(w.Stderr, joinTold("REFUSED: "+r))
	}
	if a.Fault != "" {
		fmt.Fprintln(w.Stderr, joinTold("NOTE: the check did not finish: "+a.Fault))
	}
	res := base.Result{Values: map[string]string{"warnings": fmt.Sprint(a.Warnings)}}
	if len(a.Refusals) > 0 {
		res.Exit = 1
	}
	return res
}

// JoinCheckPart holds one part to the join's entry contract, its repair fields and its check fields, and, by
// the tree its path lies in, to its party sources and to the write ledger for the files its edit lines cite.
// data is the bytes judged; path is where the part is filed, and the tree is found from path alone. The seat
// checks, which judge whole rounds, only warn, and only on a part with no refusal.
func JoinCheckPart(w base.World, path string, data []byte) JoinPartAnswer {
	var a JoinPartAnswer
	name := joinBase(path)
	if joinOdd(name) {
		return JoinPartAnswer{Refusals: []string{joinOddPart(path)}}
	}
	if joinOdd(path) {
		return JoinPartAnswer{Fault: "the part " + path + " has a path no line can hold; the join takes no such part"}
	}
	part := []joinFile{{Name: name, Path: path, Data: data}}
	dir, asked, err := base.PhysicalPathAsked(w.FS, w.Cwd, joinPathDir(path))
	if err != nil {
		return JoinPartAnswer{Fault: fmt.Sprintf("the directory of %s cannot be resolved: %v", path, err)}
	}
	place := joinPartPlaceOf(dir + "/" + name)
	// The names say where the part is filed: the working directory as it is named, then the path as given, each
	// `.` step dropped and each `..` step taking back the name before it. A link among them stays a name. Names
	// that lead to another directory than the one the part is in say nothing.
	named := joinPartNamed(w.Cwd, path)
	if _, at, err := base.PhysicalPathAsked(w.FS, w.Cwd, joinPathDir(named)); err != nil || at != asked {
		return JoinPartAnswer{Fault: "the part " + path + " is named through a `..` step that crosses a link; name it by a path that has none"}
	}
	// Whether the part is a party's, a lane's or a round's is read off its own name and its directory's.
	for _, at := range []string{path, joinPathDir(named)} {
		if text, err := joinNotAsHeld(w, at); err != nil {
			return JoinPartAnswer{Fault: fmt.Sprintf("how %s is named cannot be told: %v", at, err)}
		} else if text != "" {
			return JoinPartAnswer{Refusals: []string{"the part " + path + ": " + text}}
		}
	}
	given := joinPartPlaceOf(named)
	// Only a path that itself spells the layout places the part in the tree those names give.
	spelled := joinPartPlaceOf(path).InTree
	if spelled {
		if !given.InTree {
			return JoinPartAnswer{Fault: "the part " + path + " is named with a `.` or `..` step where its repair directory stands; name it by a path that has none"}
		}
		place = given
	}
	tree := joinTreeOf(w, "")
	sprint := "0"
	if place.InTree {
		dir = joinDropSlash(place.State) + "/planning-artifacts/s" + place.Sprint + "/shards/" + place.Dir
		if place.State == "/" || joinBase(place.State) != record.OutputName {
			return JoinPartAnswer{Fault: "the part " + path + " lies under a state directory that is not named " + record.OutputName}
		}
		tree, sprint = joinTreeOf(w, place.State), place.Sprint
	}
	if tree.Err != nil {
		return JoinPartAnswer{Fault: tree.Unresolved()}
	}
	seatDir := tree.SeatDir(sprint)

	rows := joinContractCheck(part, false, JoinDispositionKey)
	rep := joinContractTell(rows, false, func(cite string) string {
		return joinGapWhere(w, tree.Parent[:len(tree.Parent)-1], cite)
	})
	a.Refusals = append(a.Refusals, rep.Refusals...)
	for _, c := range rep.Rulings {
		// An operator's words are looked up in the state directory the path spells, and in the project's where it
		// spells none; a timed decision is the project's, asked about by the directory and the sprint the names
		// give, and by no sprint where they spell no layout.
		at, asDir, asSprint := w, dir, sprint
		if spelled {
			at = tree.W
		}
		if form, _ := joinRulingRead(c.Cite); form == joinRulingTimed {
			at, asDir, asSprint = w, joinPathDir(named), ""
			if given.InTree {
				asSprint = given.Sprint
			}
		}
		refusals, notes, fault := joinRulingCheck(at, []joinRulingCite{c}, asDir, asSprint)
		a.Refusals = append(a.Refusals, refusals...)
		a.Lines = append(a.Lines, notes...)
		if fault != "" {
			a.fault(fault)
		}
	}

	deferOK := true
	if place.InTree {
		var err error
		if deferOK, err = joinPartDefers(w, dir); err != nil {
			a.fault("how the round of " + path + " was split cannot be told: " + err.Error())
			deferOK = true
		}
	}
	if has, err := joinRepairField(); err != nil {
		a.fault(err.Error())
	} else {
		a.Refusals = append(a.Refusals, joinPartFields(name, path, data, deferOK, has)...)
	}

	seats := false
	if place.Party {
		if seats, err = joinIsDir(w, seatDir); err != nil {
			a.fault(joinUnlooked(seatDir, err))
		}
	}
	if place.Party && !seats && err == nil {
		a.Lines = append(a.Lines, "NOTE: "+name+" is a party repair part but "+seatDir+" does not exist; its sources were not resolved (the join refuses a party repair with no seat files)")
	}
	if seats {
		files, fault := joinTreeSeats(w, seatDir)
		if physical, err := joinPhysical(w, seatDir); fault != "" {
			a.fault(fault)
		} else if err != nil {
			a.fault(joinUnlooked(seatDir, err))
		} else {
			a.Refusals = append(a.Refusals, joinSrcRefusals(seatDir, joinSrcCheck(seatDir, physical, files, part))...)
		}
	}

	if !place.InTree {
		a.Lines = append(a.Lines, "NOTE: "+path+" is not under <state>/planning-artifacts/s<N>/shards/<dir>/; the party-source and ledger-citation arms were not run")
	} else {
		cited := joinCiteParts(part, tree.Place())[0].Tokens
		led := record.ArtifactWrites(tree.W)
		switch led.Answer {
		case record.ArtifactAbsent:
			a.Lines = append(a.Lines, "NOTE: no write ledger at "+tree.Ledger+"; the edit: citations of "+name+" were not resolved")
		case record.ArtifactUnreadable:
			a.fault(fmt.Sprintf("the write ledger %s cannot be read: %v", tree.Ledger, led.Err))
		default:
			// A ledger with a line that is no row is still read for the rows it has: the join refuses that
			// ledger, and a token none of its rows names is refused here as it will be there.
			if led.Answer == record.ArtifactUnparseable && len(cited) > 0 {
				a.Lines = append(a.Lines, "NOTE: the write ledger "+tree.Ledger+" does not parse as JSON lines (the join refuses that ledger); the edit: citations of "+name+" were resolved against the rows it has")
			}
			for _, t := range joinPartUnwritten(joinTreeWritten(led.Rows), cited) {
				a.Refusals = append(a.Refusals, joinPartUnwrittenText(name, t, tree.Ledger))
			}
		}
	}

	if seats && len(a.Refusals) == 0 && a.Fault == "" {
		belt := joinSeatCheck(w, seatDir, part, true)
		if belt.Fault != "" {
			a.fault(belt.Fault)
		}
		a.Lines = append(a.Lines, belt.Skips...)
		a.Lines = append(a.Lines, belt.Warnings...)
		a.Warnings = len(belt.Warnings)
	}
	a.Lines = append(a.Lines, rep.Gaps...)
	if len(a.Refusals) == 0 && a.Fault == "" {
		a.Lines = append(a.Lines, "CHECK-PART: "+path+" -- the join's entry contract, the disposition/edit/derivation repair fields and the check fields (advisor:, derivations:) hold; the cross-part arms (DOUBLE, coverage, the window) are the join's")
	}
	return a
}

// joinPartDefers: the round was split by section or by subject, or its lanes edit kept section copies, so a part of
// it may leave its derivations to the join.
func joinPartDefers(w base.World, dir string) (bool, error) {
	for _, p := range []string{dir + "/sections/.manifest", dir + "/.subject"} {
		if is, err := joinIsFile(w, p); err != nil || is {
			return is, err
		}
	}
	sections, err := JoinLaneCopiesAt(w, dir)
	return sections != "", err
}

// fault keeps the first thing the check could not read; the refusals found before and after it stay.
func (a *JoinPartAnswer) fault(text string) {
	if a.Fault == "" {
		a.Fault = text
	}
}

// joinPartNamed is a part's path by its names, from the root: the working directory first when the path is not
// absolute. No name is looked up on disk.
func joinPartNamed(cwd, path string) string {
	if !joinHasPrefix(path, "/") {
		path = cwd + "/" + path
	}
	var steps []string
	for _, s := range strings.Split(path, "/") {
		switch s {
		case "", ".":
		case "..":
			if len(steps) > 0 {
				steps = steps[:len(steps)-1]
			}
		default:
			steps = append(steps, s)
		}
	}
	return "/" + strings.Join(steps, "/")
}
