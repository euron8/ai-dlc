package hooks

import (
	"strings"
	"testing"

	"ai-dlc/internal/basetest"
	"ai-dlc/internal/record"
)

// Which rows an escalation file waives, and which of its entries settle the spawn check and name no spawn. A row is
// waived by an entry the spawn check itself takes: under one heading, OVERRIDDEN, with one status on its status line.
func TestAgentWaivers(t *testing.T) {
	const (
		over  = "**Status:** OVERRIDDEN\n"
		open  = "**Status:** HARD_BLOCK\n"
		row   = "**Spawn:** toolu_1\n"
		fixed = "**Remediation:** re-dispatched in shards.\n"
		head  = "## S291-1 Check 22\n"
	)
	keys := agentWaiverKeys{Names: map[string]bool{"toolu_1": true, "adv-1": true}, Invalid: []agentWaiverRow{{"toolu_1", "adv-1", true}}}
	for _, c := range []struct {
		name, text string
		unnamed    string // the heading reported, "" for none
		covered    bool
	}{
		{"one entry", head + over + row + fixed, "", true},
		{"by the name of the spawn", head + over + "**Spawn:** adv-1.\n" + fixed, "", true},
		{"a serial exception", head + over + "**Context:** toolu_1 ran under exception (3).\n", "", true},
		{"no repair", head + over + row, "", false},
		{"still open", head + open + row + fixed, "", false},
		{"opened again", head + over + row + fixed + open, "", false},
		{"another sprint", "## S2910-1 Check 22\n" + over + row + fixed, "", false},
		{"a smaller heading for the repair", head + over + row + "### Remediation\nre-dispatched in shards.\n", "", true},
		{"a smaller heading with no status holds the row", head + over + "### S291 rows\n" + row + fixed, "", false},
		{"a smaller entry with its own status", head + over + "x\n### S291-2 Check 22\n" + over + row + fixed, "", true},
		{"a smaller entry of no sprint", head + over + "x\n### part\n" + over + row + fixed, "", false},
		{"the row in one entry, the repair in the next", head + over + row + "### S291-2\n" + over + fixed, "", false},
		{"a smaller entry still open, the last status overridden", head + over + "### S291-2\n" + open + row + fixed + "### S291-3\n" + over, "", false},
		{"two statuses on a line", head + "**Status:** OVERRIDDEN **Status:** HARD_BLOCK\n" + row + fixed, "", false},
		{"two statuses on a line, no spawn named", head + "**Status:** OVERRIDDEN **Status:** HARD_BLOCK\nx\n", "## S291-1 Check 22", false},
		{"a tab in the heading", "## S291-1\tCheck 22\n" + over + row + fixed, "", false},
		{"no spawn named", head + over + "x\n", "## S291-1 Check 22", false},
		{"no spawn named, about something else", "## S291-1 words\n" + over + "x\n", "", false},
		{"the spawn named under a smaller heading", head + over + "### part\ntoolu_1\n", "", false},
		{"above the first entry", "### S291-1 Check 22\n" + over + row + fixed, "", false},
	} {
		doc, err := record.SuppressEntriesParse([]byte("# Pending\n\n" + c.text))
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		unnamed, uncovered := agentWaivers(doc, "291", keys)
		if strings.Join(unnamed, "|") != c.unnamed || (len(uncovered) == 0) != c.covered {
			t.Errorf("%s: unnamed %q, uncovered %v", c.name, unnamed, uncovered)
		}
		if unnamed, uncovered = agentWaivers(doc, "291", agentWaiverKeys{}); unnamed != nil || uncovered != nil {
			t.Errorf("%s, no spawn: %q %v", c.name, unnamed, uncovered)
		}
	}
}

// What the hook answers to a gate adjudicator. A file whose entries cannot be told apart waives nothing and settles
// nothing, so the dispatch is refused with its line, as the gate would refuse the file; with no spawn of the sprint to
// judge it is not looked at. A name that two rows of the sprint have waives neither, as at the gate.
func TestAgentWaiversAnswered(t *testing.T) {
	shared, _ := basetest.World(t, basetest.Installed())
	const invalid, untold = "invalid-exception", "pending.md cannot be read as entries, so none of them is taken for a waiver: line 7 is not valid UTF-8"
	entry := func(body string) string { return agentTestEntry("Check 22", body) }
	byID, byName := entry("**Spawn:** toolu_1\n**Remediation:** re-dispatched in shards."), entry("**Spawn:** adv-1\n**Remediation:** re-dispatched in shards.")
	one := agentTestLedgerRow("toolu_1", "adversary", "adversary", invalid, "")
	named := agentTestLedgerRow("toolu_1", "adv-1", "adversary", invalid, "")
	for _, c := range []struct {
		name, ledger, text string
		deny               []string // parts of the refusal, none for no refusal
	}{
		{"told", one, byID, nil},
		{"untold, a row to waive", one, byID + "\xff\n", []string{"toolu_1. Check 22 arm S3", untold}},
		{"untold, no row to waive", agentTestLedgerRow("toolu_1", "adv-1", "adversary", "x", ""), byID + "\xff\n", []string{untold}},
		{"untold, an entry that names no spawn", agentTestLedgerRow("toolu_1", "adv-1", "adversary", "x", ""), entry("x\ny") + "\xff\n", []string{untold}},
		{"untold, no spawn of the sprint", strings.Replace(one, `"sprint":291`, `"sprint":290`, 1), byID + "\xff\n", nil},
		{"by a name of its own", named + agentTestLedgerRow("toolu_2", "adv-2", "adversary", "x", ""), byName, nil},
		{"by a name that two rows have", named + agentTestLedgerRow("toolu_2", "adv-1", "adversary", "x", ""), byName, []string{"toolu_1. Check 22 arm S3"}},
		{"by the id, the name shared", named + agentTestLedgerRow("toolu_2", "adv-1", "adversary", "x", ""), byID, nil},
	} {
		w := agentTestOwn(t, shared)
		agentTestPlant(t, w.Root, agentTestTree(), map[string]string{agentTestState + "spawn-ledger.jsonl": c.ledger, agentPendingDoc[1:]: c.text})
		call := agentTestCase{in: agentTestCall("gate-adjudicator", agentTestDL+"\ngate_nonce: "+agentTestNonce)}
		first, _ := agentTestRun(w, call.payload(t, w.Root))
		if (first.Deny == "") != (c.deny == nil) {
			t.Errorf("%s: refused with %q, want %q", c.name, first.Deny, c.deny)
		}
		for _, part := range c.deny {
			if !strings.Contains(first.Deny, part) {
				t.Errorf("%s: refused with %q, want %q in it", c.name, first.Deny, part)
			}
		}
	}
}
