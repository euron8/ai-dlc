"""Completeness check for the REFUSED scan: every s325 lead Bash call running join-remediator-shards.sh or
merge-adversarial-shards.sh (not --check-part/--check-shard), paired by id; counts them, and lists those whose result
carries no 'REFUSED:' but shows a non-zero exit (is_error, or an rc/RC/exit echo with a non-zero value), and those
whose output went to a file (> or tee) so the result may not show the program's lines.
Control, same invocation: the same count over s324 (88 REFUSED rows recorded there must be <= its call count)."""
import collections, glob, json, os, re
ROOT = os.path.expanduser("~/.claude/projects/-Users-n8-git-graph")
WIN_END = os.environ.get("EXTRACT_WIN_END") or "2099"
CMD = re.compile(r"(join-remediator-shards|merge-adversarial-shards)\.sh")
def sp(t): return "s324" if "2026-11-20T04:17:36" <= t < "2026-11-29T22:01:02.570Z" else "s325" if t >= "2026-11-29T22:01:02.570Z" else "other"
n = collections.Counter(); out = []
for p in sorted(glob.glob(ROOT + "/*.jsonl")):
    uses = {}
    for l in open(p, errors="replace"):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get("timestamp") or ""
        if t > WIN_END: continue
        c = (r.get("message") or {}).get("content")
        if not isinstance(c, list): continue
        for x in c:
            if not isinstance(x, dict): continue
            if x.get("type") == "tool_use" and x.get("name") == "Bash":
                cmd = (x.get("input") or {}).get("command", "")
                if CMD.search(cmd) and "--check-part" not in cmd and "--check-shard" not in cmd and "snapshot-update" not in cmd:
                    uses[x["id"]] = (t, cmd)
            elif x.get("type") == "tool_result" and x.get("tool_use_id") in uses:
                t0, cmd = uses.pop(x["tool_use_id"]); cc = x.get("content"); cc = cc if isinstance(cc, str) else json.dumps(cc)
                s = sp(t0); n[(s, "calls")] += 1
                ref = "REFUSED:" in cc
                if ref: n[(s, "with-REFUSED")] += 1
                nz = x.get("is_error") or re.search(r"(?i)\b(rc|exit|join_rc|[a-z0-9_]*rc)[=:]\s*[1-9]", cc)
                redir = re.search(r"(>\s*\S|\btee\b)", cmd)
                if s == "s325" and not ref and (nz or redir):
                    out.append((t0, os.path.basename(p)[:8], "nonzero" if nz else "zero/unknown", "redirect" if redir else "-", cmd[:200].replace("\n", " ; "), cc[:240].replace("\n", " ; ")))
for o in sorted(out): print("%s %s %s %s | %s | RESULT %s" % o)
print({"%s %s" % k: v for k, v in sorted(n.items())})
