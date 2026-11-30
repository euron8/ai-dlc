#!/usr/bin/env python3
"""Runs of sprint-integration-check.sh in graph's s324 window, by mode, with what each printed (BL-1189 item 13).

Read-only over ~/.claude/projects/-Users-n8-git-graph. A RUN is a paired, in-window Bash call whose command has the
script at a command position (start, after ; & | ( newline, after `then`/`do`/`bash`/`sh`, or after VAR=value) and
whose segment does not begin with a reading tool (grep, sed, cat, head, tail, ls, wc, find, git, echo, bash -n);
`--help` calls are counted apart. A call that only NAMES the script is a mention, printed as the control.
A backgrounded run's own output is not in its tool result, so its RESULT line is unknown from the call alone;
the later reads of those outputs are listed (lines carrying RESULT, SUITE-SUMMARY, SCRIPT_EXIT or suite_exit).
Usage: python3 -I sic_runs.py
"""
import glob, json, os, re, time

P = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
LO, HI = "2026-11-20T04:17:36", "2026-11-29T22:00:00"
T0 = time.mktime((2026, 11, 19, 0, 0, 0, 0, 0, -1))
INV = re.compile(r"(?:^|[;&|(\n]\s*|\bthen\s+|\bdo\s+|\bbash\s+|\bsh\s+|[A-Z_]+=\S+\s+)"
                 r"(?:[\w./$\"{}-]*/)?sprint-integration-check\.sh(?=\s|$)")
READERS = re.compile(r"\s*(grep|sed|cat|head|tail|ls|wc|find|git|echo|bash -n)\b")


def is_inv(cmd):
    for m in INV.finditer(cmd):
        seg = re.split(r"[;&|\n]", cmd[:m.end()])[-1]
        if READERS.match(seg):
            continue
        return True
    return False


files = [f for f in glob.glob(P + "/*.jsonl") + glob.glob(P + "/*/subagents/*.jsonl") if os.path.getmtime(f) >= T0]
mentions, runs, helps, later = 0, [], 0, []
for f in files:
    pend = {}
    for line in open(f, errors="replace"):
        if '"tool_use"' not in line and '"tool_result"' not in line:
            continue
        try:
            r = json.loads(line)
        except Exception:
            continue
        ts = r.get("timestamp") or ""
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list):
            continue
        for b in c:
            if not isinstance(b, dict):
                continue
            if b.get("type") == "tool_use" and b.get("name") == "Bash":
                i = b.get("input") or {}
                pend[b["id"]] = (ts, i.get("command", "") or "", bool(i.get("run_in_background")))
            elif b.get("type") == "tool_result" and b.get("tool_use_id") in pend:
                ts0, cmd, bg = pend.pop(b["tool_use_id"])
                if not (LO <= ts0 < HI):
                    continue
                x = b.get("content")
                if isinstance(x, list):
                    x = " ".join(y.get("text", "") for y in x if isinstance(y, dict))
                x = x or ""
                if "sprint-integration-check" in cmd:
                    mentions += 1
                    if is_inv(cmd):
                        if "--help" in cmd:
                            helps += 1
                        else:
                            runs.append((ts0, os.path.basename(f)[:8], "--suite" in cmd, bg, bool(b.get("is_error")), x))
                        continue
                if re.search(r"RESULT (PASS|FAIL)|SCRIPT_EXIT|suite_exit", x) and ("integration" in cmd or "tasks/" in cmd):
                    later.append((ts0, os.path.basename(f)[:8],
                                  [ln[:120] for ln in x.split("\n") if re.search(r"^RESULT |SCRIPT_EXIT|suite_exit", ln)][:4]))
runs.sort()
print("transcripts scanned:", len(files))
print("control, paired in-window Bash calls NAMING the script (mentions):", mentions)
print("--help calls:", helps)
print("runs:", len(runs), "| with --suite:", sum(r[2] for r in runs), "| without:", sum(not r[2] for r in runs),
      "| backgrounded:", sum(r[3] for r in runs), "| errored:", sum(r[4] for r in runs))
for mode in (True, False):
    sel = [r for r in runs if r[2] is mode]
    print("  %s: %d runs; own output holds a `RESULT PASS` line: %d; `RESULT FAIL`: %d" % (
        "--suite" if mode else "no --suite", len(sel),
        sum(bool(re.search(r"(^|\n)RESULT PASS", r[5])) for r in sel),
        sum(bool(re.search(r"(^|\n)RESULT FAIL", r[5])) for r in sel)))
for r in runs:
    o = r[5]
    tag = "PASS" if re.search(r"(^|\n)RESULT PASS", o) else "FAIL" if re.search(r"(^|\n)RESULT FAIL", o) else "-"
    print(r[0][:19], r[1], "suite" if r[2] else "nosuite", "bg" if r[3] else "fg", "E" if r[4] else " ", tag)
print("later reads of run outputs (lines with RESULT / SCRIPT_EXIT / suite_exit):")
for x in sorted(later):
    print(" ", x[0][:19], x[1], x[2])
