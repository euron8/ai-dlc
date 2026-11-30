"""mk2.py <BL-id> <paragraph file> <out copy> <rename-first-verdict 0|1> <step token or -> <verdict line or -> [mutation]
Scratch copy of docs/backlog.md: stamps a LANDED line into the entry, optionally renames the entry's first `Verdict:` line to `Reading:`,
optionally adds a `Step:` line, appends the Verdict line and the Outcome paragraph before the entry's `verify:` line. Tree untouched.
mutation: none | no-script | no-seat | no-verdict | no-cite | bad-fell | no-tokens"""
import re, sys
bl, pf, out, ren, step, verdict = sys.argv[1:7]
mut = sys.argv[7] if len(sys.argv) > 7 else "none"
src = open("/Users/n8/git/ai-dlc-wt-273-efficiency/docs/backlog.md").read().split("\n")
para = open(pf).read().strip()
if mut == "no-script":
    para = re.sub(r"`docs/analysis/[^`]*\.(py|sh)`", "`roll`", para)
    para = para.replace("`bl804_scan.py`", "`scan`").replace("`wakes.py`", "`counter`")
if mut == "no-seat": para = re.sub(r"\bsubagent\b", "worker", para)
if mut == "no-cite": para = re.sub(r'(`core/skills/ai-dlc/steps/[^`]*\.md:\d+) "[^"]*"`', r'\1 "ZZ-ABSENT-PHRASE"`', para)
if mut == "no-tokens": para = re.sub(r"\d+(\.\d+)?M tokens", "n/a", para)
if mut == "bad-fell":
    if "did not fall" in verdict: verdict = verdict.replace("did not fall", "fell")
    else: para = para.replace("$41.3", "@@").replace("$26.5", "$41.3").replace("@@", "$26.5")
start = next(i for i, l in enumerate(src) if l.startswith("## " + bl + " "))
end = next(i for i in range(start + 1, len(src)) if src[i].startswith("## "))
if ren == "1":
    k = next(i for i in range(start, end) if src[i].startswith("Verdict:"))
    src[k] = "Reading:" + src[k][len("Verdict:"):]
ver = next(i for i in range(start, end) if src[i].startswith("verify:"))
ins = ["**LANDED (v0.1281.0).** test stamp in a scratch copy only.", ""]
if step != "-": ins += ["Step: " + step, ""]
if verdict != "-" and mut != "no-verdict": ins += [verdict, ""]
ins += [para, ""]
open(out, "w").write("\n".join(src[:ver] + ins + src[ver:]))
print("entry", start + 1, "-", end, "inserted at", ver + 1)
