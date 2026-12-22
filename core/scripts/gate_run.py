# gate_run.py -- every decision gate-run.sh makes. The shell wrapper resolves the root and
# runs this file; usage and the output grammar are in gate-run.sh's header.
import datetime
import glob
import json
import os
import re
import shlex
import subprocess
import sys

SELF = os.environ.get("GR_SELF") or os.path.dirname(os.path.abspath(__file__))
KINDS = ("script", "rule", "judgment", "multi", "lead")
COUNTS = ("native", "legacy", "-")
RES = ("PASS", "FAIL", "SKIP", "PENDING")
DEFAULT_TOKEN = "EXAMINED NOTHING"


class Exit(Exception):
    def __init__(self, code, msg=""):
        Exception.__init__(self, msg)
        self.code = code
        self.msg = msg


def die(code, msg):
    raise Exit(code, msg)


def utc_now():
    return datetime.datetime.now(datetime.timezone.utc)


def run(argv, cwd=None, env=None, timeout=1800):
    e = dict(os.environ)
    if env:
        e.update(env)
    p = subprocess.run(argv, cwd=cwd, env=e, stdin=subprocess.DEVNULL,
                       stdout=subprocess.PIPE, stderr=subprocess.STDOUT, timeout=timeout)
    return p.returncode, p.stdout.decode("utf-8", "replace")


# ------------------------------------------------------------------ arms file
def skill_dirs(root):
    return [os.path.join(root, ".claude/skills/ai-dlc"), os.path.join(root, "core/skills/ai-dlc")]


def find_skill_dir(root):
    for d in skill_dirs(root):
        if os.path.isdir(os.path.join(d, "gates")):
            return d
    die(2, "gate-run: no gates/ directory under .claude/skills/ai-dlc or core/skills/ai-dlc in %s" % root)


def load_arms(root, gate):
    if not re.match(r"^[a-z][a-z0-9-]*$", gate or ""):
        die(2, "gate-run: --gate %r is not a gate id" % gate)
    sd = find_skill_dir(root)
    path = os.path.join(sd, "gates", gate + ".arms")
    if not os.path.isfile(path):
        die(2, "gate-run: unknown gate id %r: no %s" % (gate, path))
    gtype, rows, seen = None, [], set()
    for n, line in enumerate(open(path, encoding="utf-8").read().split("\n"), 1):
        if not line.strip():
            continue
        m = re.match(r"^#\s*gate_type:\s*(\S+)\s*$", line)
        if m:
            gtype = m.group(1)
            continue
        if line.startswith("#"):
            continue
        f = line.split("\t")
        if len(f) < 4 or len(f) > 5:
            die(2, "gate-run: %s:%d: %d column(s), want 4 or 5" % (path, n, len(f)))
        cid, kind, arm, count = f[0], f[1], f[2], f[3]
        skips = []
        if len(f) == 5 and f[4].strip():
            m = re.match(r"^skip=([A-Za-z0-9_,-]+)$", f[4].strip())
            if not m:
                die(2, "gate-run: %s:%d: 5th column must be skip=<tok>[,<tok>]" % (path, n))
            skips = m.group(1).split(",")
        if kind not in KINDS or count not in COUNTS or not cid or cid in seen:
            die(2, "gate-run: %s:%d: bad kind %r, count %r or duplicate/empty id %r" % (path, n, kind, count, cid))
        if kind in ("judgment", "lead") and (arm != "-" or skips):
            die(2, "gate-run: %s:%d: a %s row carries arm '-' and no skip" % (path, n, kind))
        seen.add(cid)
        rows.append({"id": cid, "kind": kind, "arm": arm, "count": count, "skip": skips, "line": n})
    if gtype is None:
        die(2, "gate-run: %s has no '# gate_type:' header" % path)
    if not rows:
        die(2, "gate-run: %s declares no rows" % path)
    ids = {r["id"] for r in rows}
    for r in rows:
        if r["kind"] == "multi":
            tgt = r["arm"][1:] if r["arm"].startswith("@") else ""
            tr = [x for x in rows if x["id"] == tgt]
            if not tr or tr[0]["kind"] != "script":
                die(2, "gate-run: %s:%d: multi row %s must name a script row as @<row-id>" % (path, r["line"], r["id"]))
    return {"path": path, "gate_type": gtype, "rows": rows, "skill_dir": sd}


def map_titles(sd):
    t, tok = {}, DEFAULT_TOKEN
    p = os.path.join(sd, "enforcement-map.yaml")
    if os.path.isfile(p):
        cur = None
        for line in open(p, encoding="utf-8"):
            m = re.match(r'^  - id: "?([^"\s]+)"?\s*$', line)
            if m:
                cur = m.group(1)
                continue
            m = re.match(r"^    title: (.*)$", line)
            if m and cur:
                t[cur] = m.group(1).strip()
            m = re.match(r"^  token: (.+)$", line)
            if m:
                tok = m.group(1).strip()
    return t, tok


def slice_plan(root, gtype):
    rc, out = run(["bash", os.path.join(SELF, "gate-slice.sh"), "--type", gtype, "--root", root, "--format", "json"],
                  cwd=root)
    try:
        txt = out[out.index("{"):out.rindex("}") + 1]
        return json.loads(txt)
    except ValueError:
        die(2, "gate-run: gate-slice.sh could not derive the %s set: %s" % (gtype, out.strip()[:300]))


# ------------------------------------------------------------------ placeholders
# An arm's {NAME} is filled from cmd_arms's ctx: {ROOT} {SPRINT} {STEP} (the --step value) {BASE} {SHA}
# {TRANSCRIPT} {TRANSCRIPT_DIR} {SERIES} {STATE} {WORKTREE} {REVIEW}, plus {STORY} and {STORIES[:flag]} from --story.
# {REVIEW} is --review: gate-transition.sh's gate-1 code-review file for the story (an absolute path), or none / multi-index.
PH_GRAMMAR = {
    "SPRINT": r"[0-9]+", "SHA": r"[0-9a-f]{7,64}", "BASE": r"[0-9a-fA-F]{7,64}|[A-Za-z0-9_./~^-]+",
    "NONCE": r"[a-z-]+-[0-9]{8}T[0-9]{6}Z", "WORKTREE": r"/[A-Za-z0-9_./+@:~-]+",
    "STEP": r"[A-Za-z0-9_.-]+\.md", "REVIEW": r"none|multi-index|/[A-Za-z0-9_./+@:~-]+\.md",
}


def ph_ok(name, val):
    if val == "" or val.startswith("-") or "\n" in val or "\0" in val:
        return False
    g = PH_GRAMMAR.get(name)
    return re.fullmatch(g, val) is not None if g else True


def build_argv(row, ctx, story=None):
    try:
        words = shlex.split(row["arm"])
    except ValueError as e:
        die(2, "gate-run: row %s: arm does not split: %s" % (row["id"], e))
    if not words:
        die(2, "gate-run: row %s: empty arm" % row["id"])
    first = words[0]
    if "/" in first or ".." in first:
        die(2, "gate-run: row %s: first word %r must be a bare script name" % (row["id"], first))
    vals = dict(ctx)
    if story is not None:
        vals["STORY"] = story
    out = []
    for w in words:
        ms = re.fullmatch(r"\{STORIES(?::(-{1,2}[a-z][a-z-]*))?\}", w)
        if ms:
            lst = ctx.get("STORIES") or []
            if not lst:
                die(2, "gate-run: row %s: {STORIES} has no story file" % row["id"])
            for st_ in lst:
                if not ph_ok("STORY", st_):
                    die(2, "gate-run: row %s: story path outside its grammar: %r" % (row["id"], st_))
                out.extend(([ms.group(1)] if ms.group(1) else []) + [st_])
            continue
        def sub(m):
            name = m.group(1)
            if name not in vals or vals[name] in (None, ""):
                if row.get("ext_entry"):
                    die(2, "gate-run: row %s: placeholder {%s} is unfilled; fix the extension's GATE_ARM arm that names {%s}" % (row["id"], name, name))
                die(2,"gate-run: row %s: placeholder {%s} is unfilled; pass the flag that supplies it" % (row["id"], name))
            if not ph_ok(name, vals[name]):
                die(2, "gate-run: row %s: value for {%s} is outside its grammar: %r" % (row["id"], name, vals[name]))
            return vals[name]
        if re.search(r"\{[A-Z_]+\}", w) and w == words[0]:
            die(2, "gate-run: row %s: the first word carries a placeholder" % row["id"])
        w2 = re.sub(r"\{([A-Z_]+)\}", sub, w)
        if "*" in w2:
            hits = sorted(h for h in glob.glob(os.path.join(ctx["ROOT"], w2)) if os.path.isdir(h))
            if not hits:
                die(2, "gate-run: row %s: %s matches no directory under the root" % (row["id"], w2))
            w2 = os.path.relpath(hits[0], ctx["ROOT"])
        out.append(w2)
    return out


def uses_story(row):
    return "{STORY}" in row["arm"]


def uses_stories(row):
    return "{STORIES" in row["arm"]


def machinery_home(root):
    """consumer_machinery_home from core-manifest.md, the key validate-layer-entries.sh E18 reads; the
    declared default is scripts/ai-dlc-local/."""
    for d in skill_dirs(root):
        p = os.path.join(d, "core-manifest.md")
        if os.path.isfile(p):
            m = re.search(r"^consumer_machinery_home:[ \t]*(\S+)[ \t]*$", open(p, encoding="utf-8").read(), re.M)
            if m:
                return m.group(1)
    return "scripts/ai-dlc-local/"


def script_cmd(argv, ext_root=None):
    name = argv[0]
    base = os.path.join(ext_root, machinery_home(ext_root)) if ext_root else SELF
    path = os.path.join(base, name)
    if not os.path.isfile(path):
        die(2, ("gate-run: %s is not in the consumer machinery home at %s" if ext_root else
                "gate-run: %s is not beside gate-run.sh at %s") % (name, base))
    if name.endswith(".py"):
        return ["python3", path] + argv[1:]
    return ["bash", path] + argv[1:]


# ------------------------------------------------------------------ classification
def first_line(out, pats):
    lines = out.split("\n")
    for i, l in enumerate(lines, 1):
        if re.match(r"^\s*(%s)" % pats, l):
            return i, l.strip()
    for i, l in enumerate(lines, 1):
        if l.strip():
            return i, l.strip()
    return 1, ""


LEGACY_BAD = r"FAIL|ERROR|REFUSED|OVER|BLOCK|VIOLATION"


def classify_legacy(out, rc, row, token):
    """-> (res, reason, line, msg). SKIP only for a reason this row declared."""
    ok = r"ok|OK|PASS|WARN|warn"
    bad = LEGACY_BAD
    if rc == 0:
        reason = None
        if token in out:
            reason = "empty"
        elif "SKIPPED-PRE-ADOPTION" in out:
            reason = "pre-adoption"
        if reason:
            n, l = first_line(out, re.escape(token) + "|SKIPPED-PRE-ADOPTION")
            if reason in row["skip"]:
                return "SKIP", reason, n, l
            return "FAIL", "undeclared-skip:" + reason, n, l
        n, l = first_line(out, ok)
        return "PASS", None, n, l
    if ("rc%d" % rc) in row["skip"]:
        n, l = first_line(out, bad)
        return "SKIP", "rc%d" % rc, n, l
    n, l = first_line(out, bad)
    return "FAIL", "rc=%d" % rc, n, l


def parse_native(out, rc, row, declared, skips):
    """GATE-ARM lines -> {id: (res, examined, evidence, msg)}; an id no row declares is exit 2 for a core
    row, and a FAIL row for that check alone for an extension row (its script is the consumer's)."""
    got = {}
    undeclared = None
    for n, l in enumerate(out.split("\n"), 1):
        if not l.startswith("GATE-ARM "):
            continue
        t = l.split(None, 3)
        if len(t) < 3:
            continue
        cid, res = t[1], t[2]
        rest = t[3] if len(t) > 3 else ""
        if cid not in declared:
            if not row.get("ext_entry"):
                die(2, "gate-run: %s emitted GATE-ARM for undeclared id %r" % (row["id"], cid))
            undeclared = undeclared or (cid, n)
            continue
        m = re.match(r"^examined=(\d+)\s*(.*)$", rest)
        if res not in ("PASS", "FAIL", "SKIP"):
            got[cid] = ("FAIL", "-", "-", "no-verdict")
            continue
        if not m:
            got[cid] = ("FAIL", "-", "-", "no-count")
            continue
        ex, tail = m.group(1), m.group(2)
        ev, _, msg = tail.partition(" ")
        if res == "PASS" and int(ex) == 0:
            got[cid] = ("FAIL", ex, ev or "-", "examined-nothing")
        elif res == "SKIP":
            tok = ev[len("reason="):] if ev.startswith("reason=") else ""
            if tok and tok in skips.get(cid, []):
                got[cid] = ("SKIP", ex, ev, msg)
            else:
                got[cid] = ("FAIL", ex, ev or "-", "undeclared-skip:" + (tok or "none"))
        else:
            got[cid] = (res, ex, ev or "-", msg)
    for cid in declared:
        if cid not in got:
            got[cid] = ("FAIL", "-", "-", "arm-error rc=%d" % rc if rc != 0 else "no-verdict")
    if rc != 0 and not any(v[0] == "FAIL" for v in got.values()):
        for cid in got:
            got[cid] = ("FAIL", "-", "-", "arm-error rc=%d" % rc)
    if undeclared:
        for cid in declared:
            got[cid] = ("FAIL", "-", "-", "GATE_ARM script emitted GATE-ARM for undeclared id %r (output line %d); it may emit only %s" % (
                undeclared[0], undeclared[1], ", ".join(declared)))
    return got


def eval_rule(root, row):
    path = row["arm"]
    p = path if os.path.isabs(path) else os.path.join(root, path)
    if not os.path.isfile(p):
        die(2, "gate-run: rule table %s not found" % path)
    n_examined, first_bad = 0, None
    for line in open(p, encoding="utf-8").read().split("\n"):
        if not line.strip() or line.startswith("#"):
            continue
        f = line.split("\t")
        if len(f) != 5 or f[0] != row["id"]:
            continue
        for fp in sorted(glob.glob(os.path.join(root, f[1]), recursive=True)):
            if not os.path.isfile(fp):
                continue
            n_examined += 1
            rel = os.path.relpath(fp, root)
            lines = open(fp, encoding="utf-8", errors="replace").read().split("\n")
            hit = next((i for i, l in enumerate(lines, 1) if re.search(f[3], l)), 0)
            if f[2] == "absent" and hit and not first_bad:
                first_bad = ("%s:%d" % (rel, hit), f[4])
            if f[2] == "present" and not hit and not first_bad:
                first_bad = ("%s:0" % rel, f[4])
    if n_examined == 0:
        return ("FAIL", "0", "-", "examined-nothing")
    if first_bad:
        return ("FAIL", str(n_examined), first_bad[0], first_bad[1])
    return ("PASS", str(n_examined), "-", "rule table held")


def pre_adoption(root, sprint, cache):
    """A row declaring skip=pre-adoption does not run when Check 28's validator says the sprint is
    below the spec-layer floor; the token is reported as the row's SKIP reason."""
    if "v" not in cache:
        rc, out = run(["bash", os.path.join(SELF, "validate-spec-adoption.sh"), "--verdict", sprint], cwd=root,
                      env={"AI_DLC_PROJECT_ROOT": root})
        m = next((l.strip() for l in out.split("\n") if "SKIPPED-PRE-ADOPTION" in l), "")
        cache["v"] = rc == 0 and bool(m)
        cache["line"] = m[:140]
    return cache["v"]


# ------------------------------------------------------------------ arms
class Ctx:
    pass


def arg_parse(argv, spec, multi=("story",)):
    o = {k: ([] if k in multi else None) for k in spec}
    i = 0
    while i < len(argv):
        a = argv[i]
        if not a.startswith("--") or a[2:] not in spec or i + 1 >= len(argv):
            die(2, "gate-run: unknown or valueless argument %r (see --help)" % a)
        k = a[2:]
        if k in multi:
            o[k].append(argv[i + 1])
        else:
            o[k] = argv[i + 1]
        i += 2
    return o


GATE_RUN_REL = "_bmad-output/gate-run"
# WORKLIST_PATH_BEGIN
# look.sh reads WORKLIST_REL from this span by its text: one column-0 assignment of a double-quoted literal.
WORKLIST_REL = "gate-adjudication/<nonce>.worklist"


def worklist_path(st, nonce):
    """The gate's judgment worklist, under the pipeline state directory <st>."""
    return os.path.join(st, WORKLIST_REL.replace("<nonce>", nonce))
# WORKLIST_PATH_END


def gate_run_dir(root):
    """The per-run staging directory under the pipeline state directory."""
    return os.path.join(root, GATE_RUN_REL.replace("_bmad-output", os.environ.get("AI_DLC_STATE_DIR", "_bmad-output"), 1))


def state_dir(root):
    return os.path.join(root, os.environ.get("AI_DLC_STATE_DIR", "_bmad-output"))


def stories_for(root, sprint, given):
    if given:
        return [g if os.path.isabs(g) else os.path.join(root, g) for g in given]
    return sorted(glob.glob(os.path.join(root, "_bmad-output/planning-artifacts/s%s/stories/*.md" % sprint)))


def ext_checks(plan):
    return [(c["id"], c["entry"]) for c in plan.get("extension_checks", [])]


def owed_lead_rows(order, kinds, ext):
    """The rows the lead must record PASS or SKIP before close: the gate's `lead` rows close does not execute,
    then every extension check that is not a script row (no GATE_ARM line, or a refused one is a FAIL script row).
    Read from the arms record (order, kinds, ext), so arms prints exactly what close demands."""
    ids = [c for c in order if kinds.get(c) == "lead" and c not in ("12", "14", "15", "failure")]
    return ids + [c for c, _ in ext if kinds.get(c) != "script" and c not in ids]


def open_nonce(root):
    """The OPEN marker's nonce as gate-checkpoint.sh reads it (first line, whitespace stripped), or None with no marker."""
    p = os.path.join(state_dir(root), ".gate-checkpoint", "OPEN")
    if not os.path.isfile(p):
        return None
    try:
        with open(p, encoding="utf-8", errors="replace") as fh:
            return re.sub(r"\s", "", fh.readline())
    except OSError:
        return None


# A Check 26 refusal clears OPEN only when the validator's one blocking arm is the per-check FAIL arm with nothing
# appended: no carve-out status, citation, suppression or waiver clause. The message is gate_adjudication.py's block().
VGA_FAIL_ARM = re.compile(r"  - gate check\(s\) FAILED per the adjudicator: \[([^\]]*)\]\. "
                          r"The lead owns the block; this verdict is what it adopts\.")


def sole_verdict_fail(refused, rc, out, verdict, nonce):
    """True when close's only refusal is Check 26's validator exit 1 on the per-check FAIL arm alone, the verdict
    parses, carries gate_nonce == nonce, and every blocking row's verdict is exactly FAIL."""
    if rc != 1 or len(refused) != 1 or refused[0][0] != "26":
        return False
    # validate-suppression-lifetime.sh --in-force's own summary line is the one other line a bare FAIL block carries
    lines = [l for l in out.split("\n") if l.strip() and not l.startswith("IN-FORCE: ")]
    if len(lines) != 2 or not lines[0].startswith("VALIDATE-GATE-ADJUDICATION: FAIL ("):
        return False
    m = VGA_FAIL_ARM.fullmatch(lines[1])
    if not m:
        return False
    ids = re.findall(r"'([^']*)'", m.group(1))
    if not ids:
        return False
    try:
        doc = json.load(open(verdict))
    except (ValueError, OSError):
        return False
    if not isinstance(doc, dict) or doc.get("gate_nonce") != nonce:
        return False
    rows = {str(v.get("check_id")): v for v in doc.get("verdicts", []) if isinstance(v, dict)}
    return all(rows.get(c, {}).get("verdict") == "FAIL" for c in ids)


def cmd_arms(argv, root):
    o = arg_parse(argv, ["gate", "sprint", "step", "story", "base", "sha", "transcript", "transcript-dir", "series", "root", "worktree", "review"],
                  multi=("story", "series"))
    if o["root"]:
        root = os.path.abspath(o["root"])
    if not (o["sprint"] and re.fullmatch(r"[0-9]+", o["sprint"])):
        die(2, "gate-run: --sprint N is required")
    if not (o["step"] and re.fullmatch(r"[A-Za-z0-9_.-]+\.md", o["step"])):
        die(2, "gate-run: --step <step-file basename>.md is required")
    arms = load_arms(root, o["gate"])
    titles, token = map_titles(arms["skill_dir"])
    plan = slice_plan(root, arms["gate_type"])
    st = state_dir(root)
    now = utc_now()
    # A live gate of ANOTHER gate id is never overwritten: refuse before the stage dir or any .out is written. The same
    # gate id re-arms over it (a re-dispatch); an OPEN with no readable arms record, or an empty one, proceeds.
    live = open_nonce(root)
    if live and live != "%s-%s" % (arms["gate_type"], now.strftime("%Y%m%dT%H%M%SZ")):
        try:
            lmeta = json.load(open(os.path.join(gate_run_dir(root), live + ".json")))
            lgate = lmeta.get("gate")
        except (ValueError, OSError, AttributeError):
            lmeta, lgate = {}, None
        if lgate and lgate != o["gate"]:
            die(2, "gate-run: nonce %s of gate %s is open; arms --gate %s would overwrite it, so nothing was written. "
                   "Finish it first: gate-run.sh close --gate %s --nonce %s --sprint %s --step %s ..., or, "
                   "if it is abandoned, SKILL.md Rule 32 touchpoint G2 then gate-checkpoint.sh --nonce %s close" % (
                       live, lgate, o["gate"], lgate, live, lmeta.get("sprint", "<N>"), lmeta.get("step", "<its step file>"), live))
    run_id = now.strftime("%Y%m%dT%H%M%S") + "-%d" % os.getpid()
    stage = os.path.join(gate_run_dir(root), run_id)
    os.makedirs(stage, exist_ok=True)
    ctx = {"STORIES": None, "ROOT": root, "SPRINT": o["sprint"], "STEP": o["step"], "BASE": o["base"], "SHA": o["sha"],
           "TRANSCRIPT": o["transcript"], "TRANSCRIPT_DIR": o["transcript-dir"],
           "SERIES": (o["series"] or [None])[0], "STATE": st, "WORKTREE": o["worktree"],
           "REVIEW": o["review"]}
    stories = stories_for(root, o["sprint"], o["story"])
    ctx["STORIES"] = [os.path.relpath(x, root) for x in stories]
    rows = list(arms["rows"])
    core_ids = {r["id"] for r in rows}
    for c in plan.get("extension_checks", []):
        if ("arm" in c or "arm_error" in c) and c["id"] in core_ids:
            die(2, "gate-run: extension check %s (%s) carries a GATE_ARM line but its id is a core row of %s" % (
                c["id"], c["entry"], o["gate"]))
        if "arm" not in c:
            continue
        rows.append({"id": c["id"], "kind": "script", "arm": c["arm"], "count": "native",
                     "skip": c.get("skip", []), "line": 0, "ext_entry": c["entry"],
                     "arm_line": c.get("arm_line", 0)})
    skips = {r["id"]: r["skip"] for r in rows}
    results = {}
    script_out = {}
    preado = {}

    def outfile(rid, suffix=""):
        return os.path.join(stage, re.sub(r"[^A-Za-z0-9_.-]", "_", rid) + suffix + ".out")

    def cite(path, n):
        return "%s:%d" % (os.path.relpath(path, root), n)

    # pass 1: validate every row's argv before running anything, so an unfilled placeholder is exit 2
    # for a core row and that check's own FAIL row for an extension row (ext_bad)
    plans = {}
    ext_bad = {}  # extension row id -> build_argv's refusal of its GATE_ARM arm
    for r in rows:
        if r["kind"] == "script" and r["arm"] != "@close":
            try:
                if "pre-adoption" in r["skip"] and not r["arm"].startswith("validate-spec-adoption.sh") and pre_adoption(root, o["sprint"], preado):
                    plans[r["id"]] = None
                elif uses_story(r):
                    plans[r["id"]] = [build_argv(r, ctx, s) for s in stories]
                elif "{SERIES}" in r["arm"] and len(o["series"]) > 1:
                    plans[r["id"]] = [build_argv(r, dict(ctx, SERIES=x)) for x in o["series"]]
                elif uses_stories(r) and not stories:
                    plans[r["id"]] = []
                else:
                    plans[r["id"]] = [build_argv(r, ctx)]
            except Exit as e:
                if not r.get("ext_entry") or e.code != 2:
                    raise
                ext_bad[r["id"]] = e.msg[len("gate-run: "):] if e.msg.startswith("gate-run: ") else e.msg
                plans[r["id"]] = []
    ext_missing = {}  # extension row id -> (script, machinery home) for a script absent from an existing home
    for r in rows:
        if r["kind"] == "script" and r["arm"] != "@close" and plans[r["id"]] is not None:
            for a in plans[r["id"]]:
                if r.get("ext_entry"):
                    home = os.path.join(root, machinery_home(root))
                    if os.path.isdir(home) and not os.path.isfile(os.path.join(home, a[0])):
                        ext_missing[r["id"]] = (a[0], home)
                        break
                script_cmd(a, root if r.get("ext_entry") else None)
    # pass 2: run
    for r in rows:
        rid = r["id"]
        if r["kind"] == "judgment":
            results[rid] = ("PENDING", "-", "-", "adjudicator")
        elif r["kind"] == "lead":
            results[rid] = ("PENDING", "-", "-", "lead")
        elif r["kind"] == "script" and r["arm"] == "@close":
            results[rid] = ("PENDING", "-", "-", "runs at close")
        elif r["kind"] == "rule":
            results[rid] = eval_rule(root, r)
        elif r["kind"] == "script" and "pre-adoption" in r["skip"] and not r["arm"].startswith("validate-spec-adoption.sh") and pre_adoption(root, o["sprint"], preado):
            results[rid] = ("SKIP", "-", "reason=pre-adoption", preado["line"])
        elif r["kind"] == "script" and rid in ext_bad:
            results[rid] = ("FAIL", "-", "%s:%d" % (r["ext_entry"], r["arm_line"]),
                            "GATE_ARM arm refused: %s" % ext_bad[rid])
        elif r["kind"] == "script" and rid in ext_missing:
            results[rid] = ("FAIL", "-", "%s:%d" % (r["ext_entry"], r["arm_line"]),
                            "GATE_ARM script %s is not in the consumer machinery home at %s" % ext_missing[rid])
        elif r["kind"] == "script":
            if (uses_story(r) or uses_stories(r)) and not stories:
                results[rid] = ("SKIP", "0", "reason=no-stories", "no story files")
                if "no-stories" not in r["skip"]:
                    results[rid] = ("FAIL", "0", "-", "examined-nothing")
                continue
            sub = []
            for k, a in enumerate(plans[rid]):
                rc, out = run(script_cmd(a, root if r.get("ext_entry") else None), cwd=root, env={"AI_DLC_PROJECT_ROOT": root})
                of = outfile(rid, "" if len(plans[rid]) == 1 else ".%d" % k)
                open(of, "w").write(out)
                if r["count"] == "native":
                    script_out[rid] = (rc, out, of)
                    sub.append(("native", rc, out, of))
                else:
                    res, reason, n, msg = classify_legacy(out, rc, r, token)
                    ev = "reason=" + reason if res == "SKIP" else cite(of, n)
                    m = msg[:140] if res != "FAIL" or not reason else ("%s %s" % (reason, msg))[:160]
                    if res == "FAIL" and reason.startswith("rc="):
                        # every failing line, in output order, each capped; one REMEDY line still carries them all
                        bl = [l.strip() for l in out.split("\n") if re.match(r"^\s*(?!OVERRIDDEN|BLOCKED-)(%s)" % LEGACY_BAD, l)]
                        if bl:
                            m = " | ".join(("%s %s" % (reason, l))[:160] if i == 0 else l[:160] for i, l in enumerate(bl))
                    sub.append((res, "-", ev, m))
            if r["count"] == "native":
                declared = [rid] + [x["id"] for x in rows if x["kind"] == "multi" and x["arm"] == "@" + rid]
                per = {}  # check id -> one (res, examined, evidence, msg) per plan, the FAIL cite resolved against that plan's own output
                for _, prc, pout, pof in sub:
                    for cid, v in parse_native(pout, prc, r, declared, skips).items():
                        ev = cite(pof, 1) if v[0] == "FAIL" and v[2] == "-" else v[2]
                        per.setdefault(cid, []).append((v[0], v[1], ev, v[3]))
                for cid, vs in per.items():
                    fails = [v for v in vs if v[0] == "FAIL"]
                    if len(vs) == 1:
                        results[cid] = vs[0]
                    elif fails:
                        results[cid] = fails[0]
                    elif all(v[0] == "SKIP" for v in vs):
                        results[cid] = vs[0]
                    else:
                        ps = [v for v in vs if v[0] == "PASS"]
                        results[cid] = ("PASS", str(sum(int(v[1]) for v in ps)), ps[0][2], ps[0][3])
            else:
                fails = [s for s in sub if s[0] == "FAIL"]
                if len(fails) == 1:
                    results[rid] = fails[0]
                elif fails:
                    results[rid] = ("FAIL", str(len(sub)), ",".join(s[2] for s in fails), " ; ".join(s[3] for s in fails))
                elif all(s[0] == "SKIP" for s in sub):
                    results[rid] = sub[0]
                else:
                    results[rid] = ("PASS", str(len(sub)) if uses_story(r) else "-", sub[0][2], sub[0][3])
    for r in rows:
        if r["kind"] == "multi" and r["id"] not in results:
            results[r["id"]] = ("FAIL", "-", "-", "no-verdict")
    # unarmed extension checks are lead rows; an armed one ran above as a script row; a refused
    # GATE_ARM line is a FAIL row, never a lead row
    ext = ext_checks(plan)
    refused_ext = {c["id"] for c in plan.get("extension_checks", []) if "arm_error" in c}
    for c in plan.get("extension_checks", []):
        if "arm_error" in c:
            results[c["id"]] = ("FAIL", "-", "%s:%d" % (c["entry"], c["arm_line"]),
                                ("GATE_TYPES line refused (%s); expected <!-- GATE_TYPES: <type>[, <type>] --> at column 0" % c["arm_error"])
                                if c["arm_error"] == "types-indented" else
                                "GATE_ARM line refused (%s); expected <!-- GATE_ARM: <arm> | native [| skip=<tok>[,<tok>]] -->" % c["arm_error"])
    for cid, entry in ext:
        results.setdefault(cid, ("PENDING", "-", "-", "lead (extension %s)" % entry))
    order = [r["id"] for r in rows] + [c for c, _ in ext if c not in {r["id"] for r in rows}]
    kind_of = {r["id"]: r["kind"] for r in rows}
    for c, _ in ext:
        kind_of.setdefault(c, "script" if c in refused_ext else "lead")
    tally = {"PASS": 0, "FAIL": 0, "SKIP": 0, "PENDING": 0}
    for cid in order:
        res, ex, ev, msg = results[cid]
        tally[res] += 1
        print("GATE-RESULT %s %s examined=%s evidence=%s %s" % (cid, res, ex, ev, msg))
    if tally["FAIL"]:
        for cid in order:
            if results[cid][0] == "FAIL":
                print("REMEDY %s take Check %s through gate-validation.md Gate Failure now, while no adjudicator runs (%s); then re-run gate-run.sh arms" % (cid, cid, results[cid][3]))
        print("GATE-RUN %s arms FAIL nonce=- pass=%d fail=%d skip=%d pending=%d" % (o["gate"], tally["PASS"], tally["FAIL"], tally["SKIP"], tally["PENDING"]))
        return 1
    judg = [c for c in order if kind_of[c] == "judgment"]
    # the worklist is the escalated set: the ONE derivation, unioned with extension checks
    rc, out = run(["bash", os.path.join(SELF, "validate-gate-adjudication.sh"), "--expected", arms["gate_type"]], cwd=root,
                  env={"AI_DLC_PROJECT_ROOT": root})
    if rc != 0:
        die(2, "gate-run: validate-gate-adjudication.sh --expected %s exited %d: %s" % (arms["gate_type"], rc, out.strip()[:200]))
    expected = [l.strip() for l in out.split("\n") if l.strip()]
    want = set(expected)
    have = set(judg)
    if o["gate"] == arms["gate_type"]:
        bad = want ^ have
    else:
        bad = have - want
    if bad:
        die(2, "gate-run: the .arms judgment rows disagree with the derived escalated set (--expected %s) in %s: %s" % (
            arms["gate_type"], ",".join(sorted(bad)), arms["path"]))
    nonce = "%s-%s" % (arms["gate_type"], now.strftime("%Y%m%dT%H%M%SZ"))
    gck = os.path.join(SELF, "gate-checkpoint.sh")

    def gck_run(*a):
        rc, out = run(["bash", gck, "--root", root, "--nonce", nonce] + list(a), cwd=root)
        if rc != 0:
            die(2, "gate-run: gate-checkpoint.sh %s failed: %s" % (" ".join(a), out.strip()[:200]))
    gck_run("open")
    for cid in order:
        res, ex, ev, msg = results[cid]
        if kind_of[cid] in ("script", "rule", "multi") and rows_by(rows, cid) != "@close":
            gck_run("record", cid, res, ev)
        elif kind_of[cid] == "judgment":
            gck_run("record", cid, "PENDING")
    wl = "none"
    if judg:
        wl = worklist_path(st, nonce)
        os.makedirs(os.path.dirname(wl), exist_ok=True)
        spans = {}
        for rd in plan.get("reads", []):
            for c in rd.get("checks", []):
                spans[c] = "%d:%d" % (rd["offset"], rd["limit"])
        ent = dict(ext)
        with open(wl, "w") as fh:
            for c in judg:
                fh.write("%s\t%s\t%s\n" % (c, spans.get(c, "-"), ent.get(c, "-")))
    meta = {"gate": o["gate"], "gate_type": arms["gate_type"], "sprint": o["sprint"], "step": o["step"],
            "nonce": nonce, "ts": now.strftime("%Y-%m-%dT%H:%M:%SZ"), "judgment": judg, "stories": stories,
            "ext": ext, "results": {c: list(results[c]) for c in order}, "order": order,
            "kinds": kind_of, "arms": arms["path"]}
    json.dump(meta, open(os.path.join(gate_run_dir(root), nonce + ".json"), "w"), indent=1)
    final = "ADJUDICATE" if judg else "PASS"
    # the rows close will demand, from the record close reads; no nonce= token (callers take the last nonce=)
    print("LEAD-ROWS: %s" % (" ".join(owed_lead_rows(order, kind_of, ext)) or "none"))
    if judg:
        print("ADJUDICATE %s nonce=%s" % (wl, nonce))
    else:
        print("ADJUDICATE none")
    print("GATE-RUN %s arms %s nonce=%s pass=%d fail=0 skip=%d pending=%d" % (o["gate"], final, nonce, tally["PASS"], tally["SKIP"], tally["PENDING"]))
    return 0


def rows_by(rows, cid):
    for r in rows:
        if r["id"] == cid:
            return r["arm"]
    return None


# ------------------------------------------------------------------ close
def gate_passed_written(cur, gate_label, ts, nonce):
    """True when the snapshot holds a whole line the op itself wrote for this gate: `- last_gate_passed:
    <gate_label> (<ts>)` in Pipeline Position, or its activity entry in Recent Activity. The field is replaced
    when a later gate passes and the entry rotates out, so either one alone is enough. An indented copy (a
    quoted operator request), a line that only quotes the text, or one in another section does not count."""
    want = {"Pipeline Position": "- last_gate_passed: %s (%s)" % (gate_label, ts),
            "Recent Activity": "- %sZ gate %s passed (nonce %s)" % (ts[:-4], gate_label, nonce)}
    line = None
    for l in cur.split("\n"):
        if l.startswith("## "):
            line = next((v for k, v in want.items() if l[3:].strip().startswith(k)), None)
        elif line is not None and l == line:
            return True
    return False


def snapshot_apply(root, snapshot, gate_label, ts, step, nonce):
    """The snapshot-update.sh `--gate-passed` op: one atomic call per nonce. It is not idempotent on its
    Recent Activity line, and a repeat after a later gate passed would rewind the position, so a retry skips
    it when gate_passed_written() finds either line the op wrote; `ts` is the arms record's, so it is the
    same on every retry. Returns (rc, message)."""
    su = os.path.join(SELF, "snapshot-update.sh")
    if not os.path.isfile(snapshot):
        return 1, "no pipeline snapshot at %s" % snapshot
    cur = open(snapshot, encoding="utf-8", errors="replace").read()
    if gate_passed_written(cur, gate_label, ts, nonce):
        return 0, "already written by this nonce's earlier close"
    rc, out = run(["bash", su, "--snapshot", snapshot, "--gate-passed", gate_label, nonce, ts, step] + reminder_ops(root, cur), cwd=root)
    msg = out.strip()[:300]
    if rc != 0 and "REFUSED by the budget" in out:
        msg += " -- moving every movable Recent Activity entry would not bring the snapshot under the ceiling, and nothing was written; trim other sections with --move-to-history, then re-run close"
    return rc, msg


def cmd_close(argv, root):
    o = arg_parse(argv, ["gate", "nonce", "sprint", "step", "verdict", "transcript", "transcript-dir", "root"], multi=())
    if o["root"]:
        root = os.path.abspath(o["root"])
    for k in ("gate", "nonce", "sprint", "step"):
        if not o[k]:
            die(2, "gate-run: close needs --%s" % k)
    nonce = o["nonce"]
    st = state_dir(root)
    # Only the open nonce may close, and the test runs before any snapshot, gate-log, metric or ledger write;
    # gate-checkpoint.sh close repeats it last, since another arms can open between. No marker: proceeds.
    live = open_nonce(root)
    if live is not None and live != nonce:
        die(2, "gate-run: %s is not the open gate (%s is): close %s first; nothing was written" % (nonce, live or "unknown", live or "it"))
    mp = os.path.join(gate_run_dir(root), nonce + ".json")
    if not os.path.isfile(mp):
        print("gate-run: no arms record for nonce %s (%s): run `gate-run.sh arms` first" % (nonce, mp), file=sys.stderr)
        return 1
    meta = json.load(open(mp))
    if meta["gate"] != o["gate"] or meta["sprint"] != o["sprint"] or meta["step"] != o["step"]:
        print("gate-run: close flags (gate %s, sprint %s, step %s) differ from the arms record (gate %s, sprint %s, step %s)" % (
            o["gate"], o["sprint"], o["step"], meta["gate"], meta["sprint"], meta["step"]), file=sys.stderr)
        return 1
    arms = load_arms(root, o["gate"])
    titles, _ = map_titles(arms["skill_dir"])
    gtype = meta["gate_type"]
    order, kinds = meta["order"], meta["kinds"]
    results = {k: tuple(v) for k, v in meta["results"].items()}
    gck = os.path.join(SELF, "gate-checkpoint.sh")
    refused = []

    # ledger rows the lead recorded (13, H1)
    rc, led = run(["bash", gck, "--root", root, "--nonce", nonce, "list"], cwd=root)
    ledger, lnote = {}, {}
    for l in led.split("\n"):
        f = l.split("\t")
        if len(f) >= 2:
            ledger[f[0]] = f[1]
            lnote[f[0]] = f[3] if len(f) >= 4 else ""
    for c in owed_lead_rows(order, kinds, meta["ext"]):
        if ledger.get(c) not in ("PASS", "SKIP"):
            refused.append((c, "the lead has not recorded %s PASS or SKIP at this nonce" % c))

    # Check 26: the worklist equals the derived set, then the verdict is adopted fail-closed
    wl = worklist_path(st, nonce)
    verdict = o["verdict"] or os.path.join(st, "gate-adjudication", nonce + ".verdict.json")
    judg = meta["judgment"]
    if judg:
        have = [l.split("\t")[0] for l in open(wl).read().split("\n") if l.strip()] if os.path.isfile(wl) else None
        if have is None:
            refused.append(("26", "the worklist %s is missing" % wl))
        else:
            rc, out = run(["bash", os.path.join(SELF, "validate-gate-adjudication.sh"), "--expected", gtype], cwd=root,
                          env={"AI_DLC_PROJECT_ROOT": root})
            want = set(l.strip() for l in out.split("\n") if l.strip())
            if rc != 0 or (o["gate"] == gtype and set(have) != want) or not set(have) <= want:
                refused.append(("26", "the worklist ids differ from the derived escalated set"))
    if not os.path.isfile(verdict) and judg:
        refused.append(("26", "no verdict at %s" % verdict))
    vdoc = None
    vrc, vout = None, ""
    if judg and os.path.isfile(verdict):
        a = ["bash", os.path.join(SELF, "validate-gate-adjudication.sh"), gtype, verdict]
        if o["transcript"]:
            a += ["--transcript", o["transcript"]]
        if o["transcript-dir"]:
            a += ["--transcript-dir", o["transcript-dir"]]
        rc, out = run(a, cwd=root, env={"AI_DLC_PROJECT_ROOT": root})
        vrc, vout = rc, out
        n, l = first_line(out, r"FAIL|BLOCK|REFUSED|VALIDATE-GATE-ADJUDICATION")
        if rc != 0:
            refused.append(("26", "validate-gate-adjudication.sh exited %d: %s" % (rc, l)))
        else:
            try:
                vdoc = json.load(open(verdict))
            except ValueError:
                refused.append(("26", "the verdict is not JSON"))
    if refused:
        # A sole per-check FAIL verdict ends this nonce: the re-dispatch mints a fresh one, so OPEN is closed here
        # rather than left naming a nonce no pass resumes. Every other refusal keeps OPEN for the retry. Decided before
        # the REMEDY lines: once OPEN is cleared, "re-run gate-run.sh close" can never succeed.
        closed, closing = False, None
        if open_nonce(root) == nonce and sole_verdict_fail(refused, vrc, vout, verdict, nonce):
            crc, cout = run(["bash", gck, "--root", root, "--nonce", nonce, "close"], cwd=root)
            if crc == 0:
                closed = True
                closing = "gate-run: nonce %s closed on a FAIL verdict; the next pass mints a fresh nonce (gate-validation.md re-dispatch)" % nonce
            else:
                closing = "gate-run: nonce %s carries a FAIL verdict but gate-checkpoint.sh close failed (%s); OPEN is unchanged" % (
                    nonce, cout.strip()[:200])
        for c, why in refused:
            print("GATE-RESULT %s FAIL examined=- evidence=- %s" % (c, why))
            if closed:
                ids = ", ".join(re.findall(r"'([^']*)'", VGA_FAIL_ARM.fullmatch(
                    [l for l in vout.split("\n") if l.strip() and not l.startswith("IN-FORCE: ")][1]).group(1)))
                redo = ("gate-transition.sh <story> 3 <flags>" if o["gate"] == "implementation-g3" else
                        "gate-run.sh arms --gate %s" % o["gate"])
                print("REMEDY %s the adjudicator FAILed check(s) %s and nonce %s is closed: take them through Gate Failure, "
                      "then re-dispatch, which mints a fresh nonce: %s (gate-validation.md re-dispatch)" % (c, ids, nonce, redo))
            else:
                print("REMEDY %s %s; fix it and re-run gate-run.sh close" % (c, why))
        if closing:
            print(closing)
        print("GATE-RUN %s close FAIL nonce=%s pass=0 fail=%d skip=0 pending=0" % (o["gate"], nonce, len(refused)))
        return 1
    vrows = {v["check_id"]: v for v in (vdoc or {}).get("verdicts", [])}
    waivers = {}
    for c in judg:
        v = vrows.get(c)
        if v:
            # FAIL_WAIVED stays FAIL_WAIVED (a FAIL the operator waived, never a PASS) in the gate log and GATE_METRIC.
            fin = v.get("verdict") if v.get("verdict") in ("PASS", "FAIL", "FAIL_WAIVED") else "PASS"
            if fin == "FAIL_WAIVED":
                waivers[c] = str(v.get("waiver_id", "")).rstrip()
            results[c] = (fin, "-", "verdict.json", "%s: %s" % (v.get("verdict"), str(v.get("evidence", ""))[:300]))
    for c, _ in meta["ext"]:
        if kinds.get(c) == "script":
            continue
        results[c] = (ledger.get(c, "PASS"), "-", "ledger", "recorded by the lead")
    # A ledger row no arms row carries (gate-transition.sh's row 22 at implementation gate 3: PASS, SKIP or WAIVED)
    # joins the gate-log entry and the GATE_METRIC lines as a script row's result does, before its judgment half.
    order = list(order)
    for c in sorted(set(ledger) - set(order) - {"12", "13", "14", "15", "26", "H1", "failure"}):
        results[c] = (ledger[c], "-", "ledger", lnote.get(c, ""))
        order.insert(order.index(c + "r") if c + "r" in order else len(order), c)
    # snapshot op FIRST: a refusal changes nothing else
    snap = os.path.join(root, "_bmad-output/pipeline-snapshot.md")
    label = o["gate"]
    ts = meta["ts"]
    rc, msg = snapshot_apply(root, snap, label, ts, o["step"], nonce)
    if rc != 0:
        print("GATE-RESULT 14 FAIL examined=- evidence=- snapshot update refused (rc=%d): %s" % (rc, msg.replace("\n", " ")))
        print("REMEDY 14 repair the snapshot refusal (%s), then re-run gate-run.sh close (nothing else was written)" % msg.replace("\n", " "))
        print("GATE-RUN %s close FAIL nonce=%s pass=0 fail=1 skip=0 pending=0" % (o["gate"], nonce))
        return 1
    # budget evidence for Check 14
    brc, bout = run(["bash", os.path.join(SELF, "verdict.sh"), "validate-artifact-budget", "--only", "pipeline-snapshot.md", "--root", root], cwd=root)
    bline = " / ".join(re.sub(r"^\s*\d+:", "", l).strip() for l in bout.split("\n") if l.strip())[:300]
    if brc != 0:
        print("GATE-RESULT 14 FAIL examined=- evidence=- snapshot over budget: %s" % bline)
        print("REMEDY 14 trim the snapshot (Check 14 budget), then re-run gate-run.sh close")
        print("GATE-RUN %s close FAIL nonce=%s pass=0 fail=1 skip=0 pending=0" % (o["gate"], nonce))
        return 1
    gl = os.path.join(root, "_bmad-output/implementation-artifacts/gate-log.md")
    gm = os.path.join(root, "_bmad-output/implementation-artifacts/gate-metrics.jsonl")
    os.makedirs(os.path.dirname(gl), exist_ok=True)
    existing = open(gl, encoding="utf-8").read() if os.path.isfile(gl) else "# Gate Log\n"
    already = ("nonce: %s" % nonce) in existing
    if not already:
        entry = compose_entry(root, meta, o, results, order, titles, bline, ledger, lnote)
        cand = existing.rstrip("\n") + "\n\n" + entry
        tmp = gl + ".candidate"
        open(tmp, "w").write(cand)
        crc, cout = run(["bash", os.path.join(SELF, "validate-artifact-budget.sh"), "--root", root, "--check-evidence", "--gate-log", tmp], cwd=root)
        os.remove(tmp)
        if crc != 0:
            n, l = first_line(cout, r"FAIL|ERROR|OVER")
            print("GATE-RESULT 15 FAIL examined=- evidence=- check-evidence refused the candidate entry: %s" % l)
            print("REMEDY 15 the Check 14 row must carry the budget verdict line; re-run gate-run.sh close")
            print("GATE-RUN %s close FAIL nonce=%s pass=0 fail=1 skip=0 pending=0" % (o["gate"], nonce))
            return 1
        write_metrics(root, meta, results, order, kinds, gm, arms, ledger, bool(judg), waivers)
        open(gl, "w").write(cand)
    for c in ("12", "14", "15", "26"):
        if c in kinds or c in ("12", "14", "15"):
            run(["bash", gck, "--root", root, "--nonce", nonce, "record", c, "PASS"], cwd=root)
    for c in judg:
        # the ledger's closed vocabulary has no FAIL_WAIVED: an adopted waived verdict settles the row as before
        run(["bash", gck, "--root", root, "--nonce", nonce, "record", c, "PASS" if results[c][0] == "FAIL_WAIVED" else results[c][0]], cwd=root)
    rc, out = run(["bash", gck, "--root", root, "--nonce", nonce, "close"], cwd=root)
    if rc != 0:
        die(2, "gate-run: gate-checkpoint.sh close failed: %s" % out.strip()[:200])
    tally = {"PASS": 0, "FAIL": 0, "SKIP": 0, "PENDING": 0, "WAIVED": 0}
    for c in order:
        r = results[c]
        res = "PASS" if (r[0] == "PENDING" and c in ("12", "14", "15", "26")) else r[0]
        if r[0] == "PENDING" and c in ledger:
            res = ledger[c]
        elif r[0] == "PENDING" and kinds.get(c) == "lead":
            continue
        # row 22 WAIVED and a judgment FAIL_WAIVED are counted apart, never as a pass
        t = "WAIVED" if res in ("WAIVED", "FAIL_WAIVED") else res
        tally[t if t in tally else "PASS"] += 1
        print("GATE-RESULT %s %s examined=%s evidence=%s %s" % (c, res, r[1], r[2], r[3]))
    print("GATE-RUN %s close PASS nonce=%s pass=%d fail=0 skip=%d pending=0 waived=%d" % (o["gate"], nonce, tally["PASS"], tally["SKIP"], tally["WAIVED"]))
    return 0


def story_status(path):
    t = open(path, encoding="utf-8", errors="replace").read()
    m = re.match(r"^---\n(.*?)\n---", t, re.S)
    if m:
        mm = re.search(r"^status:\s*(\S+)", m.group(1), re.M)
        if mm:
            return mm.group(1).strip("\"'")
    mm = re.search(r"^\*\*Status:\*\*\s*(\S+)", t, re.M)
    return mm.group(1) if mm else "absent"


REMINDER_CORE = {"context_reminders_sent", "last_yellow_fire_tokens", "last_yellow_fire_turns", "last_red_fire_tokens", "last_red_fire_turns"}
# The sensor's `last_level` -> the snapshot's `context_reminders_sent` (none | yellow | red). `imminent` is the
# sensor's band above red (it fires only at or past T_imminent, which is above T_red), so the red band was crossed:
# it is recorded as `red` with the red fire pair.
REMINDER_LEVEL = {"none": "none", "yellow": "yellow", "red": "red", "imminent": "red"}


def reminder_ops(root, sn):
    """Check 14's copy of the context sensor's sidecar into the snapshot's Context Reminders fields, as extra
    snapshot-update.sh ops for close's one --gate-passed call. No sidecar (the recover hook deletes it on every
    compaction, and a fresh session has none) writes NOTHING, so recorded fires are never reset; nor does a
    snapshot whose `## Context Reminders` heading is absent or duplicated (the op would refuse the whole write)
    or a level outside REMINDER_LEVEL. A fire value that is not digits is skipped."""
    p = os.path.join(state_dir(root), ".context-sensor-state")
    if not os.path.isfile(p) or len(re.findall(r"^## Context Reminders", sn, re.M)) != 1:
        return []
    kv = {}
    for l in open(p, encoding="utf-8", errors="replace").read().split("\n"):
        k, eq, v = l.partition("=")
        if eq and k not in kv:
            kv[k] = v.strip()
    lvl = REMINDER_LEVEL.get(kv.get("last_level", ""))
    if lvl is None:
        return []
    ops = ["--set", "context_reminders_sent", lvl, "Context Reminders"]
    if lvl != "none":
        for key, src in (("tokens", "last_fire_tokens"), ("turns", "last_fire_turn")):
            if re.match(r"^[0-9]+$", kv.get(src, "")):
                ops += ["--set", "last_%s_fire_%s" % (lvl, key), kv[src], "Context Reminders"]
    return ops
ENTRY_HEADER = {"Timestamp", "Gate", "nonce", "validation_intensity", "steering_violations", "hard_block_fail", "story_status"}


def reminder_fields(sn):
    # `key: value` for each `- key: value` bullet of the snapshot's first `## Context Reminders` section that is not
    # one of Check 14's five fields or an entry header, and whose key and value fit the grammar; any other line is skipped.
    out, on = [], None
    for l in sn.split("\n"):
        if l.startswith("## "):
            if on is not None:
                break
            on = True if l.startswith("## Context Reminders") else None
            continue
        m = re.match(r"^- ([a-z_][a-z0-9_]*(?:\[\])?): ([A-Za-z0-9_ ,.\[\]-]{0,200})$", l.rstrip()) if on else None
        if m and m.group(1) not in REMINDER_CORE and m.group(1) not in ENTRY_HEADER:
            out.append("%s: %s" % m.groups())
    return out


def compose_entry(root, meta, o, results, order, titles, bline, ledger, lnote=None):
    sprint, gate, ts, nonce = meta["sprint"], meta["gate"], meta["ts"], meta["nonce"]
    sv = "SKIP"
    r25 = results.get("25")
    if r25 and r25[0] == "PASS":
        m = re.search(r"\d+", r25[3] or "")
        sv = m.group(0) if m else "SKIP"
    ss = ["%s: %s" % (os.path.basename(s)[:-3], story_status(s)) for s in meta["stories"] if os.path.isfile(s)]
    vi, sn = "unknown", ""
    try:
        sn = open(os.path.join(root, "_bmad-output/pipeline-snapshot.md"), encoding="utf-8", errors="replace").read()
        mv = re.search(r"^[-*]\s*\**validation_intensity:?\**:?\s*(\S+)", sn, re.M)
        vi = mv.group(1) if mv else vi
    except OSError:
        pass
    lines = ["## Gate Log: Sprint %s — %s gate (%s)" % (sprint, gate, meta["step"][:-3]), "",
             "Timestamp: %s" % ts,
             "Gate: %s | nonce: %s" % (gate, nonce),
             "validation_intensity: %s" % vi,
             "steering_violations: %s" % sv,
             "hard_block_fail: %s" % ("true" if any(results[c][0] == "FAIL" for c in order) else "false")] + reminder_fields(sn)
    lines += ["story_status:"] + ["  %s" % s for s in ss] if ss else ["story_status: none"]
    lines += ["", "| Check | Result | Evidence |", "|---|---|---|"]
    word = {"PASS": "PASSED", "FAIL": "FAILED", "SKIP": "SKIPPED", "PENDING": "PENDING"}
    ext = dict(meta["ext"])
    last = None
    for c in order:
        res, ex, ev, msg = results[c]
        if c == "14":
            last = c
            continue
        if c in ext:
            label = "[ext:%s] %s" % (os.path.basename(ext[c]).rsplit(".", 1)[0], c)
        else:
            label = "[core] %s — %s" % (c, titles.get(c, c))
        if c == "14":
            res, ev = "PASS", "snapshot updated through snapshot-update.sh; verdict.sh validate-artifact-budget --only pipeline-snapshot.md: %s" % bline
        elif c == "12":
            res, ev = "PASS", "this entry, nonce %s" % nonce
        elif c == "15":
            res, ev = "PASS", "validate-artifact-budget.sh --check-evidence passed on this entry before it was appended"
        elif c == "26":
            res, ev = "PASS", "validate-gate-adjudication.sh %s %s.verdict.json: exit 0" % (meta["gate_type"], nonce)
        elif c == "failure" and c not in ledger:
            res, ev = "SKIP", "no Gate Failure was recorded at this nonce"
        elif c in ("13", "H1", "failure") or (c in ext and meta["kinds"].get(c) != "script"):
            res = ledger.get(c, "PASS")
            # the `record` call's note (a SKIP's inapplicability clause, path:line) joins the row; no note, no suffix
            ev = "recorded by the lead at this nonce" + (": %s" % lnote[c] if (lnote or {}).get(c) else "")
        else:
            ev = ("%s %s %s" % (ev, msg, "examined=" + ex if ex != "-" else "")).strip()
        lines.append(mkrow(label, res, ev))
    if True:
        lines.append("")
        lines.append(mkrow("[core] 14 — %s" % titles.get("14", "Update pipeline snapshot"), "PASS",
                           "snapshot updated through snapshot-update.sh; verdict.sh validate-artifact-budget --only pipeline-snapshot.md: %s" % bline))
    return "\n".join(lines) + "\n"


def mkrow(label, res, ev):
    word = {"PASS": "PASSED", "FAIL": "FAILED", "SKIP": "SKIPPED", "PENDING": "PENDING"}
    tag = ""
    # every script SKIP's evidence BEGINS `reason=<tok>`; a lead row's free-text note never tags the Result cell
    m = re.match(r"reason=(\S+)", ev) if res == "SKIP" else None
    if m:
        tag = " (%s)" % m.group(1)
    return "| %s | %s | %s |" % (label, word.get(res, res) + tag, ev.replace("|", "/"))


def write_metrics(root, meta, results, order, kinds, gm, arms, ledger, validated, waivers=None):
    existing = open(gm).read() if os.path.isfile(gm) else ""
    for l in existing.split("\n"):
        if '"ts":"%s"' % meta["ts"] in l and '"gate":"%s"' % meta["gate_type"] in l and '"sprint":%s,' % meta["sprint"] in l:
            return
    gv = os.path.join(arms["skill_dir"], "steps/gate-validation.md")
    spans = {}
    if os.path.isfile(gv):
        lines = open(gv, encoding="utf-8").read().split("\n")
        idx = [(i, m.group(1)) for i, l in enumerate(lines) for m in [re.match(r"^<!-- CHECK_LOADED: (\S+) -->\s*$", l)] if m]
        for k, (i, c) in enumerate(idx):
            j = idx[k + 1][0] if k + 1 < len(idx) else len(lines)
            spans[c] = len("\n".join(lines[i:j])) // 4
    rc, sha = run(["git", "-C", root, "rev-parse", "HEAD"])
    sha = sha.strip() if rc == 0 else "unknown"
    ext = dict(meta["ext"])
    out = []
    titles, _ = map_titles(arms["skill_dir"])
    for c in order:
        if c in ("12", "13", "14", "15"):
            continue
        res = results[c][0]
        if c == "26" and res == "PENDING":
            res = "PASS" if validated else "SKIP"
        elif c == "H1" and res == "PENDING":
            res = ledger["H1"]
        elif c == "failure" and res == "PENDING":
            continue
        v = {"PASS": "PASS", "FAIL": "FAIL", "SKIP": "NA", "WAIVED": "FAIL_WAIVED", "FAIL_WAIVED": "FAIL_WAIVED"}.get(res, "DEFERRED")
        if c in ext:
            cat, tok = "extension:%s" % os.path.basename(ext[c]).rsplit(".", 1)[0], 1
            try:
                tok = max(1, os.path.getsize(os.path.join(arms["skill_dir"], ext[c])) // 4)
            except OSError:
                pass
        else:
            cat, tok = "core", max(1, spans.get(c, 1))
        row = {"v": 1, "sprint": int(meta["sprint"]), "gate": meta["gate_type"], "phase": meta["step"][:-3],
               "ts": meta["ts"], "sha": sha, "catalog": cat, "check": c,
               "title": titles.get(c, c)[:60], "verdict": v, "defect_class": None,
               "evidence": results[c][2], "tok_slice": tok}
        if res == "FAIL_WAIVED":
            # a judgment verdict FAIL_WAIVED: its own waiver_id
            row["waiver_id"] = (waivers or {}).get(c, "")
        elif v == "FAIL_WAIVED":
            # row 22 WAIVED: its note is the standing headers, ` ; `-joined; the first is the waiver
            row["waiver_id"] = results[c][3].split(" ; ")[0].rstrip()
        out.append(json.dumps(row, separators=(",", ":")))
    with open(gm, "a") as fh:
        fh.write("\n".join(out) + "\n")


# ------------------------------------------------------------------ self-probe
def self_probe():
    row = {"id": "x", "skip": ["empty"], "arm": "", "count": "legacy"}
    assert classify_legacy("ok fine\n", 0, row, DEFAULT_TOKEN)[0] == "PASS"
    assert classify_legacy("EXAMINED NOTHING: none\n", 0, row, DEFAULT_TOKEN)[:2] == ("SKIP", "empty")
    row2 = dict(row, skip=[])
    assert classify_legacy("EXAMINED NOTHING: none\n", 0, row2, DEFAULT_TOKEN)[0] == "FAIL"
    assert classify_legacy("FAIL x\n", 1, row, DEFAULT_TOKEN)[0] == "FAIL"
    g = parse_native("GATE-ARM x PASS examined=0 a:1 m\n", 0, row, ["x"], {"x": []})
    assert g["x"][0] == "FAIL" and g["x"][3] == "examined-nothing"
    g = parse_native("GATE-ARM x PASS a:1 m\n", 0, row, ["x"], {"x": []})
    assert g["x"][3] == "no-count"
    g = parse_native("", 3, row, ["x"], {"x": []})
    assert g["x"][3] == "arm-error rc=3"
    g = parse_native("GATE-ARM x PASS examined=2 a:1 m\n", 0, row, ["x"], {"x": []})
    assert g["x"][0] == "PASS"
    try:
        parse_native("GATE-ARM y PASS examined=2 a:1 m\n", 0, row, ["x"], {})
        raise AssertionError("undeclared id accepted")
    except Exit as e:
        assert e.code == 2
    try:
        build_argv({"id": "x", "arm": "foo.sh {SPRINT}"}, {"SPRINT": None})
        raise AssertionError("unfilled placeholder accepted")
    except Exit as e:
        assert e.code == 2
    try:
        build_argv({"id": "x", "arm": "../foo.sh"}, {})
        raise AssertionError("slash first word accepted")
    except Exit as e:
        assert e.code == 2
    print("gate-run SELF-PROBE PASS: refuses examined-nothing, no-count, arm-error, undeclared id, unfilled placeholder, path-bearing first word; classifies declared SKIP")
    return 0


def main(argv):
    root = os.environ.get("GR_ROOT") or os.getcwd()
    if not argv:
        print("usage: gate-run.sh arms|close ... | --help | --self-probe", file=sys.stderr)
        return 2
    try:
        if argv[0] == "--self-probe":
            return self_probe()
        if argv[0] == "arms":
            return cmd_arms(argv[1:], root)
        if argv[0] == "close":
            return cmd_close(argv[1:], root)
        die(2, "gate-run: unknown command %r" % argv[0])
    except Exit as e:
        if e.msg:
            print(e.msg, file=sys.stderr)
        return e.code


if __name__ == "__main__":
    sys.exit(main(sys.argv[1:]))
