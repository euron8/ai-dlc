import os, pickle, collections, re
D = os.path.dirname(os.path.abspath(__file__))
C, ids, inp, out, T = pickle.load(open(D + "/s327.pkl", "rb"))
calls = pickle.load(open(D + "/lib.pkl", "rb"))[0]
bym = collections.defaultdict(list)
for i, m in ids.items():
    if i in inp: bym[m].append(i)
SC = re.compile(r"scripts/ai-dlc/([\w.-]+?)\.sh")
def script(i):
    n, a, s, t = inp[i]
    if n != "Bash": return None
    f = SC.findall(a.get("command", ""))
    return f[0] if f else None
def denier(t):
    m = re.search(r"post-compact recovery", t)
    if m: return "hook:post-compact-recovery"
    if "dispatch guard" in t: return "hook:dispatch-guard(brief lacks Deliverable)" if "Deliverable" in t else "hook:dispatch-guard(other)"
    if "context-mode:" in t: return "hook:context-mode read size"
    if "steering budget" in t: return "hook:steering-budget(timeout)"
    if "too old to run" in t: return "harness:heredoc on bash 3.2"
    if "commit-inflight" in t: return "hook:commit-inflight"
    if "ask-shape" in t: return "hook:ask-shape"
    if "written only by" in t: return "hook:snapshot-write-guard"
    if "InputValidationError" in t: return "harness:input validation"
    if "hook error" in t: return "hook:other(" + re.sub(r"\W+", " ", t.split("hook error:")[1][:30]).strip() + ")"
    return None
def refusal(i):
    """source name if the call was refused / failed a check, else None"""
    if i not in out: return None
    t, e, _ = out[i]
    d = denier(t) if e else None
    if d: return d
    sc = script(i)
    for l in t.split("\n")[:60]:
        if re.match(r"\s*((?:[\w-]+: )?(?:FAIL|REFUSED|REFUSE)\b|FAIL \(|snapshot-update: (?:refused|REFUSED)|held-stories: FAIL)", l):
            if sc: return "script:" + sc
            m = re.match(r"\s*([\w-]+): ", l)
            return "script:" + m.group(1) if m else "script:(unnamed)"
    if e: return "error:" + (sc or inp[i][0])
    return None
def kind(i):
    n, a, s, t = inp[i]
    fp = str(a.get("file_path") or a.get("path") or a.get("file") or "")
    cmd = str(a.get("command") or a.get("code") or a.get("queries") or "")
    blob = fp + " " + cmd
    sc = script(i)
    if "pipeline-paused.flag" in blob: return "d2 pause-flag"
    if "postcompact-digest" in blob: return "f post-compact recovery"
    if fp.endswith(".output") or re.search(r"/private/tmp/claude-\d+/.*\.output", blob): return "b reading deliverables/subject"
    if n == "Agent" or n == "SendMessage": return "a dispatch"
    if sc in ("gen-round-briefs", "render-brief", "partition-subject", "partition-document", "strategy-rows"): return "a dispatch"
    if sc in ("wait-for-deliverable",) or n in ("Monitor", "ListAgents") or re.match(r"\s*sleep\b", cmd): return "w wait/poll"
    if n == "TaskStop": return "w wait/poll"
    if n == "AskUserQuestion": return "g operator"
    if "mcp__advisor" in n: return "v advisor"
    if "push-candidate" in blob or "pipeline-improvement" in blob or "ai-dlc-push" in blob: return "i push-candidate/engine"
    if sc == "snapshot-update" or "pipeline-snapshot" in blob or re.search(r"changelog|escalation|handoff\.md|conversation-log|decision", fp, re.I) or sc in ("requirements-bookkeeping", "sprint-status", "rotate-snapshot-archive", "architecture-prenonce") : return "d record bookkeeping"
    if n in ("Bash",) and re.search(r"^\s*date\b", cmd) and len(cmd) < 120: return "d record bookkeeping"
    if sc in ("join-remediator-shards", "merge-adversarial-shards", "verdict", "adversarial-verdict", "extract-findings", "content-seal", "architecture-close", "gate-run", "gate-checkpoint", "gate-slice", "handoff-run", "era-token") or (sc or "").startswith("validate-") or sc in ("check-owed-derivations", "resolve-cited-paths", "strategy-self-check"): return "c joins/gates/validators"
    if re.search(r"changelog|escalation", blob, re.I) and n in ("Edit", "Write"): return "d record bookkeeping"
    if n in ("Edit", "Write"):
        if re.search(r"brief|dispatch", fp, re.I): return "a dispatch"
        if "/memory/" in fp: return "i push-candidate/engine"
        if re.search(r"/scripts/|/\.claude/|validate|hook", fp): return "i push-candidate/engine"
        return "h lead-authored edit"
    if re.search(r"scripts/ai-dlc/|\.claude/(hooks|skills|schemas|rules|settings)|steps/[\w-]+\.md", blob):
        if re.search(r"steps/[\w-]+\.md|SKILL\.md", blob) and not re.search(r"scripts/ai-dlc|hooks", blob): return "r reading step/role/skill prose"
        return "i push-candidate/engine"
    if re.search(r"SKILL\.md|roles/|postcompact-digest|/rules/|_gate-procedures", blob): return "r reading step/role/skill prose"
    if re.search(r"_bmad-output|docs/|SPEC|prd|architecture|stor|review|repair|adversar", blob, re.I):
        if re.search(r"brief", fp, re.I): return "a dispatch"
        return "b reading deliverables/subject"
    if n == "Bash" and re.search(r"^\s*(cd [^;&|]+(&&|;)\s*)?git\b", cmd): return "j git"
    if "ctx_search" in n or n == "ToolSearch": return "f/r search for cut output"
    return "z other"
ORDER = sorted(calls, key=lambda m: (calls[m]["u"], calls[m]["i"]))
ORDER = [m for m in ORDER if m in C]
CL = {}; prev = {}
ref = {}
for m in ORDER:
    c = C[m]; u = c["u"]
    if c["cls"] == "compaction-recovery": k = "f post-compact recovery"
    elif bym[m]:
        ks = [kind(i) for i in bym[m]]
        k = ks[0]
    else: k = "t text-only (" + prev.get(u, "?")[:1] + ")"
    rs = [refusal(i) for i in bym[m]]; rs = [r for r in rs if r]
    if rs: ref[m] = rs[0]
    CL[m] = k
    if not k.startswith("t "): prev[u] = k
# repair spans: after a refused call of script S, calls until the next non-refused run of S (hooks: the next non-refused call of the same tool); cap 12
span = {}
seq = collections.defaultdict(list)
for m in ORDER: seq[C[m]["u"]].append(m)
for u, L in seq.items():
    for x, m in enumerate(L):
        if m not in ref or m in span: continue
        src = ref[m]; span[m] = src
        if CL[m].startswith("f "): continue
        tool = inp[bym[m][0]][0]; sc = script(bym[m][0])
        tail = []; done = False
        for n in L[x + 1: x + 13]:
            if CL[n].startswith("f "): break
            tail.append(n)
            if any((sc and script(i) == sc and not refusal(i)) or (not sc and inp[i][0] == tool and not refusal(i)) for i in bym[n]):
                done = True; break
        if done:
            for n in tail: span.setdefault(n, src)
def secs(m): return T.get(m, [0, 0, 0])
def table(key, keys, title, top=40):
    g = collections.defaultdict(lambda: [0, 0.0, 0.0, 0.0])
    for m in keys:
        a = g[key(m)]; a[0] += 1
        for j in range(3): a[j + 1] += secs(m)[j] / 3600
    print("==", title)
    for k, a in sorted(g.items(), key=lambda kv: -(kv[1][1] + kv[1][2] + kv[1][3]))[:top]:
        print("  %-48s calls %5d model %.2fh tool %.2fh other %.2fh" % (k, a[0], a[1], a[2], a[3]))
table(lambda m: CL[m], ORDER, "class, every s327 lead call (first tool decides; refused calls stay in their class)")
table(lambda m: ("e refusal+repair" if (m in span and not CL[m].startswith("f ")) else CL[m]), ORDER, "class with refused calls and their repair spans moved into e")
table(lambda m: span[m], list(span), "e: refusal source (refused call + calls until it next succeeded, cap 12)")
table(lambda m: ref[m], list(ref), "refused calls only, by source", 30)
def st(m): return C[m]["step"].split("[")[0]
g = collections.defaultdict(lambda: collections.defaultdict(float)); n = collections.defaultdict(collections.Counter)
for m in ORDER:
    k = "e" if (m in span and not CL[m].startswith("f ")) else CL[m][0]
    g[st(m)][k] += sum(secs(m)) / 3600; n[st(m)][k] += 1
print("== step x class: hours(calls)")
for s in sorted(g, key=lambda s: -sum(g[s].values())):
    print(" ", s, " ".join("%s %.2f(%d)" % (k, v, n[s][k]) for k, v in sorted(g[s].items())))
for k in ("z other", "b reading deliverables/subject", "h lead-authored edit", "i push-candidate/engine", "c joins/gates/validators", "d record bookkeeping", "a dispatch"):
    ex = collections.Counter()
    for m in ORDER:
        if CL[m] == k and bym[m]:
            nm, a, s, t = inp[bym[m][0]]
            v = str(a.get("file_path") or a.get("command") or a.get("code") or a.get("description") or "")
            v = script(bym[m][0]) or (os.path.basename(v) if nm in ("Read", "Edit", "Write") else v[:45])
            ex[(nm[:12], re.sub(r"\d+", "N", v.replace("\n", " ")))] += 1
    print("-- sample", k, ex.most_common(12))
pickle.dump((CL, span, ref, bym), open(D + "/cls.pkl", "wb"))
