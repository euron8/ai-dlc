package seal

import (
	"fmt"
	"path"
	"strings"

	"ai-dlc/internal/base"
	regexp "ai-dlc/internal/base/lazyre"
)

// Admission is whether a file's closing completion marker may be consumed.
type Admission struct {
	File     string
	Admitted bool
	Text     string // with a refusal: why, naming the file, and the remedy
}

// The mark instruction as role files spelled it before the cutover, and the token a role file carried
// while it still told a seat to fall back to a bare line. All three are built from parts: the old suite's
// checks read this file as text.
const (
	oldWaitScript   = "wait-for-deliverable" + ".sh"
	oldMarkText     = oldWaitScript + " --mark" + " "
	oldRepairText   = oldWaitScript + " --mark" + "-repair"
	oldFallbackText = "unknown arg: " + "--mark"
)

const (
	markerSeat   = "seat-complete"
	markerRepair = "repair-complete"
	repairSeat   = "remediator"
)

// marker is what a file's last non-blank line says, when it is a completion marker.
type marker struct {
	Kind   string // markerSeat or markerRepair; "" when the line is no marker
	Seat   string // the role whose file instructs the mark
	HasSha bool   // the line carries a sha= field
	Sha    string // its value, which may be empty
}

var blanks = regexp.MustCompile(`[ \t]+`)

func parseMarker(last string) marker {
	var m marker
	fields := blanks.Split(strings.Trim(last, " \t"), -1)
	switch {
	case strings.HasPrefix(last, seatMarker):
		m.Kind = markerSeat
		if len(fields) >= 3 {
			m.Seat = fields[2]
		}
	case strings.HasPrefix(last, repairMarker):
		m.Kind, m.Seat = markerRepair, repairSeat
	default:
		return m
	}
	for _, f := range fields {
		if v, ok := strings.CutPrefix(f, "sha="); ok {
			m.HasSha, m.Sha = true, v
		}
	}
	return m
}

var seatWord = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)

// seatNamesRole says whether a marker's seat field can be a role file's name.
func seatNamesRole(seat string) bool { return seatWord.MatchString(seat) }

// markerState cuts a file's path, as spelled, at its FIRST planning directory: the state directory before
// it and the path from the planning directory on. ok is false for a path with none.
func markerState(logical string) (state, rel string, ok bool) {
	cut := "/" + planningName + "/"
	i := strings.Index(logical, cut)
	if i < 0 {
		return "", "", false
	}
	return logical[:i], planningName + "/" + logical[i+len(cut):], true
}

// plainSpelling is a path as its text reads: no "." name, no doubled slash, each ".." taken with the name
// before it. climbs says the path held a "..": only then can the text and the system name two files.
func plainSpelling(p string) (clean string, climbs bool) {
	for _, part := range strings.Split(p, "/") {
		if part == ".." {
			climbs = true
		}
	}
	return path.Clean(p), climbs
}

// readsSealed says whether a path, as it reads, is a file of the sealed set.
func readsSealed(p string) bool {
	_, rel, ok := markerState(p)
	return ok && Sealed(rel)
}

// instructsMark says whether role text tells a seat to run the mark, in the old words or the new.
func instructsMark(kind, role string) bool {
	if kind == markerRepair {
		return strings.Contains(role, oldRepairText) || strings.Contains(role, MarkRepairInstruction)
	}
	if strings.Contains(role, oldMarkText) {
		return true
	}
	// The repair instruction begins with the mark instruction: it does not instruct a seat's own mark.
	for rest := role; ; {
		i := strings.Index(rest, MarkInstruction)
		if i < 0 {
			return false
		}
		rest = rest[i+len(MarkInstruction):]
		if !strings.HasPrefix(MarkRepairInstruction, MarkInstruction) || !strings.HasPrefix(rest, MarkRepairInstruction[len(MarkInstruction):]) {
			return true
		}
	}
}

// windowClosed decides a bare marker from its seat's role text. The window in which a bare marker is still
// admitted is open while the role file tells a seat to fall back to a bare line, or carries no mark
// instruction at all (role text older than the mark); it is closed once the file instructs the mark.
func windowClosed(kind, role string) bool {
	if strings.Contains(role, oldFallbackText) {
		return false
	}
	return instructsMark(kind, role)
}

func bodyDiffersText(engine, file string, m marker, have string) string {
	return fmt.Sprintf("%s ends in a %s: marker whose sha=%s is not the body above it (%s): the file changed after it was marked; restore it, then mark it again with `%s`",
		base.ShownName(file), m.Kind, orWord(m.Sha, "<empty>"), orWord(have, "<unreadable>"), markAgain(engine, file, m))
}

func noRoleText(engine, file string, m marker, root string) string {
	return fmt.Sprintf("%s ends in a bare %s: marker (no sha=) and no readable role file for seat '%s' resolves under %s (.claude/team-roles/ or core/team-roles/), so the legacy window for a bare marker cannot be shown open; run `%s`, which seals it",
		base.ShownName(file), m.Kind, m.Seat, base.ShownName(root), markAgain(engine, file, m))
}

func closedText(engine, file string, m marker, roleFile string) string {
	return fmt.Sprintf("%s ends in a bare %s: marker (no sha=), and %s already instructs the mark, so the legacy window is closed and any writer could have appended this line; run `%s`, which seals it",
		base.ShownName(file), m.Kind, base.ShownName(roleFile), markAgain(engine, file, m))
}

// roleFiles is where a seat's role file may be, in the order tried.
func roleFiles(root, seat string) []string {
	return []string{root + "/.claude/team-roles/" + seat + ".md", root + "/core/team-roles/" + seat + ".md"}
}

// markAgain is the command that closes a seat's file with its mark; the words that only its seat knows are
// placeholders.
func markAgain(engine, file string, m marker) string {
	if m.Kind == markerRepair {
		return base.EngineCommand(engine, MarkVerb, "--repair", base.ShellWord(file), "<pass>")
	}
	seat := "<seat>"
	if m.Seat != "" {
		seat = base.ShellWord(m.Seat)
	}
	return base.EngineCommand(engine, MarkVerb, base.ShellWord(file), "<step>", seat, "<shard>...", "findings=<n>")
}
