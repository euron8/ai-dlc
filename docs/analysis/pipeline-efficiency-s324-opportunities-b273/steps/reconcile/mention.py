"""Counts `--set current_step_file X` matches (SET_RE of extract.py, after heredoc stripping) that sit inside a double- or single-quoted
argument of the command (a MENTION in --activity / --note text), against matches that are bare arguments. Lead transcripts, pipeline-bucket
sessions, window 2026-11-20T04:17:36Z..2026-11-29T22:00Z and the s323 window (2026-11-12T13:45:38Z..2026-11-20T04:17:36Z)."""
import json, glob, re, sys, shlex, collections, os
SET_RE = re.compile(r"--set\s+[\"']?current_step_file[\"']?\s+[\"']?([\w./-]+)")
def strip_heredocs(cmd):
    out = []; end = None
    for ln in cmd.split("\n"):
        if end is not None:
            if ln.strip() == end: end = None
            continue
        out.append(ln)
        m = re.search(r"<<-?\s*(?:'([^']+)'|\"([^\"]+)\"|([A-Za-z_][A-Za-z0-9_]*))", ln)
        if m: end = m.group(1) or m.group(2) or m.group(3)
    return "\n".join(out)
def inquote(s, pos):
    q = None; i = 0
    while i < pos:
        ch = s[i]
        if q is None:
            if ch in "\"'": q = ch
            elif ch == '\\': i += 1
        else:
            if ch == '\\' and q == '"': i += 1
            elif ch == q: q = None
        i += 1
    return q is not None
W0, W1 = '2026-11-12T13:45:38', '2026-11-29T22:00:00'
res = collections.Counter(); ex = []
for p in sorted(glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/*.jsonl')):
    for l in open(p, errors='replace'):
        if 'current_step_file' not in l: continue
        try: r = json.loads(l)
        except Exception: continue
        t = r.get('timestamp') or ''
        if not (W0 <= t < W1) or r.get('type') != 'assistant': continue
        for x in (r.get('message') or {}).get('content') or []:
            if not isinstance(x, dict) or x.get('type') != 'tool_use' or x.get('name') != 'Bash': continue
            s = strip_heredocs(str((x.get('input') or {}).get('command') or ''))
            if 'snapshot-update.sh' not in s: continue
            for m in SET_RE.finditer(s):
                sp = 323 if t < '2026-11-20T04:17:36' else 324
                k = 'mention-in-quotes' if inquote(s, m.start()) else 'bare-argument'
                res[(sp, k)] += 1
                if k == 'mention-in-quotes' and len(ex) < 400: ex.append((sp, os.path.basename(p)[:8], t[:19], m.group(1)))
print(dict(res))
for e in ex[:30]: print(e)
