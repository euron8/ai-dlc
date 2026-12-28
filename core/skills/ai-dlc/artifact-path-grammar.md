# Artifact path grammar

**One home for where a pipeline artifact lives and what it is called.** Core prescribes the
grammar; the consumer declares its own areas and kinds in the file named by
`consumer_artifact_paths_file:` in `layer-contract.yaml`.

## Why this exists

**Currency is DECLARED, never searched.** The sprint a session is working is
`_bmad-output/implementation-artifacts/sprint-status.yaml`, key `sprint: N`, resolved by
`scripts/ai-dlc/go/ai-dlc sprint id`. Every place that instead asks the filesystem which artifact is
current is a second answer that can disagree with the first. The chain that works has three
links, and the middle one is where it breaks:

1. declared identity → `N`
2. a **TOTAL** function from `N` to a path
3. **no search**

**Flatness is not the defect. A filename grammar with no reserved slot for the sprint is.**
`docs/retro/` is the control that proves it: 299 files, flat, 288 of them matching `sprint-<N>.md`
exactly, six core programs reading it, and not one of them ever asks which is newest — each
composes the path from a sprint number it was given. Where link 2 is total, flat is fine. Where it
is partial, the reader must search, and search means mtime.

Two live defects were measured on the reference consumer, both of them link 2 being partial:

- **The Stop hook and the acknowledge hook pick the live adversarial series by mtime
  across 135 files spanning 56 sprints in one never-pruned directory.** Both hooks carry the
  confession in their own comments, and both say the same thing about why it cannot be fixed
  where they stand: *"There is no naming-safe scope to add — series names take the sprint as a
  SUFFIX as well as a prefix."* That sentence is the case for this file, written by the release
  that could not fix it.
- **Check 6 of the mandatory-rules check globs `story-${SPRINT_N}-*.md`, and for sprints 298
  and 299 that glob matched ZERO files** — 73 stories in those sprints are spelled
  `story-S<N>-…` with a capital S. The loop body never ran, the failure counter stayed 0, and the
  check printed PASS. Control on the same directory in the same read: `story-297-*` matches 11.
  Two of the last four closed sprints had their Dev Agent Record compliance verified against
  nothing.

**And the inconsistency ORIGINATES IN CORE.** Measured across core's own shipped rule files:
**65 artifact paths prescribed, 41 conforming, 24 carrying a sprint token outside the reserved
slot**, in four positions and five spellings. The consumer's mess is core's grammar faithfully
executed. Fixing a consumer without fixing the prescription re-creates it next sprint.

## The grammar

```
<area>/                          area root = DURABLE, sprint-independent, never moves
  <name>.md                        prd.md, architecture.md, product-brief.md, active-epics.md
  s<N>/                          every artifact PRODUCED BY sprint N
    <kind>[-<subject>][-p<M>].md   architecture-adversarial-p2.md, retro.md
    stories/
      story-<M>-<slug>.md          the sprint comes from the DIRECTORY; <M> is the story index
```

Six rules. The first five are mechanically checkable against a path that already exists; the
sixth governs the INPUT that produces one, and is checkable only as its result:

1. **`s<N>` is the only spelling of a sprint** — lowercase `s`, no zero padding, never `S<N>`,
   never `sprint-<N>`, never a bare number. **`s*` is the same slot quantified over every
   sprint**, and it is the ONLY wildcard the slot accepts. A cross-sprint read (discovery
   reading prior retros, a reviewer naming the retro class) is not a currency question, so it
   is not the search this grammar forbids — what is forbidden is asking the filesystem WHICH
   ONE IS CURRENT. Both spellings are whole components: `s*-retro.md` is a basename carrying a
   sprint token and rule 2 still rejects it.
2. **No basename may carry a sprint token.** The directory is the only sprint slot. That is what
   collapses four positions into one and makes conformance a single rule rather than a union of
   patterns. **The one exemption is a declared id**: a project whose own ids look like a sprint
   (`s3`, `s93-2`, `adr-s162`) lists them in the `not-sprint-ids:` block of the file named by
   `consumer_artifact_paths_file:`, and the readers mask them before testing for a token. A
   component that is entirely a sprint token is never masked.
3. **A file at an area root carries no sprint token and no `s<N>/` parent.** That is what makes it
   durable, and it is the predicate a close-out sweep has never had.
4. **`kind` comes from a declared closed set** — the consumer's, in the file named by
   `consumer_artifact_paths_file:`, the way `pr-classes.md` and `story-fields.md` already work.
   Core cannot know what artifacts this project produces.
5. **`p<M>` is the only pass marker** — no `pass<M>`, no `-pass-<M>`. Ordering stays `order_key()`'s
   job, never mtime's.
6. **A name you hand a sub-skill is a path component.** Where an invoked skill composes its own
   output directory from a session or run name — the `/bmad-*` skills do — that name lands in the
   path, and rules 1 through 3 govern it exactly as they govern a basename you write yourself.
   **So the name carries no sprint token.** Core directs those invocations and owns neither the
   sub-skill's internals nor the directory it builds; the name passed IN is the one part core
   does own, and the only point at which this is decidable before the file exists. Prescribing an
   output path does not reach it — core already prescribes one for several of these skills and the
   sub-skill still built its own directory beside the prescribed file. The pre-push validator
   judges the produced path either way, so a name chosen for comfort blocks a push at a step
   nobody connects to the naming.

## Areas

An area is a durable root that never moves and never carries a sprint token itself.

```
areas:
  _bmad-output/planning-artifacts
  _bmad-output/implementation-artifacts
  _bmad-output/retro-artifacts
  _bmad-output/specs
  _bmad-output/party-mode
  _bmad-output/party-mode-transcripts
  docs/retro
  docs/reviews
  docs/escalations
```

**The scan roots are WIDER than the areas, deliberately.** Rule 2 forbids a sprint token in any
basename core prescribes, including paths that are not sprint artifacts at all — a rotation
archive of a live log is not something sprint N produced, but `gate-log-archive-s<N>.md` is still a
sprint token in a filename and still makes a reader search for it. So I82 extracts under these
roots, which cover the areas above and everything beside them:

```scan-roots
_bmad-output
docs/retro
docs/reviews
docs/escalations
```

Two lists rather than one because they answer different questions — *where does an `s<N>/`
directory live* versus *what does the enforcement read* — and every area is asserted to sit under
a scan root, so widening one cannot silently orphan the other.

**`docs/retro/` is a net loss in isolation and is included anyway.** Its function is already
total, so moving it from `sprint-<N>.md` to `s<N>/retro.md` buys nothing on its own. It is in
because **a convention with a carve-out is two conventions**, and the cost is named here so the
sub-release that pays it knows it is paying a known price rather than fixing a defect.

## What is NOT an artifact path

The grammar governs artifacts a sprint PRODUCES. It does not govern:

- **Live logs and state at `_bmad-output/` root** — `pipeline-snapshot.md`,
  `pipeline-continuation-log.md`, `spawn-ledger.jsonl`, `pipeline-paused.flag`,
  `.context-sensor-state`. These are singletons whose whole point is that there is exactly one,
  and a sprint slot would create a second.
- **Rotation archives of those logs.** Rule 25(c) moves an epoch out of a live log; the epoch is
  not a sprint's product. Their current `-archive-s<N>.md` spelling is nonetheless in the
  migration ledger below, because it is a sprint token in a basename and the rule has no
  exceptions — it becomes `s<N>/<log>-archive.md`.
- **`_bmad-output/pipeline-history/`** — the single snapshot archive,
  `pipeline-snapshot-archive.md`, written only by `scripts/ai-dlc/go/ai-dlc snapshot rotate`.
  It carries no sprint token because it is not per-sprint: see the exception at the end of the
  destination table below, which explains why this one archive does not take an `s<N>/` slot.

## What a syntactic check CANNOT catch, measured

`story-<id>-<slug>.md` and `<story-id>-review.md` both PASS rule 2 as written, because `<id>` is a
placeholder and the sprint is hidden inside it — and `story-<id>-` is the exact form Check 6's
glob broke on. **A check keyed on the sprint TOKEN cannot see a sprint number that a placeholder
conceals**, and for a whole band of releases that was read here as a limit of prescription-time
enforcement altogether: rule 2 still forbids the expanded form, so the class was handed to
`scripts/ai-dlc/go/ai-dlc check artifact-paths` — the consumer-side validator, which reads real filenames rather than
prescriptions.

**THAT HANDOFF WAS TOO WIDE, and the cost of reading it as total is measured.** One prescription
sent the same blocking defect to the reference consumer in two sprints two apart, each time
reaching an operator as one FAIL row among roughly 160 push-time checks, after the files existed —
so each occurrence bought a migration. **The distribution's `ai-dlc-release check enforcement-map` I99
now closes the prescription-side half**, by keying on the placeholder's NAME rather than on a token: a basename
placeholder naming something the pipeline mints per sprint (`sprint`, `N`, `id` as a
hyphen-delimited segment) is reported where it is written.

**The reserved slot excuses a SPRINT placeholder and never an ID one**, and that distinction is
the arm rather than a detail of it. `s<N>/<artifact>-p<M>.md` is exempt: the sprint is in the
directory and the placeholder conceals nothing. `s<N>/<story-id>-review.md` is NOT, because the
pipeline mints ids sprint-first — `s306-1`, `S292-1` — so it expands to a basename carrying the
sprint with the slot correctly placed. `scripts/ai-dlc/go/ai-dlc check artifact-paths` exempts only the component AT
the slot index, and a basename is never at that index, so it BLOCKS the expansion: measured on a
scratch consumer tree, `docs/reviews/s306/1-code-review.md` is conforming and
`docs/reviews/s306/s306-1-code-review.md` is a blocking path. An earlier revision of this
paragraph claimed the whole in-slot case was exempt, which would have sent an author following
this page's own remedy straight to a push-time failure.

**What survives is per-NAME rather than per-class.** A placeholder whose name gives no hint —
`<slug>`, `<artifact>` — can still expand to a filename carrying a sprint, and no expression can
tell that from the prescription. `scripts/ai-dlc/go/ai-dlc check artifact-paths` remains the reader for that residue
and for every already-written file. Stated at this width so a later session does not take the
residue for the whole class and re-defer the half that is now checkable.

**And that validator closes MOST of the gap, not all of it — measured, because the sentence above
reads as though it closes all of it.** `<story-id>-review.md` expands to `S292-ff-s3-…-review.md` and is
caught. `story-<id>-<slug>.md` expands two ways, and only one of them carries a token anything can
see: on the reference consumer **761 of 1024 story files spell the sprint as a bare leading
number** (`story-297-1-slug.md`), which is character-for-character the `story-<M>-<slug>.md` this
grammar itself prescribes. No expression can separate those two **from the name**.

**AND THE NAME WAS NEVER WHERE THE ANSWER WAS.** That corpus was deferred for a whole release on
the strength of the sentence above, which is true and was the wrong question. This grammar places
`stories/` **only under `s<N>/`**, so a `stories/` directory with no `s<N>/` component above it
cannot hold a conforming file *whatever the file is called*: everything in one predates the
grammar, by construction. Both the migration and the pre-push validator read it positionally.
**Position says the file is legacy; it does not say the leading number is the sprint.** In the
pre-s199 era `story-<A>-<B>` opens with the carry-over ITEM or epic number, and an item number
falls inside the same range the tree's sprints use, so "every `A` is in the sprint range" cannot
separate the two readings. The file's own `**Sprint:**` header can: over the reference consumer's
786 `story-<A>-<B>` files at the pre-migration ref, 319 headers agree with `A`, **146 name a
different sprint** (every one lower than `A`; none where `A` is 199 or more), 6 are unreadable and
315 are absent. So the migration reads `A` only where the header is absent or names the same
sprint; a readable header naming another sprint wins, and the move is reported as `header>name`; a
header that is there and does not read as a number is a refusal.

What survives is per-FILE rather than per-directory, and it is what survives BOTH readings the
migration attempts. A story path naming no sprint is not refused on its name alone: the migration
first reads the file's own `**Sprint:** <N>` header — markdown-bold prose, not the schema's
`sprint:` key, which matches none of this population — and then a leading number in the basename.
The header is asked FIRST because the basename is the wider channel and the wrong one to trust:
`bug-124-…` and `bug-125-…` open with a carry-over ITEM number while their own headers declare
sprints 72 and 73. Every recovery is REPORTED with the channel that produced it, because a
recovered sprint is the migration's claim rather than something the path stated.

The header value may carry an `S` prefix — `**Sprint:** S303` is the consumer's own spelling on 46
lines at HEAD — and is canonicalised, so `007` and `7` resolve to the one slot `s7/` rather than
minting two homes for one sprint. **A header that is PRESENT but unreadable is a refusal, never a
fall-back to the basename**: `TBD`, a range like `53-54`, and the template's unfilled
`[sprint ID/name]` all stop there, because for a carry-over story the leading number in the name is
the ITEM, so guessing from it files the story under a sprint that does not own it — worse than
refusing.

`sync-paths-story-no-sprint` is therefore the residue where both channels come back empty, plus a suffixed
sprint like `131b` for which no legal `s<N>/` slot spelling exists. It leaves the class when the
file is renamed **or** when that header is added. **23 on the reference consumer before recovery,
against 951 the migration moves**; scored against the commit that later placed all 23 by hand,
the two channels together recover 18 and refuse 5. That commit is also why the remedy text no
longer says "rename": `git show --numstat -M` scores all 23 of those placements as pure directory
moves, 0 insertions and 0 deletions, so no operator ever renamed one.

## Enforcement

| where | what | status |
|---|---|---|
| core's own prescriptions | the distribution's `ai-dlc-release check enforcement-map` **I82** — every artifact path core prescribes conforms or is in the ledger below | **LIVE** |
| core's readers | readers compose a path from the declared sprint instead of searching | **LIVE** (10c) |
| an authoring agent | `SKILL.md` Rule 25 points here — READ AND FOLLOW (native Read, in consecutive `offset`/`limit` chunks of at most 16 KB covering the whole file, never `ctx_*`) before writing an artifact to a path the rulebook does not already name | **LIVE** (10c) |
| the consumer's tree | `scripts/ai-dlc/go/ai-dlc sync artifact-paths` — dry run by default, `--apply` to move | **LIVE** (10d) |
| the consumer's tree, ongoing | `scripts/ai-dlc/go/ai-dlc check artifact-paths` on the consumer pre-push — real filenames, every push | **LIVE** (10e) |
| all four of the above | `scripts/ai-dlc/go/ai-dlc paths artifact` — the ONE reader of the blocks below, held to one by the distribution's Go test `TestDeclaredPathsHaveOneReader` | **LIVE** (10e) |

### Staying on the grammar: what the pre-push validator blocks, and what it does not

A migration is a one-time event and a convention with only a migration behind it has a half-life.
`scripts/ai-dlc/go/ai-dlc check artifact-paths` is the standing arm, wired into the consumer pre-push:

```
scripts/ai-dlc/go/ai-dlc check artifact-paths            # verdict, as the hook runs it
scripts/ai-dlc/go/ai-dlc check artifact-paths --report   # …plus the census, same verdict
```

**IT BLOCKS ON A PATH THAT NAMES ONE SPRINT OUTSIDE ITS SLOT, not on every non-conforming path, and that scope is measured rather than
chosen for comfort.** On the reference consumer, immediately after the migration ran for real:

```
paths the migration would still MOVE            0     <- what a push blocks on
REFUSED by the migration, still non-conforming  48    45 ambiguous, 3 with no derivable area
under a stories/ directory, DEFERRED          1024    263 of them carry a visible token
```

Blocking on all 1072 would wedge first contact on a tree whose operator had already done
everything core asked, and the stories deferral is CORE's own decision — so a gate demanding it be
cleared demands something no core tool provides. A gate that fires on a tree nobody can clean is a
gate the operator turns off, and then nothing is enforced at all.

**NOTHING IS EXEMPTED BY A LIST.** Every non-blocking class is computed from the path itself:
a name that mentions two sprints, a sprint directory with no area to anchor it, a file under
`stories/`. There is no ledger to fall out of date and nothing that can be added to it by hand,
and an entry leaves its class the moment the obstruction is removed — rename an ambiguous file
badly and the next push blocks on it. All of them are COUNTED every run, and `--report` prints
every one with its reason.

**Every path the check blocks is moved by the migration or named by it with a reason.** The
migration asks the check's own rule about each place it would move a file to, and about each file it
would leave; where the check would still block that path, the file is named as
`sync-paths-still-refused` and the others move. It also moves files the check only names. Two
programs reading one grammar do not fail interestingly on their own; they fail by disagreeing, which
leaves a push blocked on a path its own stated remedy will not move.

**It probes itself every run.** The verdict rides on the areas read at runtime out of
this file, and a classifier that matched nothing would report the same empty blocking set as a
fully-migrated tree. For each declared area, six paths with known answers go
through the same classifier first; a wrong
answer on any of them exits 2 rather than reporting a clean tree.

**An empty subject is NOT a pass.** A consumer with no tracked file under any scan root gets
the printed line `SKIP empty` and exit 0 — failing a greenfield tree would make this grammar unadoptable, and
printing PASS over nothing is the zero-verification pass this repo keeps finding.

### Running the migration

**Dry run first, and read the refusals.** The verb writes nothing without `--apply`.

```
scripts/ai-dlc/go/ai-dlc sync artifact-paths              # plan + refusals, writes nothing
scripts/ai-dlc/go/ai-dlc sync artifact-paths --apply      # staged renames, verified per file
```

**Progress goes to stderr; stdout carries only the report.** On a tree with at least 1000
tracked files under the scan roots, the plan phase prints
`sync artifact-paths: <total> tracked file(s) to read` and then
`sync artifact-paths: read <i> of <total>` every 1000 files. `--apply` prints
`sync artifact-paths: <n> move(s) to apply` and `sync artifact-paths: <i> of <n> done` when it has
at least 1000 moves. Below
1000 nothing is printed, and stdout is the same
with or without progress, so a script that parses the report sees no change.

It moves by staged renames only, never deletes, and never edits a file's content. Each file is
renamed on disk, and each batch of moves is staged by one `git update-index --index-info`, which
copies the source's own index entry (mode and blob) to the destination path and removes the
source entry. That leaves the index exactly as a `git mv` per file would. Each move is
confirmed as *source absent AND destination readable AND sha256 identical to the pre-move
source*, per file — a count of moved files cannot see whether the right bytes arrived, which is
the only failure a migration really has.

A file whose move cannot be made is named as `sync-paths-not-moved` and left as it was; the others
move, and the run ends with exit 1. A move that fails its confirmation, or a batch that cannot be
staged, stops the run with exit 1: that batch's files are put back, one that cannot be is named on
stderr, and the batches before it stay staged. `--apply` requires a clean tree, so before anything
else is changed `git reset --hard` undoes the staged moves; `git checkout -- .` does not, because
they are in the index. After the reset, an untracked copy of a moved file can remain;
`git ls-files --others` lists it.

**Rehearsed on a clone of the reference consumer before shipping**, 5145 tracked files scanned:

```
moves planned / applied / verified      2667  (git reported 2670 renames, 0 content changes,
                                               tracked file count identical either side)
REFUSED                                   48  45 ambiguous, 3 with no derivable area
DEFERRED (stories/, see below)          1001
re-run after applying                exit 1  <- nothing left to move; the 48 refused are named again.
                                               With none refused: exit 0, `already conforming`
```

That rehearsal moved files with a `git mv` per file. The batched staging that replaced it stages
each destination with the source's own blob, so the staged content of every move is still the
pre-move blob. "0 content changes" therefore still holds by construction.

**And the story corpus, measured on the same consumer once the deferral was lifted** — a second
dry run, after the first migration had already been applied for real:

```
tracked files scanned                   5148
moves planned                            951  <- the story corpus, in every derivable spelling
REFUSED                                   98  72 ambiguous, 3 with no area,
                                               23 story files with no sprint in the name
in a stories/ dir outside the slot       1001  the subject; 23 of the 1024 under any stories/
                                               directory were already conforming
```

**The pre-push validator's blocking set and this plan are not the same set.** A path the migration
refuses can still be blocked by the validator, `sync-paths-collision` and `sync-paths-dest-exists`
among them; it is resolved by hand.

**Eight things it will not do, each reported rather than guessed:**

- **Two paths mapping to one destination** are each REFUSED as `sync-paths-collision`, with every source
  named. Neither moves.
- **A path whose destination already exists** (a file, a directory or a symlink, or a path the index
  holds), or has a file, a symlink or an index entry such as a submodule where a directory above it
  has to be, is REFUSED as `sync-paths-dest-exists`, naming source and
  destination, and what stands above it. What is there is never overwritten. Decide
  which file is the artifact and re-run.
- **A path the check would still block**, where it would be moved to or where it stands with no other
  place to go (`_bmad-output/stories/story-1-1-2fa-login.md`), is REFUSED as
  `sync-paths-still-refused`, with the check's reason. Rename it, or declare the area it belongs in,
  and re-run.
- **A path that would move and is no regular file** (a symlink, a submodule, or a tracked file that
  is not on disk) is REFUSED as `sync-paths-no-file`, naming the destination. Move it by hand, a
  symlink with its target put right.

- **A path naming two different sprints** (`story-S246-1-s11-...`, `gate-log-archive-s291-s292.md`)
  is REFUSED as `sync-paths-ambiguous`. Which sprint owns it is not derivable, and picking one silently files an artifact
  under the wrong sprint forever.
- **A sprint directory directly under a scan root that is not an area** (`_bmad-output/s177/`) is
  REFUSED as `sync-paths-no-area`. There is no area to anchor the slot to.
- **A story file whose sprint neither its `**Sprint:**` line nor a leading number in its name gives**
  (`bug-mobile-layout.md`), or whose `**Sprint:**` line does not read as a number, is REFUSED as
  `sync-paths-story-no-sprint`. It is non-conforming — the `stories/` directory it sits in
  has no `s<N>/` above it — but there is nothing to derive a destination from, and a guess would
  file it under a sprint that never produced it. Rename it and the next run moves it. **23 on the
  reference consumer.** This replaced the wholesale `stories/` deferral: the class is no longer
  *this directory is hard*, it is *this file cannot be placed*, and it empties one rename at a time.
- **A path holding a tab or a newline** is REFUSED as `sync-paths-unsafe-name`. Planned moves are
  handed on as lines, so such a name cannot be carried through them intact. Rename it without the
  tab or newline and the next run moves it. So is a path in which a name would be empty, `.` or `..`
  once its sprint is taken out. Every other byte is read as it is. Tracked paths are
  listed NUL-delimited, so `core.quotePath` never quotes a non-ASCII, backslash or double-quote
  name out of the scan.

**Areas it had to INFER are reported too, and the report sends you to YOUR file, not this one.**
This grammar declares eight. The reference consumer held sprint-tokened files in **nine** more —
the pre-run estimate said eight and the real run also found `_bmad-output/research`, on a single
file, which is the direction a count taken from a sample always misses in. They migrate under a
derived area and the report names each one, because inferring silently would leave the declaration
wrong while the tree moved on.

**Those nine are CONSUMER areas and do not belong in this file.** They go in the file named by
`consumer_artifact_paths_file:`, per the rule at the top of this page, and the migration READS
that file and joins its areas to the eight above — so declaring one is what stops it being
inferred. Before that join existed the report said *"the grammar file is INCOMPLETE and should
declare them"*, which named a core file that a pull overwrites; a consumer session followed it
literally and proposed adding nine consumer-specific areas to core. The remedy now names the
consumer's own path, resolved from the contract rather than restated.

**The pointer landed with the release that emptied the ledger, and that ordering was the point.**
A `SKILL.md` line saying "artifact paths follow this file" would, before 10c, have told an agent to
obey a grammar the step files it was executing broke in 24 places. An instruction that contradicts
the step being followed is worse than no instruction: the agent resolves it by guessing, and a
guess is a sixth spelling. The first agent told to follow this file is the first agent whose step
file already does.

**The readers that moved in 10c, and what each stopped doing:**

| reader | was | is |
|---|---|---|
| the Stop hook, the acknowledge hook | `ls -t` over every adversarial series in one directory — 135 files, 56 sprints | glob inside `s<N>/`, `<N>` from `scripts/ai-dlc/go/ai-dlc sprint id`; no cross-sprint fallback |
| `scripts/ai-dlc/go/ai-dlc check mandatory-rules` Check 6 | a zero-match glob printed PASS | a zero match FAILS when story files sit in a `stories/` directory outside every sprint slot, and that count is the control; with none there it is a SKIP, and other sprints' slots are not counted |
| `scripts/ai-dlc/go/ai-dlc check retro-evidence` | `docs/retro/sprint-<N>.md` | `docs/retro/s<N>/retro.md`, with absent distinguished from uncited |
| `scripts/ai-dlc/go/ai-dlc check spec-adoption declare` | `docs/retro/sprint-*.md`, sprint parsed from the basename | `docs/retro/s*/retro.md`, sprint read from the directory |
| `scripts/ai-dlc/go/ai-dlc provenance check` | a retro-path regex whose silence exempted every retro | same regex on the new shape |
| `scripts/ai-dlc/go/ai-dlc check draft-stamps` | a missing artifact directory reported as PASS | `PASS WITH SKIPS`, naming what ran |

## Migration ledger

**EMPTY, and it is empty because 10c rewrote every entry rather than because anything was
excused.** What follows is what the list was for, kept because the ledger will be used again.

A path listed here is a prescription core makes TODAY that this grammar forbids — listed rather
than fixed when the readers cannot move in the same release, since rewriting a prescription while
a hook still globs the old shape breaks that hook on the next sprint's first artifact.

**The list is bound in BOTH directions by I82.** A prescription that is neither conforming nor
listed fails the build — that is the arm that stops a sixth spelling. A listed path that core no
longer prescribes ALSO fails the build, so the ledger cannot outlive what it excuses. It is a
ratchet, not a carve-out: it can only shrink. Both arms were re-proven against the empty list with
guarded mutants, because an empty ledger is exactly the shape in which a dead join and a satisfied
one read the same.

```legacy-artifact-paths
```

**What each became.** This is now the map 10d's migration works from, and it is complete —
**the version 10a shipped was not, and it said it was.** Its header read *"so 10c has no design
work left to do"*, and it had no row for either log at `_bmad-output/` ROOT: those two sit under a
scan root but under no AREA, so no row in the table could be composed for them without a decision
nobody had made. The rule below is that decision, and it is one rule rather than a row per log.

| today | under this grammar |
|---|---|
| `planning-artifacts/s<N>-<artifact>-adversarial-p<M>.md` | `planning-artifacts/s<N>/<artifact>-adversarial-p<M>.md` |
| `planning-artifacts/s<N>-research-notes.md` | `planning-artifacts/s<N>/research-notes.md` |
| `planning-artifacts/ui-mockups-sprint-N.md` | `planning-artifacts/s<N>/ui-mockups.md` |
| `planning-artifacts/s<N>-epics/epics.md` | `planning-artifacts/s<N>/epics/epics.md` |
| `retro-artifacts/sprint-<N>-retro-draft.md` | `retro-artifacts/s<N>/retro-draft.md` |
| `specs/spec-s<N>-<slug>/SPEC.md` | `specs/s<N>/<slug>/SPEC.md` |
| `party-mode-transcripts/sprint-<N>-retro.md` | `party-mode-transcripts/s<N>/retro.md` |
| `docs/retro/sprint-<N>.md` | `docs/retro/s<N>/retro.md` |
| **every rotation archive**, wherever its live log sits — `implementation-artifacts/gate-log-archive-s<N>.md`, `pipeline-continuation-log-archive-s<N>.md`, `context-mode-protection-log-archive-s<N>.md`, `compaction-log-archive-s<N>.md` | `implementation-artifacts/s<N>/<basename>-archive.md` |

**Rotation archives all land in `implementation-artifacts/s<N>/`**, including the logs whose LIVE
copy sits at `_bmad-output/` root. One destination rule rather than one per log, and it agrees
with the only archive 10a did place. A second rotation inside one sprint appends an ordinal
(`-2`, `-3`) — never a sprint token, and never the span (`gate-log-archive-pre-s<N+1>.md` is
retired; an archive covering more than its own sprint states the span in its first line, where a
reader can act on it, instead of in a filename nothing parses).

**AN INTER-SPRINT EPOCH TAKES THE CLOSED SPRINT'S SLOT PLUS AN ORDINAL, AND THAT IS WHAT THE
ORDINAL IS FOR.** A hook-written log re-fills after its retro rotation, so route-fresh-start.md Step 1a can
find it over budget at the START of the next sprint. The only `s<N>/` on disk is the closed
sprint's, and its `<basename>-archive.md` is already that retro's output, so the epoch goes to
`<basename>-archive-2.md` beside it. **Never overwrite the existing archive** (Rule 25(a)
no-loss, irreversible), and never mint a status token like `-pending`: the ordinal already
covers this and a second spelling would be the fourth destination this file exists to prevent.

**THE BAR ON CREATING `s<N+1>/` EARLY IS ABOUT ORDERING, NOT ABOUT THE NUMBER BEING UNKNOWN.**
It is knowable — `scripts/ai-dlc/go/ai-dlc sprint id` resolves it at that point and core hooks call it
on Stop and PreToolUse. Stating it as unknown is falsifiable in one command, and a reader who
falsifies it discounts the no-loss warning beside it. The real constraint is that `roll()` owns
directory creation; a slot minted before the roll pre-empts it.

**AN ORDINAL ARCHIVE MUST STATE ITS SPAN IN ITS FIRST LINE, AND `mv` CANNOT DO THAT.** The move
preserves bytes, so the archive opens with the live log's re-seeded header and claims a span it
does not have. Write the line explicitly after the move. This matters most for the inter-sprint
window, which no retro's audit opens on its own.

**A BASENAME ALREADY ON DISK MAY VIOLATE ALL OF THIS, AND NOTHING MIGRATES IT.** Measured on the
reference consumer: `s251/gate-log-archive-pre.md` carries exactly the status token this rule
forbids, and a dated `pipeline-continuation-log-archive-<ts>.md` sits at `_bmad-output/` ROOT —
wrong directory and retired spelling, written while the prose still said "a dated archive".
`is_archive()` exempts both from the budget check forever, so they are unmeasured rather than
flagged. This rule binds what is WRITTEN from here; the orphans are a migration nobody has run.

**ONE ARCHIVE IS EXEMPT FROM THAT DESTINATION RULE, and the exemption is stated here rather than
left as two rules disagreeing.** `pipeline-snapshot-archive.md` lands at
`_bmad-output/pipeline-history/`, not in a sprint slot. The rule above earns its sprint slot from
a READER: the steerability audit reads the live flow log, and an unrotated log "would read all of
history instead of this sprint". The snapshot history has no reader — measured, its name appears
in no core file except write instructions, a pause-write allowlist arm and a protect-hook
exclusion — so a sprint slot buys nothing here and costs one file per sprint. That is the exact
condition this archive exists to end: the reference consumer reached 158 dated snapshot archives,
in five different timestamp spellings, before anything bounded them. One file, appended forever,
written only by `scripts/ai-dlc/go/ai-dlc snapshot rotate`.

Three spellings of one `docs/retro/` path (`sprint-<N>.md`, `sprint-N.md`, `sprint-*.md`) collapse
to one entry when they move, which is the whole argument in miniature.

**The story corpus was the one area 10c left flat, and the READERS have now moved onto the
grammar ahead of the files.** `planning-artifacts/stories/` was syntactically conforming — the
directory carries no sprint token — while the sprint hid inside the FILENAMES
(`story-<N>-<M>-slug.md`, `story-S<N>-<M>-slug.md`), which is precisely the limit §*What a
syntactic check CANNOT catch* documents.

`stories_dir` is now a TEMPLATE the schema owns (`sprint-status.json`), carrying the sprint slot,
with `{sprint}` substituted as a number for one sprint's corpus or as `*` for every sprint's.
Programs that need the corpus resolve it from there, and the distribution's Go test
`TestDeclaredPathsHaveOneReader` fails on one that writes that directory in one string or joins it
with `+`. The story-id join is re-derived in the same direction
as everything else here: the sprint comes from the DECLARATION and the entry key contributes only
the index, so `story-302-1` resolves to `s302/stories/story-1-*.md` and no spelling of the sprint
in a basename can hide a story from Check 6 again.

**The FILES follow in the next release, and until they do a tree still holding them flat reports
FINDINGS rather than silence** — an unresolvable story entry is a finding by the schema's own
rule, and Check 6 fails with the migration command in its message. That direction is deliberate:
the previous shape of this defect was a check that verified nothing and printed PASS.
