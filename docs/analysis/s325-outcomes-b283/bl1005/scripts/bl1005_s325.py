"""BL-1005 s325 reading (batch 283). Read-only.

usage: python3 -I bl1005_s325.py <graph clone> <ref> <sprint> <spawns.jsonl> [<transcripts root>]

1. Every shards/stories-p<N> and shards/stories-p<N>-held dir of the sprint at <ref>. For each pass N>=2 a part shard
   (cross.md excluded) is UNCHANGED-TEXT when its `artifact_sha:` equals the sha of the SAME STORY (keyed by the
   `artifact:` basename) in pass N-1 (main dir plus held dir of N-1). The ordinal comparison of
   adversarial_yield.py:355-361 / bl1005_unchanged.py is printed beside it as a second key.
2. C/M per shard by the `### ... CRITICAL|MAJOR` heading rule (adversarial_yield.py:48) and the provenance
   findings_critical / findings_major fields.
3. Price: sprint spawns (any step, role adversary) whose FIRST user prompt names `stories-p<N>/<NN>.md` (or `stories-p<N>-held/`).
"""
import glob, json, os, re, subprocess, sys

g, ref, sprint, spawns = sys.argv[1:5]
TR = sys.argv[5] if len(sys.argv) > 5 else os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
P = "_bmad-output/planning-artifacts/s%s/shards" % sprint
HEAD = re.compile(r"^### .*\b(CRITICAL|MAJOR)\b")
IMPOSSIBLE = "QZXV-NO-SUCH-TOKEN-B283-1005"

def git(*a):
    return subprocess.run(["git", "-C", g] + list(a), capture_output=True, check=True).stdout.decode("utf-8", "replace")

def ls(d):
    return [n for n in git("ls-tree", "--name-only", ref, d + "/").split("\n") if n.endswith(".md")]

dirs = sorted(n for n in git("ls-tree", "-d", "--name-only", ref, P + "/").split("\n")
              if re.search(r"/stories-p\d+(-held)?$", n))
print("dirs:", [(os.path.basename(d), len(ls(d))) for d in dirs])
print("impossible dir %s/stories-p9-NOSUCH files: %d" % (P, len(ls(P + "/stories-p9-NOSUCH"))))

def field(t, k):
    m = re.search(r"^%s: (\S+)" % k, t, re.M)
    return m.group(1) if m else None

passes = {}
for d in dirs:
    m = re.search(r"/stories-p(\d+)(-held)?$", d); p = int(m.group(1))
    for n in ls(d):
        t = git("show", "%s:%s" % (ref, n)); f = os.path.basename(n)
        passes.setdefault(p, []).append(dict(cross=(f == "cross.md"),
            p=p, dir=os.path.basename(d), f=f, story=os.path.basename(field(t, "artifact") or "?"),
            sha=field(t, "artifact_sha"), cm=sum(1 for l in t.split("\n") if HEAD.match(l)),
            crit=field(t, "findings_critical"), major=field(t, "findings_major"), verdict=field(t, "verdict")))

# spawns: first user prompt of each sprint spawn
rows = [json.loads(l) for l in open(spawns)]
rows = [r for r in rows if str(r["sprint"]) == str(sprint)]
path_of = {os.path.basename(p)[:-6]: p for p in glob.glob(TR + "/*/subagents/*.jsonl")}
def first_prompt(u):
    p = path_of.get(u)
    if not p: return None
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        if r.get("type") == "user":
            c = r["message"].get("content")
            if isinstance(c, list): c = " ".join(x.get("text", "") for x in c if isinstance(x, dict))
            return c or ""
    return ""
fp = {r["unit"]: first_prompt(r["unit"]) for r in rows}
print("sprint %s spawns %d, with transcript %d" % (sprint, len(rows), sum(1 for v in fp.values() if v is not None)))
def match(tok):
    return [r for r in rows if fp.get(r["unit"]) and tok in fp[r["unit"]]]
print("impossible token %s matches %d spawns" % (IMPOSSIBLE, len(match(IMPOSSIBLE))))

grand = [0, 0.0, 0.0, 0]
for p in sorted(passes):
    sh = passes[p]
    pm = []
    for s in sh:
        tok = "stories-p%d/%s" % (p, s["f"])  # dispatch path; a held shard was dispatched to stories-pN/ and moved
        # exclude a dispatcher / fan-in prompt that names more than one shard path of this pass
        ms = [r for r in match(tok) if r.get("role") == "adversary" and len(set(re.findall(r"stories-p%d(?:-held)?/(\d\d|cross)\.md" % p, fp[r["unit"]]))) == 1]
        s["spawns"] = ms; pm.extend(ms)
    nm = sum(1 for s in sh if len(s["spawns"]) == 1)
    multi = [(s["dir"], s["f"], len(s["spawns"])) for s in sh if len(s["spawns"]) != 1]
    print("p%d: %d shard files incl cross (%s); C/M headings %d; spawns matched %d (shards with exactly 1: %d; other: %s); pass $%.2f %.3f h %.1fM tok" % (
        p, len(sh), ",".join(sorted(set(s["dir"] for s in sh))), sum(s["cm"] for s in sh), len(pm), nm, multi,
        sum(r["usd"] for r in pm), sum(r["minutes"] for r in pm) / 60, sum(r["tok"] for r in pm) / 1e6))
    for r in pm: print("      spawn %s %s step=%s %s $%.3f %.1f min tok %d | %s" % (r["unit"][:14], r["start"][:16], r["step"], r["model_ran"], r["usd"], r["minutes"], r["tok"], r.get("description")))
    if p - 1 in passes:
        prev_story = {s["story"]: s["sha"] for s in passes[p - 1] if not s["cross"]}
        prev_ord = {s["f"]: s["sha"] for s in passes[p - 1] if s["dir"].endswith("p%d" % (p - 1)) and not s["cross"]}
        same = [s for s in sh if not s["cross"] and s["sha"] and s["sha"] == prev_story.get(s["story"])]
        same_ord = [s for s in sh if not s["cross"] and s["sha"] and s["sha"] == prev_ord.get(s["f"])]
        sh = [s for s in sh if not s["cross"]]
        print("   p%d unchanged since p%d, keyed by story: %d of %d: %s" % (p, p - 1, len(same), len(sh), [(s["dir"], s["f"], s["story"]) for s in same]))
        print("   p%d unchanged since p%d, keyed by ordinal (bl1005_unchanged.py): %d of %d" % (p, p - 1, len(same_ord), len(sh)))
        for s in same:
            sp = s["spawns"]
            print("     %s/%s %s: headings C/M %d, provenance critical %s major %s verdict %s | spawns %d %s $%.3f %.3f h %.2fM tok" % (
                s["dir"], s["f"], s["story"], s["cm"], s["crit"], s["major"], s["verdict"], len(sp),
                ",".join(sorted(set(r["model_ran"] for r in sp))), sum(r["usd"] for r in sp), sum(r["minutes"] for r in sp) / 60, sum(r["tok"] for r in sp) / 1e6))
            grand[0] += 1; grand[1] += sum(r["usd"] for r in sp); grand[2] += sum(r["minutes"] for r in sp) / 60; grand[3] += s["cm"]
print("TOTAL unchanged-text shard reads p>=2: %d, $%.2f, %.3f spawn-hours, C/M %d" % tuple(grand))
