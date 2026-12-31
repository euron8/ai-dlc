package round

import (
	"fmt"
	"strings"

	"ai-dlc/internal/base"
	"ai-dlc/internal/prov"
	"ai-dlc/internal/record"
)

// briefNo is why a verb wrote nothing: Exit 1 with the word for what was refused, Exit 2 for arguments that
// cannot be taken, an input that cannot be read or a write that failed.
type briefNo struct {
	Exit int
	Word string
	Text string
}

func briefRefuse(word, format string, a ...any) *briefNo {
	return &briefNo{Exit: 1, Word: word, Text: fmt.Sprintf(format, a...)}
}

func briefCannot(format string, a ...any) *briefNo {
	return &briefNo{Exit: 2, Text: fmt.Sprintf(format, a...)}
}

// Paths under the project root that a brief names, each built from its parts.
const (
	briefClaude      = "." + "claude"
	briefRolesDir    = briefClaude + "/team-roles/"
	briefSkillsDir   = briefClaude + "/skills/"
	briefProcedures  = briefSkillsDir + "ai-dlc/steps/" + "_gate-procedures" + ".md"
	briefSpecSkill   = briefSkillsDir + "bmad-spec/SKILL" + ".md"
	briefSubjectFile = "." + "subject"
	briefSectionsDir = "sections"
	briefSectionsMap = briefSectionsDir + "/." + "manifest"
	briefSubjectMan  = "requirements-subject" + ".md"
	briefRoleMarker  = "team-roles/"
)

// briefArea is the brief area as a refusal names it.
const briefArea = record.BriefArea

// The marks of the generated region a review or elicitation brief copies, each built from its parts.
const (
	briefRegionBegin = "<!-- BEGIN GENERATED: " + "provenance-block/"
	briefRegionEnd   = "<!-- END GENERATED: " + "provenance-block"
	briefRegionEndOf = "<!-- END GENERATED"
	briefRegionBlock = prov.Marker
)

// briefPairSep stands between a stem and its hash in the notarization line a brief gives its reader. It is
// the one written character of the class shard.PartPairSep reads.
const briefPairSep = "@"

// briefRead is how a brief tells its reader to read a file in pieces.
const (
	briefChunks  = "consecutive `offset`/`limit` chunks of at most 16 KB"
	briefHalve   = "when a chunk is refused for size, halve its limit"
	briefThrough = briefChunks + " through its last line"
)

// briefDigits: one or more ASCII digits and nothing else.
func briefDigits(s string) bool {
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return s != ""
}

// briefNumber is a run of digits without its leading zeros: the form two spellings of one number share.
func briefNumber(digits string) string {
	for len(digits) > 1 && digits[0] == '0' {
		digits = digits[1:]
	}
	return digits
}

// briefLess compares two numbers given as digits, of any length.
func briefLess(a, b string) bool {
	a, b = briefNumber(a), briefNumber(b)
	if len(a) != len(b) {
		return len(a) < len(b)
	}
	return a < b
}

// briefOnly: every byte of s is an ASCII letter or digit or one of extra.
func briefOnly(s, extra string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || strings.IndexByte(extra, c) >= 0) {
			return false
		}
	}
	return true
}

// briefLowerWord: lower-case ASCII letters, digits and '-' only, one or more, not opening with '-'.
func briefLowerWord(s string) bool {
	if s == "" || s[0] == '-' {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= '0' && c <= '9' || c == '-') {
			return false
		}
	}
	return true
}

// briefBase is what follows the last slash.
func briefBase(p string) string { return p[strings.LastIndexByte(p, '/')+1:] }

// briefLines is a text's lines, a last one with no line end included; none for an empty text.
func briefLines(text string) []string {
	if text == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(text, "\n"), "\n")
}

// briefTrimEnd drops every line end that closes a text.
func briefTrimEnd(text string) string { return strings.TrimRight(text, "\n") }

// briefWords cuts a line at its runs of spaces and tabs; the runs that open and close it give no word.
func briefWords(l string) (out []string) {
	start := -1
	for i := 0; i <= len(l); i++ {
		if i == len(l) || l[i] == ' ' || l[i] == '\t' {
			if start >= 0 {
				out = append(out, l[start:i])
				start = -1
			}
			continue
		}
		if start < 0 {
			start = i
		}
	}
	return out
}

// briefContract is the line that opens a dispatch prompt whose dispatch does not select the role's current
// definition: the role contract, read first.
func briefContract(roleFile string) string {
	return "Your operating contract is `" + roleFile + "`. Read it and follow it as your FIRST action before any other work, reading it with native Read in " + briefChunks + " covering the whole file, never `ctx_*`."
}

// briefPrompt is the dispatch prompt of one brief of an adversary, repair or single round, with the empty
// line after it; for a brief the dispatch guard would not read, one line in its place that says how to
// dispatch it. readable: the brief lies in the brief area. sent: the prompt opens with the contract line.
func briefPrompt(path string, size int, readable, sent bool, roleFile, role string) string {
	switch {
	case !readable:
		return "no prompt for " + base.ShownName(path) + ": it is outside " + briefArea + ", where the dispatch guard reads no brief; re-run from the project root with an --out-dir under " + briefArea + "\n\n"
	case size > record.BriefLimit:
		return fmt.Sprintf("no prompt for %s: it is %d bytes, over the %d the dispatch guard reads from a %s line; send the bytes of that file as the prompt\n\n", base.ShownName(path), size, record.BriefLimit, record.BriefPromptKey)
	}
	out := ""
	if sent {
		out = briefContract(roleFile) + "\n"
	}
	return out + record.BriefRoleKey + " " + role + "\n" + record.BriefPromptKey + " " + path + "\nRead that brief file whole and follow it.\n\n"
}

// briefPartyPrompt is the dispatch prompt of one party seat's brief: the contract line when the seat's
// definition is not current, then the role and the brief.
func briefPartyPrompt(path string, sent bool, role string) string {
	out := ""
	if sent {
		out = briefContract(briefRolesDir+role+".md") + "\n"
	}
	return out + record.BriefRoleKey + " " + role + "\n" + record.BriefPromptKey + " " + path + "\n\n"
}

// briefSizeNo refuses a brief that, written with its closing line end, is over the limit.
func briefSizeNo(name, text, remedy string) *briefNo {
	if n := len(text) + 1; n > record.BriefLimit {
		return briefRefuse(BriefRefusedSize, "brief %s would be %d bytes, over the %d the dispatch guard reads, so its shard, Deliverable and mark readers would read nothing; %s", base.ShownName(name), n, record.BriefLimit, remedy)
	}
	return nil
}

// briefRenderClause is the rule for a spec that is repaired through its memlog: dir holds the spec, pass
// labels the Render line, closing is the command the render comes before.
func briefRenderClause(dir, pass, closing string) string {
	spec := "`" + dir + "/SPEC.md`"
	memlog := "`" + dir + "/" + record.JoinMemlogName + "`"
	return "Render before you mark: a finding whose fix lies in " + spec + " is repaired by appending a `(decision)` entry to " + memlog + ", never by an Edit to SPEC.md. When " + memlog + " carries a `(decision)` entry after its last `(event) Render` line (yours or an earlier dispatch's), re-derive " + spec + " WHOLE from " + memlog + " under the instructions you Read from `" + briefSpecSkill + "` with the native Read, in " + briefChunks + " covering the whole file, then append `- (event) Render " + pass + ": " + record.JoinMemlogPhrase + " <last decision>` to " + memlog + ", both BEFORE your " + closing + "; the lead dispatches no render agent; a lead re-render is its own whole-file Write of " + spec + " plus its own Render line. A Render is one whole-file write of " + spec + " with the Write tool, by the writer that appends the Render line, made after walking every `(decision)` since the last true Render against the whole file; reading " + spec + " is allowed, a Render line whose writer made no Write of " + spec + " is a Hand-edit, a Bash write onto " + spec + " (redirect, `cp`, a script) is a Hand-edit, and when a finding, or a `SPEC-RENDER: DEFERRED` line, names a Render line, whether or not a `(decision)` follows it, you append `- (event) Correction " + pass + ": line <n> \"<false Render line>\" was a Hand-edit` to " + memlog + " (`<n>` is the memlog's whole-file line number, frontmatter included), walk every `(decision)` since the last true Render, Write " + spec + " whole, and append `- (event) Render " + pass + "-render: " + record.JoinMemlogPhrase + " <last decision>`, a pass label not already in " + memlog + ", all before your " + closing + ". A `(decision)` that changes a `CAP-<m>` carries the same change, in this dispatch, to every `prd.md` FR that cites `(CAP-<m>)`; in a sharded repair, where `prd.md` is another part's file, you do not edit it: the hand-off to the `prd.md` part's owner is a second entry of your record, disposition `escalated`, carrying the same `source:` token and listing each such FR."
}

// briefCapClause is the reverse of the render rule's close: a change to the requirements document that the
// spec must follow. edit: the spec is a subject of the same single repair, so that remediator changes it;
// otherwise it is another owner's and the change is handed off.
func briefCapClause(edit bool) string {
	head := "A change you make to a `prd.md` FR that cites `(CAP-<m>)` and alters what that CAP states, and that was not itself made to match a CAP change, is owed to the SPEC too:"
	if edit {
		return head + " `SPEC.md` is a subject of this repair, so you make the `CAP-<m>` change in this dispatch, by a `(decision)` entry in its `" + record.JoinMemlogName + "` and the Render, never by an Edit to SPEC.md."
	}
	return head + " you do not edit `SPEC.md` or its `" + record.JoinMemlogName + "`; the hand-off to the SPEC owner is a second entry of your record, disposition `escalated`, carrying the same `source:` token and naming the FR, the `CAP-<m>` and what it must now state, which the lead reads with `" + briefProgram + " " + JoinEscalationsVerb + " <record>`."
}

// briefMarkClose is a remediator part's write-early rule and the one command that closes its record.
func briefMarkClose(engine, deliverable, step, ordinal string) string {
	return "Write your part record EARLY and grow it as you work: its header first, then each entry as soon as that finding is applied; the lead's `" + WaitCompleteFlag + "` beat reads a part that never grows as not delivered.\n" +
		"When you have finished, and only then, close your record with ONE Bash call: `" + briefMarkCommand(engine, WaitMarkVerb, deliverable, step, WaitRemediatorSeat, ordinal, WaitFindingsField+"<n>") + "`, where <n> is the number of entries in your record. Never write its closing line yourself and never edit the record after that call."
}

// briefSectionPart tells a section part that it edits only its copy.
func briefSectionPart(document, first, last, file string) string {
	return "Your part: lines " + first + "-" + last + " of " + document + ", split into your section file " + file + ". Edit ONLY that section file, never " + document + ". A finding's document line L is line L-" + first + "+1 of your section file. Every `edit:` line cites " + file + " by that full path; a `derivation:` fence names " + document + ", never the section file."
}

// briefFindHead opens the list of findings a repair part applies.
const briefFindHead = "Apply ALL of these findings; read each finding's full text in its source file, in `offset`/`limit` chunks of at most 16 KB; " + briefHalve + " (the token is `<file>#<id>`):"

// briefRepairClose closes a repair part's brief: where it writes, then the mark. story: the part is one
// story file, which the brief calls the subject.
func briefRepairClose(story bool, mark string) string {
	if story {
		return "Edit the subject with Write or Edit, never Bash. Write your repair record to the deliverable path.\n" + mark
	}
	return "Edit with Write or Edit, never Bash. Write your repair record to the deliverable path.\n" + mark
}

// briefRoleFull is the sentence that sends an adversary to its role file; briefRoleFirst a remediator's.
func briefRoleFull(roleFile string) string {
	return " FIRST read your full role contract: " + roleFile + " (whole file, in " + strings.Replace(briefThrough, "chunks", "Read chunks", 1) + "; " + briefHalve + ") and follow it."
}

func briefRoleFirst(roleFile string) string {
	return " FIRST action: Read " + roleFile + " (whole file, " + briefThrough + "; " + briefHalve + ") and follow it exactly."
}

// briefHead joins a brief's first line to its body. The sentence that sends the reader to the role file
// stands on the first line when the run keeps it, and in any brief whose own text names a role file's
// directory: the dispatch guard binds the first such path in a prompt, so the brief's own must come first.
func briefHead(first, sentence string, keep bool, body string) string {
	if keep || strings.Contains(body, briefRoleMarker) {
		first += sentence
	}
	return first
}
