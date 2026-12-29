# Setup-substitution sites

Read on demand from `SKILL.md` step 7, `mask-reinject.md`, `bucket-actions.md` and `untangle.md`: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N.

A setup site is a place in a core-manifest file that `ai-dlc-setup` fills with consumer-specific
config: an ownership path, a deploy command, a smoke command. A difference there is consumer config,
not rulebook divergence. Model and effort are not sites: `aiDlcRoles.<role>` and `aiDlcModels` in the
consumer's `.claude/settings.json` hold them, and no role file states one.

## Where the sites are declared

- **Which files carry a site, and whether each is as it should be:**
  `scripts/ai-dlc/go/ai-dlc-update classify --only setup-sites --base <base> --theirs <theirs>` prints one row
  per such file. Its first field is `SETUP-SITE-OK`, `SETUP-SITE-DRIFT`, `SETUP-SITE-ABSENT`,
  `SETUP-SITE-UNREADABLE`, `SETUP-SITE-UNLOCATABLE`, `SETUP-SITE-COLLISION` or `SETUP-SITE-ANCHOR-LOST`. A
  line `DETECTOR`, `setup-sites`, `ran` or `refused`, and the row count closes them; `NOTE` lines on stderr are no rows. Exit 0 means
  no site failed; exit 1 means one or more rows failed, so read them; exit 2 means something could not be read
  and the answer is incomplete.
- **How to find a site inside its file:** the `sites:` block under `## Sites` in
  `.claude/skills/ai-dlc-update/reconcile/setup-sites.md` is the one declaration of each site's `shape`, `heading`,
  `next_heading`, `after_line` and `match`. Read a site's entry there and never restate it from memory. Only an entry in
  that block is a site: a `{token}`-shaped HTML comment in a core file is not one by its shape.

## How a site is matched

- A `single-line` site carries a `match` regex with exactly one capture group, and the captured group is the
  live consumer value. A site that also carries `after_line` is the first line matching `match` at or after the
  nearest line matching `after_line`. In `deploy-validate.md` the project's command can have several lines: then the
  value is all of its lines inside that block of code, not only the one that `match` finds.
- Mask, reinject and compare ONLY the captured span, never the whole line, wherever the site shares its line
  with fixed core prose.
- A `heading-block` site spans everything between `heading` and the next occurrence of `next_heading`, exclusive
  of `next_heading` itself. The block may no longer contain the original HTML comment: do not assume it does.

**Anchor-drift.** When a site's `match` or `heading` cannot be located in `theirs`, STOP and put that site to the
operator. Never silently drop a live consumer value, and never append it somewhere plausible.
