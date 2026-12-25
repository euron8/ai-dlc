# The Go design, for your signature

You have one choice to make. Signing also accepts six things, listed after it. The first is a recommendation of mine that you can change; the other five are consequences of the design that you should know before signing. Everything before that is the context you need for them.

## What gets built

Five Go programs, built from one shared body of Go code. They are separate because different things start them, and a failure in each lands on something different:

| Program | What starts it | What it does | What its failure lands on |
|---|---|---|---|
| the hook program | Claude Code, on each tool call and session event (start, stop, compaction) | every guard that is a separate hook script today | that tool call or event |
| the pipeline program | the lead or an agent, from a command written in a step or role file | records, review rounds, gates and the rules they check | that pipeline step |
| the push program | git, at a push | the rules that guard a push | that push |
| the update program | the update skill | delivers a release to a consumer project | that pull |
| the release program | the lead of this repo | this repo's release steps and release rules | that release |

Where one of our shell scripts starts another to get an answer today, the Go code makes a function call inside one process. Commands that are not ours are still started as commands: git, gh, a consumer's own checks and tests, and, in the update program only, the incoming release's programs.

The shared code is split into packages (directories of Go code) in a fixed order. A package uses the ones below it directly. Where today's scripts call upward against that order, the lower package runs the higher command by its name, inside the same process; the design lists every such case.

## How it is tested

No old test is carried over and none is mapped to a new one. Each piece of work gets its tests from two questions asked fresh: who relies on this, and what must not go wrong for them. The shell is opened only to answer what those questions leave open, such as a file's exact format.

The code is written in two layers:

- **Decisions** are plain functions: data in, answer out, touching nothing outside the program. Every refusal, timeout and "how long to wait" is meant to be one. They are tested directly, with one case where the rule fires and the nearest case where it stays quiet.
- **Everything outside the program** (files, git, the clock, other processes, locks) is reached through one object. In tests, that object is a real temporary directory and a real git repository, with a clock the test moves by hand, so a test of a wait does not sleep.

Decisions live in their own files. Two automatic checks police the layers: one fails if any code reaches outside except through that object, the other fails if a decision file uses it. Neither can force a builder to put a decision in a decision file, and the design gives no other check for that; it rests on the builder following the design.

Six places where our code meets something else get their own tests, and no builder adds to that list. Four run the built program: a hook given a recorded real Claude Code payload, git running the push hook on a real push, install and uninstall into an empty directory, and a full update between two repository copies. Two read the repo's files: every Go command named in a step or role file exists, and no file still names a deleted script. Locks are tested with several real processes competing.

What no test covers, as the design states it:

- A machine so loaded that Claude Code's own time limit on a hook runs out first. If Claude Code then lets the call through, a guard that waits can be skipped. This is unknown today.
- How long a real sleep takes.
- The script that restarts Claude Code from a terminal, which stays shell and has no test afterwards.

## How it reaches a consumer

A consumer is a project with AI/DLC installed. Go source ships; nothing built is committed. Each program has a short shell starter file that builds the program when it is first needed and again when the source changes. A consumer needs Go 1.27 or newer installed, from the switch-over on (next section), and install checks for it. Consumers compile and run the programs; they do not run the Go tests.

## How the conversion runs

**Build phase.** About fifty pieces of work. Each goes to one fresh session with a card: its purpose, the exact command names, who calls it and what must not go wrong. They go in nine groups, called waves. A wave starts when the one before it has landed. Sessions in a wave run in parallel, except where one needs another's code and the design orders them. During this phase nothing runs the Go code except its own tests; the shell keeps running as it does today. Each piece lands as an ordinary versioned release, so consumers receive Go source that nothing runs yet.

**The switch-over.** One release in which Go becomes what runs. In it, the shell scripts, the hook scripts and the old test suite are deleted, and every step file, role file and rule that names a script is reworded to name the Go command. It is one release because the scripts depend on each other in both directions (the design cites the calls), so a partial cut would leave the same logic running in two copies.

**What shell remains afterwards:** the starter files, the two git hook files (a few lines each), install, uninstall and bootstrap, and the script that restarts Claude Code. A consumer's own checks and tests remain the consumer's shell and are still run.

**Files kept for one pull.** The pull that brings the switch-over to a consumer is run by that consumer's installed shell update engine, which needs its own files to finish. So the switch-over release keeps them unchanged: the 33 engine scripts, 28 other scripts and one Python package they run, and the data files they read. The design calls that list a floor; a full rehearsal on scratch copies corrects it before the switch-over. A later release removes them, only on your word that every consumer has pulled. Two kinds of data file that Go also reads stay permanently.

## Your one choice

The hook guards run inside the hook program. Two situations leave a guard unable to answer:

- **No built program exists**: a fresh clone, a new worktree, or a machine without Go.
- **A guard crashes** inside a built program.

What should happen to the tool call?

- **A (recommended): refuse it.** With no build, the call is refused with a message; where Go works, the build finishes and the retry goes through. If Go is missing or the source does not compile, that session can make no tool call until someone fixes it from a terminal. A crashed guard counts as a refusal that names the guard.
- **B: let it through, with a message.** With no build, calls go through unguarded until the build finishes, or indefinitely if it cannot. A crashed guard counts as no objection.

Limits that hold under either option:

- A only refuses before a tool call. Guards on other events (stop, for example) cannot block when there is no build.
- Whether Claude Code honours the refusal the way its documentation says has not been observed in this repo. The first hook builder observes it in a real session before any other hook is built.
- A waiting guard may be skippable by Claude Code's time limit, as above.
- During the one pull that delivers the switch-over, that session's hook files disappear partway and its guards stay off for the rest of that session; the new ones apply in sessions started after the pull. The session does nothing but the pull.

A tree that has built once keeps running its last good build while a new one compiles, and goes on running it with a message if the new one fails to compile. So the no-build case is the first use of a clone or worktree, or a machine without Go.

I recommend A: under B, work can continue unguarded on the strength of a message that an agent may not act on. These are the two the design lays out, not the only possible answers. If you want something else, say so. It would go back to the design's author and its readers before you sign, because the starter file knows only which event it is, not which guards would have applied.

## What signing accepts

1. **The update engine and this repo's release tools are converted too**, with no shell copy kept beyond the files above. Your words left open which scripts stay and how far the redesign reaches; this is my recommendation from what you said about technical debt. You can exclude either, but it is not a small change, and the design is not written for it. The update engine runs pipeline scripts by name, so a shell engine kept past the switch-over would need those scripts kept beside their Go versions, with old tests to maintain for them. Today's release tool depends on parts of the old suite that the switch-over deletes, so keeping it means rewriting it. Either exclusion sends that part of the design back for rework before you sign.
2. **What a consumer has to do.** Install Go; run one pull in a session that does nothing else (the settings merge happens inside that pull). The CI templates we ship gain a Go setup step. After the pull, a new command lists every one of the consumer's own files that names a script we deleted, with the Go command or commands that replace it, or a note that nothing does, and the consumer's own session fixes them. A consumer's own script files, gate checks, overrides and tests can name our scripts today. Whatever runs a deleted script fails until it is fixed. An old test of ours that the consumer edited is skipped with a message on every push until deleted. A consumer that has not taken the switch-over by the time the kept files are removed has to pull twice. Every pull remains yours to authorize.
3. **One edit to the existing push hook.** You said zero work on the existing suite. The build phase makes one change to it: an added step in this repo's push hook that runs the Go tests, because that file is the only thing git runs at a push. No old test is edited at any point. Side effects: eighteen old tests re-run on every Go change, because they declare everything under `core/` or `core/scripts/` as input, and no build push can skip the whole suite. Whether any old test's recorded process count moves when Go files are added is not settled by reading; the first build release shows it.
4. **The shell is frozen during the build.** No shell fix is planned. One you order has to be made twice, in the shell and in the Go.
5. **Behaviour is rebuilt from need.** Something a shell script does today that no caller relies on is not rebuilt, and no list is kept of what was left out.
6. **Around the switch-over.** While it is prepared, no release lands on this repo that touches the files being reworded. After it, no branch cut before it can be pushed. I write the new text of CLAUDE.md and the rulebooks, and close or reword the open backlog entries and plans whose subject is deleted. That is my commitment as lead, not a line of the design: you see that text before the switch-over is pushed.

## Status

Signed by the operator on 2026-12-24 with choice A (refuse). This is the presentation as it was put to the operator, with the name of a consumer project and the counts taken from it removed.
