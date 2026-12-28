<!-- CORE_MANIFEST v1 -->
# Core manifest — the upstream-owned file set

This file is the single source of truth for the **core** layer (Rule 27):
the upstream-owned files `/ai-dlc-update` overwrites wholesale and that a
consumer MUST NOT edit in place. The gate-validation **Core-layer
immutability** check, the edit-time `core-guard` check of `hooks/ai-dlc-hook.sh`, and Rule 27
all read this list rather than enumerating it inline, so the set is defined
in exactly one place on the pipeline side.

**Layer grain is DECLARED, in the `machinery:` and `rulebook:` lists below.** A
`rulebook` entry is consumer-readable prose: a change to one goes into a consumer
layer (`overrides/` to shadow a rule, `extensions/` to add one). A `machinery`
entry has **no layer grain** — there is no `overrides/` or `extensions/` entry
for a hook, a validator, a schema, a template or the update engine. It is
upstream-owned like the rest, but a consumer that needs different behavior
configures it through the declared `AI_DLC_*` tunables or takes the change
upstream. The core-guard routes on this distinction, and `ai-dlc-update`'s
self-update cycle pulls the machinery set autonomously, because a file with no
layer grain has nothing for an operator to adjudicate.

The two lists PARTITION every entry: the distribution's `ai-dlc-release check enforcement-map`
fails if one is in neither or both, so a new entry cannot be added without
classifying it.

**An unclaimed core subtree fails in both directions.** It carries no edit-time
protection, so a consumer can edit it in place and the next pull either clobbers
the change or raises a false BOTH-CHANGED conflict. And Check 16's stub audit asks
this list whether a marker sits in an upstream-owned file, so an unclaimed core
file is audited as consumer-authored — a bar it can never clear, because a core
file cannot carry a consumer backlog item and the guard denies the edit that would
add one. Every subtree `install.sh` overwrites wholesale MUST appear below.

**Every entry is a glob over a directory that is exclusively ours.** A glob names
our set only where that holds. `scripts/` does not hold it — a consumer's own audit
scripts sit beside ours under no distinguishing prefix — so core scripts have a
directory of their own, `scripts/ai-dlc/`, and the manifest claims all of it. The
same rule governs any new entry: where a directory is shared, give core its own
directory inside it rather than listing the files we own there. Do NOT enumerate
what a glob can name.

**A file in `scripts/ai-dlc/` is core whether or not the distribution ships that
name.** The directory is the boundary, not the file list, so the guard denies an
in-place edit AND denies the `Write` that would create such a file, routing the
author to `scripts/ai-dlc-local/`.

**`templates/` is the SECOND shared directory, and it had no escape hatch until
`0.525.0`.** The same reasoning applies to it verbatim: `templates/*.md` claims every
`.md` a consumer puts there, so a consumer-authored template is `[core]`-owned by a
glob and upstream has never held the file. That combination makes `retro.md`'s
disposition for a `[core]` finding unactionable in BOTH directions — there is nothing
upstream to file a push candidate against, and editing it locally is what the rule
forbids — while the consumer's pre-push blocks on the tier-1 finding. Measured on the
reference consumer: one such file, authored there, never upstream at any commit.

`templates_local_home:` below is that hatch, and it is a DECLARATION rather than a new
glob because the entry is read by many programs and narrowing it would touch
every one of them. Core keeps the whole `templates/*.md` glob; a consumer's own
templates go in the declared local directory, which core never reads, never writes and
never overwrites.

**No entry names a test.** `tests/fixtures/` is the consumer's: core ships nothing there.
Older releases did, and named their tests here. A sprint that began before this list arrived is still
judged by the old list when it closes: remove a leftover old test in the update's own commit, or after
that sprint has closed.

**Consumer-authored ai-dlc scripts do not belong there.** A consumer's own
pipeline tooling — snapshot resets, dormant-gate audits, sprint-entry sweeps —
goes in the **consumer machinery home**, which core never reads, never writes and
never overwrites. The two directories differ by ownership, not by subject.

**The home is DECLARED, as `consumer_machinery_home:` below**, and its readers take it from
there: the core guard, for the deny text that routes an author to it, and `ai-dlc check layer-entries`.
The update engine does not take the home from here: the path is written in `reconcile/setup-sites.md`
and again in the engine's own code. A release that changes it changes all three.
The distribution's `ai-dlc-release check enforcement-map` fails when `install.sh` or `uninstall.sh`
names a path under it.

The home's INTERNAL layout is the consumer's. Core makes no claim about which
subdirectories exist inside it, and the one reader that walks it searches the whole
tree rather than a declared subdirectory list — a list core cannot enforce is one
more restatement.

**Only the `ai-dlc-*` hooks are core.** The glob is `hooks/ai-dlc-*.sh`, not
`hooks/*.sh`: a consumer may ship its OWN hooks alongside the core set. Those are
consumer-owned — the guard MUST NOT deny an edit to them and the immutability
check MUST NOT flag them. Every hook `/ai-dlc-update` ships carries the
`ai-dlc-` prefix; the prefix is the boundary.

Paths are relative to the ai-dlc skill directory
(`.claude/skills/ai-dlc/` in a consumer, `core/skills/ai-dlc/` upstream),
except these prefixes, which resolve outside it:

| entry prefix       | consumer path                    |
|--------------------|----------------------------------|
| `team-roles/`      | `.claude/team-roles/`            |
| `hooks/`           | `.claude/hooks/`                 |
| `session-driver/`  | `.claude/session-driver/`        |
| `schemas/`         | `.claude/schemas/`               |
| `rules/`           | `.claude/rules/`                 |
| `skills/`          | `.claude/skills/`                |
| `scripts/`         | `scripts/` (project root)        |
| `git-hooks/`       | `.githooks/` (project root)      |

The mapping is one function of the Go package `base` (`core_owned_decide.go`), which the core guard
and the gate checks both call. The shell scripts that still run have a copy of their own.

```yaml
core_manifest:
  - core-manifest.md
  - enforcement-map.yaml
  - layer-contract.yaml
  - git-hooks/pre-push
  - SKILL.md
  - steps/*.md
  - rule-bodies/*.md
  - escalations.md
  - rule-authoring.md
  - artifact-path-grammar.md
  - postcompact-digest.md
  - templates/*.md
  - templates/smoke-surface.txt
  - team-roles/*.md
  - team-roles/appendix/*.md
  - hooks/ai-dlc-*.sh
  - session-driver/*.sh
  - schemas/*.json
  - rules/*.md
  - skills/ai-dlc-setup/**
  - skills/ai-dlc-update/**
  - scripts/ai-dlc/*

machinery:
  - core-manifest.md
  - enforcement-map.yaml
  - layer-contract.yaml
  - git-hooks/pre-push
  - templates/*.md
  - templates/smoke-surface.txt
  - postcompact-digest.md
  - hooks/ai-dlc-*.sh
  - session-driver/*.sh
  - schemas/*.json
  - rules/*.md
  - skills/ai-dlc-setup/**
  - skills/ai-dlc-update/**
  - scripts/ai-dlc/*

rulebook:
  - SKILL.md
  - steps/*.md
  - rule-bodies/*.md
  - escalations.md
  - rule-authoring.md
  - artifact-path-grammar.md
  - team-roles/*.md
  - team-roles/appendix/*.md

consumer_machinery_home: scripts/ai-dlc-local/
consumer_machinery_subdirs: lib/ hooks/ fixtures/ config/ tests/
templates_local_home: .claude/skills/ai-dlc/templates-local/
```

**Note on the second copy.** `ai-dlc-update`'s
`reconcile/setup-sites.md` carries its own duplicate of this list by
design — a HARD CONSTRAINT keeps that skill self-contained and forbids it
from reading pipeline files. The two lists MUST be kept in sync when the
core file set changes, apart from the differences named next; they are the only two authoritative
copies. That copy lists what core still owns, and also `gates/*.arms`, which core no longer ships.
`ai-dlc-update/fixture-manifest.md` beside it lists the old test directories, which core no longer
ships either. The update engine reads both. No old test and no `gates/*.arms` is an entry here.
