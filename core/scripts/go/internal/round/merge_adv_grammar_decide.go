package round

// MergeFindingGrammarText is what a finding is and how it is keyed, for whoever writes a findings file.
const MergeFindingGrammarText = "" +
	"FINDING GRAMMAR (the partition the merge checks)\n" +
	"  A finding is a `### ` heading carrying a severity word inside the shard `## Findings` section (up to the next\n" +
	"  `## ` heading); lines inside ``` or ~~~ fences are not headings. A fence opens on a run of 3+ backticks whose\n" +
	"  info string carries no backtick, or 3+ tildes, and closes only on a bare run of its own character. Its severity\n" +
	"  is the FIRST of CRITICAL / MAJOR / MINOR / NIT in the heading. Each finding carries EXACTLY ONE line\n" +
	"      stories: <ordinal>[, <ordinal>...]          e.g. `stories: 03` or `stories: 01, 04`\n" +
	"  outside a fence, citing ordinals from the ordinal map (`" + MergeMapVerb + "`). A per-ordinal shard may cite ONLY its own\n" +
	"  ordinal; a cross shard only findings citing two or more DISTINCT ordinals. Every cited ordinal must be\n" +
	"  within 1..K.\n" +
	"  A CRITICAL or MAJOR finding also carries one or more `quote:` lines; one with none is never refused, it is\n" +
	"  unjoinable and blocks.\n" +
	"  Per shard, the CRITICAL-heading count must equal `findings_critical` and the MAJOR-heading\n" +
	"  count `findings_major` -- otherwise the partition is checked over findings that are not\n" +
	"  the ones the counts describe.\n" +
	"  The severity word is UPPERCASE and is read with its letter case, so `### F-1 (major)` carries no\n" +
	"  severity.\n" +
	"  `### ` UNDER `## Findings` IS RESERVED FOR A FINDING. A `### ` heading there opens a finding\n" +
	"  ONLY if it carries one of CRITICAL / MAJOR / MINOR / NIT; on the\n" +
	"  convergence axis a CRITICAL or MAJOR one must also carry a FINDING ID (THE FINDING ID, below), so\n" +
	"  `### F-1 (MAJOR)` counts 1 and `### MAJOR: x` is REFUSED. Any other unfenced\n" +
	"  `### ` heading there -- `### Probes run (no finding)`, `### F-7 — INFO`, `### F-1 (major)` -- is\n" +
	"  REFUSED, never skipped and never counted, with a message naming the reserved form and the fix:\n" +
	"  move it under its own `## ` section, or demote it to `#### `. Fenced lines stay ignored. The\n" +
	"  refusal runs AFTER the CRITICAL/MAJOR count check, so a severity-less heading whose declared\n" +
	"  counts disagree is still refused on the count, and BEFORE the seat-complete count.\n" +
	"  `INFO` is not a severity: an INFO note is a non-finding the shard moves out of `## Findings` or\n" +
	"  demotes, and the remedy text says so.\n" +
	"  A finding is NEVER a `## ` heading. An unfenced `## ` heading outside the provenance block whose\n" +
	"  first token is a finding id (`F-1`, `M1`: capital letters, an optional `-`, digits) is REFUSED\n" +
	"  wherever it sits -- under `## Findings`, after it, or in a shard with no `## Findings` section at\n" +
	"  all. It would end the section there and merge the shard as zero findings.\n" +
	"\n" +
	"THE FINDING ID (convergence axis only; the elicitation axis is unchanged)\n" +
	"  A finding's id is what the ID RULE derives from its heading: the leading `#` run, the marks * ` _ [ ] and a\n" +
	"  leading word `Finding` are dropped, and the id is the first run of letters, digits, `.` and `-` that opens\n" +
	"  what is left, less any `.` and `-` at its end; a run that carries no digit is no id. J3, the convergence\n" +
	"  rule, closes a MAJOR only by a remediator `source: <shard>#<id>`\n" +
	"  token keyed on that id, counting keys DISTINCT. So four shapes are REFUSED, at the\n" +
	"  phase of the reservation above (the merge, its dry run and the header check alike):\n" +
	"    - a CRITICAL or MAJOR heading the rule derives no id from (`### MAJOR — wiring check`): no token\n" +
	"      can ever close it. The remedy names the keyed form `### F-<n> — MAJOR — <title>`. CRITICAL is\n" +
	"      held too, though no arm keys CRITICALs today: its repair is a `source:` token like any other.\n" +
	"      MINOR / NIT headings stay keyless-allowed (no arm keys them).\n" +
	"    - two headings of ANY severity in one shard deriving the SAME id (`### **F-1** — MAJOR` and\n" +
	"      `### F-1. — MINOR` both derive `F-1`): one token cannot close both, and a MINOR's token would\n" +
	"      close the MAJOR. The same id in two DIFFERENT shards is fine -- the key carries the shard file.\n" +
	"    - a fence still open at end of file: J3 reads the merged shards as one text, so it hides every\n" +
	"      later shard's findings from J3 while the merge, parsing each shard alone, counts them.\n" +
	"    - an unfenced `## Shard: ` line of the shard's own, outside its provenance block, that J3 maps to a shard file\n" +
	"      other than this shard's (`## Shard: story 3` in 1.md -> 3.md; `## Shard: notes` -> `?`). The merged pass\n" +
	"      carries the line verbatim and J3 re-points every later finding at it, so `3.md#F-1` is the key and\n" +
	"      `source: 1.md#F-1` never closes it. EVERY heading is checked, not only the\n" +
	"      first: a matching `## Shard: story 1` followed by `## Shard: notes` still re-points what follows. The\n" +
	"      shard's own file is its basename (`.draft` dropped) with the ordinal read as a number, as the merge keys\n" +
	"      it, so `## Shard: part 04` in 4.md or 04.md matches. A heading that maps to its own file is\n" +
	"      accepted: it keys exactly as the heading the merge writes above it.\n"
