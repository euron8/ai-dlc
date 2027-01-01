package round

import (
	"fmt"
	"strconv"
	"strings"

	"ai-dlc/internal/base"
)

// Arm R: the repair-introduced count and keys of a pass are the ones derived from the bytes on disk.

// How a pass's declared repair-introduced count and keys stand against the derivation.
type convRiKind int

const (
	convRiAgrees  convRiKind = iota // both are the derivation's
	convRiFewer                     // it declares some of the derived keys, or none, and as many as it says
	convRiOld                       // it declares what the derivation gave before the rules for a bare sha (mergeAdvRepairOut.Old)
	convRiDiffers                   // neither
)

// convRiDeclared reads the two values a pass declares; the digits are "-" when it writes none.
func convRiDeclared(pass []byte) (digits, keys string) {
	return convOr(convHeaderRead(pass).Repair, "-"), ConvBlockField(pass, "repair_introduced_keys")
}

// convRiStands decides for arm R and for a merge of a pass that is there, so that the two cannot disagree. Keys are
// compared in order, however they are spaced. A pass that declares fewer blocks on more, and a count is believed
// only beside as many keys: blocking reads the count.
func convRiStands(digits, keys string, got mergeAdvRepairOut) convRiKind {
	said := base.FieldsAwk(keys)
	if convRiIs(digits, said, got) {
		return convRiAgrees
	}
	at := 0
	for _, k := range got.Keys {
		if at < len(said) && said[at] == k {
			at++
		}
	}
	if at == len(said) && digits == strconv.Itoa(len(said)) {
		return convRiFewer
	}
	if got.Old != nil && convRiIs(digits, said, *got.Old) {
		return convRiOld
	}
	return convRiDiffers
}

// convRiEdited is convRiStands for a pass whose bytes are not the ones the write ledger records. read is the count the
// gate takes off: that of the merged bytes where history holds them, else 0. Where there is one it is the count that is
// judged, so the gate cannot take off another number than the one that was held against the derivation. No other answer
// than the derivation's own stands there, and so no note.
func convRiEdited(digits, keys, read string, got mergeAdvRepairOut) convRiKind {
	if read != "0" {
		digits = read
	}
	if convRiStands(digits, keys, got) == convRiAgrees {
		return convRiAgrees
	}
	return convRiDiffers
}

// convRiIs: the count and the keys are the derivation's own.
func convRiIs(digits string, said []string, got mergeAdvRepairOut) bool {
	return digits == strconv.Itoa(got.Introduced) && strings.Join(said, " ") == strings.Join(got.Keys, " ")
}

// convRiNote is what is said of a pass whose declared count stands though the derivation gives another. read is the
// count the pass is judged by, which is not the declared one where the write ledger does not bear it out.
func convRiNote(kind convRiKind, name, digits, keys, read string, got mergeAdvRepairOut) string {
	count := "The pass is read with " + read + ", as the note on its attestation says"
	if kind == convRiOld {
		if read == digits {
			count = "The declared count stands"
		}
		since := fmt.Sprintf("such a story was held to the ceiling of %d%%: %s", got.CeilingPct, got.Held)
		if got.Unknown {
			since = "a pass was given no discount where no story of it is known to be that file"
		}
		return fmt.Sprintf("NOTE (R): %s. They differ because the pass before it names one file by a bare sha, and %s was merged before %s. %s. Nothing has to be done to the pass file, and it must not be edited. Another full pass may still be run.",
			convRiSaid(name, digits, keys, got), name, since, count)
	}
	if read == digits {
		count = "The lower count stands for blocking"
	}
	return "NOTE (R): " + convRiSaid(name, digits, keys, got) + ". " + count + ", and these keys close only by a repair: " + strings.Join(got.Keys, " ")
}

// convRiFinding is the finding on a pass whose values cannot stand. read is as for convRiNote. An
// edited pass has the merge's bytes to go back to; where those fail too, and for a pass that holds them, the pass is merged again.
func convRiFinding(name, digits, keys, read string, edited bool, got mergeAdvRepairOut) string {
	as, back := "", "move"
	if edited {
		back = "put back the bytes the merge wrote, from a commit that holds them, if there is one; if arm R still fails, move"
	}
	if read != digits {
		as = ". It was edited since it was merged and is read with " + read + ", as the note on its attestation says"
	}
	return fmt.Sprintf("%s%s. Fix: %s the file aside and merge the pass again from its shards with `%s`, while the reviewed files still hold the bytes it names.",
		convRiSaid(name, digits, keys, got), as, back, base.Command(MergeAdversarialVerb, "<the arguments of this round's merge>"))
}

func convRiSaid(name, digits, keys string, got mergeAdvRepairOut) string {
	return fmt.Sprintf("%s declares findings_major_repair_introduced=%s with keys {%s}, but its own bytes and the snapshots derive %d with keys {%s} (`%s`)",
		name, digits, strings.Join(base.FieldsAwk(keys), " "), got.Introduced, strings.Join(got.Keys, " "), base.Command(MergeRepairIntroducedVerb, base.ShellWord(name)))
}
