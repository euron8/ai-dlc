package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// briefMapRow is one row of an ordinal map: the line as written and its tab-separated fields, the ordinal
// first.
type briefMapRow struct {
	Line string
	F    []string
}

// briefMapFields is how many fields a row of an axis's map has: files `<ordinal> <name>`, sections
// `<ordinal> <first> <last> <heading>`, subject `<ordinal> <file> <first> <last> <stem heading>`.
func briefMapFields(axis string) int {
	switch axis {
	case briefAxisSections:
		return 4
	case briefAxisSubject:
		return 5
	}
	return 2
}

// briefMapRows reads a map, by one rule in every verb: an empty line and a line that opens with `#` are no
// row; every other line is exactly its axis's fields, none empty, the ordinal and the line numbers digits.
// A map with no row, with one number twice, or whose last line has no line end, is refused.
func briefMapRows(text, axis, name string) (rows []briefMapRow, no *briefNo) {
	want := briefMapFields(axis)
	if text != "" && !strings.HasSuffix(text, "\n") {
		return nil, briefRefuse(BriefRefusedMapRow, "--map %s does not close with a line end, so its last row is not a whole one; pass the map the axis's own map verb printed", base.ShownName(name))
	}
	seen := map[string]bool{}
	for _, l := range briefLines(text) {
		if l == "" || l[0] == '#' {
			continue
		}
		f := strings.Split(l, "\t")
		ok := len(f) == want && strings.IndexByte(l, '\r') < 0
		for _, v := range f {
			ok = ok && v != ""
		}
		if ok {
			ok = briefDigits(f[0])
			switch axis {
			case briefAxisSections:
				ok = ok && briefDigits(f[1]) && briefDigits(f[2])
			case briefAxisSubject:
				ok = ok && briefDigits(f[2]) && briefDigits(f[3])
			}
		}
		if !ok {
			return nil, briefRefuse(BriefRefusedMapRow, "--map %s row %s is not a row of the %s axis's map (%d tab-separated fields, none empty, the ordinal and line numbers digits); pass the map the axis's own map verb printed", base.ShownName(name), strconv.Quote(l), axis, want)
		}
		if n := briefNumber(f[0]); seen[n] {
			return nil, briefRefuse(BriefRefusedMap, "--map %s repeats ordinal %s; regenerate it with the axis's own map verb", base.ShownName(name), f[0])
		} else {
			seen[n] = true
		}
		rows = append(rows, briefMapRow{Line: l, F: f})
	}
	if len(rows) == 0 {
		return nil, briefRefuse(BriefRefusedMap, "--map %s has no row; regenerate it with the axis's own map verb", base.ShownName(name))
	}
	return rows, nil
}

// briefOrdinals is the ordinals of some rows as the map spells them.
func briefOrdinals(rows []briefMapRow) (out []string) {
	for _, r := range rows {
		out = append(out, r.F[0])
	}
	return out
}

// briefCover is the positions 1..k, joined by sep.
func briefCover(k int, sep string) string {
	var out []string
	for i := 1; i <= k; i++ {
		out = append(out, strconv.Itoa(i))
	}
	return strings.Join(out, sep)
}

// briefRegion copies a generated provenance region out of a role or procedures file: from the first line
// that opens with the region's begin mark for kind, through the first line after it that holds the end
// mark, or to the end of the file. ok is false unless the copy holds the block's own mark and, after it,
// an end mark.
func briefRegion(text, kind string) (region string, ok bool) {
	begin := briefRegionBegin + kind + " "
	var out []string
	on := false
	for _, l := range briefLines(text) {
		if !on && strings.HasPrefix(l, begin) {
			on = true
		}
		if !on {
			continue
		}
		out = append(out, l)
		if strings.Contains(l, briefRegionEnd) {
			break
		}
	}
	region = briefTrimEnd(strings.Join(out, "\n"))
	at := strings.Index(region, briefRegionBlock)
	return region, at >= 0 && strings.Contains(region[at+len(briefRegionBlock):], briefRegionEndOf)
}

// briefRegionSkill is the skill an elicitation region names: on its first line that opens with `skill:`, the
// word after it, up to a separator or a `#`. "" for none, and for a word that is no single directory name.
func briefRegionSkill(region string) string {
	sep := func(c byte) bool { return c == ' ' || c >= '\t' && c <= '\r' }
	for _, l := range briefLines(region) {
		v, ok := strings.CutPrefix(l, "skill:")
		if !ok {
			continue
		}
		for v != "" && sep(v[0]) {
			v = v[1:]
		}
		end := 0
		for end < len(v) && !sep(v[end]) && v[end] != '#' {
			end++
		}
		v = v[:end]
		if v == "." || v == ".." || !briefOnly(v, "._-") {
			return ""
		}
		return v
	}
	return ""
}

// briefPredecessor is the previous pass's record among the prior records of a files-axis review: the one
// whose name closes with `-adversarial-p<k>.md` for the highest k below pass. "" for none.
func briefPredecessor(prior []string, pass string) string {
	best, bestK := "", ""
	for _, p := range prior {
		b := briefBase(p)
		at := strings.LastIndex(b, "-adversarial-p")
		stem, md := strings.CutSuffix(b, ".md")
		if at < 0 || !md || at+len("-adversarial-p") > len(stem) {
			continue
		}
		k := stem[at+len("-adversarial-p"):]
		if !briefDigits(k) || !briefLess(k, pass) {
			continue
		}
		if best == "" || briefLess(bestK, k) {
			best, bestK = p, k
		}
	}
	return best
}

// briefAdvIn is everything the briefs of a review or elicitation round are written from. Paths are as a
// brief names them; texts are as read, without the line ends that close them.
type briefAdvIn struct {
	Round, Axis, Sprint, Artifact, Pass string
	ShardDir                            string
	Rows                                []briefMapRow
	K                                   int    // of the full map
	AllOrd                              string // the full map's ordinals, joined by ", "
	FullMap                             string // subject: the full map's rows
	SubjectDir, Doc                     string
	SubjectFiles                        string // subject: every file of it, joined by ", "
	Notarize                            string // subject: the two notarization lines and what introduces them
	RoleFile, RoleName                  string
	Sent                                bool
	StepLabel                           string
	Focus, Gated                        string
	Prior                               []string
	Region, Method                      string
}

// briefAdvSeat is the seat word of an adversary's mark.
const briefAdvSeat = "adversary"

const briefAdvReadWhole = "in " + briefThrough + ", and " + briefHalve

// briefNotarize is what a subject-axis brief tells its reader to write in its provenance block. pairs are
// `<stem><sep><sha256>`.
func briefNotarize(manifest string, pairs []string) string {
	out := "Your provenance block notarizes the whole subject. Write these two lines in it exactly as they stand here, both values whole, whatever file your findings cite:\nartifact: " + manifest + "\nartifact_sha:"
	for _, p := range pairs {
		out += " " + p
	}
	return out
}

// briefMethod names the elicitation skill as a shard's method. missing: the skill file was not there.
func briefMethod(skillFile string, missing bool) string {
	out := "Method: Read `" + skillFile + "` whole (" + briefChunks + "), treat `" + strings.TrimSuffix(skillFile, "SKILL.md") + "` as the skill root for the bare paths it names, and follow it, scoped to your part; it supplies the method. Record findings and edit nothing."
	if missing {
		out += " That file was missing when this brief was written: if it does not exist when you Read it, write in your deliverable that the skill file `" + skillFile + "` is missing, record no findings, keep the provenance block below with zero counts (the join needs it; with that sentence in the deliverable it is not a forged block), close the deliverable as this brief says, and stop."
	}
	return out
}

// briefAdvBriefs writes a round's briefs in memory: one a map row, then the cross brief. names are the
// shard keys in order (`<ordinal>`, then `cross`).
func briefAdvBriefs(in briefAdvIn) (names, texts []string, no *briefNo) {
	header := WaitHeaderConvergence
	if in.Round == "elicitation" {
		header = WaitHeaderElicitation
	}
	priorBlock := ""
	if len(in.Prior) > 0 {
		if in.Pass != "elicitation" {
			priorBlock = "Pass " + in.Pass + " reviews the REPAIR, not the document again. "
		}
		priorBlock += "Read these prior records first:"
		for _, p := range in.Prior {
			priorBlock += "\n" + p
		}
	}
	wholeBlock := ""
	if in.Axis == briefAxisFiles {
		if pred := briefPredecessor(in.Prior, in.Pass); pred != "" {
			wholeBlock = "Your story is reviewed WHOLE, not only the repair, when it is unchanged since the previous pass. Decide it this way: read the previous pass record `" + pred + "` (one of the prior records above) and its `artifact_sha:` line, a list of `<stem>@<sha>` or `<stem>=<sha>` pairs or one bare sha; take the pair whose `<stem>` is your story file's basename without `.md`; run `shasum -a 256 <your story file>` as one read-only Bash call. A bare sha is the sha of the file that the record's `artifact:` line names: when that is your story file, compare with that sha; when it is another file, the record gives no sha for your story. When the two shas match, the story is unchanged: review the WHOLE story, not only the repair. When they differ, or the record gives no sha for your story, review the repair."
		}
	}
	grammar := briefTrimEnd(MergeFindingGrammarText)
	add := func(key, shard, subject string) *briefNo {
		deliverable := in.ShardDir + "/" + key + ".md"
		body := record.BriefDeliverableKey + " " + deliverable + "\n" + record.BriefShardKey + " " + shard + "\n" + record.BriefRoleKey + " " + in.RoleName + "\n\n" + subject + "\n\nReview focus: " + in.Focus
		if priorBlock != "" {
			body += "\n\n" + priorBlock
			if wholeBlock != "" && key != "cross" {
				body += "\n\n" + wholeBlock
			}
		}
		if in.Gated != "" {
			body += "\n\n" + in.Gated
		}
		body += "\n\nRecord shape: the merge's grammar is the contract (FINDING GRAMMAR and THE FINDING ID, both below). Write the header EARLY: the title line, the `shard:` line, then the provenance block without its `verdict:` value. Each finding is a `### ` heading inside `## Findings` with an UPPERCASE severity word; on the convergence axis each CRITICAL or MAJOR finding carries its id. You are a SHARD: write the literal `NOT_ACCESSIBLE` for tool_use_id, `mode: subagent`, `lead_role: " + in.StepLabel + "`; delete each line's trailing ` #` comment because the merge reads every value literally. Fill `invoked_at` with the real UTC time and the counts truthfully." +
			"\n\n" + grammar +
			"\n\n" + in.Region +
			"\n\nWrite the deliverable with Write or Edit, never Bash. Once you have finished, and only then, close with ONE Bash call: `" + WaitCommand(WaitMarkVerb, deliverable, header, briefAdvSeat, key, WaitFindingsField+"<n>") + "` where <n> is the number of `### ` findings you wrote."
		first := briefHead("You are an AI/DLC ADVERSARIAL "+in.Round+" shard for sprint "+in.Sprint+"'s "+in.Artifact+" ("+in.Axis+" axis, pass "+in.Pass+").", briefRoleFull(in.RoleFile), in.Sent, body)
		text := first + "\n\n"
		if in.Method != "" {
			text += in.Method + "\n\n"
		}
		text += body
		if in.Axis == briefAxisSubject {
			if no := briefSizeNo(key+".brief", text, "shorten the --focus or --gated text, or pass fewer --prior records"); no != nil {
				return no
			}
		}
		names, texts = append(names, key), append(texts, text)
		return nil
	}
	k := strconv.Itoa(in.K)
	for _, r := range in.Rows {
		o := r.F[0]
		var shard, subject string
		switch in.Axis {
		case briefAxisFiles:
			shard = o + "/" + k + " " + r.F[1]
			subject = "Subject: ONE story file, " + in.SubjectDir + "/" + r.F[1] + ". Read it fully (in one Read; a file over 16 KB " + briefAdvReadWhole + "), plus the locked-requirements block and the sources it cites. Cite ONLY your own ordinal in `stories:` lines; cross-story defects are the cross shard's job."
		case briefAxisSubject:
			shard = o + "/" + k + " " + r.F[4]
			_, heading, _ := strings.Cut(r.F[4], " ")
			span := "Your span: lines " + r.F[2] + "-" + r.F[3] + " of the REAL file " + r.F[1] + ", part " + o + " of the requirements subject"
			if heading == record.PartSubjectWhole {
				span = "Your part: the WHOLE file " + r.F[1] + ", lines " + r.F[2] + "-" + r.F[3] + ", part " + o + " of the requirements subject"
			}
			subject = span + " (read that range of the real file, read-only, never a copy, " + briefAdvReadWhole + "; you may read the subject's files whole for context, but raise findings only on your span). Every finding carries exactly one `sections:` line citing ONLY your own ordinal (" + o + ").\n\n" + in.Notarize
		default:
			shard = o + "/" + k + " " + r.F[3]
			subject = "Your span: lines " + r.F[1] + "-" + r.F[2] + " of the REAL document " + in.Doc + " (read that range of the real file, read-only, never a copy; you may read the whole document for context, " + briefAdvReadWhole + ", but raise findings only on your span). Every finding carries exactly one `sections:` line citing ONLY your own ordinal (" + o + ")."
		}
		if no := add(o, shard, subject); no != nil {
			return nil, nil, no
		}
	}
	var cross string
	switch in.Axis {
	case briefAxisFiles:
		cross = "Subject: EVERY story file under " + in.SubjectDir + " (the whole map). Read them all (each in one Read; a file over 16 KB " + briefAdvReadWhole + "). Raise cross-story defects only; every finding carries one `stories:` line citing two or more of the map ordinals (" + in.AllOrd + ")."
	case briefAxisSubject:
		cross = "Subject: the whole requirements subject, every file of it: " + in.SubjectFiles + " (read each whole and read-only, " + briefAdvReadWhole + "). Raise cross-part defects only, within one file or across files; every finding carries one `sections:` line citing two or more of the map ordinals (" + in.AllOrd + ").\nThe map (" + k + " parts; ordinal, file, first line, last line, part):\n" + in.FullMap + "\n\n" + in.Notarize
	default:
		cross = "Subject: the whole document " + in.Doc + " (read it " + briefAdvReadWhole + "). Raise cross-section defects only; every finding carries one `sections:` line citing two or more of the map ordinals (" + in.AllOrd + ")."
	}
	if no := add("cross", "cross/"+k+" g1/1 "+briefCover(in.K, ", "), cross); no != nil {
		return nil, nil, no
	}
	return names, texts, nil
}

// briefAdvJoin is the command that waits on every deliverable of a review or elicitation round, with the
// header flag the round's kind owns.
func briefAdvJoin(round, shardDir string, names []string) string {
	header := WaitHeaderConvergence
	if round == "elicitation" {
		header = WaitHeaderElicitation
	}
	words := []string{WaitCompleteFlag, WaitShardHeaderFlag, header}
	for _, n := range names {
		words = append(words, shardDir+"/"+n+".md")
	}
	return WaitCommand(WaitVerb, words...)
}
