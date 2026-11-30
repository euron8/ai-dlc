timeline reader scripts (sprint 324). Run: bash run.sh (uses python3 -I; args = OUT dir, engine-timeline.txt)
steps_engine.py -> steps_engine.out : per step (gate-validation[x] folded into x) first/last UTC, lead segment count, lead-active h, share per installed engine
  engine = version at the branch reconcile commit; 0.1195.0 assumed from 2026-11-21T01:17:05Z; active spread evenly over each segment's first-to-last
sessions.py -> sessions.out : every sprint-324 lead session with kind (P pipeline=ai-dlc/bmad-spec skill, U update=ai-dlc-update, O other), active h, op_wait h, compactions;
  totals by kind, compactions, op_wait total, per-UTC-day [active, op_wait, agent_wait]
run.sh : runs both and prints the check lines
Inputs: scratchpad/out.efQCR6/{segs,units}.jsonl, scratchpad/engine-timeline.txt
Reproduced: 57 sessions 15/32/10; 57.9/19.6/0.9 h; compactions 89 pipeline / 100 all; op_wait 83.5 h
Step lead-active totals match: implementation 28.9, stories 9.7, architecture 5.3, coe 3.6, requirements 2.9, handoff 2.4, retro 1.8, sprint-review 1.3, deploy 1.2, route 0.8
Note: steps_engine TOTAL 58.04 h is non-pre-step lead active (includes s323-tail retro/deploy segments)
