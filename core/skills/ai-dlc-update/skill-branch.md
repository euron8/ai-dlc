# Skill branch: the PR tests and the return

Read on demand from `SKILL.md` step 1, when the current branch matches the skill-branch grammar: read it in consecutive bounded native Read chunks (offset+limit) of at most 16 KB, never `ctx_*`, and re-read it on need after a compaction. "Step N" means SKILL.md step N, and "the next sentences" are step 1's derivation of the branch a skill branch was cut from, which stays in SKILL.md; so is "the reflog derivation below".

     On a match, run
     this one command, `<b>` being the current branch, which prints one row per
     same-repository PR from it:
     `gh pr list --head <b> --state all --json number,state,baseRefName,headRefOid,isCrossRepository --jq '.[]|select(.isCrossRepository|not)|[.number,.state,.baseRefName,.headRefOid]|@tsv'`
     Then four tests, in order. (1) Any row whose state is `OPEN`: STOP with "PR #N from
     <branch> is still open: merge or close it, then re-invoke from this branch." Merging
     it in the UI, or with the literal merge command, moves no checkout; on the re-invoke
     from THIS branch the merged-PR return below makes the move. Never check out the base
     yourself; to leave the branch unmerged, name step 8's RETURN PROCEDURE in its ABANDON
     form instead.
     (2) The `MERGED` rows' distinct `baseRefName` set is exactly one branch, and that branch
     does not match the skill-branch grammar. (3) The local tip, `git rev-parse HEAD`, equals
     the `headRefOid` of one `MERGED` row.
     (4) When the reflog derivation below yields the branch this one was cut from, that
     `MERGED` row's `baseRefName` equals it; otherwise STOP naming both, before any return,
     and offer step 8's RETURN PROCEDURE to that `baseRefName` or its ABANDON form to the
     branch it was cut from, running neither; re-invoking with the same arguments repeats this STOP, so the operator names one.
     With no matching reflog line, (2) alone decides the base.
     When (2) and (3) both hold and (4) passed, run step 8's RETURN
     PROCEDURE for that PR; when it succeeds, STOP this invocation and re-invoke
     `/ai-dlc-update` with the operator's original arguments in full, under step 2's
     re-invoke rule, because the stamp and this SKILL.md were both read on the
     skill branch. Anything else (no row, closed-unmerged rows only, more than one base, a
     base that matches the grammar, a tip equal to no merged head, or `gh` unavailable or
     failing) is a STOP that names the branch and every row's PR number and base, and
     returns nowhere. That STOP also checks for `.claude/.ai-dlc-applying` and says whether
     an apply is unfinished, then names the continuations and runs none of them:
     `scripts/ai-dlc/go/ai-dlc-update pull finish <base> <theirs>` as step 7's finish text gives it, step-8 delivery of
     this branch, or step 8's RETURN PROCEDURE in its ABANDON form to `<cut-from>` (the
     branch it was cut from, derived as the next sentences state) to abandon it.
     When `git ls-tree HEAD .claude/hooks/ai-dlc-hook.sh` prints nothing, and `.claude/.ai-dlc-applying` is there or
     `.claude/settings.json` names `ai-dlc-hook.sh`, that STOP names this list in place of the bare `pull finish`:
     the updater that began the apply was replaced before it ended, and no AI/DLC guard runs until action 3 has
     written the settings. Once the operator takes it, run it on
     this branch, with `<base>` and `<theirs>` read from the marker first (action 4 removes it), and after an
     interruption go on at the first action not done. With the marker gone, run the `apply gates` of
     action 3 until it lets you go on, then go on at action 5: `<base>` is the `commit:` of
     `git show HEAD:.claude/.ai-dlc-version` and `<theirs>` that of `.claude/.ai-dlc-version`, each as
     `git --git-dir="$(git rev-parse --git-common-dir)/ai-dlc-dist" rev-parse <commit>` prints it.
     1. Copy out of the project every edit that
        `git status --porcelain -- .claude/agents .claude/settings.json .gitignore` lists, and take your own edit out of
        `.gitignore`; make it again after the pull request merges. Then run
        `scripts/ai-dlc/go/ai-dlc-update pull apply --carried-machinery-slice <base> <theirs>`, and merge each
        file of a `WORK classify` line by step 4 of `SKILL.md`. When it names no file, the merges are done already.
        When it stops at a `HARD` row, settle that by the row's own text and run it again.
     2. `scripts/ai-dlc/go/ai-dlc-update pull finish --carried-machinery-slice <base> <theirs>`; it exits 1 and
        withholds `.claude/settings.json` as `finish-template-json-unmerged`. Settle any other row it withholds
        and run it again before action 3. Once a `pull finish` exits 0, never run it again: run the
        `apply gates` of action 3 if they have not passed, then go on with action 5.
     3. `scripts/ai-dlc/go/ai-dlc-update settings merge --base <base> --theirs <theirs>`. Then
        `scripts/ai-dlc/go/ai-dlc-update apply gates --base <base> --theirs <theirs>`. Do what the rows
        under each line that is not PASS say, and run it again. Go on only when it exits 0 and each `HARD-*` row
        still under `hard-blockers` is one the operator accepted for that path.
     4. The command of action 2 again; it exits 0.
     5. `scripts/ai-dlc/go/ai-dlc sync agents`, then `scripts/ai-dlc/go/ai-dlc-update sync ignore`.
     6. `scripts/ai-dlc/go/ai-dlc-update pull record <base> <theirs> -- <the files actions 3 and 5 changed>`.
     7. `scripts/ai-dlc/go/ai-dlc-update pull deliver <base> <theirs>`.
