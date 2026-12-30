package record

import (
	"bytes"
	"fmt"
	"sort"
	"strings"

	regexp "ai-dlc/internal/base/lazyre"
)

// sprintRollView is one view that is there, with what roll saw around it. The slot fields are filled for a
// view that carries a sprint number; they describe that sprint's freeze slot.
type sprintRollView struct {
	View, Path string
	Raw        []byte // the bytes roll freezes
	Text       string // the same, line endings folded, for comparing with an existing freeze
	HasSprint  bool
	Sprint     int
	HasStatus  bool
	Status     string

	SlotDir    string     // the slot's directory
	DirKind    string     // absent, other (not a directory) or file-kind "dir": see sprintDirIsDir
	Slot       sprintSeen // the slot itself
	Legacy     sprintSeen // the old spelling of the freeze
	Bmad       sprintSeen // where a planner's file in the slot is moved to
	SlotIsBmad bool       // the slot holds a planner's own status file, not a freeze
}

const sprintDirIsDir = "dir"

// sprintRollStep is what roll does for one view, in this order: move or remove a planner's file, write the
// freeze, write the new sprint's file.
type sprintRollStep struct {
	View, Path string
	MoveFrom   string // a planner's file in the slot: renamed to MoveTo
	MoveTo     string
	Remove     string // a planner's file in the slot equal to the one already moved: removed
	RemoveLike string
	FreezeTo   string // "" when a freeze is already there
	Freeze     []byte
}

var sprintBmadKeyRE = regexp.MustCompile(`(?m)^development_status:(?:[ \t]*$|[ \t]*\{|[ \t]*#|[ \t]+[^` + sprintPySpace + `])`)

// sprintIsBmadCopy reports whether a file in a freeze slot is a planner's own status file: no top-level
// sprint key and a column-0 development_status key. A file with a sprint key is a freeze whatever else it
// carries.
func sprintIsBmadCopy(s *SprintSchema, data []byte) bool {
	text := sprintFold(string(data))
	_, has, _, _, _ := sprintTop(s, text) // a key whose number cannot be read is a key all the same
	return !has && sprintBmadKeyRE.MatchString(text)
}

// sprintRollPlan decides a roll to target with no write: every view's step, and every refusal. A refusal
// names its view and path and carries a remedy. Any refusal means nothing is written.
func sprintRollPlan(target int, views []sprintRollView) (steps []sprintRollStep, refusals []string) {
	// A view ahead of the target would be rolled backward.
	for _, v := range views {
		if v.HasSprint && v.Sprint > target {
			refusals = append(refusals, fmt.Sprintf(
				"%s view %s holds sprint %d, AHEAD of the target %d: rolling would move it backward. Remedy: set `sprint:` in %s back to the sprint it should hold, or roll to sprint %d instead.",
				v.View, v.Path, v.Sprint, target, v.Path, v.Sprint))
		}
	}
	// The views must agree on the sprint. A view already at the target is exempt only when every view
	// behind it is at exactly target-1: the half of a half-rolled tree, which a re-run completes.
	behind := map[string]int{}
	compared := map[string]int{}
	halfRolled := true
	for _, v := range views {
		if v.HasSprint && v.Sprint < target {
			behind[v.View], compared[v.View] = v.Sprint, v.Sprint
			halfRolled = halfRolled && v.Sprint == target-1
		}
	}
	if !halfRolled {
		for _, v := range views {
			if v.HasSprint && v.Sprint == target {
				compared[v.View] = v.Sprint
			}
		}
	}
	distinct := map[int]bool{}
	var names []string
	for view, n := range compared {
		distinct[n] = true
		names = append(names, view)
	}
	if len(distinct) > 1 {
		sort.Strings(names)
		var paths []string
		for _, name := range names {
			for _, v := range views {
				if v.View == name {
					paths = append(paths, v.Path)
				}
			}
		}
		refusals = append(refusals, sprintDisagreeText(compared)+" Remedy: make "+strings.Join(paths, " and ")+
			" carry the same `sprint:` and `status:`, then re-run roll.")
	}

	for _, v := range views {
		if !v.HasSprint || v.Sprint >= target {
			continue // no sprint key, already rolled, or refused above
		}
		if v.Status != "done" {
			refusals = append(refusals, fmt.Sprintf(
				"%s view holds sprint %d with status '%s': refusing to roll forward to %d over a sprint that is not closed. Remedy: close it (`ai-dlc sprint close --evidence <text>` after its retro), or set `status: done` in %s if it already closed, then re-run roll.",
				v.View, v.Sprint, v.Status, target, v.Path))
			continue
		}
		if v.DirKind == sprintOther {
			refusals = append(refusals, fmt.Sprintf(
				"%s: %s exists and is not a directory, so roll cannot freeze sprint %d into it. Remedy: move %s aside, then re-run roll.",
				v.View, v.SlotDir, v.Sprint, v.SlotDir))
			continue
		}
		if v.Slot.Kind == sprintOther {
			refusals = append(refusals, fmt.Sprintf(
				"%s: the freeze slot %s exists and is not a file (a directory or a link that leads nowhere), so roll cannot freeze sprint %d into it. Remedy: move %s aside, then re-run roll.",
				v.View, v.Slot.Path, v.Sprint, v.Slot.Path))
			continue
		}
		step := sprintRollStep{View: v.View, Path: v.Path}
		slotIsFreeze := v.Slot.Kind == sprintIsAFile
		if slotIsFreeze && v.SlotIsBmad {
			slotIsFreeze = false
			switch v.Bmad.Kind {
			case sprintOther:
				refusals = append(refusals, fmt.Sprintf(
					"%s: %s is a planner's own status file and the place it would be moved to, %s, exists and is not a file (a directory or a link that leads nowhere). Remedy: move %s aside, then re-run roll.",
					v.View, v.Slot.Path, v.Bmad.Path, v.Bmad.Path))
				continue
			case sprintIsAFile:
				if !bytes.Equal(v.Bmad.Data, v.Slot.Data) {
					refusals = append(refusals, fmt.Sprintf(
						"%s: %s is a planner's own status file and the place it would be moved to, %s, already exists with DIFFERENT bytes. Remedy: compare %s with %s; delete or rename the one that is not the planner run you want to keep, then re-run roll.",
						v.View, v.Slot.Path, v.Bmad.Path, v.Slot.Path, v.Bmad.Path))
					continue
				}
				step.Remove, step.RemoveLike = v.Slot.Path, v.Bmad.Path
			default:
				step.MoveFrom, step.MoveTo = v.Slot.Path, v.Bmad.Path
			}
		}
		// A freeze in either spelling is a freeze. Writing the slot beside an old-spelling copy of the same
		// sprint would make the second archive a re-run must never make.
		var existing *sprintSeen
		switch {
		case slotIsFreeze:
			existing = &v.Slot
		case v.Legacy.Kind == sprintIsAFile:
			existing = &v.Legacy
		}
		if existing != nil {
			if sprintFold(string(existing.Data)) != v.Text {
				refusals = append(refusals, fmt.Sprintf(
					"%s: %s already exists and DIFFERS from the view it would freeze. A close was finished by hand, or the archive was edited. Refusing to overwrite. Remedy: compare %s with %s; if the view is the record of sprint %d, delete %s, otherwise copy %s over %s; then re-run roll.",
					v.View, existing.Path, existing.Path, v.Path, v.Sprint, existing.Path, existing.Path, v.Path))
				continue
			}
		} else {
			step.FreezeTo, step.Freeze = v.Slot.Path, v.Raw
		}
		steps = append(steps, step)
	}

	// A view with no sprint key beside a view that would be written leaves a tree the id refuses.
	var gone []string
	for _, v := range views {
		if !v.HasSprint {
			gone = append(gone, v.Path)
		}
	}
	if gone != nil && len(behind) > 0 {
		sort.Strings(gone)
		refusals = append(refusals, sprintNoKeyText(gone))
	}
	if refusals != nil {
		return nil, refusals
	}
	return steps, nil
}
