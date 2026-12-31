# Gate-adjudicator appendix: the implementation gate

**At an `implementation` gate you are the only seat** — your brief carries `shard: 1/1 implementation`
and you derive your slice with
`scripts/ai-dlc/go/ai-dlc check adjudication expected implementation --shard 1/1 --nonce <gate_nonce>`. The checks decided by a script
arm or a rule table never appear on that list; of Check 2 you judge the hard-block half alone, since its
vocabulary half is Check 2c and its suppression-lifetime half is Check 2t; both are already decided.

At a gate opened with `gate arms --repaired`, Check 2t is answered at `gate close`, after your verdict.

Do not judge the suppression lifetimes there either; judge the hard-block half as at any other gate.
