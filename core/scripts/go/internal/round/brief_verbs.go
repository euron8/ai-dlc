package round

import (
	"fmt"

	"ai-dlc/internal/base"
)

// The verbs that write the briefs that start a round, and the brief of any one dispatch (unit D5).
const (
	BriefAdversaryVerb = "round brief adversary"
	BriefRepairVerb    = "round brief repair"
	BriefCrossVerb     = "round brief cross"
	BriefSingleVerb    = "round brief single"
	BriefPartyVerb     = "round brief party"
	BriefDispatchVerb  = "round brief dispatch"
)

// Commands of higher packages. The first two are only printed, in a brief or on a line the lead acts on; the
// third is called by name, and only an answer of exit 0 with no status lets a brief leave out the sentence
// that sends its reader to the role file.
const (
	BriefDriveJoinCommand    = "drive join"
	BriefTaughtSchemaCommand = "sync taught-schema"
	BriefAgentsCheckVerb     = "sync agents"
)

// The names a verb's Result.Values carries.
const (
	BriefValueRefused      = "refused"       // with exit 1: one of the words below
	BriefValueBriefs       = "briefs"        // with exit 0: how many briefs this run wrote
	BriefValueSkillMissing = "skill_missing" // with exit 0: the elicitation skill file that is not there
)

// What a refusal is about.
const (
	BriefRefusedMap         = "map"
	BriefRefusedMapRow      = "map-row"
	BriefRefusedSerial      = "serial"
	BriefRefusedShardDir    = "shard-dir"
	BriefRefusedArea        = "area"
	BriefRefusedSize        = "size"
	BriefRefusedProvenance  = "provenance"
	BriefRefusedSubject     = "subject"
	BriefRefusedSplit       = "split"
	BriefRefusedFindings    = "findings"
	BriefRefusedOwner       = "owner"
	BriefRefusedPlan        = "plan"
	BriefRefusedRouteFile   = "route-file"
	BriefRefusedSeatRows    = "seat-rows"
	BriefRefusedDeliverable = "deliverable"
	BriefRefusedShard       = "shard"
	BriefRefusedField       = "field"
	BriefRefusedEmpty       = "empty"
)

// briefProgram is how a printed command names the program.
const briefProgram = mergeProgram

// The usage of each verb, after its name.
const (
	briefAdversaryUsage = "--round review|elicitation --axis files|sections|subject --sprint N --artifact A --pass M|elicitation --shard-dir D --map F --out-dir D --focus F [--gated F] [--subject-dir D | --doc P] [--role-file P] [--procedures-file P] [--step-label S] [--prior P]..."
	briefRepairUsage    = "--axis files|sections|subject --sprint N --artifact A --pass M|party|elicitation --shard-dir D --map F --findings-dir D --out-dir D [--subject-dir D | --doc P] [--gated F] [--role-file P]"
	briefCrossUsage     = briefRepairUsage + " --plan-file P"
	briefSingleUsage    = "--sprint N --artifact A --pass M --deliverable P --findings F --subject P... --out-dir D [--role-file P]"
	briefPartyUsage     = "--axis files|sections|subject --sprint N --step W --seats \"a b\" --map F --out-dir D --cited-paths F --since E [--focus F] [--subject-dir D | --doc P]"
	briefDispatchUsage  = "--role R --step S [--shard I] --deliverable P --mark-step M [--field k=v]... [--plan P] --out D"
)

func init() {
	base.Register(base.Verb{Name: BriefAdversaryVerb, Usage: briefAdversaryUsage, Run: BriefAdversary})
	base.Register(base.Verb{Name: BriefRepairVerb, Usage: briefRepairUsage, Run: BriefRepair})
	base.Register(base.Verb{Name: BriefCrossVerb, Usage: briefCrossUsage, Run: BriefCross})
	base.Register(base.Verb{Name: BriefSingleVerb, Usage: briefSingleUsage, Run: BriefSingle})
	base.Register(base.Verb{Name: BriefPartyVerb, Usage: briefPartyUsage, Run: BriefParty})
	base.Register(base.Verb{Name: BriefDispatchVerb, Usage: briefDispatchUsage, Run: BriefDispatch})
}

// briefEnd prints why a verb wrote nothing and answers it: exit 1 with the word for a refusal, exit 2 for a
// run that could not be made.
func briefEnd(w base.World, verb string, no *briefNo) base.Result {
	fmt.Fprintf(w.Stderr, "%s: %s\n", verb, no.Text)
	if no.Exit == 1 {
		return base.Result{Exit: 1, Values: map[string]string{BriefValueRefused: no.Word}}
	}
	return base.Result{Exit: 2}
}

// briefDone answers a run that wrote n briefs.
func briefDone(n int, skillMissing string) base.Result {
	v := map[string]string{BriefValueBriefs: fmt.Sprint(n)}
	if skillMissing != "" {
		v[BriefValueSkillMissing] = skillMissing
	}
	return base.Result{Values: v}
}
