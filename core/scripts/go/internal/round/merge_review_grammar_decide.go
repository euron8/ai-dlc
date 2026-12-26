package round

// MergeReviewGrammarText is the grammar of a review shard, for the reviewer who writes one: what its lines are,
// what backs its verdict, which story a QA review is bound to and how a finding names its files.
const MergeReviewGrammarText = "" +
	"VERDICT BACKING. A shard's verdict must be backed by its OWN findings, read off the merge's own\n" +
	"  --gate (never inferred from the path). It is a per-shard rule, the same one\n" +
	"  whether the merge, the shard check or the mark (which runs the shard check over the count it is about to write) applies it:\n" +
	"    THE SEVERITY BOUNDARY (qa). The judging rule is lifted from the CURRENT qa.md, but WHETHER a\n" +
	"      shard is held to it is read off a record the shard did not write: qa.md as installed at the\n" +
	"      manifest's frozen sha, read in the manifest's worktree with replace refs off, at\n" +
	"      `.claude/team-roles/qa.md`, then at `core/team-roles/qa.md`, and run through the same\n" +
	"      container lift. No container there: the shard is held to COUNT-ONLY, stdout carries\n" +
	"          LEGACY: <shard> held to the count-only QA rule only because the frozen sha <sha>'s <path> declares no severity containers\n" +
	"      and the merge goes on (exit 0 when nothing else refuses). Any container there, or that qa.md\n" +
	"      UNREADABLE (no commit, or the file in neither layout): the severity rule applies -- an\n" +
	"      unreadable record never acquits, as the key= rule's unreadable engine never does. The merge\n" +
	"      and the shard check (and so the mark) re-derive the manifest and apply it; the serial check reads\n" +
	"      no manifest and applies no severity rule.\n" +
	"    SEVERITY MODE (code-review always; qa when qa.md's template declares the three containers)\n" +
	"      NEEDS_REWORK, and under code-review BLOCKED, needs at least one `#### ` finding under the\n" +
	"      Critical or Important container; APPROVED or PASS carries NO finding under Critical\n" +
	"      (Important under it is allowed). A `#### ` under `## Findings` with no `### ` container\n" +
	"      above it in that section is REFUSED, under both gates, as unclassed.\n" +
	"    COUNT-ONLY MODE (qa, when qa.md's template declares NO container: the qa.md a project has\n" +
	"      installed until the reconcile merge delivers the template)\n" +
	"      NEEDS_REWORK needs at least one `#### ` finding under `## Findings`, in any container or\n" +
	"      none; PASS has no condition. stdout carries, once, before any other line,\n" +
	"          LEGACY: <qa.md path> declares no severity containers; QA verdict backing is count-only\n" +
	"  The container names are LIFTED, by ONE function for both gates, from the role file's `## Findings`\n" +
	"  template after its first `## Verdict` -- the first word of each `### ` heading, matched\n" +
	"  case-insensitively by prefix -- never retyped. code-reviewer.md must declare exactly three; qa.md\n" +
	"  exactly three or none; any other count is REFUSED. A NEEDS_REWORK/BLOCKED refusal names both\n" +
	"  exits, owner first: set the gate's best verdict and let the owning shard carry the finding,\n" +
	"  otherwise file the finding here with a parts set this shard may own; in severity mode it also\n" +
	"  names the one-edit remedy, moving a finding the shard already carries under Critical or Important.\n" +
	"  An APPROVED/PASS-with-Critical refusal names both: downgrade the finding with evidence, or set\n" +
	"  NEEDS_REWORK. Each takes `[owner: <key>]`, the shard's own.\n" +
	"\n" +
	"STORY-BIND. This holds the story file named with a QA review.\n" +
	"  It must be the story file sprint-status lists at the frozen sha, and its basename must\n" +
	"  carry the review's index (`story-<idx>.md`, or `story-<idx>-<slug>.md` whose slug does not open\n" +
	"  with a digit, so index `1` never names `story-1-2-y.md`) OR the view's row naming it at the frozen\n" +
	"  sha must be keyed under that index (THE ROW STEM RULE: the key with the REVIEW's sprint\n" +
	"  stripped from the slot after `story-` only, is `story-<idx>`, so\n" +
	"  `6-qa-validation.md` binds `story-1-6-<slug>.md` under row `story-<N>-6`, and `story-3-3` in sprint 3\n" +
	"  names index 3), else STORY-BIND REFUSES. The one-story and history checks below count an entry under\n" +
	"  the index by the same two rules; and on the no-run exemption claim, when the story binds by\n" +
	"  the row alone, the history check holds the story's pairs to the index from the base to frozen (every row a\n" +
	"  version of the view in that window pairs with the story's basename must be keyed under the index), so a\n" +
	"  range that re-keys the view cannot bind another story's file, and read its waiver, under this index,\n" +
	"  while a re-key the lead made in planning, before the base, binds. THE DECLARED-ROW RULE is the fallback\n" +
	"  when both fail, for a story file named `story-<idx>-<slug>.md` whose slug opens with a digit (review 4-1, story\n" +
	"  `story-4-1-903b-<slug>.md`, row `story-<N>-10`): it binds when (F2) the one row naming it at the frozen sha\n" +
	"  declares it by `file:` (a key-only row resolving through its key binds nothing), (F3) that row's key names no other\n" +
	"  reading of the name (each leading run of its components after `story-` that is an index, `4`, `4-1-903b`, by\n" +
	"  THE ROW STEM RULE), so `story-2-1` never binds `story-2-1-y.md` to index 2, (F4) the key's slot after `story-` is the review's\n" +
	"  sprint, and (F5) no other entry of the view at <base> or <frozen> names a file `story-<idx>.md` or `story-<idx>-*.md`\n" +
	"  of ANY slug, or is keyed under the index; no base, no fallback. Each failure refuses with the index refusal's\n" +
	"  text, then the row and the condition that failed. The review's\n" +
	"  <idx> is `-`-joined components, each digits with at most one trailing lower-case letter (`1-1`,\n" +
	"  `2-3a`), so a review named for a slug (`1-1-z-qa-validation.md`) carries no index; or a letter-led index (`B1`,\n" +
	"  `B-1`, `DASH`), any text with no `/`, `.` or whitespace, bound the same way: the index is compared with the story file's\n" +
	"  basename and the view's entries LITERALLY (no pattern is built from it), so an index the view lists under no story\n" +
	"  is REFUSED by the row and basename checks. Empty and a leading `-` carry no index. And the story file must\n" +
	"  be the ONLY story under that index: every entry of the implementation view at <base> and at\n" +
	"  <frozen> (the story listing) whose declared `file:` or resolved file passes the\n" +
	"  same index rule is REFUSED unless it IS the story file, WHATEVER its status; and a view that gives no\n" +
	"  answer at either ref (absent, no `sprint:`, a `stories:` block that is not ok) is REFUSED, never\n" +
	"  read as \"nothing listed\". A range that adds a fresh story under the index, and lists it under\n" +
	"  another key or by repointing the row's `file:`, still has the real story named at <base>; a base\n" +
	"  one record-only commit made by deleting the view, stripping the row's status, naming the story\n" +
	"  twice or renaming its file (the row keeps its `file:`) is refused the same way. And every `file:`\n" +
	"  value that a commit of the implementation view added or removed between the commit that created\n" +
	"  the story file's directory and <frozen> (the view history, which owns the view's path and\n" +
	"  grammar) refuses when it is under the index, in this sprint and not the story file, so a base whose row\n" +
	"  was deleted or repointed off the index still has the real story named in the view's history; a\n" +
	"  history that cannot be read is REFUSED, and a key-only row (no `file:`) is not seen. When the story bound by THE\n" +
	"  DECLARED-ROW RULE, the history reads under it too: a version of the view from the base to frozen pairing the story's\n" +
	"  basename with a key passes when that key meets F3 and F4, and a `file:` value of another basename under the index\n" +
	"  by any slug (`story-<idx>-*.md`, a digit-led slug included) refuses. The one-story check is unchanged by the rule,\n" +
	"  whose F5 already reads both ends. THE SPRINT is the review's own:\n" +
	"  <N> of its lead-assigned slot `docs" + "/reviews/s<N>/` (qa.md; in the merge, the shard directory's\n" +
	"  `docs" + "/reviews/s<N>/shards/` parent), and a claimed exemption on a review path carrying no `s<N>` is REFUSED. The\n" +
	"  view's `sprint:` must read <N> at <base> and at <frozen>, and the story file must sit in the stories directory of sprint <N>, so a seat\n" +
	"  that rolls the view to another sprint cannot move the directory the walk starts from. That walk starts at\n" +
	"  that directory's creation, chosen by ancestry and refused when ambiguous, and refuses a shallow repository; at\n" +
	"  that creation commit only, a `file:` value its parent's view (an earlier sprint) resolves into that sprint's own\n" +
	"  stories directory (the story-file rule) is the earlier sprint's story retired by the roll and is\n" +
	"  not named. Replace objects and grafts are ignored by every git call that reads it; the view's readers are asked\n" +
	"  with the seat's AI_DLC_SPRINT_STATUS_SCHEMA and AI_DLC_PROJECT_ROOT unset (so it reads the schema its own install\n" +
	"  ships), the merge unsets git's GIT_DIR and GIT_WORK_TREE family at entry, and the serial check reads <N> from the\n" +
	"  review's logical directory, so a relative review path names its slot. A slot is named exactly `s<N>`, `s` then\n" +
	"  digits and nothing else (`s2x`, `s2.Ab12` carry no sprint).\n" +
	"\n" +
	"STORY-BIND ON THE RUN BRANCH. The index rule and the view-row rule above also hold a `Canonical run:` that IS a\n" +
	"  run, whenever a story file and a frozen sha are given (the merge always has its manifest's sha), so a run claim never\n" +
	"  carries another story's story file. THE DECLARED-ROW RULE holds there too, F5 included, and refuses a run claim given\n" +
	"  no base. The one-story, history and record-only rules stay the exemption's own.\n" +
	"\n" +
	"SHARD GRAMMAR (the role file's \"As a shard\" clause cites this; it does not restate it).\n" +
	"  Outside ``` / ~~~ fences, at column 0, each shard carries EXACTLY ONE of each:\n" +
	"      reviewed-sha: <full frozen sha>        must equal the manifest's sha (40 or 64 hex\n" +
	"                                             characters -- never a go-signal's short sha)\n" +
	"      shard-verdict: APPROVED | NEEDS_REWORK | BLOCKED     (--gate code-review)\n" +
	"      shard-verdict: PASS | NEEDS_REWORK                   (--gate qa)\n" +
	"  A shard carries NO line Check 1's grep matches. Shapes that DO match, and so must not appear\n" +
	"  in a shard outside a fence: any heading whose text is or ends in `Verdict` or `Decision`\n" +
	"  (`## Verdict`, `### QA Decision`), a label `Verdict:` or `<Word> verdict: ...` (`QA verdict:\n" +
	"  PASS`), and the same in bold (`**Verdict:** PASS`). A pipe-led table row does not match, so\n" +
	"  QA's per-AC results are a table (`| AC | Result | Expected | Got |`, qa.md's shape; a column\n" +
	"  headed `Verdict` is read the same way as `Result`), one row per AC. The merge does not\n" +
	"  police that per shard; it counts Check 1's matches over the ASSEMBLED file and refuses\n" +
	"  unless there is exactly one, which is the property that matters.\n" +
	"  --gate qa ONLY, counted outside fences, case-insensitively, on a `## ` or `### ` heading\n" +
	"  whose text BEGINS with the section name, whatever follows it -- `## Acceptance Criteria:`,\n" +
	"  `##  acceptance criteria`, `### Deferred ACs` and `## Deferred / operator-owned` all count.\n" +
	"  A `#### ` heading never counts: that level is a FINDING, and a finding titled\n" +
	"  `#### Acceptance criteria ...` is a finding, not a second per-AC section:\n" +
	"      the FIRST cross shard carries EXACTLY ONE `## Acceptance Criteria` (the story's per-AC\n" +
	"      table) and AT MOST ONE `## Deferred ACs` (every deferred-AC discharge predicate); a part\n" +
	"      shard and every other cross shard carry NEITHER. The closing writer reads both from the\n" +
	"      merged file, so a second copy, or one in another shard, is a second answer to one question.\n" +
	"  A FINDING is a `#### ` heading inside the shard's `## Findings` section (to the next `## `),\n" +
	"  under the template's `### Critical / Important / Suggestions` containers. Each finding\n" +
	"  carries EXACTLY ONE line\n" +
	"      parts: <ordinal>[, <ordinal>...]\n" +
	"  before the next heading. A part shard cites ONLY its own ordinal; a cross shard cites two\n" +
	"  or more DISTINCT ordinals (each such set has one owner, the shard the cross-owner rule names, and a second\n" +
	"  finding citing the identical set is REFUSED). Ordinals compare numerically\n" +
	"  (`1` and `01` are one ordinal).\n" +
	"  Every shard carries a `## Findings` section, even an empty one; a shard without one is\n" +
	"  REFUSED. A `parts:` line anywhere else -- under another `## ` section, before the first\n" +
	"  `#### `, indented, or behind a list bullet (`- parts: 3`) -- is REFUSED, never skipped: a\n" +
	"  finding written as a bullet or under `## Critical Issues` would otherwise merge uncited.\n" +
	"  HAND-OVERS, BOTH GATES (a code-review part shard replays its part's mutation-REDs exactly as\n" +
	"  a QA part shard does, so the grammar, the declared count and the join are one). A part shard\n" +
	"  whose mutation-RED replay for an AC cannot reach a GREEN baseline hands that AC to the FIRST\n" +
	"  cross shard (the execution owner: the replay runs in the frozen worktree) with a finding\n" +
	"  (under `### Important`, never `### Deferred...`) carrying its one `parts: <own ordinal>` line\n" +
	"  and EXACTLY ONE column-0 line\n" +
	"      handover: <AC-id>\n" +
	"  The first cross shard runs each handed-over replay and records it inside a `#### ` finding as\n" +
	"  one column-0 line per replay\n" +
	"      handover-run: <ordinal> <AC-id> RED | GREEN-SURVIVED | NO-BASELINE\n" +
	"  A cross finding carrying `handover-run:` lines cites exactly the ordinals those lines name,\n" +
	"  one or more, and is exempt from the owner rule; every other cross finding still cites two or\n" +
	"  more. <AC-id> is one token of\n" +
	"  letters, digits, `.`, `_`, `-` that BEGINS with a letter or digit. Both lines count only\n" +
	"  outside fences. REFUSED: a `handover:` line in any cross shard; a `handover-run:` line in a\n" +
	"  part shard or in any cross shard but the first; either line outside a `#### ` finding,\n" +
	"  indented, bulleted or in another case; a\n" +
	"  MALFORMED hand-over line anywhere -- the label decorated (`**handover:**`, `*handover*:`),\n" +
	"  quoted (`` `handover: AC7` ``, `> handover: AC7`), hyphenated (`hand-over:`) or, at column 0,\n" +
	"  missing its colon (`handover AC7`, `handover - AC7`); a `handover:` line naming more than one\n" +
	"  AC, or none; two `handover:` lines in one finding; the\n" +
	"  same hand-over twice; and any hand-over (keyed `<ordinal> <AC-id>`) not matched by exactly\n" +
	"  one `handover-run:`, or a `handover-run:` matching no hand-over.\n" +
	"  THE DECLARED COUNT. Every PART shard carries, beside `reviewed-sha:` and `shard-verdict:`,\n" +
	"  EXACTLY ONE column-0 line outside fences\n" +
	"      handovers: <n>\n" +
	"  with <n> a non-negative decimal integer (`0` when it handed nothing over) equal to the number\n" +
	"  of `handover:` lines the merge PARSED in that shard. REFUSED: a part shard with no such line or\n" +
	"  two, a non-integer <n>, an <n> that differs from the parsed count, and any `handovers:` line in\n" +
	"  any cross shard. This is the fail-closed half: a hand-over spelled any way the parser does not\n" +
	"  read is not counted, so it disagrees with its writer's declaration whatever the spelling. The\n" +
	"  malformed-line refusals above stay, for the precise message on the common forms; the no-colon\n" +
	"  form there takes any run of non-alphanumerics as its separator (` - `, an em or en dash, `=`,\n" +
	"  `->`), ends at the AC-id's token boundary rather than the end of the line, and both it and the\n" +
	"  decorated form allow a numbered-list prefix (`1. `). A hand-over is not a verdict\n" +
	"  of its own, but its replay is a HARD GATE: a `handover-run:` result of GREEN-SURVIVED (the\n" +
	"  mutation did not turn the test RED) or NO-BASELINE (the cross shard could not reach GREEN\n" +
	"  either) raises the merged verdict to NEEDS_REWORK whatever the shard verdicts say, and never\n" +
	"  lowers one: under --gate code-review a BLOCKED shard keeps the merge BLOCKED.\n" +
	"  EXACTLY ONCE. Each hand-over is keyed `<ordinal> <AC-id>` and joined in both directions: a\n" +
	"  hand-over no replay names, a replay no hand-over names, the same hand-over handed over twice and\n" +
	"  the same replay recorded twice are each REFUSED, so every handed-over replay is accounted for\n" +
	"  exactly once, counted, across the part shards and the execution owner.\n" +
	"  THE ADVISOR LINE, BOTH GATES. Every shard, part and cross, carries outside fences EXACTLY ONE\n" +
	"  column-0 line\n" +
	"      advisor: called | unavailable\n" +
	"  `called` when an advisor call returned a result; `unavailable` when the tool was absent, or every\n" +
	"  call errored or was rate-limited (remediator.md's meanings). It is checked PER SHARD, never on the\n" +
	"  merged file, which carries one per delivered shard. Under the serial check the review file carries one.\n" +
	"  REFUSED in every era: two such lines; a value outside the two (trailing blanks and CR tolerated, as\n" +
	"  the remediator join tolerates them); and the label indented, bulleted (the remediator's own\n" +
	"  `- advisor: called` is the near-miss), decorated (`**advisor:**`) or numbered. The label is matched\n" +
	"  in lower case only, so a prose `Advisor: ...` sentence is neither the line nor a malformed one.\n" +
	"  THE ERA. A shard with NO such line is refused only when the gate's role file (qa.md under --gate qa,\n" +
	"  code-reviewer.md under --gate code-review) carries the sentinel \"column-0 `advisor:`\" as the shards were\n" +
	"  briefed on it: read with `git show` at the manifest's frozen sha, consumer layout first, the way\n" +
	"  the SEVERITY BOUNDARY reads qa.md. A role file tracked at the sha without the sentinel prints\n" +
	"  one `LEGACY: advisor: line not checked: <path> prescribes no column-0 `advisor:` label` line and\n" +
	"  accepts the absence; a file unreadable at the sha holds it. A role file UNTRACKED at the sha falls\n" +
	"  back to the on-disk installed copy in the manifest's worktree, as for the canonical-run lines: without\n" +
	"  the sentinel, LEGACY; with it, the absence is REFUSED naming the fallback (`untracked at <sha>, read\n" +
	"  on disk`) and its remedy, commit `.claude/team-roles/`, because the on-disk copy may postdate the\n" +
	"  shards. The serial check keys on the INSTALLED role file, as its canonical-run branch does.\n" +
	"  THE CLASS LINE, BOTH GATES. A `#### ` finding under a Critical or Important container in\n" +
	"  `## Findings` carries at most one column-0 line outside fences\n" +
	"      Class: <one member of the set the gate's role file's template declares>\n" +
	"  The set is LIFTED from the gate's installed role file (code-reviewer.md under --gate\n" +
	"  code-review, qa.md under --gate qa) by one lift for both gates,\n" +
	"  never retyped; qa.md's set equals code-reviewer.md's.\n" +
	"  REFUSED: a present value outside that set, and two `Class:` lines in one\n" +
	"  finding. A finding with NO `Class:` line is ACCEPTED: old-engine findings carry none, and an\n" +
	"  unclassed finding is fail-closed downstream (the review routing sends the next\n" +
	"  pass to a full re-review or re-validation), so an omission costs a pass and never a miss. An\n" +
	"  installed role file declaring no `Class:` template line (a project between the engine pull\n" +
	"  and the reconcile merge, at either gate) declares no set, and no `Class:` line is checked.\n" +
	"  Checked per shard by the merge and the shard check, and on the one file by the serial check.\n" +
	"  THE FILES LINE, BOTH GATES, read by the same pass as THE CLASS LINE (so a role file declaring no\n" +
	"  Class set checks neither). A CODE or TEST finding carries at most one column-0 line outside fences\n" +
	"      Files: <repo-relative path>[, <repo-relative path>...]\n" +
	"  REFUSED: a `Files:` line on a finding whose Class is not CODE or TEST (none included); two in one\n" +
	"  finding; an empty list; an entry carrying a backtick, `:`, `,` or a blank, a leading `/` or `./`,\n" +
	"  or a `..` component; and, under the merge and the shard check, an entry that is neither tracked at\n" +
	"  the manifest's frozen sha nor a path <base>..<sha> changes (a deleted file is allowed). Matched\n" +
	"  whole, never by basename, and never read off HEAD. The serial check has no frozen sha and runs the\n" +
	"  syntactic refusals only; a path naming no file there moves that file between the narrowed set and\n" +
	"  its residue, both of which are reviewed. A CODE or TEST finding with NO `Files:` line is ACCEPTED:\n" +
	"  the narrowing answers FULL on it, so an omission costs a narrowing, never a miss.\n" +
	"  THE NARROWED MANIFEST. A manifest carrying a `narrow-from` line (a tab, then a repo-relative path) is re-derived with\n" +
	"  that path, resolved under the shard directory's work tree. A narrowed manifest\n" +
	"  whose narrow-from line is dropped is re-derived flagless, and is REFUSED by the map comparison whenever that\n" +
	"  map differs from its own part lines; when the residue is empty the two partitions are identical\n" +
	"  and the merge accepts it.\n"
