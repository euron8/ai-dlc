import json, re, statistics, collections
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3/"
FAM = re.compile(r"(?:pytest|npm (?:run )?\w+|npx \w+|[\w.-]+\.sh|git (?:push|fetch|merge|pull|rebase|commit|log|diff|status|worktree)|cargo \w+|python3? -m \w+|sleep|until|while)")
rows = [json.loads(l) for l in open(D + "calls.jsonl")]
def fam(cmd):
    m = FAM.findall(cmd)
    return re.sub(r"^.*/", "", m[0]) if m else (cmd.split()[0] if cmd.split() else "?")
for r in rows: r["fam"] = fam(r["cmd"])
WINS = {"s322-hand(control)": ("2026-11-09T00:00:00Z", "2026-11-13T08:00:00Z"),
        "s323": ("2026-11-12T13:45:38.211Z", "2026-11-20T04:17:36.019Z"),
        "s324": ("2026-11-20T04:17:36.019Z", "2026-11-29T21:59:58.036Z")}
def sel(kind, famname, w, errs=True):
    a, b = WINS[w]
    return [r for r in rows if r["kind"] == kind and r["fam"] == famname and a <= r["ts"] < b and (errs or not r["err"])]
def st(L):
    if not L: return "0 calls"
    t = [x["lat"] for x in L]
    return f"{len(L)} calls, {sum(t)/len(t):.1f} s a call (median {statistics.median(t):.1f}, max {max(t):.0f}), {sum(t)/3600:.2f} h, errors {sum(x['err'] for x in L)}, bg {sum(x['bg'] for x in L)}"
print("== BL-1168 families (subagent), all calls incl. errors | non-error")
for fm in ("validate-spawn-ledger.sh", "wait-for-deliverable.sh", "test-pytest-admission.sh"):
    for w in WINS:
        print(f"{fm:28} {w:20} ALL {st(sel('sub', fm, w))}")
        print(f"{'':28} {'':20} OK  {st(sel('sub', fm, w, False))}")
print("== BL-1168 wait-for-deliverable by mode (sub, non-error)")
for w in ("s322-hand(control)", "s323", "s324"):
    L = sel("sub", "wait-for-deliverable.sh", w, False)
    c = collections.defaultdict(list)
    for x in L:
        m = re.search(r"--(complete|mark-repair|mark|check-part)\b", x["cmd"])
        c[m.group(1) if m else "bare-wait"].append(x["lat"])
    print(w, {k: (len(v), round(sum(v), 0), round(sum(v) / len(v), 1)) for k, v in sorted(c.items())})
print("== BL-1168 validate-spawn-ledger also in LEAD transcripts")
for w in WINS: print(w, "lead", st(sel("lead", "validate-spawn-ledger.sh", w)))
print("== BL-1167 lead git push (family key)")
for w in WINS:
    L = sel("lead", "git push", w)
    print(w, "ALL", st(L))
    print(w, "OK ", st([x for x in L if not x["err"]]))
    pipe = [x for x in L if (x["first"] or "").lstrip().startswith(("/ai-dlc ", "/ai-dlc\n", "<command-message>ai-dlc<")) or "ai-dlc-update" not in (x["first"] or "")]
    upd = [x for x in L if "ai-dlc-update" in (x["first"] or "")]
    print(w, "  update-session pushes:", st(upd))
    print(w, "  other (pipeline) pushes:", st([x for x in L if x not in upd]))
    fg = [x for x in L if not x["bg"] and not x["err"] and x["lat"] >= 20]
    print(w, "  foreground ok >=20s (hook ran):", st(fg))
