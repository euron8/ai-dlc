package checks

import (
	"fmt"

	"ai-dlc/internal/base"
	"ai-dlc/internal/record"
)

// CloseLayerDebt reports the obligations the layer adjudications left open, and the rows whose prose reads
// like an obligation nobody declared. It is a report: what it finds is printed and never changes the exit. A
// register that cannot be read is exit 2, so that it never looks like a register with no open debt.
func CloseLayerDebt(w base.World, args []string) base.Result {
	shown, asJSON, ok := closeDebtArgs(args, "--register")
	if !ok {
		return base.Usage(w, CloseLayerDebtVerb)
	}
	if shown == "" {
		shown = record.CloseRegisterPath(w)
	}
	rows, err := record.CloseRegisterRead(w, closeAbs(w, shown))
	if err != nil {
		return base.Refuse(w, "%s: EXAMINED NOTHING: the register %s cannot be read: %v. This is not zero open debts.", CloseLayerDebtVerb, base.ShownName(shown), err)
	}
	rep := closeDebtCompute(rows, w.Now().Unix())
	if asJSON {
		fmt.Fprint(w.Stdout, closeDebtJSON(rep, " "))
	} else {
		fmt.Fprint(w.Stdout, closeDebtText(rep, base.ShownName(shown)))
	}
	return base.Result{}
}
