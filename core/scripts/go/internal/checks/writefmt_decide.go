package checks

import (
	"bytes"
	"fmt"
	"slices"

	"ai-dlc/internal/base"
)

// writefmtRow declares where the format of an artifact's entries is stated. In is the file, as the distribution
// has it; Anchor is a text of that file which cannot outlive the format. One artifact may have several rows.
type writefmtRow struct{ Name, In, Anchor string }

// writefmtRows is every declared format. None names a shell file: such a file goes, and its format stays.
var writefmtRows = []writefmtRow{
	{"audit-anchors.md", "core/schemas/audit-anchors.json", "audit-anchors-schema"},
	{"audit-anchors-archive.md", "core/schemas/audit-anchors.json", "audit-anchors-schema"},
	{"pipeline-history", "core/scripts/go/internal/record/snapshot_rotate_decide.go", "<!-- rotated from %s: %d lines, %d entries -->"},
	{"gate-adjudication", "core/schemas/gate-adjudication-verdict.json", "GATE_ADJUDICATION_VERDICT v1"},
	{"ai-dlc-update", "core/schemas/layer-adjudication-register.json", "subject_digest"},
	{"ai-dlc-update", "core/scripts/go/internal/record/ledger_entry.go", "func LedgerLines("},
	{"implementation-artifacts", "core/schemas/sprint-status.json", "sprint-status-schema"},
	{"party-mode-transcripts", "core/schemas/provenance-block.json", "SKILL_INVOCATION_PROVENANCE v1"},
	{"party-mode", "core/scripts/go/internal/round/brief_party_decide.go", "form is the seat grammar"},
	{"party-mode", "core/scripts/go/internal/record/merge_marker_decide.go", "seat-complete: <step> <seat> <shard> [key=<key>] [sha=<hex>] findings=<n>"},
	{"specs", "core/scripts/go/internal/checks/specshape_format.go", "A capability block opens at"},
	{"step-changes.jsonl", "core/scripts/go/internal/record/step_changes_decide.go", "func stepChangeLine("},
}

type writefmtState int

const (
	writefmtMissing writefmtState = iota // no such file
	writefmtAbsent                       // nor the whole part of the install it belongs to
	writefmtStale                        // the file does not hold the anchor
	writefmtSound
)

// writefmtJudge is the state of a row: whether its file is there, whether the part of the install that owns the
// file is, and the file's bytes.
func writefmtJudge(file, part bool, body []byte, anchor string) writefmtState {
	switch {
	case !file && !part:
		return writefmtAbsent
	case !file:
		return writefmtMissing
	case anchor == "" || !bytes.Contains(body, []byte(anchor)):
		return writefmtStale
	}
	return writefmtSound
}

type writefmtAnswer struct {
	Declared, Undeclared []string // artifact names, in order
	Skipped              int      // rows
	Findings             []base.Finding
}

// writefmtDecide joins the artifacts that are kept and appended to with the rows and their states. ceiling is the
// most artifacts that may have no row; below 0 there is none.
func writefmtDecide(artifacts []string, rows []writefmtRow, states []writefmtState, ceiling int) (a writefmtAnswer) {
	find := func(rule, path, format string, args ...any) {
		a.Findings = append(a.Findings, base.Finding{Rule: rule, Path: path, Text: fmt.Sprintf(format, args...)})
	}
	if len(artifacts) == 0 {
		find("format-no-artifacts", "", "the state paths name no artifact that is kept, so nothing can be held to a format")
		return a
	}
	declared, sound := map[string]bool{}, map[string]bool{}
	for i, r := range rows {
		declared[r.Name] = true
		if !slices.Contains(artifacts, r.Name) {
			find("format-ghost", r.In, "states the format of %s, which is no artifact that is kept", r.Name)
		}
		switch states[i] {
		case writefmtSound:
			sound[r.Name] = true
		case writefmtAbsent:
			a.Skipped++
		case writefmtMissing:
			find("format-missing", r.In, "is to state the format of %s and is not there", r.Name)
		case writefmtStale:
			find("format-stale", r.In, "is to state the format of %s and no longer holds %q", r.Name, r.Anchor)
		}
	}
	names := slices.Compact(slices.Sorted(slices.Values(artifacts)))
	for _, n := range names {
		if !declared[n] {
			a.Undeclared = append(a.Undeclared, n)
		} else if sound[n] {
			a.Declared = append(a.Declared, n)
		}
	}
	if ceiling >= 0 && len(a.Undeclared) > ceiling {
		find("format-undeclared", "", "%d artifacts have no declared format, above the ceiling of %d: declare the new one's format; the ceiling only goes down", len(a.Undeclared), ceiling)
	}
	return a
}
