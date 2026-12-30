# AI/DLC — AI Development Lifecycle

Autonomous development pipeline for Claude Code + BMAD Method.
Single conversation from idea to production deployment.

## What it does

`/ai-dlc` orchestrates the full software development lifecycle:
planning, architecture, implementation, testing, code review, QA,
deployment, and retrospective — autonomously in one conversation.

**9 pipeline variants** auto-detected from project state:
- Greenfield, Feature, Bug fix, Carry-over sprint, Sprint execution
- Brownfield A/B/C (mid-implementation, full analysis, doc validation)
- Analysis-only (no implementation)

**Structural enforcement** at every phase:
- 19+ gate validation checks including harness meta-checks (not advisory — gates fail if violated)
- LOCKED_REQUIREMENTS anchoring (prevents requirement drift)
- Three-tier escalation (HARD_BLOCK, DECIDED_AUTONOMOUSLY, DEFERRAL_REQUEST)
- Evidence-producing mandatory checks (dev, code review, QA)
- Production integrity tests as a hard gate
- Retro improvements applied at all 5 enforcement layers
- Minimum-mechanism mandate (KISS, Rule 26) — over-engineering is a
  review finding class; retro audits remove guard machinery that
  catches nothing

## Prerequisites

- [Go](https://go.dev/dl/) on `PATH`, at the version `core/scripts/go/go.mod` names or
  newer. With no usable Go and no earlier build of the same source, install and
  uninstall both stop before they write or remove anything. The installed project
  needs it too, on every machine that works in it: its programs are built from
  source. There too, with no usable Go and no earlier build, every tool call Claude
  Code makes in the project is refused, with
  "ai-dlc hooks cannot run: Go <version> or newer is not on the path". While the first
  build runs, a call is refused with "ai-dlc hooks are building; retry"
- [Claude Code](https://github.com/anthropics/claude-code) with Agent Teams enabled
- [BMAD Method](https://github.com/bmad-code-org/BMAD-METHOD) v6.11.0 or later installed
  (`npx bmad-method install` with BMM, CIS, TEA modules)
- [context-mode](https://github.com/mksglu/context-mode) plugin installed
  once at user level — **required**. Provides the sandbox execution (`ctx_*`)
  that AI/DLC routes large reads and batch operations through to keep raw
  bytes out of the resident context. Install it once per machine, not per
  project:
  `claude plugin marketplace add mksglu/context-mode`, then
  `claude plugin install context-mode@context-mode --scope user`. A project
  enables it; a project may only set `"context-mode@context-mode": false` in
  its `enabledPlugins` to disable it. AI/DLC's install does not enable it and
  the reconcile retires a project-level `true`. The install wires the hook program
  (`ai-dlc-hook`), whose protect check prevents context-mode from consolidating rule
  files that must load verbatim.

### Required environment for autonomous execution

AI/DLC runs autonomously — agents edit files, execute commands, spawn
teammates, and deploy without human approval at each step. This
requires two environment settings:

```bash
export CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1
```

And launching Claude Code with `--dangerously-skip-permissions`:

```bash
claude --dangerously-skip-permissions
```

**Without these, the pipeline will stall** at every file write, shell
command, and teammate spawn waiting for manual approval — breaking the
autonomous flow.

**Option: create a launch function** for convenience. Add to your
shell profile (`~/.zshrc`, `~/.bashrc`, etc.):

```bash
claude-myproject() {
  ANTHROPIC_MODEL=claude-opus-4-6[1m] \
  CLAUDE_CODE_EXPERIMENTAL_AGENT_TEAMS=1 \
  claude --dangerously-skip-permissions "$@"
}
```

Replace `myproject` with your project name and adjust the model string
for your environment (see `QUICKSTART.md` for Bedrock variants).

**What `--dangerously-skip-permissions` means:** Agents can execute
any shell command, edit any file, and make network calls without
confirmation. Risk is mitigated by ownership boundaries in team role
files, the lead's orchestration, gate validation, and git (work on a
branch). If you are not comfortable with blanket permissions, you can
omit the flag and approve each action manually, but expect significant
interruption to the autonomous flow.

## Install

```bash
git clone https://github.com/euron8/ai-dlc.git
cd ai-dlc
./scripts/install.sh /path/to/your-project
```

The installer copies core files, creates directory structure, and
generates templates. It also installs:
- The hook program's starter (`.claude/hooks/ai-dlc-hook.sh`)
- The source of the Go programs and the small files that start them
  (`scripts/ai-dlc/go/`). No built program is put in the project: each is built on
  first use, under `~/.cache/ai-dlc/go-build`, so a first install builds two
  programs before it writes anything
- CI workflow templates (if `.github/workflows/` exists)
- The `ai-dlc-update` skill (the distribution→consumer pull path)
- A pre-push hook (`.githooks/pre-push`), which stays off until you enable it

The pre-push hook runs `ai-dlc-push`. In your project, check your own additions to the
skill first, then enable the hook, once per clone:

```bash
scripts/ai-dlc/go/ai-dlc check layer-entries
git config core.hooksPath .githooks
```

### Adopting `ai-dlc-update` on an older install

Consumers installed before `ai-dlc-update` existed do not have the skill, and
its first landing cannot go through `install.sh` — that overwrite is exactly
what `ai-dlc-update` exists to avoid. Land it additively instead. This writes two
directories, the update skill and `scripts/ai-dlc/go/`, and the stamp's
`skill_version` and `skill_commit` lines; the stamp's `version` and `commit` stay as
they are. It refuses an ai-dlc clone that has uncommitted changes, and a project that is not
at the top of its git repository:

```bash
./scripts/bootstrap-update-skill.sh /path/to/your-project
```

Then run `/ai-dlc-update` in the consumer (bare = the full pull and update PR). With
`dry-run` it writes the report and changes no rulebook file, but it first updates itself,
and that can push and merge a self-update to `origin`. The skill self-updates thereafter, so this is a one-time step. Fresh
installs already include the skill and skip this.

If your project already has `CLAUDE.md`, `QUICKSTART.md`, coding conventions, team
roles, a `.githooks/pre-push`, or a workflow, rule, schema, session-driver or
`docs/ai-dlc-patterns/` file with a name AI/DLC ships, the installer archives them to
`docs/pre-ai-dlc/` before replacing. It archives `.claude/settings.json` too, and merges
its own entries into yours.

A file of yours in `.claude/agents/` with the name of an AI/DLC role, such as `dev.md`, is
replaced by the role's definition. The program first copies it to `.claude/agents-replaced/`
and prints the copy's name; to keep it in use, give it another name. That directory ignores
itself, so git does not commit it. Your edits in a definition that AI/DLC generated are not
copied.

The `/ai-dlc-setup` wizard takes your project's rules, paths, services and conventions from
the archived `CLAUDE.md` and `docs/coding-conventions.md`, leaves out review processes and
role definitions, and asks you where a rule conflicts with AI/DLC's own. It does not take
over your team roles, and asks for ownership paths again. Do not count on it for `QUICKSTART.md` or any
other archived file: compare those yourself.

The installer creates some files once and leaves them to you (the
crosswalk, machinery, PR-class, story-field, artifact-path and
smoke-surface files, `docs/ai-dlc-feedback.md` and the two skill-layer
READMEs). It also creates `docs/operator-runbooks/deploy-protocol.md` once, which the
check described here does not cover. When your `.gitignore` matches one of the others, `git add -A` skips
it silently, so it never reaches history. The installer then prints
`WARNING hidden <path>` with the pattern that matches, whether it created
the file or found it already there. To commit the file, run
`git add -f -- <path>` from the directory the warning names. To keep it
untracked on purpose, ignore it by its exact path (a `<path>` line in
`.gitignore`), which silences the warning when that line stands after every
other pattern that matches the file and no pattern ignores a directory above
it. A path git could not check prints `WARNING unchecked <path>`. The install
goes on after these warnings, and outside a git work tree it prints
`ignore check: SKIPPED` and checks nothing. When the check itself cannot
run, the install stops before it writes the version stamp.

## Uninstall

```bash
./scripts/uninstall.sh /path/to/your-project
```

Removes all AI/DLC skills, team roles, templates, hooks, programs
and CI workflows. That includes files you have filled in or written to:

- everything of yours under `.claude/skills/ai-dlc/`: `extensions/`, `overrides/`, and the
  crosswalk, machinery, PR-class, story-field and artifact-path files
- every `.md` file in `.claude/team-roles/` and its `appendix/`, roles you added included
- everything in `scripts/ai-dlc/` and `docs/ai-dlc-patterns/`, files you added included
- every `.claude/hooks/ai-dlc-*.sh` and `.claude/rules/ai-dlc-*.md`, your own included
- the generated role files in `.claude/agents/`, with your edits; your own files that they
  replaced stay in `.claude/agents-replaced/`, and uninstall names them
- `.githooks/pre-push` and the workflows `validate-retro-compliance.yml` and
  `validate-ci-gates.yml`, with your edits
- `CLAUDE.md`, `QUICKSTART.md`, `docs/coding-conventions.md`, `docs/ai-dlc-feedback.md`
  and `docs/escalations/pending.md`

Copy what you want to keep first: the only versions it
puts back are the originals the installer archived in `docs/pre-ai-dlc/`. Preserves your
planning artifacts (`_bmad-output/`), code reviews, and retrospectives. It lists what it
will remove and asks first; `--force` skips the question.

Some things stay for you to delete by hand:

- The AI/DLC block in `.gitignore`, when `jq` is not on `PATH` or
  `.claude/schemas/pipeline-state-paths.json` is gone, when the block is not closed
  by its end line, or when `.gitignore` holds a NUL byte or cannot be read or written
- A filled `docs/operator-runbooks/deploy-protocol.md`, schema, session-driver and other
  rule files you edited, and settings you changed: uninstall names each one it keeps
- `docs/smoke-surface.txt`, which uninstall does not name
- Tests an older AI/DLC installed under `tests/fixtures/`
- Archives that may hold your own work, kept as `docs/pre-ai-dlc-kept-<time>/`
- `core.hooksPath`, if you set it: `git config --unset core.hooksPath`
- The built programs under `~/.cache/ai-dlc/go-build`: each checkout that runs AI/DLC has its own
  directory there, and the file `source` in it names the checkout's Go directory it was built from

## Configure

**Recommended:** Run the guided setup wizard in Claude Code:

```
/ai-dlc-setup
```

The wizard scans your project, auto-detects settings, asks targeted
questions, replaces all template variables, selects enforcement
patterns, and validates the result.

**Manual alternative:** Search for `{template_variable}` placeholders:

```bash
grep -rn '{[a-z_]*}' .claude/skills/ai-dlc/ .claude/team-roles/ \
  CLAUDE.md QUICKSTART.md docs/coding-conventions.md docs/operator-runbooks/deploy-protocol.md
```

Replace the names the setup wizard asks about (`.claude/skills/ai-dlc-setup/SKILL.md`).
Leave the others, such as `{sprint}`, `{planning_artifacts}` and `{skill}`: they are part of
the pipeline's own text. `{running_digest_command}` and `{function_verification_command}` in
`.claude/skills/ai-dlc/steps/deploy-validate.md` stand for commands of your project, but do
not edit that file for them, because the gate counts it as a change to core. Give your
commands in an override (`.claude/skills/ai-dlc/overrides/README.md`).

Key variables:

| Variable | What to set |
|----------|------------|
| `{deploy_command}` | Your deployment command |
| `{smoke_test_command}` | Your smoke/integration test command |
| `{ownership_paths}` | Source directories the dev role owns |
| `{qa_ownership_paths}` | Test directories the QA role owns |

Models are not placeholders: `aiDlcModels` and `aiDlcRoles` in `.claude/settings.json`
set them.

## Use

```
/ai-dlc Build a user dashboard with real-time metrics
```

Each team role's model and effort come from `aiDlcRoles` in
`.claude/settings.json`: `low` for the pre-reviewer, `medium` for every other role.
The lead session's effort and model are yours to set (`/effort`, `/model`).

The pipeline auto-detects the variant and runs to completion. The only
human checkpoint is production validation after deployment. The retro
runs at the end with a pause for your commentary.

## Patterns

Optional enforcement modules that add gate checks for specific project
characteristics. The installer copies pattern files to
`docs/ai-dlc-patterns/` in your project for reference.

| Pattern | Use when |
|---------|----------|
| `graphql-schema-verification` | Project queries GraphQL APIs |
| `financial-plausibility` | Project computes derived values |
| `api-field-verification` | Frontend consumes API data |
| `high-cost-action-gating` | Project has expensive/irreversible operations |
| `bundle-verification` | Frontend has a build pipeline |

**Recommended:** `/ai-dlc-setup` (Step 8) walks you through pattern
selection and configures everything automatically.

**Manual installation** for each pattern you want:

1. Open the pattern file in `docs/ai-dlc-patterns/<pattern>.md`
2. Copy the markdown block from the **Configuration** section
3. Paste it into `docs/coding-conventions.md` under the appropriate
   section (the pattern file tells you where)
4. Replace the pattern's template variables with your project values
   (listed under **Template variables** in the pattern file, when it has any)
5. If the pattern specifies additions to `code-reviewer.md`, add those
   to `.claude/team-roles/code-reviewer.md` as well

## Project Structure

```
your-project/
  .claude/
    hooks/
      ai-dlc-hook.sh              # Starts the hook program on every hook event
    skills/ai-dlc/
      SKILL.md                    # Entry point (Rules 2-32)
      steps/                      # 24 pipeline step files
    skills/ai-dlc-setup/
      SKILL.md                    # Guided configuration wizard
    skills/ai-dlc-update/         # distribution->consumer pull path (reconcile)
      SKILL.md
      reconcile/                  # Reference files, and scripts no one runs by hand
    team-roles/                   # 19 role definitions
    agents/                       # Agent definitions rendered from the roles
    rules/  schemas/              # Rules every session loads; record formats
    session-driver/               # Optional tmux driver that chains sessions
  .githooks/
    pre-push                      # Push checks, off until you enable them
  CLAUDE.md                       # Project config (autonomy rules live in SKILL.md)
  QUICKSTART.md                   # Reference documentation
  scripts/
    ai-dlc/go/                    # The ai-dlc programs and their source
  docs/
    coding-conventions.md         # Project coding standards
    ai-dlc-feedback.md            # Feedback loop log
    escalations/pending.md        # Escalation file
    reviews/                      # Code review output
    retro/                        # Sprint retrospectives
  _bmad-output/
    planning-artifacts/           # Briefs, PRDs, stories
    implementation-artifacts/     # Gate log, sprint status
    party-mode-transcripts/       # Retro party-mode transcripts
```

## Architecture

Three layers:

**Core** — Universal pipeline logic. Gate validation (19+ checks
including harness meta-checks), escalation model (3 tiers),
requirement anchoring, 31 pipeline rules (2 to 32, in SKILL.md), session
model, team roles, the Go programs that validate, and the hook
program. Does not change per project.

**Patterns** — Reusable enforcement modules. Each pattern is a
generalizable gate check with a configuration interface. Install the
ones your project needs.

**Project Config** — Your deployment commands, test commands, file paths,
thresholds, conventions. Stays in your project, never flows upstream.

## Feedback Loop

When your project discovers a new failure mode:

1. Add a project-specific rule to handle it
2. Log it in `docs/ai-dlc-feedback.md` with the generalizability assessment
3. During retro, review the feedback log
4. If generalizable, extract the pattern and contribute upstream
5. Replace your project-specific rule with the pattern + config

This ensures lessons learned in one project benefit all projects using
AI/DLC, without project-specific details leaking into the core.

## Working on the distribution

Enable the gate, once per clone:

```sh
git config core.hooksPath .githooks
```

`.githooks/pre-push` runs `ai-dlc-push`, `ai-dlc-release check`, `go vet` and `go test`, then
`ai-dlc-release check pushed-tree` once more. Each runs whatever the ones before it
answered, and any that fails blocks the push. An installed project has its own pre-push
hook ([Install](#install)).

**There is no GitHub Actions CI, deliberately** — not here and not in the reference
consumer. The gate runs on the machine doing the pushing: no runner, no network, no
third party. `git push --no-verify` bypasses it, and that is a decision made on the
record rather than a default fallen into.

This exists because ai-dlc shipped fifteen validators and a CI template *to its
consumers* while gating none of its own. Every check ran only when a human remembered
to type it, and that is how three releases shipped half-wired: the enforcer named, and
never invoked.

## Versioning

AI/DLC follows [Semantic Versioning](https://semver.org/spec/v2.0.0.html).
The current release is recorded in [`VERSION`](VERSION); release notes
live in [`CHANGELOG.md`](CHANGELOG.md).

**Bump rules:**

- **MAJOR** — breaking change to the skill contract, hook protocol,
  gate-validation schema, install layout, or any consumer-visible
  interface that requires manual migration. Pre-1.0, breaking changes
  may land in MINOR.
- **MINOR** — additive: new steps, new patterns, new validation checks,
  new hook capabilities, new templates. Existing consumers keep working
  without migration.
- **PATCH** — wording, doc fixes, internal cleanup, non-behavioral edits.

**For consumers:** `scripts/install.sh` writes a stamp at
`.claude/.ai-dlc-version` in your project, capturing the installed
version, upstream commit sha, and install timestamp. To detect drift
from upstream, run from your project root:

```bash
<path-to-ai-dlc>/core/scripts/go/ai-dlc-update latest .
```

It needs `curl` and network access. It compares your stamp against the upstream `VERSION` on `main` and
prints "Up to date.", or that your project is ahead of `main`, or "Behind:"
with both versions and a link to the changelog. When it is behind, run
`/ai-dlc-update` in the project to upgrade. It exits 0 when you are current or ahead, 1
when you are behind, and 2 when it cannot tell.

## License

Apache License 2.0 — see [LICENSE](LICENSE).
