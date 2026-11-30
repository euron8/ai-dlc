import json, re, collections, statistics
D = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3/"
rows = [json.loads(l) for l in open(D + "calls2.jsonl")]
W = {"s322": ("2026-11-08T20:32:04.358Z", "2026-11-12T13:45:38.211Z"), "s323": ("2026-11-12T13:45:38.211Z", "2026-11-20T04:17:36.019Z"), "s324": ("2026-11-20T04:17:36.019Z", "2026-11-29T21:59:58.036Z")}
SCR = ["pull.sh", "emit-report.sh", "apply.sh", "deploy-validate-run.sh", "retro-close.sh", "retro-open.sh", "retro-gate.sh", "sprint-integration-check.sh", "sprint-review-seats.sh", "check-sprint-review-verdicts.sh", "gate-run.sh"]
print("executed (paired result, not is_error) lead+sub Bash calls whose command names the script; ok / all; seconds")
for sc in SCR:
    line = [sc]
    for w, (a, b) in W.items():
        L = [r for r in rows if a <= r["ts"] < b and re.search(re.escape(sc), r["cmd"])]
        ok = [r for r in L if not r["err"]]
        line.append(f"{w}: {len(ok)}/{len(L)} ({sum(r['lat'] for r in ok):.0f}s)")
    print("  ".join(line))
print("pull.sh modes in s324 (non-error):")
c = collections.Counter()
for r in rows:
    a, b = W["s324"]
    if a <= r["ts"] < b and "pull.sh" in r["cmd"] and not r["err"]:
        m = re.search(r"pull\.sh\s+(\w[\w-]*)", r["cmd"]); c[m.group(1) if m else "?"] += 1
print(dict(c))
print("update-session lead sessions using pull.sh in s324:", len({r["file"] for r in rows if a <= r["ts"] < b and "pull.sh" in r["cmd"] and r["kind"] == "lead"}))
print("negative control (absent script): ", sum(1 for r in rows if "zzq-no-such-script-9.sh" in r["cmd"]))
