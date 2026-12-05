import json, glob, os, re
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
UNITS = ["e201e5fc", "2613b5ec", "21a8328e", "6f6d316f", "bb2caaf5", "bc951132", "f4f0c775", "02fa396f", "e1805468", "038453ec"]
VR = re.compile(r"(?:self-update|reconcile distribution) 0\.1\d\d\d\.0 → (0\.1\d\d\d\.0)")
for u in UNITS:
    for p in glob.glob(ROOT + "/" + u + "*.jsonl"):
        first = None; got = None; br = None
        for line in open(p, errors="replace"):
            if '"timestamp"' not in line: continue
            r = json.loads(line)
            t = r.get("timestamp")
            if not t: continue
            if first is None: first = t; br = r.get("gitBranch")
            g = ((r.get("attachment") or {}).get("context") or {}).get("gitStatus")
            if g:
                m = VR.search(g); got = (t, m.group(0) if m else "no-version-in-gitStatus"); break
        print(u, "first", first, "branch", br, "session-start gitStatus newest engine commit:", got)
