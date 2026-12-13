"""gapcls.py <tt.txt> <t0> <t1>: split wall of a step window by what the lead was waiting for.
Each gap between consecutive timeline records is classed by the NEXT record:
 human = a user message that is not a notification/hook/system text; bashbg = task-notification with b-id;
 agent = task-notification / agent-message with a-id; compaction = continued-session record; lead = everything else (lead working or model latency)."""
import sys, re, datetime, collections
def P(ts): return datetime.datetime.strptime(ts[:19], "%Y-%m-%dT%H:%M:%S")
t0, t1 = sys.argv[2], sys.argv[3]
prev = None
acc = collections.Counter(); cnt = collections.Counter()
big = collections.defaultdict(list)
for l in open(sys.argv[1]):
    if l[:4] != "2026":
        continue
    ts = l[:19]
    if not (t0 <= ts <= t1):
        continue
    body = l[22:]
    if prev is not None:
        g = (P(ts) - P(prev)).total_seconds()
        role = l[20]
        if role == "u" and "<task-notification>" in body:
            m = re.search(r"<task-id>(.)", body)
            k = "agent-notice" if m and m.group(1) == "a" else "bash-bg-notice"
        elif role == "u" and "Another Claude session sent a message" in body:
            k = "agent-notice"
        elif role == "u" and "This session is being continued" in body:
            k = "compaction"
        elif role == "u" and not body.startswith("RESULT") and "Stop hook feedback" not in body and "<system-reminder>" not in body[:30]:
            k = "human"
        elif role == "u" and "Stop hook feedback" in body:
            k = "stop-hook"
        else:
            k = "lead-or-tool"
        if g >= 20:
            acc[k] += g; cnt[k] += 1
            big[k].append(g)
        else:
            acc["lead-or-tool(<20s gaps)"] += g
    prev = ts
tot = sum(acc.values())
for k, v in acc.most_common():
    print("%-28s %7.1f min  %3d gaps>=20s" % (k, v / 60, cnt.get(k, 0)))
print("total", round(tot / 60, 1), "min")
