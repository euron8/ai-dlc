package hooks

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// typedCalls make a command out of words.
var typedCalls = map[string]bool{"WaitCommand": true, "Command": true, "EngineCommand": true, "UpdateCommand": true, "lifeRun": true, "shcmdUsage": true, "put": true,
	"operAckProceed": true}

// typedPlaces hold the program's place: a text that joins one to words is a command. "program" counts where it is joined.
var typedPlaces = map[string]bool{"shcmdProgram": true, "remedProgram": true, "writeSnapshotProgram": true, "ProgramPath": true, "UpdateProgramPath": true, "Program": true,
	"shcmdBarePushText": true}

// typedHelpers type what a text prints; a test that calls one types something.
var typedHelpers = map[string]bool{"printedType": true, "printedVerb": true, "printedTaken": true, "printedAnswers": true, "printedShell": true, "printedListed": true}

// typedShell is a command of another program in the text of a message, by its first words.
var typedShell = regexp.MustCompile(`\b(?:cd|ls|du|rg) |\bgit (?:-C|add|am|apply|branch|checkout|cherry-pick|commit|config|diff|fetch|log|ls-files|merge|mv|push|rebase|remote|reset|restore|revert|rm|show|stash|status|switch|update-index|worktree)\b|\b(?:rm|mkdir) -|\b(?:touch|mv) `)

// typedVerb is the name of a constant that holds a registered verb. A verb held under another name is not seen.
var typedVerb = regexp.MustCompile(`^Verb|Verb$`)

// typedBare is the name of the verb that stands between backticks with no program before it in this sum: the part before it ends in the
// mark that opens a command, a backtick or the ~ that a text turns into one.
func typedBare(n *ast.BinaryExpr) (string, bool) {
	name := ""
	switch y := n.Y.(type) {
	case *ast.Ident:
		name = y.Name
	case *ast.SelectorExpr:
		name = y.Sel.Name
	}
	before := n.X
	if b, ok := before.(*ast.BinaryExpr); ok {
		before = b.Y
	}
	l, ok := before.(*ast.BasicLit)
	if !ok || l.Kind != token.STRING || !typedVerb.MatchString(name) {
		return "", false
	}
	text, err := strconv.Unquote(l.Value)
	return name, err == nil && (strings.HasSuffix(text, "`") || strings.HasSuffix(text, "~"))
}

// typedSites gives, for each declaration of this package's own sources, the places where it makes or writes out a command, and the test
// functions that call a helper which types one.
func typedSites(t *testing.T) (sites map[string][]string, tests map[string]bool) {
	t.Helper()
	sites, tests = map[string][]string{}, map[string]bool{}
	files, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range files {
		if !strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, e.Name(), nil, 0)
		if err != nil {
			t.Fatal(err)
		}
		for _, d := range f.Decls {
			in := "a declaration of " + e.Name()
			switch d := d.(type) {
			case *ast.FuncDecl:
				in = d.Name.Name
			case *ast.GenDecl:
				if v, ok := d.Specs[0].(*ast.ValueSpec); ok {
					in = v.Names[0].Name
				}
			}
			if strings.HasSuffix(e.Name(), "_test.go") {
				ast.Inspect(d, func(n ast.Node) bool {
					if c, ok := n.(*ast.CallExpr); ok {
						if f, ok := c.Fun.(*ast.Ident); ok && typedHelpers[f.Name] {
							tests[in] = true
						}
					}
					return true
				})
				continue
			}
			at := func(what string, pos token.Pos) {
				sites[in+" "+what] = append(sites[in+" "+what], fset.Position(pos).String())
			}
			defined := map[*ast.Ident]bool{} // the names a constant is declared by are no use of it
			if g, ok := d.(*ast.GenDecl); ok {
				for _, spec := range g.Specs {
					if v, ok := spec.(*ast.ValueSpec); ok {
						for _, name := range v.Names {
							defined[name] = true
						}
					}
				}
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
					if typedCalls[name] {
						at(name, n.Pos())
					}
				case *ast.BinaryExpr:
					if name, ok := typedBare(n); ok {
						at("bare "+name, n.Y.Pos())
					}
					for _, x := range []ast.Expr{n.X, n.Y} {
						if i, ok := x.(*ast.Ident); ok && i.Name == "program" {
							at("program", i.Pos())
						}
					}
				case *ast.Ident:
					if typedPlaces[n.Name] && !defined[n] {
						at(n.Name, n.Pos())
					}
				case *ast.BasicLit:
					if n.Kind != token.STRING {
						break
					}
					text, err := strconv.Unquote(n.Value)
					if err != nil {
						t.Fatal(err)
					}
					for _, m := range typedShell.FindAllString(text, -1) {
						at("`"+strings.TrimSpace(m), n.Pos())
					}
				}
				return true
			})
		}
	}
	return sites, tests
}

// typedJoin says of each of these places, as "declaration what", what follows it: a test that types what is printed there, or in words
// why there is nothing to type. One for each place, in the order of the source.
var typedJoin = map[string][]string{
	"agentShardText bare JoinVerb":                {"says after which step the serial remediator is dispatched"},
	"agentShardDirText bare MergeAdversarialVerb": {"says which verb gave the answer that follows"},
	"agentMarkRefusal bare WaitMarkVerb":          {"says which call of the brief would be refused"},
	"agentDeliverableText bare WaitMarkVerb":      {"names a line the brief may hold, to say when it names no file"},
	"agentCitationRefusal WaitCommand":            {"TestPrintedDispatchCommands"},
	"agentFlightAdvice ProgramPath":               {"TestPrintedInflightCommands"},
	"agentFlightAdvice WaitCommand":               {"TestPrintedInflightCommands"},
	"agentFlightLaunchRow Command": {"reports the clock read the hook itself ran, and tells nobody to run it",
		"reports the write the hook itself tried; the command to run follows it in agentFlightAdvice"},
	"agentMarkGrammar EngineCommand":    {"TestPrintedDispatchCommands"},
	"agentMarkScan EngineCommand":       {"TestPrintedDispatchCommands"},
	"agentPlanRemedy WaitCommand":       {"TestPrintedGatePlanCommand"},
	"agentRewriteText WaitCommand":      {"TestAgentDispatchPrintedRender"},
	"agentSeatText WaitCommand":         {"names the verb that writes such a brief, and prints it without its arguments"},
	"agentSeatText bare WaitMarkVerb":   {"says which line of the brief none of was read"},
	"agentSeatText bare JoinVerb":       {"names the join that would refuse the seat"},
	"agentSerialNote EngineCommand":     {"TestPrintedDispatchCommands"},
	"agentSerialNote bare WaitMarkVerb": {"says which call the brief seals the record with"},
	"agentSprintNote WaitCommand":       {"TestAgentDispatchSprintMended", "TestAgentDispatchSprintMended"},

	"remedGateDeny remedProgram": {"TestPrintedDecisionCommands"},
	"remedProgram ProgramPath":   {"the name the refusal's command is built from"},

	"lifeRun shcmdProgram":          {"the helper that puts the program in front of a verb"},
	"lifeHandoffReason lifeRun":     {"TestPrintedInflightCommands", "TestPrintedInflightCommands", "TestPrintedHandoffCommands", "TestPrintedHandoffCommands", "TestPrintedHandoffCommands"},
	"lifeHandoffReason `git add":    {"TestPrintedHandoffCommands"},
	"lifeHandoffReason `git commit": {"TestPrintedHandoffCommands"},
	"lifeHandoffReason `git push":   {"TestPrintedHandoffCommands", "TestPrintedHandoffCommands", "names a bare push to say it is not the one to run"},
	"lifeHandoffReason `mkdir -":    {"TestPrintedHandoffCommands"},
	"lifeHandoffReason `touch":      {"TestPrintedHandoffCommands", "TestPrintedHandoffCommands", "a sentence about the touch before it"},
	"lifeHandoffReason `rm -":       {"TestPrintedHandoffCommands", "TestPrintedHandoffCommands"},
	"lifeSeriesReason lifeRun": {"TestPrintedSeriesAndDueCommands", "TestPrintedSeriesAndDueCommands", "TestPrintedSeriesAndDueCommands",
		"TestPrintedSeriesAndDueCommands", "TestPrintedSeriesAndDueCommands"},
	"lifeOwesWords lifeRun":                                {"TestOperAckOwes", "TestOperAckOwes"},
	"lifeSeriesReason operAckProceed":                      {"TestPrintedSeriesAndDueCommands"},
	"lifeDueReason lifeRun":                                {"TestPrintedDecisionCommands", "TestPrintedDecisionCommands"},
	"lifeDefaultReason lifeRun":                            {"TestPrintedDefaultStopCommands"},
	"lifeDefaultReason shcmdProgram":                       {"TestPrintedDefaultStopCommands"},
	"lifeDefaultReason `touch":                             {"TestPrintedDefaultStopCommands"},
	"lifeRoundRead lifeRun":                                {"TestPrintedReportCommands"},
	"lifeSensorText shcmdProgram":                          {"TestPrintedSnapshotCommands"},
	"lifeEntryLeftText program":                            {"TestPrintedGateCheckpointCommands", "TestPrintedGateCheckpointCommands"},
	"lifeBounded program":                                  {"builds a pattern that commands are matched against"},
	"FrameShellRuns program":                               {"compares a command's words with a program, and writes nothing"},
	"a declaration of life_recover_text_decide.go Program": {"the field that holds the program's place"},
	"lifeRecoverRow Program":                               {"gives the block the program's place"},
	"lifeRecoverText Program":                              {"TestPrintedSnapshotCommands", "TestPrintedSnapshotCommands", "TestPrintedSnapshotCommands"},
	"lifeRecoverText `git branch":                          {"names what the lead reports, and is no command"},
	"lifeRecoverGateText Program":                          {"TestPrintedGateCheckpointCommands", "TestPrintedGateCheckpointCommands"},
	"lifeRecoverGateText put": {"TestPrintedGateCheckpointCommands", "TestPrintedGateCheckpointCommands",
		"TestPrintedGateCheckpointCommands"},

	"operAckConfirm shcmdProgram":         {"TestPrintedPauseCommands"},
	"operAckPauseDeny shcmdProgram":       {"TestPrintedPauseCommands", "TestPrintedPauseCommands"},
	"operAckRule8 shcmdProgram":           {"TestPrintedPauseCommands", "TestPrintedPauseCommands"},
	"operAckKinds bare ConvergeKindsVerb": {"is the verb alone as the rule writes it, which the typed command replaces"},
	"operAckKinds shcmdProgram":           {"TestPrintedRevertStill"},
	"operAckStopText shcmdProgram":        {"TestPrintedPauseCommands"},
	"operConvergePastSaid shcmdProgram":   {"TestPrintedPastStopCommands"},
	"operConvergePastSaid operAckProceed": {"TestPrintedPastCeiling"},
	"operAckRule8 operAckProceed":         {"TestPrintedPauseCommands"},
	"operAckProceed shcmdProgram":         {"TestPrintedPauseCommands"},

	"shcmdProgram `git push":  {"the text of the constant; each place that prints it has its own row"},
	"shcmdUsage shcmdProgram": {"builds a registered argument form from the verb", "builds the --help form of a verb with no usage"},
	"shcmdShapeReason bare WaitVerb": {"says which call was refused", "says which call was refused",
		"names what a call that could not be read holds"},
	"shcmdShapeReason bare WaitStatusVerb": {"names a call that may stay in the foreground, without its arguments"},
	"shcmdShapeReason shcmdProgram":        {"TestPrintedSnapshotCommands", "TestPrintedSnapshotCommands"},
	"shcmdShapeReason shcmdUsage":          {"prints the argument form, which holds placeholders for every operation and is no command to type"},
	"shcmdShapeReason `git checkout":       {"names the writes that are refused"},
	"shcmdBudgetReason shcmdProgram":       {"TestPrintedBudgetCommands"},
	"shcmdBudgetReason `git push":          {"says which call was refused", "says which call was refused"},
	"shcmdBudgetReason `cd":                {"TestPrintedHandoffCommands"},
	"shcmdBudgetReason shcmdBarePushText":  {"TestPrintedHandoffCommands", "TestPrintedHandoffCommands", "TestPrintedHandoffCommands"},
	"shcmdBudgetReason bare VerbAudit":     {"names the verb that counts such calls, and asks nobody to run it"},
	"shcmdAdvSkipText shcmdProgram":        {"TestPrintedHandoffCommands", "TestPrintedHandoffCommands"},
	"shcmdAdvSkipText `git push":           {"says which push was refused", "TestPrintedHandoffCommands"},
	"shcmdAdvWhat `git push":               {"a label for the kind of call"},
	"shcmdCommitReason shcmdProgram":       {"TestShcmdCommitRemediesClear"},
	"shcmdCommitReason `git commit":        {"says which call is refused", "says which call may be refused", "says that a dry run is not refused"},
	"shcmdCommitTexts `git commit":         {"a text a command is matched against"},
	"shcmdCommitWrapped program":           {"compares a command's words with a program, and writes nothing"},

	"writeSnapshotProgram ProgramPath":           {"the name the deny's commands are built from"},
	"writeSnapshotDenyText writeSnapshotProgram": {"TestPrintedSnapshotCommands"},
	"writeProtectWords ProgramPath":              {"names the program's reader, look, as a group of verbs: the sentence is about the caller's own refused call, whose words it does not hold"},
	"writeProtectInstead `cd":                    {"TestPrintedWayRoundCommands", "the rg command is judged and not run, since a box need not have rg (TestWriteProtectInstead)"},
	"writeProtectInstead `ls":                    {"TestPrintedWayRoundCommands"},
	"writeProtectInstead `du":                    {"TestPrintedWayRoundCommands"},
	"writeProtectInstead `rg":                    {"the rg command is judged and not run, since a box need not have rg (TestWriteProtectInstead)"},
	"writeArtpathContext Command":                {"TestPrintedReportCommands"},
	"writeArtpathContext WaitCommand":            {"TestWriteArtpathPrintedCommands"},
	"writeArtpathLine `mkdir -":                  {"TestWriteArtpathPrintedCommands"},
	"writeArtpathLine `mv":                       {"TestWriteArtpathPrintedCommands"},
	"writeArtpathPlaces Command":                 {"says that the verb has no other place for a file"},
	"writeArtpathPlaceOf Command":                {"says which verb neither reads nor moves a link"},
	"writeArtpathFeedback `git mv":               {"names the move that is not to be made"},
	"writeArtpathBash `git ls-files":             {"says which listing did not end"},
}

// Each place of this package that makes or writes out a command has a test that types it, or a word why none is owed.
func TestTypedJoin(t *testing.T) {
	sites, tests := typedSites(t)
	if len(sites) == 0 {
		t.Fatal("no place was found")
	}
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
			if !strings.Contains(by, " ") && !tests[by] {
				t.Errorf("%s: %s types nothing", site, by)
			}
		}
	}
}
