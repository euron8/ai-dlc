package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// briefPartyIn is everything a party round's briefs are written from. Bound says, for each seat, whether
// its rendered definition is current. Paths are as a brief names them; texts are without the line ends that
// close them.
type briefPartyIn struct {
	Axis, Sprint, Step string
	Seats              []string
	Bound              map[string]bool
	Rows               []briefMapRow
	MapName, MapText   string
	SubjectDir, Doc    string
	Focus, Cited       string
	SeatDir            string // where the seats' deliverables go
	Engine             string // record.EngineDir
}

// briefPartyMember is one member of the round: the brief's file name, the seat, the deliverable and the
// brief's text.
type briefPartyMember struct{ Name, Seat, Deliverable, Text string }

// briefSeats reads the seats: names of lower-case ASCII letters and '-', a letter first, with one or more
// spaces between them, none twice.
func briefSeats(s string) (seats []string, why string) {
	const want = "--seats \"<seat> <seat>...\" is required: space-separated seat names, each a lower-case letter and then lower-case letters and '-'"
	if s == "" {
		return nil, want
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; !(c >= 'a' && c <= 'z' || c == ' ' || c == '-') {
			return nil, want
		}
	}
	for _, seat := range strings.Split(s, " ") {
		switch {
		case seat == "":
			continue
		case seat[0] == '-':
			return nil, "--seats: seat '" + seat + "' does not open with a lower-case letter"
		case briefHas(seats, seat):
			return nil, "--seats names '" + seat + "' twice"
		}
		seats = append(seats, seat)
	}
	if len(seats) == 0 {
		return nil, "--seats names no seat"
	}
	return seats, ""
}

// briefPartyCover refuses a map whose ordinals are not exactly 1..K: a party round covers every part.
func briefPartyCover(rows []briefMapRow, name string) *briefNo {
	have := map[string]bool{}
	for _, r := range rows {
		have[briefNumber(r.F[0])] = true
	}
	for i := 1; i <= len(rows); i++ {
		if !have[strconv.Itoa(i)] {
			return briefRefuse(BriefRefusedMap, "--map %s has an ordinal gap: %d rows but no ordinal %d; a party round covers 1..K, so regenerate the map with the axis's own map verb", base.ShownName(name), len(rows), i)
		}
	}
	return nil
}

// briefPartyBriefs writes a party round's briefs in memory: every seat's cross member first, then every
// seat's part members.
func briefPartyBriefs(in briefPartyIn) (out []briefPartyMember, no *briefNo) {
	k := strconv.Itoa(len(in.Rows))
	cover := briefCover(len(in.Rows), ",")
	read := strings.Replace(briefThrough, "chunks", "Read chunks", 1) + "; " + briefHalve
	var whole string
	switch in.Axis {
	case briefAxisFiles:
		whole = "Subject: EVERY story file under " + in.SubjectDir + " (the whole map below). Read them all (in " + read + ")."
	case briefAxisSections:
		whole = "Subject: the whole document " + in.Doc + " (read it in " + read + ")."
	default:
		whole = "Subject: every subject file the map below names, whole (read each in " + read + ")."
	}
	whole += " Raise cross-part defects only: every finding cites two or more of the map ordinals (" + cover + ") on its `sections:` line.\nThe map (" + k + " parts):\n" + in.MapText
	add := func(name, seat, deliverable, shard, token, subject, own string) *briefNo {
		cite := "citing the map ordinals it rests on"
		if own != "" {
			cite += ", your own ordinal (" + own + ") among them"
		}
		body := record.BriefDeliverableKey + " " + deliverable + "\n" + record.BriefShardKey + " " + shard + "\n" + record.BriefRoleKey + " " + seat + "\n" + record.BriefEngineKey + " " + base.ShellWord(in.Engine) + "\n\n" + subject +
			"\n\nYou edit nothing: not the subject and not any other file; your one write is your deliverable, with Write or Edit, never Bash. Every finding in it opens a `##` heading whose first token is the finding's id (`## F-1 (major) sections: 2`), carrying one `sections:` line " + cite + ". Ids collide across seats, so a finding is named by your file and its id together. That `##` form is the seat grammar; never write a finding as a `### ` heading."
		if in.Focus != "" {
			body += "\n\nReview focus:\n" + in.Focus
		}
		body += "\n\nThe subject's cited paths, resolved. A path the subject cites that has no line below resolves as cited; a `SUFFIX <cited> <path>` line names the path to read in its place; an `AMBIGUOUS` path is listed with `git ls-files` before it is read; an `ABSENT` path does not exist and is not read.\n" + in.Cited +
			"\n\nWrite your deliverable EARLY: Write its header first (a title line naming the step, your seat and your part), then append each finding as soon as it is verified. When you have finished, and only then, close it with ONE Bash call, `" + briefMarkCommand(in.Engine, WaitMarkVerb, deliverable, in.Step, seat, token, WaitFindingsField+"<n>") + "`, where <n> is the number of `##` findings in the file (0 when it carries none). Never write its closing line yourself and never edit the file after that call."
		first := briefHead("You are the "+seat+" seat of the AI/DLC party round of step "+in.Step+" (sprint "+in.Sprint+", "+in.Axis+" axis).", briefRoleFull(briefRolesDir+seat+".md"), !in.Bound[seat], body)
		text := first + "\n\n" + body
		if no := briefSizeNo(name, text, "shorten the focus or the cited-paths text, or split the round"); no != nil {
			return no
		}
		out = append(out, briefPartyMember{name, seat, deliverable, text})
		return nil
	}
	for _, seat := range in.Seats {
		if no := add(seat+"-cross.brief", seat, in.SeatDir+"/"+in.Step+"-"+seat+"-cross.md", "cross/"+k+" g1/1 "+cover, "cross",
			"You are this seat's ONE cross agent: you read the WHOLE subject.\n"+whole, ""); no != nil {
			return nil, no
		}
	}
	for _, seat := range in.Seats {
		for _, r := range in.Rows {
			o := r.F[0]
			var key, subject string
			switch in.Axis {
			case briefAxisFiles:
				key = r.F[1]
				subject = "Subject: ONE story file, " + in.SubjectDir + "/" + r.F[1] + ". Read it fully (in " + read + ")."
			case briefAxisSections:
				key = r.F[3]
				subject = "Your span: lines " + r.F[1] + "-" + r.F[2] + " of the REAL document " + in.Doc + " (read that range of the real file, read-only; you may read the whole document for context, in " + read + ", but raise findings only on your span)."
			default:
				key = r.F[4]
				subject = "Your span: lines " + r.F[2] + "-" + r.F[3] + " of " + r.F[1] + ", part " + o + " of the subject (read that range read-only; you may read the whole file for context, in " + read + ", but raise findings only on your span)."
			}
			key = strings.TrimLeft(key, " \t")
			if key == "" {
				return nil, briefRefuse(BriefRefusedMapRow, "--map %s row %s has no part key in the %s axis's column; regenerate it with the axis's own map verb", base.ShownName(in.MapName), o, in.Axis)
			}
			n := briefNumber(o)
			if no := add(seat+"-"+o+".brief", seat, in.SeatDir+"/"+in.Step+"-"+seat+"-"+o+".md", n+"/"+k+" "+key, o, subject, n); no != nil {
				return nil, no
			}
		}
	}
	return out, nil
}
