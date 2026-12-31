package state

import "testing"

// Each word a step file, a role file or another program acts on is one constant of this package, and the
// constant holds exactly the word written here.
func TestStoryOutputWords(t *testing.T) {
	rows := []struct{ got, want string }{
		{StoryTransitionFire, "SEAM-C: FIRE"},
		{StoryTransitionContinue, "SEAM-C: CONTINUE "},
		{StoryDispatchBrief, "BRIEF:"},
		{StoryDispatchDeliverable, "Deliverable: "},
		{StoryIntegrateAncestor, "ANCESTOR"},
		{StoryIntegrateMerged, "MERGED"},
		{StoryIntegrateConflict, "CONFLICT"},
		{StoryIntegrateNoRef, "NO-REF"},
		{StoryIntegrateLostLine, "LOST-LINE"},
		{StoryIntegrateAbsentAtBase, "ABSENT-AT-BASE"},
		{StoryIntegrateDupRecord, "DUP-RECORD"},
		{StoryIntegrateNoRecord, "NO-RECORD"},
		{StoryIntegrateNoRegistry, "NO-REGISTRY"},
		{StoryIntegrateUnregistered, "UNREGISTERED"},
		{StoryIntegrateSuiteSummary, "SUITE-SUMMARY"},
		{StoryIntegrateSuiteFail, "SUITE-FAIL"},
		{StoryIntegrateSuiteSilent, "SUITE-SILENT"},
		{StoryIntegrateSuiteNotReg, "SUITE-NOT-REGISTRY"},
		{StoryIntegrateSuiteVacuous, "SUITE-VACUOUS"},
		{StoryIntegrateSuiteOpen, "SUITE-NOT-FINISHED"},
		{StoryIntegrateSuiteNotAdmitted, "SUITE-NOT-ADMITTED"},
		{StoryIntegrateResultPass, "RESULT PASS"},
		{StoryIntegrateResultFail, "RESULT FAIL"},
		{StoryIntegrateExaminedNone, "EXAMINED NOTHING"},
		{reviewSeatsJoinedWord, "JOINED"},
		{reviewSeatsRedispatchWord, "REDISPATCH"},
		{reviewSeatsTotalWord, "SEATS"},
		{reviewVerdictsPass, "PASS"},
		{reviewVerdictsFail, "FAIL"},
		{requirementsPrecheckWord, "PRECHECK"},
		{requirementsPrecheckClean, "PRECHECK clean"},
		{requirementsPrecheckSkip, "PRECHECK SKIP MIRROR"},
		{RequirementsRederiveDone, "REDERIVED"},
		{RequirementsRederiveSkipped, "SKIPPED"},
		{RequirementsRederiveStale, "STILL-STALE"},
		{requirementsMirrorDone, "MIRRORED"},
		{requirementsMirrorSame, "UNCHANGED"},
		{RequirementsSealDone, "SEALED"},
		{RequirementsSealMoved, "MOVED"},
		{RequirementsSealNot, "NOT-SEALED"},
	}
	seen := map[string]bool{}
	for _, r := range rows {
		if r.got != r.want {
			t.Errorf("the constant holds %q, want %q", r.got, r.want)
		}
		if seen[r.want] {
			t.Errorf("%q is listed twice", r.want)
		}
		seen[r.want] = true
	}
}
