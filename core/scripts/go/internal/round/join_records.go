package round

import (
	"fmt"
	"strconv"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/seal"
)

func init() {
	base.Register(base.Verb{Name: JoinSourcesVerb, Usage: "--sprint <N> <record> [<lane record>]...", Run: JoinRecordSources})
	base.Register(base.Verb{Name: JoinEscalationsVerb, Usage: "[--sprint <N>] <record> [<lane record>]...", Run: JoinRecordEscalations})
}

// JoinRecordSources checks a party repair's record that no join wrote: every entry's source resolves on the pair
// (seat file, finding id), the seats it applies are finished and recorded, and the entry contract holds. It
// then reports the escalations as JoinRecordEscalations does. It writes nothing.
func JoinRecordSources(w base.World, args []string) base.Result {
	return joinRecords(w, JoinSourcesVerb, args)
}

// JoinRecordEscalations checks the entry contract of a record with no seat files and reports its escalations: the
// open ones, the closed ones, the count, the routed findings no later source covers. The report is printed
// whether or not the record is refused; an open escalation is never a refusal. It writes nothing.
// Exit 0 pass, 1 refused, 2 could not run. Values: escalated, closed, cross_open (absent with no route file).
func JoinRecordEscalations(w base.World, args []string) base.Result {
	return joinRecords(w, JoinEscalationsVerb, args)
}

// joinRecordsArgs reads `[--sprint N] <record>...`.
func joinRecordsArgs(args []string) (sprint string, given bool, records []string, ok bool) {
	for i := 0; i < len(args); i++ {
		switch {
		case args[i] == "--sprint":
			if i+1 >= len(args) || given {
				return "", false, nil, false
			}
			sprint, given = args[i+1], true
			i++
		case args[i] == "" || joinHasPrefix(args[i], "-"):
			return "", false, nil, false
		default:
			records = append(records, args[i])
		}
	}
	return sprint, given, records, len(records) > 0
}

// joinRecordsOrder is the refusal for records given in an order that hides a closure: a lane round's record
// first, or round one's without the lane round's record that lies beside it. onDisk says whether a file of
// that name stands in the first record's directory.
func joinRecordsOrder(records []string, onDisk func(name string) bool) string {
	first := records[0]
	name, dir := joinBase(first), "."
	if at := joinLastIndex(first, "/"); at >= 0 {
		dir = first[:at]
	}
	if joinHasSuffix(name, ".md") && joinIndex(name, "-serial-repair-p") >= 0 {
		return first + " is a lane round's record; pass the round-1 record it repairs first, then this one"
	}
	sibling := joinRecordsLane(name)
	if sibling == "" || !onDisk(sibling) {
		return ""
	}
	for _, r := range records[1:] {
		if joinBase(r) == sibling {
			return ""
		}
	}
	return dir + "/" + sibling + " is the lane round's record for " + first + ", and its entries close this record's escalations; pass it after this one"
}

// joinRecordsLane is the name of the lane round's record that follows a round-one record; "" for a name that is no
// round-one record's. A pass that is no number still names one: a file of that name beside the record is not
// passed over.
func joinRecordsLane(name string) string {
	if artifact, pass, ok := JoinLaneName(name); ok {
		return artifact + "-repair-p" + pass + ".md"
	}
	if at := joinLastIndex(name, "-repair-p"); at >= 0 && joinHasSuffix(name, ".md") {
		return name[:at] + "-serial" + name[at:]
	}
	return ""
}

func joinRecords(w base.World, verb string, args []string) base.Result {
	sources := verb == JoinSourcesVerb
	sprint, given, paths, ok := joinRecordsArgs(args)
	if !ok {
		return base.Usage(w, verb)
	}
	if joinHasPrefix(sprint, "s") {
		sprint = sprint[1:]
	}
	if !given && !sources {
		sprint = "0"
	}
	if !joinDigits(sprint) {
		return joinRefuse(w, "REFUSED: --sprint must be a sprint number (got '%s')", sprint)
	}
	sprintN, err := strconv.Atoi(sprint)
	if err != nil {
		return joinRefuse(w, "REFUSED: --sprint must be a sprint number (got '%s')", sprint)
	}
	var records []joinFile
	for _, p := range paths {
		if joinOdd(p) {
			return joinRefuse(w, "REFUSED: the record %s has a path no line can hold", p)
		}
		if is, err := joinIsFile(w, p); err != nil {
			return joinRefuse(w, "REFUSED: the record %s", joinUnlooked(p, err))
		} else if !is {
			return joinRefuse(w, "REFUSED: %s needs an existing record (got '%s')", verb, p)
		}
		if text, err := joinNotAsHeld(w, p); err != nil {
			return joinRefuse(w, "REFUSED: the record %s", joinUnlooked(p, err))
		} else if text != "" {
			return joinRefuse(w, "REFUSED: the record %s", text)
		}
		data, err := w.FS.ReadFile(p)
		if err != nil {
			return joinRefuse(w, "REFUSED: the record %s cannot be read: %v", p, err)
		}
		records = append(records, joinFile{Name: joinBase(p), Path: p, Data: data})
	}
	refused := func(text string) base.Result {
		fmt.Fprintln(w.Stderr, joinTold("REFUSED: "+text))
		return base.Result{Exit: 1}
	}
	firstDir := joinPathDir(paths[0])
	unlooked := ""
	text := joinRecordsOrder(paths, func(name string) bool {
		is, err := joinIsFile(w, firstDir+"/"+name)
		if err != nil {
			unlooked = joinUnlooked(firstDir+"/"+name, err)
		}
		return is
	})
	if unlooked != "" {
		return joinRefuse(w, "REFUSED: %s", unlooked)
	}
	if text != "" {
		return refused(text)
	}

	// The seal: a record whose bytes are not those of its newest row is refused before anything reads it.
	tree := joinTreeOf(w, "")
	if tree.Err != nil {
		return joinRefuse(w, "REFUSED: %s", tree.Unresolved())
	}
	if is, err := joinIsDir(w, tree.State); err != nil {
		return joinRefuse(w, "REFUSED: %s", joinUnlooked(tree.State, err))
	} else if is {
		seals, err := seal.Check(w, tree.State, paths)
		if err != nil {
			return joinRefuse(w, "REFUSED: the content-seal check over %s did not run: %v", tree.Ledger, err)
		}
		for _, s := range seals {
			if s.Status == seal.StatusMismatch {
				return refused(s.File + " " + s.Text)
			}
		}
	}

	seatDir := tree.SeatDir(sprint)
	var refusals, out []string
	var src joinSrcResult
	if sources {
		if is, err := joinIsDir(w, seatDir); err != nil {
			return joinRefuse(w, "REFUSED: %s", joinUnlooked(seatDir, err))
		} else if !is {
			return refused("no seat files at " + seatDir + "; a party repair's sources resolve there")
		}
		if joinSrcKind(records[0].Data) == "PART" {
			return refused(paths[0] + " names only part tokens (<N>.md, cross-<N>.md) in its source: lines, so it is not a party repair; its escalations are read with " + base.Command(JoinEscalationsVerb, "--sprint", base.ShellWord(sprint), base.ShellWord(paths[0])))
		}
		seats, fault := joinTreeSeats(w, seatDir)
		if fault != "" {
			return joinRefuse(w, "REFUSED: %s", fault)
		}
		physical, err := joinPhysical(w, seatDir)
		if err != nil {
			return joinRefuse(w, "REFUSED: %s", joinUnlooked(seatDir, err))
		}
		src = joinSrcCheck(seatDir, physical, seats, records)
		refusals = append(refusals, joinSrcRefusals(seatDir, src)...)
		belt := joinSeatCheck(w, seatDir, records, false)
		if belt.Fault != "" {
			return joinRefuse(w, "REFUSED: %s", belt.Fault)
		}
		refusals = append(refusals, belt.Refusals...)
		out = append(out, belt.Skips...)
		if src.Entries == 0 {
			refusals = append(refusals, paths[0]+" carries no entry with a 'disposition:' line; nothing is attributed")
		}
	} else {
		keyed := false
		for _, l := range joinFieldLines(records[0].Data) {
			if JoinDispositionKey(l) {
				keyed = true
				break
			}
		}
		if !keyed {
			return refused(paths[0] + " carries no entry with a 'disposition:' line; no escalation can be read")
		}
	}

	// The entry contract and the closure, positional across the records in the order given.
	rep := joinContractTell(joinContractCheck(records, true, JoinDispositionKey), true, func(cite string) string {
		return joinGapWhere(w, tree.Parent[:len(tree.Parent)-1], cite)
	})
	refusals = append(refusals, rep.Refusals...)
	ruled, notes, fault := joinRulingCheck(w, rep.Rulings, "", sprint)
	if fault != "" {
		return joinRefuse(w, "REFUSED: %s", fault)
	}
	refusals = append(refusals, ruled...)
	out = append(out, notes...)
	for _, r := range records {
		refusals = append(refusals, JoinChecksField(r.Data, true, true).Refusals(r.Name)...)
	}
	spec := joinSpecCheck(w, joinSpecIn{Sprint: sprintN, Stale: true, Write: true, Records: records})
	if spec.Fault != "" {
		return joinRefuse(w, "REFUSED: %s", spec.Fault)
	}
	refusals = append(refusals, spec.Refusals...)

	// The lines that say the record checked out print only on a pass; the escalation report always prints.
	if len(refusals) == 0 {
		if sources {
			out = append(out, fmt.Sprintf("SOURCES: %s -- %d entries, %d sources, every one resolved in %s", paths[0], src.Entries, src.Sources, seatDir))
		} else {
			out = append(out, "ESCALATIONS: "+paths[0]+" -- every escalated entry, open or closed by a closes: line")
		}
	}
	out = append(out, rep.Escalated...)
	out = append(out, rep.Settled...)
	out = append(out, fmt.Sprintf("ESCALATED-COUNT: %d (%d closed by a later repaired entry's closes: line)", rep.EscN, rep.EscX))
	values := map[string]string{"escalated": strconv.Itoa(rep.EscN), "closed": strconv.Itoa(rep.EscX)}
	routeLines, open, routed, fault := joinRecordsRoute(w, paths[0], records)
	if fault != "" {
		return joinRefuse(w, "REFUSED: %s", fault)
	}
	out = append(out, routeLines...)
	if routed {
		values["cross_open"] = strconv.Itoa(open)
	}
	out = append(out, rep.Chains...)
	out = append(out, rep.Gaps...)
	if len(refusals) == 0 {
		out = append(out, spec.Lines...)
	}
	for _, l := range out {
		fmt.Fprintln(w.Stdout, l)
	}
	for _, r := range refusals {
		fmt.Fprintln(w.Stderr, joinTold("REFUSED: "+r))
	}
	res := base.Result{Values: values}
	if len(refusals) > 0 {
		res.Exit = 1
	}
	return res
}

// joinRecordsRoute reports which routed findings of round one no later source covers. The route file lies in
// round one's repair directory, found from the first record's name; with none there, nothing is printed.
func joinRecordsRoute(w base.World, first string, records []joinFile) (lines []string, open int, routed bool, fault string) {
	dir := joinRouteDir(first)
	at := record.JoinPartitionPath(dir)
	if is, err := joinIsFile(w, at); err != nil {
		return nil, 0, false, "the route file " + joinUnlooked(at, err)
	} else if !is {
		return nil, 0, false, ""
	}
	data, err := w.FS.ReadFile(at)
	if err != nil {
		return nil, 0, false, fmt.Sprintf("the route file %s cannot be read: %v", at, err)
	}
	if _, bad := record.JoinPartitionValidate(at, data); len(bad) > 0 && len(data) > 0 {
		return nil, 0, false, "the route file is damaged, so what it left open cannot be told: " + bad[0].Text
	}
	in := joinRouteOpenIn{Route: record.JoinPartitionParse(data), Empty: len(data) == 0}
	for _, r := range records {
		in.Records = append(in.Records, r.Data)
	}
	if last := joinRouteLastShard(records[0].Data); last != "" && joinIndex(last, "/") < 0 {
		is, err := joinIsFile(w, dir+"/"+last)
		if err == nil && is {
			in.LastPart, err = w.FS.ReadFile(dir + "/" + last)
			in.LastPartRead = true
		}
		if err != nil {
			return nil, 0, false, fmt.Sprintf("the part %s/%s cannot be read: %v", dir, last, err)
		}
	}
	lines, open = joinRouteOpen(in)
	return lines, open, len(lines) > 0, ""
}
