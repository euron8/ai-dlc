"""mk.py <BL-id> <paragraph file> <verdict line or -> <out ledger copy> [mutation]
Copies docs/backlog.md, stamps `**LANDED (v0.1281.0).**` into the entry, inserts the Outcome paragraph (and the Verdict line before it) before the entry's `verify:` line.
mutation: none | no-script | no-before | no-seat | no-verdict"""
import re, sys
bl, pf, verdict, out = sys.argv[1:5]
mut = sys.argv[5] if len(sys.argv) > 5 else "none"
src = open("/Users/n8/git/ai-dlc-wt-273-efficiency/docs/backlog.md").read().split("\n")
para = open(pf).read().strip()
if mut == "no-script": para = para.replace("docs/analysis/pipeline-efficiency-s317-s322/scripts/resumes.py", "resumes").replace("docs/analysis/pipeline-efficiency-s317-s322/scripts/ask_split.py", "ask_split").replace("docs/analysis/pipeline-efficiency-s317-s320/scripts/roll.py", "roll")
if mut == "no-before": para = re.sub(r"\bbefore\b", "earlier", para)
if mut == "no-seat": para = re.sub(r"\bsubagent\b", "worker", para)
start = next(i for i, l in enumerate(src) if l.startswith("## " + bl + " "))
end = next(i for i in range(start + 1, len(src)) if src[i].startswith("## BL-"))
ver = next(i for i in range(start, end) if src[i].startswith("verify:"))
ins = ["**LANDED (v0.1281.0).** test stamp in a scratch copy only.", ""]
if verdict != "-" and mut != "no-verdict": ins += [verdict, ""]
ins += [para, ""]
new = src[:ver] + ins + src[ver:]
open(out, "w").write("\n".join(new))
print("inserted at line", ver + 1, "entry", start + 1, "-", end)
