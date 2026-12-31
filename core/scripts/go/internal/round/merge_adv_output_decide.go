package round

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
)

// mergeAdvOutProgram is the program the pass file's row in the write ledger is written under.
const mergeAdvOutProgram = "merge-adversarial-shards"

// mergeAdvOutPass is all a pass file says.
type mergeAdvOutPass struct {
	mergeAdvMapped
	Shards   int
	Sum      *mergeAdvLoopSum
	Paired   int
	Repair   mergeAdvRepairOut
	Measure  string
	Reruns   []string // the `rerun:` lines
	Era      bool     // the first pass of a series opened under the era
	Verdict  string
	Blocking string
	Diverged string // what stamped the divergence, "" for none
}

// mergeAdvOutRender writes the pass file. Its bytes are compared with a file already there, so no sentence,
// heading or field may move, except the writer's name, as mergeAdvOutAsWritten reads it.
func mergeAdvOutRender(p mergeAdvOutPass) []byte {
	var b strings.Builder
	line := func(format string, a ...any) { fmt.Fprintf(&b, format+"\n", a...) }
	when := func(cond bool, format string, a ...any) {
		if cond {
			line(format, a...)
		}
	}
	if p.Elicitation {
		line("# %s -- advanced elicitation (merged from %d shards)", p.Artifact, p.Shards)
		line("\nMerged by %s --elicitation; elicitation is not a convergence pass and carries no verdict.", mergeAdvHdrProgram)
	} else {
		line("# %s -- adversarial pass %d (merged from %d shards)", p.Artifact, p.PassN, p.Shards)
		line("\nVerdict RECOMPUTED by %s from the summed residue; shard verdicts are advisory.", mergeAdvHdrProgram)
		when(p.Era, "%s", base.EraToken)
		when(p.Diverged != "", "%s stamped by: %s.", mergeAdvVerdictDivergent, p.Diverged)
	}
	line("\n## Shard ordinal map\n\n```text")
	for _, r := range p.Rows {
		line("%s", r)
	}
	line("```")
	b.WriteString(p.Sum.Body.String())
	line("\n<!-- %s", mergeAdvBlockOpen)
	line("skill: %s", p.Sum.Role["skill"])
	line("invoked_at: %s", p.Sum.Earliest)
	line("tool_use_id: %s", p.Sum.CrossID)
	line("shard_tool_use_ids:%s", p.Sum.IDs)
	for _, r := range p.Reruns {
		line("%s", r)
	}
	line("mode: %s", p.Sum.Role["mode"])
	line("lead_role: %s", p.Sum.Role["lead_role"])
	line("artifact: %s", p.Sum.Artifact)
	switch p.Mode {
	case mergeAdvDeriveSubject:
		line("artifact_sha:%s", p.ShaList)
	case mergeAdvDeriveDocument:
		line("artifact_sha: %s", p.DocSHA)
	default:
		line("artifact_sha:%s", p.Sum.ShaList)
	}
	when(p.PartSha != "", "part_sha:%s\npart_run: %s", p.PartSha, p.PartRun)
	when(p.Mode == mergeAdvDeriveDocument, "shard_wall:%s", p.Sum.WallList)
	line("findings_critical: %d", p.Sum.Critical)
	line("findings_critical_prior_scope: %d", p.Sum.Prior)
	when(p.Paired != 0, "findings_critical_paired: %d", p.Paired)
	line("findings_major: %d", p.Sum.Major)
	line("findings_major_underived: %d", p.Sum.Underived)
	if !p.Elicitation && p.Repair.State != mergeAdvRepairFirst {
		line("findings_major_repair_introduced: %d", p.Repair.Introduced)
		line("findings_major_unjoined: %d", p.Repair.Unjoined)
		when(p.Measure == mergeAdvRepairWords, "repair_share_measure: %s", mergeAdvRepairWords)
		when(len(p.Repair.Keys) > 0, "repair_introduced_keys: %s", strings.Join(p.Repair.Keys, " "))
	}
	line("findings_minor: %d", p.Sum.Minor)
	when(p.Sum.ResolvesSet, "resolves_divergence: %s", p.Sum.Resolves)
	when(p.From != "", "shard_set_derived_from: %s", p.From)
	when(!p.Elicitation, "verdict: %s", p.Verdict)
	line("%s -->", mergeAdvBlockClose)
	return []byte(b.String())
}

// mergeAdvOutLess is a pass file without the lines of its provenance block that open with one of keys.
func mergeAdvOutLess(pass []byte, keys ...string) []byte {
	var b bytes.Buffer
	scan := prov.BlockScan()
	scan.CloseWins = true
	for _, line := range mergeAdvLines(pass) {
		place := scan.Next(line)
		in := place == prov.Opening || place == prov.Inside
		drop := false
		for _, k := range keys {
			drop = drop || in && strings.HasPrefix(line, k+":")
		}
		if !drop {
			b.WriteString(line + "\n")
		}
	}
	return b.Bytes()
}

// mergeAdvOutAsWritten is the file on disk as it is compared with pass, this merge's output. The writer line is the
// third. Where the disk's third line is pass's with mergeAdvHdrOldProgram in the writer's place, it is read as
// pass's. Every other byte, and a file of fewer than three ended lines, is returned as it is.
func mergeAdvOutAsWritten(pass, disk []byte) []byte {
	end := []byte("\n")
	now, was := bytes.SplitN(pass, end, 4), bytes.SplitN(disk, end, 4)
	if len(now) < 4 || len(was) < 4 {
		return disk
	}
	before, after, named := bytes.Cut(now[2], []byte(mergeAdvHdrProgram))
	if !named || string(was[2]) != string(before)+mergeAdvHdrOldProgram+string(after) {
		return disk
	}
	was[2] = now[2]
	return bytes.Join(was, end)
}

// mergeAdvOutSame: the file on disk is this merge's output, or that output as it reads without the
// repair-introduced lines, without the part lines, or without both. A series that was merged before those lines
// were written merges again unchanged. A declaration added to the file on disk since is passed over, as mergeAdvOutDeclared does.
func mergeAdvOutSame(p mergeAdvOutPass, pass, disk []byte) bool {
	less, declared := mergeAdvDeclaredLess(disk)
	return mergeAdvOutSameBytes(p, pass, disk) || declared && mergeAdvOutSameBytes(p, pass, less)
}

func mergeAdvOutSameBytes(p mergeAdvOutPass, pass, disk []byte) bool {
	repair := mergeAdvOutLess(pass, "findings_major_repair_introduced", "findings_major_unjoined", "repair_introduced_keys")
	if bytes.Equal(pass, disk) || bytes.Equal(repair, disk) {
		return true
	}
	return p.PartSha != "" && (bytes.Equal(mergeAdvOutLess(pass, "part_sha", "part_run"), disk) ||
		bytes.Equal(mergeAdvOutLess(repair, "part_sha", "part_run"), disk))
}

// mergeAdvOutDiffers refuses to replace a pass file that says something else. pending is why the
// repair-introduced join had nothing to read, "" when it had.
func mergeAdvOutDiffers(p mergeAdvOutPass, pass, disk []byte, pending string) string {
	out := p.Out + " already exists and differs from this merge; a pass file is never overwritten"
	if pending != "" {
		out += " (the repair-introduced join of this merge is PENDING: " + pending + ")"
	}
	if len(p.Reruns) > 0 && bytes.Equal(mergeAdvOutLess(pass, "rerun"), disk) {
		out += ": " + p.Out + " was merged without --rerun; re-merge it without --rerun"
	}
	return out
}

// The results of a merge.
const (
	mergeAdvOutMerged    = "merged"
	mergeAdvOutUnchanged = "unchanged"
	mergeAdvOutDry       = "dry-run"
)

// mergeAdvOutLine is the line a finished merge prints; a caller cuts it up by its words.
func mergeAdvOutLine(p mergeAdvOutPass, result string, superseded int) string {
	tail := ""
	if len(p.mergeAdvMainArgs.Reruns) > 0 {
		tail = " superseded=" + strconv.Itoa(superseded)
	}
	switch {
	case result == mergeAdvOutDry:
		return "DRY-RUN: clean"
	case result == mergeAdvOutUnchanged:
		return fmt.Sprintf("UNCHANGED: %s verdict=%s", p.Out, p.Verdict)
	case p.Elicitation:
		return fmt.Sprintf("MERGED: %s elicitation shards=%d critical=%d major=%d minor=%d (no verdict)%s", p.Out, p.Shards, p.Sum.Critical, p.Sum.Major, p.Sum.Minor, tail)
	}
	return fmt.Sprintf("MERGED: %s verdict=%s shards=%d critical=%d major=%d underived=%d blocking=%s ceiling=%d%s",
		p.Out, p.Verdict, p.Shards, p.Sum.Critical, p.Sum.Major, p.Sum.Underived, p.Blocking, ConvMajorExitCeiling, tail)
}

// mergeAdvOutValues is the same for a caller in the program. An elicitation round has no verdict.
func mergeAdvOutValues(p mergeAdvOutPass, result string, superseded int) map[string]string {
	n := func(v int64) string { return strconv.FormatInt(v, 10) }
	out := map[string]string{"result": result, "record": p.Out, "shards": strconv.Itoa(p.Shards),
		"critical": n(p.Sum.Critical), "major": n(p.Sum.Major), "underived": n(p.Sum.Underived)}
	if !p.Elicitation {
		out["verdict"], out["blocking"], out["ceiling"] = p.Verdict, p.Blocking, strconv.Itoa(ConvMajorExitCeiling)
	}
	if len(p.mergeAdvMainArgs.Reruns) > 0 {
		out["superseded"] = strconv.Itoa(superseded)
	}
	return out
}

// mergeAdvOutUnattested is the note of a pass file whose row could not be written.
func mergeAdvOutUnattested(out string) string {
	return "NOTE: the program seal row for " + out + " was not appended"
}
