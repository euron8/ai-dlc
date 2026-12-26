package checks

// closeEscAnswer is what the escalation rule answers about one sha: whether an authorized escalation (or a
// timed decision releasing AUDIT-PAST) names it, the first accepting header, the refusal lines, and the
// rule's own exit (0 answered yes, 1 answered no, 2 could not be answered).
type closeEscAnswer = EscAnswer

// closeEscAuditPast is the one call this unit makes into the escalation rule. A test of the audit's own
// decisions sets it to a stand-in.
var closeEscAuditPast = EscAuditPast
