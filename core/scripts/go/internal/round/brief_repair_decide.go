package round

import (
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// briefSeatCited is the seat files a findings file's tokens cite: of each line's first word that holds
// `.md#`, what stands before its first `#`, without its directory.
func briefSeatCited(text string) (out []string) {
	for _, l := range briefLines(text) {
		words := briefWords(l)
		if len(words) == 0 || !strings.Contains(words[0], ".md#") {
			continue
		}
		k := briefBase(words[0][:strings.IndexByte(words[0], '#')])
		if k != "" {
			out = append(out, k)
		}
	}
	return out
}

// The marks that open and close the file list of a subject manifest, built from their parts.
const (
	briefManifestOpen  = "REQUIREMENTS_" + "SUBJECT v1"
	briefManifestClose = "REQUIREMENTS_" + "SUBJECT_END"
)

// briefManifestFiles is the `file: <stem> <path>` rows between a subject manifest's two marks, read a line
// at a time: the words are cut at blanks, and the path is all that follows the stem.
func briefManifestFiles(text string) (out [][2]string) {
	blank := func(c byte) bool { return c == ' ' || c == '\t' }
	word := func(s string) (w, rest string) {
		i := 0
		for i < len(s) && !blank(s[i]) {
			i++
		}
		w = s[:i]
		for i < len(s) && blank(s[i]) {
			i++
		}
		return w, s[i:]
	}
	in := false
	for _, l := range briefLines(text) {
		l = strings.Trim(l, " \t")
		k, rest := word(l)
		st, rel := word(rest)
		joined := k + " " + st + " " + rel
		if strings.Contains(joined, briefManifestOpen) {
			in = true
			continue
		}
		if strings.Contains(joined, briefManifestClose) {
			in = false
		}
		if in && k == "file:" {
			out = append(out, [2]string{st, rel})
		}
	}
	return out
}

// briefToken is a findings line's token: what stands before its first space.
func briefToken(line string) string {
	tok, _, _ := strings.Cut(line, " ")
	return tok
}

// briefTokens is the tokens of a findings file, one a line that has one.
func briefTokens(text string) (out []string) {
	for _, l := range briefLines(text) {
		if tok := briefToken(l); tok != "" {
			out = append(out, tok)
		}
	}
	return out
}

// briefCrossOwned finds the cross findings that a part's findings file lists too, compared by the token
// without its directory. parts are the part files with text, in map order.
func briefCrossOwned(cross string, parts []briefPartFind) (dup []string) {
	for _, p := range parts {
		var names []string
		for _, l := range briefLines(p.Text) {
			names = append(names, briefBase(briefToken(l)))
		}
		for _, l := range briefLines(cross) {
			tok := briefToken(l)
			if tb := briefBase(tok); tb != "" && briefHas(names, tb) {
				dup = append(dup, tok+" in "+p.Ordinal+".txt")
			}
		}
	}
	return dup
}

// briefPartFind is one part's findings file: the ordinal as the map spells it, and the file's text.
type briefPartFind struct{ Ordinal, Text string }

// briefRepIn is everything a repair round's part briefs are written from.
type briefRepIn struct {
	Axis, Sprint, Artifact, Pass string
	ShardDir, Step               string
	K                            int
	SubjectDir, Doc              string
	RoleFile, RoleName           string
	Sent                         bool
	Gated                        string // subject axis only
	Engine                       string // record.EngineDir
	Parts                        []briefRepPart
}

// briefRepPart is one part that has findings. Stem, File and Copy are the subject axis's (Copy "-" for a
// part with no section copy); Key is the files or sections axis's part key; First and Last a section's
// lines; SpecDir the directory a spec part's memlog is in.
type briefRepPart struct {
	Ordinal, Find string
	Key           string
	Stem, File    string
	First, Last   string
	Copy, Heading string
	SpecDir       string
}

// briefRepBriefs writes a repair round's part briefs in memory.
func briefRepBriefs(in briefRepIn) (names, texts []string, no *briefNo) {
	k := strconv.Itoa(in.K)
	for _, p := range in.Parts {
		deliverable := in.ShardDir + "/" + p.Ordinal + ".md"
		mark := briefMarkClose(in.Engine, deliverable, in.Step, p.Ordinal)
		var shard, part string
		story := false
		switch {
		case in.Axis == briefAxisFiles:
			story = true
			shard = p.Ordinal + "/" + k + " " + p.Key
			part = "Subject: ONE story file, " + in.SubjectDir + "/" + p.Key + ". " + briefFindHead
		case in.Axis == briefAxisSections:
			shard = p.Ordinal + "/" + k + " " + p.Key
			part = briefSectionPart(in.Doc, p.First, p.Last, in.ShardDir+"/"+briefSectionsDir+"/"+p.Ordinal+".md") + "\n\n" + briefFindHead
		default:
			cap := ""
			if p.Stem == "prd" {
				cap = "\n" + briefCapClause(false)
			}
			switch {
			case p.Stem == "SPEC":
				shard = p.Ordinal + "/" + k + " SPEC " + record.PartSubjectWhole
				part = briefRenderClause(p.SpecDir, in.Pass, WaitMarkVerb) + " Every `edit:` line for a SPEC fix cites `" + p.SpecDir + "/" + record.JoinMemlogName + "`. Cite `" + p.SpecDir + "/SPEC.md` on an `edit:` line exactly when you re-rendered it in this dispatch, and never otherwise. Append to `" + record.JoinMemlogName + "` with Edit and write `SPEC.md` with Write, never through Bash or a script.\n\n" + briefFindHead
			case p.Copy == "-":
				shard = p.Ordinal + "/" + k + " " + p.Stem + " " + record.PartSubjectWhole
				part = "Your part: the WHOLE file " + p.File + ", edited in place (a whole-file part: no section copy). Every `edit:` line cites it by that path." + cap + "\n\n" + briefFindHead
			default:
				shard = p.Ordinal + "/" + k + " " + p.Stem + " " + p.Heading
				part = briefSectionPart(p.File, p.First, p.Last, p.Copy) + cap + "\n\n" + briefFindHead
			}
		}
		body := record.BriefDeliverableKey + " " + deliverable + "\n" + record.BriefShardKey + " " + shard + "\n" + record.BriefRoleKey + " " + in.RoleName + "\n" + record.BriefEngineKey + " " + base.ShellWord(in.Engine) + "\n\n" + part + "\n" + briefTrimEnd(p.Find)
		if in.Gated != "" {
			body += "\n\n" + in.Gated
		}
		body += "\n\n" + briefRepairClose(story, mark)
		text := briefHead("You are one shard of the AI/DLC "+in.Artifact+" repair (sprint "+in.Sprint+", "+in.Axis+" axis, pass "+in.Pass+").", briefRoleFirst(in.RoleFile), in.Sent, body) + "\n\n" + body
		if in.Axis == briefAxisSubject {
			if no := briefSizeNo(p.Ordinal+".brief", text, "shorten the --gated text, or route some of this part's findings to the serial remediator"); no != nil {
				return nil, nil, no
			}
		}
		names, texts = append(names, p.Ordinal), append(texts, text)
	}
	return names, texts, nil
}

// briefCrossNote is the note a lane or fan-in brief carries for its cross findings.
func briefCrossNote(artifact, sprint, axis, lanePass, findDir, cross string, laneItem bool) string {
	stale := "the bytes from BEFORE the parallel part repairs: they are at least one round of edits stale (the plan lists no lane item)"
	if laneItem {
		stale = "the bytes from BEFORE the parallel part repairs, and the lane remediators' edits come after those: they are two rounds of edits stale"
	}
	out := "CROSS NOTE of the AI/DLC " + artifact + " repair (sprint " + sprint + ", " + axis + " axis, pass " + lanePass + "): append this text to the brief of every lane remediator and of the fan-in remediator whose plan lines carry a `CROSS:` item. The plan line owns each cross finding; no cross.md repair deliverable exists and no separate agent writes one (each token's source is the adversary pass's cross shard record, `shards/<stem>-p<M>/cross.md`, the token's directory).\n\n" +
		"Each `CROSS:` item's key is a finding token `<file>#<id>`; read its full text in its source file (in `offset`/`limit` chunks of at most 16 KB, halving the limit when one is refused for size). These cross findings are listed in " + findDir + "/cross.txt:\n" + cross
	if !strings.HasSuffix(cross, "\n") {
		out += "\n"
	}
	return out + "\nThe cross findings were written against " + stale + ". Before applying a CROSS item, run `" + briefProgram + " " + briefDeriveCheck + " <file-or-dir>...` on each source file from the project root and re-derive every finding it reports STALE; re-read every finding's cited text in the current files before editing on it.\n" +
		"Each entry you write for a CROSS item carries a `source:` line naming that finding's token, so the join's CROSS-OPEN report closes it.\n"
}

// briefPlanLane reads a join plan's lane round by this unit's own line rule: the first line whose words are
// exactly `LANE-ARTIFACT: <name> --pass <M>`, the path on the first `LANE-ARTIFACT-PATH:` line, whether any
// line opens with `LANE-ITEM:`, and the key of every cross item, without its directory.
func briefPlanLane(text string) (name, pass, path string, item bool, owners []string) {
	gotLane, gotPath := false, false
	for _, l := range briefLines(text) {
		f := briefWords(l)
		if len(f) == 0 {
			continue
		}
		switch f[0] {
		case "LANE-ARTIFACT:":
			if !gotLane && len(f) == 4 && f[2] == "--pass" {
				name, pass, gotLane = f[1], f[3], true
			}
		case "LANE-ARTIFACT-PATH:":
			if !gotPath {
				gotPath = true
				if len(f) > 1 {
					path = f[1]
				}
			}
		case "LANE-ITEM:":
			item = true
			if len(f) > 2 && f[2] == "CROSS:" {
				owners = append(owners, briefBase(briefAt(f, 3)))
			}
		case "FANIN:":
			if len(f) > 1 && f[1] == "CROSS:" {
				owners = append(owners, briefBase(briefAt(f, 2)))
			}
		}
	}
	return name, pass, path, item, owners
}

func briefAt(f []string, i int) string {
	if i < len(f) {
		return f[i]
	}
	return ""
}
