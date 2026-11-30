import json, re, statistics
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3/"
FAM = re.compile(r"(?:pytest|npm (?:run )?\w+|npx \w+|[\w.-]+\.sh|git (?:push|fetch|merge|pull|rebase|commit|log|diff|status|worktree)|cargo \w+|python3? -m \w+|sleep|until|while)")
rows = [json.loads(l) for l in open(D + "calls.jsonl")]
def fam(c):
    m = FAM.findall(c); return re.sub(r"^.*/", "", m[0]) if m else ""
P = [r for r in rows if r["kind"] == "lead" and fam(r["cmd"]) == "git push" and "ai-dlc-update" not in (r["first"] or "")]
def st(L):
    if not L: return "0"
    t = [x["lat"] for x in L]
    return f"n={len(L)} sum {sum(t):.0f} s median {statistics.median(t):.0f} max {max(t):.0f}"
for name, a, b in (("s323", "2026-11-12T13:45:38", "2026-11-20T04:17:36"), ("s324", "2026-11-20T04:17:36", "2026-11-29T21:59:58"),
                   ("s324 before 0.1265.0", "2026-11-20T04:17:36", "2026-11-27T01:43:00"), ("s324 from 0.1265.0", "2026-11-27T01:43:00", "2026-11-29T21:59:58")):
    L = [r for r in P if a <= r["ts"][:19] < b]
    fg = [r for r in L if not r["bg"] and not r["err"] and r["lat"] >= 20]
    print(name, "| pipeline-session lead pushes:", len(L), "| foreground non-error >=20 s (hook ran):", st(fg), "| errors:", sum(r["err"] for r in L), "| background:", sum(r["bg"] for r in L))
print("control: any-push rows", len([r for r in rows if fam(r["cmd"]) == "git push"]), "; absent token rows", len([r for r in rows if "zzq-no-such-9" in r["cmd"]]))
