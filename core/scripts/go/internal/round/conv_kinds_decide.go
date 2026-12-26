package round

import "fmt"

// convKindsIn is what the kinds a record could use for the last pass are decided from.
type convKindsIn struct {
	Last       string // the last pass's file name
	Met        bool   // the last pass closes the series
	AnyMet     bool   // some pass closes it
	OtherBytes bool   // a pass before the last reviewed bytes other than the ones on disk
	Releases   int    // the releases the series would have with one more record for the last pass
	Ceiling    string
}

// convKindRow is one kind's answer. Arm is "" when a record of that kind could resolve the last pass.
type convKindRow struct{ Kind, Arm, Why string }

func convKindsDecide(in convKindsIn) []convKindRow {
	var out []convKindRow
	for _, k := range convKinds {
		row := convKindRow{Kind: k}
		switch k {
		case "REVERT_REPAIR":
			if !in.OtherBytes {
				row.Arm, row.Why = "F", "no pass before "+in.Last+" notarized bytes other than the ones on disk"
			}
		case "CHANGE_APPROACH", "RESTART_CYCLE":
			if convNumGreater(in.Releases, in.Ceiling) && !in.Met {
				row.Arm, row.Why = "I", fmt.Sprintf("it would be release %d of this series, over the ceiling of %s", in.Releases, in.Ceiling)
			}
		case "REOPEN_AFTER_MET":
			if !in.AnyMet {
				row.Arm, row.Why = "J", "no pass of this series stamps "+convVerdictMet
			}
		}
		out = append(out, row)
	}
	return out
}

// convOtherBytes says whether a pass before the last reviewed bytes other than the artifact's, whichever of the
// readings of the artifact is taken.
func convOtherBytes(passes []convPass, readings []string) bool {
	for _, now := range readings {
		other := false
		for _, p := range passes[:len(passes)-1] {
			other = other || (p.Sha != "" && p.Sha != now)
		}
		if !other {
			return false
		}
	}
	return true
}
