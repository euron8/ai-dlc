package update

import "ai-dlc/internal/base"

// The rows of unit U6: the three scripts that worked on the ledger of candidate fixes.
func init() {
	const dir, prog = "core/skills/ai-dlc-update/reconcile/", "ai-dlc-update "
	reverify, rotate, drain := dir+"ledger-reverify"+".sh", dir+"ledger-rotate"+".sh", dir+"push-drain"+".sh"
	for _, r := range []base.Replacement{
		{Old: reverify, Verb: prog + LedgerReverifyVerb},
		{Old: reverify, Form: "--receipt-tokens", Note: "not built: nothing reads it"},
		{Old: rotate, Verb: prog + LedgerRotateVerb},
		{Old: rotate, Form: "--apply", Verb: prog + LedgerRotateApplyVerb},
		{Old: drain, Verb: prog + LedgerDrainVerb},
		{Old: drain, Form: "--digest", Verb: prog + LedgerDigestVerb},
	} {
		base.AddReplaced(r)
	}
}
