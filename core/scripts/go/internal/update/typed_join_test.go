package update

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"ai-dlc/internal/base"
)

// typedPrints are the functions that make a command of this program out of words.
var typedPrints = map[string]bool{"NextStep": true, "applyRun": true, "next": true, "restore": true, "pullDeliverAgain": true, "pullFinishThat": true, "applyReadoptStep": true, "command": true, "pullBaseShown": true, "applyDeriveOwedCheck": true, "nextShowTo": true}

// typedNames are the constants that hold a program's place: a function that uses one makes a command by itself.
var typedNames = map[string]bool{"NextProgram": true, "applyDeriveProgram": true}

// typedShell is a command of another program in the text of a message, by its first two words.
var typedShell = regexp.MustCompile(`\bgit (?:-C|--git-dir|add|am|apply|archive|branch|checkout|cherry-pick|clean|clone|commit|config|diff|fetch|hash-object|log|merge|mv|push|rebase|remote|reset|restore|revert|rm|show|stash|status|switch|update-index|gc|init|ls-files|reflog|submodule|tag|worktree)\b|\b(?:rm|mv|cp|mkdir|chmod) -|\bgh pr create\b|\bnpx [a-z]+`)

// typedTypes says whether a test hands something to the kit that types, and the function that holds its rows.
func typedTypes(d ast.Decl) (does bool, rows string) {
	ast.Inspect(d, func(n ast.Node) bool {
		if c, ok := n.(*ast.CallExpr); ok && len(c.Args) == 2 {
			if f, ok := c.Fun.(*ast.Ident); ok && f.Name == "inParts" {
				rows = c.Args[1].(*ast.Ident).Name
			}
		}
		if s, ok := n.(*ast.SelectorExpr); ok {
			switch s.Sel.Name {
			case "printed", "typed", "line", "typedFor", "creates":
				does = true
			}
		}
		return true
	})
	return does, rows
}

// typedSites gives, for each function of this package's own sources, the places where it makes or names a command for the user, in the order of the source.
func typedSites(t *testing.T) (sites map[string][]string, tests map[string]bool) {
	t.Helper()
	sites, tests = map[string][]string{}, map[string]bool{}
	parts := map[string]string{} // a test whose rows are in a function of their own
	files, err := os.ReadDir(".")
	must(t, err)
	for _, e := range files {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		must(t, err)
		at := func(site string, pos token.Pos) { sites[site] = append(sites[site], fset.Position(pos).String()) }
		for _, d := range f.Decls {
			in := "a declaration of " + e.Name()
			if fn, ok := d.(*ast.FuncDecl); ok {
				in = fn.Name.Name
			}
			if strings.HasSuffix(e.Name(), "_test.go") {
				if tests[in], parts[in] = typedTypes(d); parts[in] == "" {
					delete(parts, in)
				}
				continue
			}
			ast.Inspect(d, func(n ast.Node) bool {
				switch n := n.(type) {
				case *ast.CallExpr:
					name := ""
					switch f := n.Fun.(type) {
					case *ast.Ident:
						name = f.Name
					case *ast.SelectorExpr:
						name = f.Sel.Name
					}
					if typedPrints[name] {
						at(in+" "+name, n.Pos())
					}
				case *ast.Ident:
					if _, ok := d.(*ast.FuncDecl); ok && typedNames[n.Name] {
						at(in+" "+n.Name, n.Pos())
					}
				case *ast.BasicLit:
					if n.Kind != token.STRING {
						break
					}
					text, err := strconv.Unquote(n.Value)
					must(t, err)
					for _, m := range typedShell.FindAllString(strings.ReplaceAll(text, "git --literal-pathspecs ", "git "), -1) {
						at(in+" `"+m, n.Pos())
					}
				}
				return true
			})
		}
	}
	for test, rows := range parts {
		tests[test] = tests[rows]
	}
	return sites, tests
}

// typedJoin says of each of these places, as "function what", what follows it: a test, or its helper, that types what is printed there,
// or in words why there is nothing to type. One for each place, in the order of the source.
var typedJoin = map[string][]string{
	"selfupOpen applyRun":                                     {"TestSelfupWithoutACloneIsFollowed"},
	"said applyRun":                                           {"TestDeliverWithoutRecords"},
	"applyTell restore":                                       {"TestDeliverWithoutRecords", "TestDeliverLooksAgain"},
	"pullOnce applyRun":                                       {"TestDeliverWithoutRecords", "TestDeliverWithoutRecords"},
	"sameOrigin `git --git-dir":                               {"TestCloneOriginIsFollowed"},
	"pullOnce `git reset":                                     {"TestDeliverWithoutRecords"},
	"pullOpen `git am":                                        {"the name of what is in progress"},
	"pullSeriesEnd `git cherry-pick":                          {"TestDeliverInASeriesOfReverts"},
	"pullModeLeft pullDeliverAgain":                           {"TestDeliverIsNotHeld"},
	"pullModeLeft `git update-index":                          {"TestDeliverIsNotHeld"},
	"pullMidwayWords `git reset":                              {"TestDeliverInTheMiddle"},
	"pullMidwayWords pullDeliverAgain":                        {"TestDeliverInASeries", "TestDeliverInTheMiddle"},
	"unproven pullDeliverAgain":                               {"TestDeliverWithoutRecords"},
	"stillWhole pullDeliverAgain":                             {"TestDeliverLooksAgain"},
	"releaseNotes pullDeliverAgain":                           {"TestUpdateOfAHiddenGoTree", "TestDeliverOfAGoTreeThatChanged"},
	"applyGoPut `git -C":                                      {"TestDeliverOfAGoTreeThatChanged"},
	"pullBaseStamp `git fetch":                                {"TestDeliverWithoutRecords"},
	"ignoreAdd `git add":                                      {"TestIgnoredFileIsFollowed"},
	"ignoreUnknown `git status":                               {"TestIgnoredFileIsFollowed"},
	"pullForeignWords `git stash":                             {"TestDeliverWithoutRecords"},
	"pullForeignWords pullDeliverAgain":                       {"TestDeliverWithoutRecords"},
	"pullLeftoverTests applyRun":                              {"TestPullResolveNamesLeftoverTests"},
	"pullNotWholeWords `git checkout":                         {"TestDeliverWithoutRecords"},
	"pullNotWholeWords nextShowTo":                            {"TestDeliverWithoutRecords"},
	"restore nextShowTo":                                      {"TestApplyPlacedIsFollowed"},
	"classifyShowTo nextShowTo":                               {"TestCoreDriftIsFollowed"},
	"applyAfterHooks nextShowTo":                              {"TestAfterWriteWaysAreFollowed"},
	"finishRefile nextShowTo":                                 {"TestFinishWaysAreFollowed"},
	"stampBack nextShowTo":                                    {"TestFinishStampedAndMarkedIsFollowed"},
	"owed NextStep":                                           {"TestDeliverTellsOfOwedSettings"},
	"body pullDeliverAgain":                                   {"TestPullDeliver"},
	"ApplyReadoptMerge applyRun":                              {"TestOverrideWaysAreFollowed"},
	"ClassifyRegister applyRun":                               {"TestRegisterIsFollowed"},
	"applyDeriveJoined applyDeriveProgram":                    {"TestUnreadRecordIsFollowed"},
	"applyDeriveJudge applyDeriveOwedCheck":                   {"TestDerivationWaysAreFollowed"},
	"applyGoConflictRow `git stash":                           {"TestGoTreeGoneIsFollowed"},
	"applyStampStep applyRun":                                 {"TestOverrideWaysAreFollowed"},
	"classifyLayerOpen applyRun":                              {"TestOverrideWaysAreFollowed"},
	"classifyTestRetire `git rm":                              {"TestRetiredTestIsFollowed"},
	"file NextStep":                                           {"TestRereadTyped"},
	"NextStep NextProgram":                                    {"makes the words for its callers"},
	"reportNormal NextProgram":                                {"reads a report", "reads a report"},
	"say NextProgram":                                         {"TestRetiredNamesAreFollowed"},
	"applyDeriveOwedCheck applyDeriveProgram":                 {"makes the words for its callers"},
	"PullCutFrom NextStep":                                    {"a usage line"},
	"PullMergeApproval NextStep":                              {"a usage line"},
	"PullPRBody NextStep":                                     {"a usage line"},
	"PullUncommitted pullFinishThat":                          {"TestAnUpdateIsNotCarriedAlong"},
	"a declaration of ledger_sh_decide.go `git -C":            {"a pattern that reads a receipt", "a pattern that reads a receipt", "a pattern that reads a receipt", "a pattern that reads a receipt"},
	"a declaration of pull_deliver_notes_decide.go `npx bmad": {"an installer that comes from the network"},
	"answer NextStep":                                         {"TestAdoptIsFollowed"},
	"applyAdoptOwed NextStep":                                 {"TestAdoptIsFollowed"},
	"applyAdoptParse next":                                    {"reads a list", "reads a list", "reads a list", "reads a list"},
	"applyAfterAgents applyRun":                               {"TestAfterWriteSyncsAreFollowed"},
	"applyAfterHooks `git -C":                                 {"TestAfterWriteWaysAreFollowed"},
	"applyAfterHooks `mkdir -":                                {"TestAfterWriteWaysAreFollowed"},
	"applyAfterHooks `rm -":                                   {"TestAfterWriteWaysAreFollowed"},
	"applyAfterHooks applyRun":                                {"TestAfterWriteWaysAreFollowed", "TestAfterWriteWaysAreFollowed", "TestAfterWriteWaysAreFollowed"},
	"applyAfterIgnore `git add":                               {"says what a broad add would commit"},
	"applyAfterIgnore applyRun":                               {"TestAfterWriteWaysAreFollowed"},
	"applyAfterTaught applyRun":                               {"TestAfterWriteSyncsAreFollowed", "TestAfterWriteSyncsAreFollowed"},
	"applyAfterTracked `git rm":                               {"TestAfterWriteWaysAreFollowed"},
	"applyAfterUnknown applyRun":                              {"TestAfterWriteSyncsAreFollowed"},
	"decided `git --git-dir":                                  {"TestRecommendedIsTaken"},
	"decided `git show":                                       {"TestRecommendedIsTaken"},
	"pullFinish applyRun":                                     {"TestRecommendedIsTaken"},
	"pullHunkDecision `git show":                              {"TestRecommendedIsTaken", "TestRecommendedIsTaken"},
	"pullEarlierTaken `git show":                              {"TestRecommendedIsTaken"},
	"applyAway `rm -":                                         {"TestRecommendedIsTaken"},
	"applyDeriveCommand NextStep":                             {"TestDerivationWaysAreFollowed"},
	"applyDeriveJoined next":                                  {"TestUnreadRecordIsFollowed"},
	"applyDistOf NextStep":                                    {"TestClassifyWithoutACloneIsFollowed"},
	"applyGoConflictRow `git checkout":                        {"TestGoTreeGoneIsFollowed"},
	"applyLayerRows applyReadoptStep":                         {"TestOverrideWaysAreFollowed", "TestOverrideWaysAreFollowed"},
	"applyFilledUnrecorded next":                              {"TestFinishHoldsForFilledValuesAfterAnOlderEngine"},
	"applyLayerRows next":                                     {"TestOverrideWaysAreFollowed"},
	"applyMarkerParse next":                                   {"reads a list"},
	"applyMergesLeft next":                                    {"TestFinishWaysAreFollowed", "TestFinishWaysAreFollowed", "TestLeftOpenIsFollowed"},
	"applyOpenLeft next":                                      {"TestLeftOpenIsFollowed", "TestLeftOpenIsFollowed"},
	"applyPlanOf NextStep":                                    {"TestLeftOpenIsFollowed"},
	"applyPlanOf next":                                        {"TestLeftOpenIsFollowed", "TestLeftOpenIsFollowed"},
	"applyReadoptStep NextStep":                               {"makes the words for its callers"},
	"applyRelabel NextStep":                                   {"TestRelabelIsFollowed"},
	"applyRun NextStep":                                       {"makes the words for its callers"},
	"ledgerDrainApplyRun applyRun":                            {"TestLedgerDrainApply"},
	"applySupersededRows applyReadoptStep":                    {"TestSupersededOverrideIsFollowed"},
	"applyUnapplied next":                                     {"TestFinishWaysAreFollowed", "TestFinishWaysAreFollowed"},
	"applyUnapplied restore":                                  {"TestFinishWaysAreFollowed"},
	"back restore":                                            {"puts the project back and prints no command"},
	"classifyBegin NextStep":                                  {"TestClassifyWithoutACloneIsFollowed"},
	"classifyBehindText `git -C":                              {"TestCoreDriftIsFollowed"},
	"classifyNext NextStep":                                   {"TestBlockersAskAloneIsFollowed"},
	"classifyShowTo `git -C":                                  {"TestCoreDriftIsFollowed"},
	"commits `git log":                                        {"says how a command of its own ended"},
	"finish next":                                             {"TestRefusalsAreFollowed", "TestRefusalsAreFollowed", "TestFinishOfAnotherBaseIsFollowed"},
	"finishRefile `git -C":                                    {"TestFinishWaysAreFollowed"},
	"finishRefile next":                                       {"TestFinishWaysAreFollowed"},
	"finishRows NextStep":                                     {"TestRefusalsAreFollowed", "TestRelabelIsFollowed"},
	"finishRows next":                                         {"TestFinishWaysAreFollowed", "TestFinishWaysAreFollowed", "TestFinishBaseIsFollowed", "TestFinishWithoutAReportIsFollowed"},
	"finishRows restore":                                      {"TestFinishWaysAreFollowed"},
	"flight next":                                             {"TestFlightIsFollowed", "TestFlightIsFollowed", "TestLaterApplyKeepsAStoppedFinish", "TestRefusalsAreFollowed", "TestRefusalsAreFollowed"},
	"ignoreRemedy `git add":                                   {"says what git does with the file", "says what git does with the file"},
	"leftNotes pullDeliverAgain":                              {"TestDeliverAgentsNoteIsFollowed"},
	"markerStays `rm -":                                       {"TestMarkThatStaysIsFollowed"},
	"next NextStep":                                           {"makes the words for its callers"},
	"next next":                                               {"TestFinishStampedAndMarkedIsFollowed", "TestFinishStampedAndMarkedIsFollowed"},
	"notApplied applyRun":                                     {"TestRefusalsAreFollowed", "TestRefusalsAreFollowed"},
	"notOurs `git checkout":                                   {"TestPullWaysAreFollowed"},
	"notOurs `git log":                                        {"TestPullDeliver"},
	"notOurs `git push":                                       {"TestPullDeliver"},
	"notOurs applyRun":                                        {"TestPullWaysAreFollowed", "TestPullWaysAreFollowed"},
	"notOurs pullFinishThat":                                  {"TestPullWaysAreFollowed"},
	"orient `git -C":                                          {"TestReportFullIsFollowed"},
	"placed restore":                                          {"TestApplyPlacedIsFollowed"},
	"publish `gh pr create":                                   {"TestPullDeliver"},
	"publish `git push":                                       {"says how a command of its own ended"},
	"publish pullDeliverAgain":                                {"TestPullDeliver"},
	"pullAgentsNote `git add":                                 {"TestDeliverAgentsNoteIsFollowed"},
	"pullApply NextStep":                                      {"TestPullWaysAreFollowed"},
	"pullApply applyRun":                                      {"makes the words for its callers"},
	"pullApply command":                                       {"pullApplyAfterStop", "TestPullWaysAreFollowed"},
	"pullMidway applyRun":                                     {"TestApplyInTheMiddle"},
	"pullArm applyRun":                                        {"TestApplyUnrecordedGoesOn", "TestRefusalsAreFollowed"},
	"pullAskedNotes `git diff":                                {"TestDeliverNotesAreTyped"},
	"pullBaseShown `git show":                                 {"TestPullWaysAreFollowed"},
	"pullCommits applyRun":                                    {"TestPullWaysAreFollowed", "TestPullWaysAreFollowed"},
	"pullDeliverAgain applyRun":                               {"makes the words for its callers"},
	"pullFinishThat applyRun":                                 {"TestPullWaysAreFollowed", "makes the words for its callers"},
	"pullFinishThat pullBaseShown":                            {"TestPullWaysAreFollowed"},
	"pullHookedWords `git reset":                              {"TestDeliveryWaysAreFollowed"},
	"pullHookedWords applyRun":                                {"TestDeliveryWaysAreFollowed"},
	"pullHookedWords pullDeliverAgain":                        {"TestDeliveryWaysAreFollowed", "TestDeliveryWaysAreFollowed"},
	"pullKeepsNote `git commit":                               {"TestPullLinesAreTyped"},
	"pullKeptNote `git restore":                               {"TestDeliverNotesAreTyped"},
	"pullGoCutWords `git ls-files":                            {"TestUpdateOfAHiddenGoTree"},
	"pullGoCutWords `git update-index":                        {"TestUpdateOfAHiddenGoTree"},
	"pullLacksNote `git add":                                  {"TestPullLinesAreTyped"},
	"pullLacksNote `git commit":                               {"TestPullLinesAreTyped"},
	"pullMovedWords `git hash-object":                         {"TestPullLinesAreTyped", "TestPullLinesAreTyped"},
	"pullMovedWords `git restore":                             {"TestPullLinesAreTyped"},
	"pullMovedWords `git stash":                               {"TestPullWaysAreFollowed", "TestPullLinesAreTyped"},
	"pullMovedWords applyRun":                                 {"TestPullWaysAreFollowed", "TestPullDeliver"},
	"pullNotNewer applyRun":                                   {"TestRefusalsAreFollowed", "TestApplyFromASideBranch"},
	"pullOverlapWords applyRun":                               {"TestPullDeliver"},
	"pullOverlapWords pullDeliverAgain":                       {"TestPullDeliver"},
	"pullOverrideNote `git add":                               {"TestDeliverNotesAreTyped"},
	"pullOverrideNote `git diff":                              {"TestDeliverNotesAreTyped"},
	"pullOverrideNote applyRun":                               {"TestDeliverNotesAreTyped", "TestDeliverNotesAreTyped", "TestDeliverNotesAreTyped"},
	"pullRecord applyRun":                                     {"TestRefusalsAreFollowed", "TestRefusalsAreFollowed"},
	"pullReplacedNote `git show":                              {"TestPullLinesAreTyped"},
	"pullSnapshotTake `git restore":                           {"TestRefusalsAreFollowed", "TestRefusalsAreFollowed"},
	"pullSnapshotTake `git show":                              {"TestRefusalsAreFollowed"},
	"pullSnapshotTake `git stash":                             {"TestRefusalsAreFollowed"},
	"pullSnapshotTake `rm -":                                  {"TestRefusalsAreFollowed"},
	"pullSnapshotTake pullFinishThat":                         {"TestPullWaysAreFollowed", "TestPullWaysAreFollowed"},
	"pullStampGate applyRun":                                  {"TestPullWaysAreFollowed", "TestPullWaysAreFollowed", "TestRefusalsAreFollowed", "TestRefusalsAreFollowed"},
	"pullStampGate pullBaseShown":                             {"TestPullWaysAreFollowed"},
	"pullUntangleWords `gh pr create":                         {"TestPullDeliver"},
	"pullUntangleWords `git add":                              {"TestPullLinesAreTyped"},
	"pullUntangleWords `git commit":                           {"TestPullLinesAreTyped"},
	"pullUntangleWords `git push":                             {"TestPullDeliver"},
	"pullUntangleWords applyRun":                              {"TestPullDeliver"},
	"pullUsage NextStep":                                      {"a usage line"},
	"pullWritesCheck `git restore":                            {"TestPullDeliver"},
	"ready applyRun":                                          {"TestRefusalsAreFollowed"},
	"ready pullDeliverAgain":                                  {"TestPullDeliver"},
	"record NextStep":                                         {"TestAfterWriteWaysAreFollowed"},
	"recover restore":                                         {"puts the project back and prints no command"},
	"ref next":                                                {"reads a list"},
	"remove `git rm":                                          {"says how a command of its own ended", "says how a command of its own ended", "says how a command of its own ended"},
	"reportArgs NextStep":                                     {"TestReportWaysAreFollowed"},
	"reportNormal `git -C":                                    {"finds the clone's path in a printed line, to compare two reports"},
	"reportRendered `git rm":                                  {"a heading that says what an apply would do"},
	"reportRun NextStep":                                      {"TestReportWaysAreFollowed"},
	"reportSay NextStep":                                      {"TestReportWaysAreFollowed"},
	"restore NextStep":                                        {"TestRestoredTokensAreFollowed"},
	"restore `chmod -":                                        {"TestApplyPlacedIsFollowed"},
	"restore `git -C":                                         {"TestApplyPlacedIsFollowed"},
	"restore `mkdir -":                                        {"TestApplyPlacedIsFollowed"},
	"selfupPushWith NextStep":                                 {"TestSelfupAgainIsFollowed"},
	"selfupSigned `git config":                                {"says how a command of its own ended", "says how a command of its own ended"},
	"selfupSwitch `git checkout":                              {"says how a command of its own ended", "says how a command of its own ended"},
	"selfupWhole `git restore":                                {"TestSelfupWholeIsFollowed"},
	"set next":                                                {"reads a list", "reads a list"},
	"settingsNext NextStep":                                   {"TestSettingsCheckIsFollowed"},
	"sh `git -C":                                              {"an example for the user who writes a receipt"},
	"staged `git diff":                                        {"says how a command of its own ended"},
	"stampBack `git checkout":                                 {"TestFinishStampedAndMarkedIsFollowed"},
	"step NextStep":                                           {"made for a step that writes, which prints it nowhere"},
	"then applyRun":                                           {"TestGatesAreFollowed", "TestGatesAreFollowed"},
	"unhidden `git update-index":                              {"TestSelfupHiddenIsFollowed", "TestSelfupHiddenIsFollowed"},
	"where `git diff":                                         {"says which difference a line stands in"},
}

// A command that this package comes to print must get its test, or its reason, here.
func TestTypedJoin(t *testing.T) {
	sites, tests := typedSites(t)
	for site, at := range sites {
		if by := typedJoin[site]; len(by) != len(at) {
			t.Errorf("%s: the table has %d for %d places, %s: type what the new one prints in a test, and enter it", site, len(by), len(at), strings.Join(at, " "))
		}
	}
	for site, all := range typedJoin {
		if len(sites[site]) == 0 {
			t.Errorf("%s: no such place is left", site)
		}
		for _, by := range all {
			if strings.HasPrefix(by, "OWED") {
				t.Errorf("%s: %s", site, by)
			}
			if typed, there := tests[by]; !strings.Contains(by, " ") && !typed {
				t.Errorf("%s: %s (there: %v) types nothing", site, by, there)
			}
		}
	}
}

// typedBareSaid is a verb of the update that a text names without the program, by its place: why no command is owed there.
var typedBareSaid = map[string]string{
	"init: ai-dlc check layer-debt":                              "a row of the table from old name to verb; TestReplacedIsTyped types what is printed of it",
	"pullCommit: run deliver":                                    "the deliver that the reader has just typed",
	"splitNames: run deliver":                                    "the deliver that the reader has just typed",
	"pick: run deliver":                                          "the deliver that the reader has just typed",
	"pullRequest: run deliver":                                   "the deliver that the reader has just typed",
	"commit: Run deliver":                                        "the deliver that the reader has just typed",
	"publish: Run deliver":                                       "the deliver that the reader has just typed",
	"pullOverlapWords: then deliver":                             "the deliver that the reader has just typed",
	"a declaration of pull_deliver_notes_decide.go: run deliver": "the deliver that the reader has just typed",
	"pullOnce: then deliver":                                     "the deliver that the reader has just typed",
}

// A command that is not whole in the text is no print site to the join: the program without its place, or a verb alone that the reader is
// told to run.
func TestTypedNames(t *testing.T) {
	var verbs []string
	for _, v := range base.Verbs() {
		verbs = append(verbs, regexp.QuoteMeta(v.Name))
	}
	bare := regexp.MustCompile(`(?:^|[^/a-z-])ai-dlc(?:-update)? (?:` + strings.Join(verbs, "|") + `)\b|(?i:\b(?:run|then) (?:pull )?(?:apply|finish|deliver|resolve|record|merge|dry-run)\b)`)
	for _, s := range []string{"run `ai-dlc-update pull resolve` first", "then run apply again", "ai-dlc sync ignore"} {
		if !bare.MatchString(s) {
			t.Errorf("%q is not seen", s)
		}
	}
	if s := applyRun(PullResolveVerb) + " of ai-dlc hooks"; bare.MatchString(s) {
		t.Errorf("%q is a whole command", s)
	}
	seen := map[string]bool{}
	files, err := filepath.Glob("*.go")
	must(t, err)
	for _, name := range files {
		if strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(token.NewFileSet(), name, nil, 0)
		must(t, err)
		for _, d := range file.Decls {
			in := "a declaration of " + name
			if fn, ok := d.(*ast.FuncDecl); ok {
				in = fn.Name.Name
			}
			ast.Inspect(d, func(n ast.Node) bool {
				l, ok := n.(*ast.BasicLit)
				if !ok || l.Kind != token.STRING {
					return true
				}
				text, err := strconv.Unquote(l.Value)
				must(t, err)
				for _, m := range bare.FindAllString(text, -1) {
					at := in + ": " + strings.TrimSpace(m)
					if seen[at] = true; typedBareSaid[at] == "" {
						t.Errorf("%s: %q: print the whole command, or say in the table why none is owed", name, at)
					}
				}
				return true
			})
		}
	}
	for at := range typedBareSaid {
		if !seen[at] {
			t.Errorf("%q is in no text", at)
		}
	}
}
