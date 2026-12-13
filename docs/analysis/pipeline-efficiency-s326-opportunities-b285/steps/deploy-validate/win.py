"""win.py <calls.tsv> <t0> <t1> : stats of tool calls in a step window (dedupe the -1s rewrite duplicates)."""
import sys, re, collections
f, t0, t1 = sys.argv[1:4]
rows = []
for l in open(f):
    p = l.rstrip("\n").split("\t")
    if len(p) < 7 or not (t0 <= p[0] <= t1):
        continue
    rows.append(p)
tools = collections.Counter(r[3] for r in rows if r[2] != "-1")
print("tool counts (secs!=-1):", dict(tools.most_common(12)))
asks = [r for r in rows if r[3] == "AskUserQuestion"]
print("AskUserQuestion:", [(r[0][11:16], int(r[2])) for r in asks])
adv = [r for r in rows if r[3] == "mcp__advisor__consult"]
print("advisor consults:", len(adv), "secs", sum(max(0, int(r[2])) for r in adv))
pushes = [r for r in rows if r[3] == "Bash" and re.search(r'git (-C \S+ )?push', r[5]) and not r[5].startswith('{"command": "cd ')]
print("git push calls:", [(r[0][11:19], int(r[2]), "bg" if "run_in_background" in r[5] else "fg") for r in pushes])
sl = [r for r in rows if r[3] == "Bash" and int(r[2]) >= 90]
print("Bash >=90s:", [(r[0][11:19], int(r[2])) for r in sl])
ag = [r for r in rows if r[3] == "Agent"]
print("Agent calls:", len(ag))
cm = [r for r in rows if r[3] == "Bash" and re.search(r'git (-C \S+ )?commit', r[5]) and not r[5].startswith('{"command": "cd ')]
print("git commit calls:", len(cm))
