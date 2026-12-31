package round

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
	"ai-dlc/internal/shard"
)

// BriefAdversary writes the briefs of one review or elicitation round: one a map row and the cross brief,
// and the command that waits on them; it prints that command and a dispatch prompt for each brief. Every
// refusal is judged before the first write.
func BriefAdversary(w base.World, args []string) base.Result {
	a, why := briefParse(args, briefAdversaryFlags, briefAdversaryMany)
	if why != "" {
		fmt.Fprintf(w.Stderr, "%s: %s\n", BriefAdversaryVerb, why)
		return base.Usage(w, BriefAdversaryVerb)
	}
	kind := a.get("--round")
	if kind != "review" && kind != "elicitation" {
		return briefEnd(w, BriefAdversaryVerb, briefCannot("--round must be review or elicitation"))
	}
	r, no := briefRoundOpen(w, BriefAdversaryVerb, kind, false, a)
	if no != nil {
		return briefEnd(w, BriefAdversaryVerb, no)
	}
	in, missing, no := r.adversaryIn(a)
	if no != nil {
		return briefEnd(w, BriefAdversaryVerb, no)
	}
	names, texts, no := briefAdvBriefs(in)
	if no != nil {
		return briefEnd(w, BriefAdversaryVerb, no)
	}
	join := briefAdvJoin(kind, r.shardDir, names)
	var files []briefFile
	for i, n := range names {
		files = append(files, briefFile{n + ".brief", texts[i] + "\n"})
	}
	files = append(files, briefFile{briefJoinFile, join + "\n"})
	if no := r.write(files); no != nil {
		return briefEnd(w, BriefAdversaryVerb, no)
	}
	if missing != "" {
		fmt.Fprintf(w.Stderr, "%s: WARNING: %s is missing, so this elicitation round's members have no method to follow; install the %s skill before dispatching them\n", BriefAdversaryVerb, base.ShownName(missing), briefBase(strings.TrimSuffix(missing, "/SKILL.md")))
	}
	r.report(names, texts, join)
	return briefDone(len(names), missing)
}

// briefJoinFile is the file in the out directory that holds the command that waits on a round.
const briefJoinFile = "join.cmd"

// report prints what a round wrote: the count, the wait command, and a dispatch prompt for each brief.
func (r *briefRound) report(names, texts []string, join string) {
	out := r.w.Stdout
	fmt.Fprintf(out, "%s: wrote %d brief(s) under %s\n", r.verb, len(names), base.ShownName(r.out))
	fmt.Fprintf(out, "join: %s\n", join)
	fmt.Fprintln(out, "dispatch prompts, one per brief:")
	for i, n := range names {
		fmt.Fprint(out, briefPrompt(r.out+"/"+n+".brief", len(texts[i])+1, r.outIn, r.sent, r.roleFile, r.roleName))
	}
}

// adversaryIn reads everything the briefs of a review or elicitation round are written from. missing is the
// elicitation skill file when it is not there.
func (r *briefRound) adversaryIn(a briefArgs) (in briefAdvIn, missing string, no *briefNo) {
	w := r.w
	in = briefAdvIn{Round: r.kind, Axis: r.axis, Sprint: r.sprint, Artifact: r.artifact, Pass: r.pass, ShardDir: r.shardDir,
		Rows: r.rows, K: len(r.rows), AllOrd: strings.Join(briefOrdinals(r.rows), ", "), SubjectDir: r.subjDir, Doc: r.doc,
		RoleFile: r.roleFile, RoleName: r.roleName, Sent: r.sent, StepLabel: a.get("--step-label")}
	if a.get("--focus") == "" {
		return in, "", briefCannot("--focus FILE is required for a %s round; write the round's declared focus to a file and pass it", r.kind)
	}
	focus, no := briefReadText(w, a.get("--focus"), "--focus")
	if no != nil {
		return in, "", no
	}
	in.Focus = briefTrimEnd(focus)
	source, sourceName, region := r.roleAt, r.roleFile, "adversary-pass"
	roleText, no := briefReadText(w, r.roleAt, "--role-file")
	if no != nil {
		return in, "", no
	}
	sourceText := roleText
	if r.kind == "elicitation" {
		source, sourceName, region = r.place.fromRoot(briefProcedures), briefProcedures, "elicitation"
		if p := a.get("--procedures-file"); p != "" {
			source, sourceName = p, p
		}
		if sourceText, no = briefReadText(w, source, "--procedures-file"); no != nil {
			return in, "", no
		}
	}
	if g := a.get("--gated"); g != "" {
		gated, no := briefReadText(w, g, "--gated")
		if no != nil {
			return in, "", no
		}
		in.Gated = briefTrimEnd(gated)
	}
	for _, p := range a.many["--prior"] {
		if p == "" || strings.ContainsAny(p, "\n\r") {
			return in, "", briefCannot("--prior takes one path")
		}
		shown, no := r.place.shown(p, true)
		if no != nil {
			return in, "", no
		}
		in.Prior = append(in.Prior, shown)
	}
	if in.StepLabel == "" {
		in.StepLabel = "stories-test-strategy.md"
		if r.axis == briefAxisSubject {
			in.StepLabel = "requirements.md"
		}
	}
	if r.axis != briefAxisFiles {
		if no := r.fullMap(&in); no != nil {
			return in, "", no
		}
	}
	var ok bool
	if in.Region, ok = briefRegion(sourceText, region); !ok {
		return in, "", briefRefuse(BriefRefusedProvenance, "no generated provenance region for %s in %s; reinstall ai-dlc, or render it with `%s %s`", region, base.ShownName(sourceName), briefProgram, BriefTaughtSchemaCommand)
	}
	if r.kind == "elicitation" {
		skill := briefRegionSkill(in.Region)
		if skill == "" {
			return in, "", briefRefuse(BriefRefusedProvenance, "the elicitation provenance region in %s names no skill; reinstall ai-dlc, or render it with `%s %s`", base.ShownName(sourceName), briefProgram, BriefTaughtSchemaCommand)
		}
		file := briefSkillsDir + skill + "/SKILL.md"
		if there, no := briefLook(w, r.place.fromRoot(file)); no != nil {
			return in, "", no
		} else if !there {
			missing = file
		}
		in.Method = briefMethod(file, missing != "")
	}
	return in, missing, nil
}

// fullMap asks the partitioner, once, for the full map of a sections or subject round: K and the ordinals
// a cross finding may cite are its rows, and every row given must be one of them, byte for byte. On the
// subject axis it also reads the subject's manifest and hashes each of its files as they are on disk now.
func (r *briefRound) fullMap(in *briefAdvIn) *briefNo {
	w := r.w
	var lines, ordinals []string
	what := base.ShownName(r.docArg)
	if r.axis == briefAxisSubject {
		what = "the sprint " + r.sprint + " requirements subject"
		man := r.place.at(r.shardDir[:strings.LastIndex(r.shardDir, "/shards/")] + "/" + briefSubjectMan)
		if there, no := briefLook(w, man); no != nil {
			return no
		} else if !there {
			return briefRefuse(BriefRefusedSubject, "no subject manifest at %s; the subject's first `%s %s %s` writes it", base.ShownName(man), briefProgram, shard.PartSubjectMapVerb, r.sprint)
		}
		text, no := briefReadText(w, man, "the subject manifest")
		if no != nil {
			return no
		}
		m, err := shard.PartSubjectMap(w, shard.PartSubjectAsk{Sprint: r.sprint, Manifest: man})
		if err != nil {
			return briefMapNo(what, err)
		}
		if m.Serial != "" {
			return briefSerialNo(what, m.Serial)
		}
		if !briefSameFiles(briefManifestFiles(text), m.Files) || len(m.Files) == 0 {
			return briefRefuse(BriefRefusedSubject, "%s does not list its subject files as the subject's first map writes them, one `file: <stem> <path>` a line", base.ShownName(man))
		}
		rel := strings.TrimPrefix(m.Manifest, m.Root+"/")
		var pairs, paths []string
		for _, f := range m.Files {
			at := m.Root + "/" + f.Path
			if there, no := briefLook(w, at); no != nil {
				return no
			} else if !there {
				return briefRefuse(BriefRefusedSubject, "%s lists %s, which is not a file under %s", base.ShownName(man), base.ShownName(f.Path), base.ShownName(m.Root))
			}
			data, err := w.FS.ReadFile(at)
			if err != nil {
				return briefCannot("cannot hash the subject file %s: %v", base.ShownName(at), err)
			}
			sum := sha256.Sum256(data)
			pairs = append(pairs, f.Stem+briefPairSep+hex.EncodeToString(sum[:]))
			paths = append(paths, f.Path)
		}
		in.Notarize, in.SubjectFiles = briefNotarize(rel, pairs), strings.Join(paths, ", ")
		for _, row := range m.Rows {
			lines, ordinals = append(lines, row.Line()), append(ordinals, row.Ordinal)
		}
	} else {
		m, err := shard.PartSections(w, r.docArg, "")
		if err != nil {
			return briefMapNo(what, err)
		}
		if m.Serial != "" {
			return briefSerialNo(what, m.Serial)
		}
		for _, row := range m.Rows {
			lines, ordinals = append(lines, row.Line()), append(ordinals, row.Ordinal)
		}
	}
	if len(lines) == 0 {
		return briefRefuse(BriefRefusedMap, "the partitioner gave no full map of %s", base.ShownName(what))
	}
	for _, row := range r.rows {
		if !briefHas(lines, row.Line) {
			return briefRefuse(BriefRefusedMap, "--map %s row %s is not a row of the full map of %s as it partitions now; the map is of other bytes: regenerate it", base.ShownName(r.mapName), strconv.Quote(row.Line), what)
		}
	}
	in.K, in.AllOrd, in.FullMap = len(lines), strings.Join(ordinals, ", "), strings.Join(lines, "\n")
	return nil
}

// briefMapNo is the answer to a partitioner that gave no map: its own refusal is ours, and a map it could
// not make could not be read.
func briefMapNo(what string, err error) *briefNo {
	var r *shard.PartDocRefusal
	if errors.As(err, &r) && r.Exit == 1 {
		return briefRefuse(BriefRefusedMap, "the partitioner gave no full map of %s: %s", base.ShownName(what), base.ShownName(r.Reason))
	}
	return briefCannot("the full map of %s could not be made: %v", base.ShownName(what), base.ShownName(err.Error()))
}

func briefSerialNo(what, reason string) *briefNo {
	return briefRefuse(BriefRefusedSerial, "%s does not partition (%s); it is reviewed by one adversary with `shard: none (serial-document)`, never by round briefs", base.ShownName(what), base.ShownName(reason))
}

// briefSameFiles: the manifest's file rows read the same by this unit's line rule and by the record's own.
func briefSameFiles(mine [][2]string, theirs []record.PartSubjectFile) bool {
	if len(mine) != len(theirs) {
		return false
	}
	for i, f := range theirs {
		if mine[i] != [2]string{f.Stem, f.Path} {
			return false
		}
	}
	return true
}
