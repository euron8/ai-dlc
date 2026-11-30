"""usage: harness.py <BL-id> <mode> <verdict-line-or-> ; builds docs/backlog.md in the scratch clone from HEAD with the draft inserted
before the entry's Step: line (plus a LANDED stamp, and a Verdict line when given), then runs the efficiency arms.
modes: ok | noscript (script paths removed) | shape (the word token-equivalent removed) | nofigs (before/after/'to' removed)"""
import re, subprocess, sys, os, shutil
SP = "/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/outcome-c.aBEUe3/"
R = open(SP + "clone.path").read().strip()
bl, mode, verdict = sys.argv[1], sys.argv[2], sys.argv[3]
subprocess.run(["git", "-C", R, "checkout", "-q", "--", "docs/backlog.md"], check=True)
subprocess.run(["git", "-C", R, "update-ref", "refs/remotes/origin/main", "70c7de7bb"], check=True)
# the scratch scripts the drafts name, copied where a commit would put them
d = R + "/docs/analysis/pipeline-efficiency-s324-outcomes-b273/scripts"
os.makedirs(d, exist_ok=True)
for f in ("collect.py", "an1.py", "an3.py", "steps_push.py", "rv.sh", "upd.py", "upd2.py", "pulls.sh", "groups.py", "late.py", "plan.py", "g2.sh"):
    shutil.copy(SP + f, d + "/" + f)
para = open(SP + "drafts/" + bl + ".txt").read().strip()
if mode == "noscript":
    para = re.sub(r"[A-Za-z0-9_./-]+\.(py|sh)", "SCRIPT", para)
elif mode == "shape":
    para = para.replace("token-equivalent", "token equivalence")
elif mode == "nofigs":
    para = re.sub(r"\b[Bb]efore\b", "earlier", para); para = re.sub(r"\b[Aa]fter\b", "later", para)
    para = re.sub(r"(\$?[0-9][0-9.,]*( ?[a-z%]{1,4})?) to (\$?[0-9])", r"\1 and \3", para)
f = R + "/docs/backlog.md"
lines = open(f).read().split("\n")
s = next(i for i, l in enumerate(lines) if l.startswith("## " + bl + " "))
e = next((i for i in range(s + 1, len(lines)) if lines[i].startswith("## BL-")), len(lines))
st = next(i for i in range(e - 1, s, -1) if lines[i].startswith("Step:"))
ins = [para, ""] if mode == "partial" else ["**LANDED (v0.1282.0).** harness stamp, not a proposal.", "", para, ""]
if verdict != "-": ins += [verdict, ""]
lines[st:st] = ins
open(f, "w").write("\n".join(lines))
print("entry %s lines %d-%d; Step line moved to %d; mode %s; verdict %s; paragraph bytes %d" % (bl, s + 1, e, st + 1 + len(ins), mode, verdict, len(para)))
