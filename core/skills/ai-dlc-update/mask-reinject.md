# Mask/reinject transform

Read on demand from `SKILL.md`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N.

## Setup-substitution sites

Some core-manifest files carry consumer config `ai-dlc-setup` filled in at
install time — ownership paths, deploy/smoke commands — living
inside otherwise upstream-owned files (team-role files, `deploy-validate.md`,
`implementation.md`). These are consumer config, not rulebook divergence, and
a plain overwrite destroys them. `setup-sites.md`, beside this file, says where
every such site is declared. This transform is used by BOTH SKILL.md step 7
(every ordinary pull) and step 7u of `untangle.md`. On an ordinary pull the
apply resolves the clean case itself (`RESOLVED setup-site-merge`), so the steps
below apply to the setup-sited files it still hands back as `semantic-merge`.

For each file with a declared site, before overwriting with `theirs`:
1. Locate each declared site in `ours` (its regex `match`, or its
   `heading`/`next_heading` span) and extract the captured value(s).
2. Overwrite the file with `theirs` — **the complete `theirs` content,
   verbatim**: its HTML `<!-- ... -->` config comments, blank lines and adjacent
   prose included. Do NOT carry over `ours`'s structure around the sites.
3. Re-locate each site by the SAME locator in the freshly-written `theirs`
   content and reinject ONLY the extracted value into the captured span
   (single-line sites) or the heading-block body (heading-block sites).
   A line of prose in `theirs` can name the same `{token}`: where `ours` has the
   value in that line, put the value in place of the token there too. Touch
   nothing else — a single-line site's
   `<!-- {token} -->` doc comment two lines up is NOT part of the span and
   MUST survive from `theirs` untouched. After reinject, the file must equal
   `theirs` byte-for-byte EXCEPT inside the declared site spans and at those
   tokens; if it differs anywhere else, redo it from a clean `theirs` copy.
4. **Anchor-drift:** if a site's locator cannot be found in the freshly-written
   `theirs` content, STOP and
   ask the operator where the value goes — do not drop the
   value, and do not guess a new location for it.

**A project's command that `theirs` has no place for.** `ours` can hold a command of the
project where an older release had a `{token}` that `theirs` no longer has. Take the text
of `theirs`, and before the old text goes, name the command in the report of the pull and
tell the operator where to put it:
- in place of `{running_digest_command}` in `deploy-validate.md` §2b: the
  `Running digest command` line of `docs/operator-runbooks/deploy-protocol.md`;
- a probe written into §3b, for `{function_verification_command}`: the
  `Function verification command` line of that file.

Where the project has no such file, the line goes in the `## Deployment Commands` section of
`CLAUDE.md`. For any other token, ask the operator where the command goes.

**Setup site inside an overridden section.** A setup site can sit inside a
section that ALSO has a consumer `overrides/` entry shadowing it. These are two
independent layers. **Core** is still restored to `theirs` verbatim and the
setup value reinjected into its span; the **override** shadows the section at load
time per Rule 27 (`overrides > core`) using its own body, which describes only its
deliberate change and does NOT restate the setup lines. Do NOT let the override's
presence cause core to keep `ours`'s structure at the site.

SKILL.md's "Layered consumers" section is a fast-forward everywhere EXCEPT at
declared sites.

## Files generated from a template (`TEMPLATE-PROSE-MERGE`)

`CLAUDE.md`, `docs/coding-conventions.md` and `QUICKSTART.md` are generated from
`templates/<file>.template` and filled by `ai-dlc-setup`. In the template, every
consumer-fill region is introduced by a `<!-- {token}: … -->` marker, and the token
marks the substitution point. The reconcile of each file is a three-way merge:

- **base-template** = `templates/<file>.template` at `<base>`, `<file>` being the base name (`coding-conventions.md`).
- **theirs-template** = the same path at `<theirs>`.
- **ours** = the consumer's live file.

1. **Map the fill regions** in base-template: the token line itself for an inline
   token (`- Deploy command: \`{deploy_command}\``), or the span from the token to the
   next heading for a block token (`{project_operations_protocol}`). The prose BETWEEN
   fill regions is upstream boilerplate.
2. **Extract ours.** For each fill region, capture the consumer's live content at the
   corresponding position in `ours`.
3. **Compute the boilerplate delta**: base-template → theirs-template, restricted to
   the prose outside the fill regions.
4. **Rebuild**: theirs-template's boilerplate with each captured value reinjected.
   When the delta adds, removes or moves no fill region, apply the delta to `ours`
   between its fill regions instead; no rebuild is needed.
5. **Anchor-drift STOP.** If a token or marker of base-template cannot be located in
   `ours`, STOP and ask the operator where the value goes. Never best-effort-place
   a preserved value.

A `Running digest command` or `Function verification command` line in the
`## Deployment Commands` section of `ours` is the project's, though the template has no
such line: carry it into the rebuilt file unchanged.

The apply hands each such file back as a `WORKLIST template-prose-merge` row and records
its bytes and mode on a `template:` line in `.claude/.ai-dlc-applying`. The finish withholds
the stamp while the file still matches that record. If leaving the file unchanged is the
disposition, delete that file's own `template:` line, lower the number on the `template-hashes:`
line by one, and run the finish again; a marker whose number and lines differ is refused (exit 2).
