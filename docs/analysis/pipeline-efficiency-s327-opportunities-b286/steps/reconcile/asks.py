"""asks.py: s327 session map, gaps between sessions, overlap of operator spans with other sessions, and every AskUserQuestion."""
import sys, json, os, pickle, collections, datetime as dt, glob, re
R = os.path.dirname(os.path.abspath(__file__)) + '/'
ROOT = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def I(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%m-%d %H:%M')
rows, _ = pickle.load(open(R + 'v_defaults/rows.pkl', 'rb'))
S = collections.defaultdict(lambda: [1e18, 0, collections.Counter(), ''])
for r in rows:
    if r['sp'] == 327:
        e = T(r['t']); x = S[r['s']]; x[0] = min(x[0], e); x[1] = max(x[1], e); x[2][r['c']] += r['gap']; x[3] = r['bk']
prev = None
print('sessions of s327 (first, last, bucket, hours a/o/g/x)')
for s, x in sorted(S.items(), key=lambda k: k[1][0]):
    c = x[2]; print(' ', s[:8], I(x[0]), I(x[1]), x[3], '%.1f %.1f %.1f %.1f' % (c['a']/3600, c['o']/3600, c['g']/3600, c['x']/3600))
# union of pipeline sessions
iv = sorted((x[0], x[1], s) for s, x in S.items() if x[3] == 'pipeline')
print('pipeline gaps between sessions (not charged):')
end = iv[0][1]; tot = 0
for a, b, s in iv[1:]:
    if a > end: print('  %s -> %s %.1f h' % (I(end), I(a), (a - end) / 3600)); tot += a - end
    else: print('  overlap at', s[:8], '%.2f h' % ((min(end, b) - a) / 3600))
    end = max(end, b)
print(' sum gaps h %.1f; first %s last %s span h %.1f' % (tot / 3600, I(iv[0][0]), I(end), (end - iv[0][0]) / 3600))
# asks
n = 0; tot = 0; asks = []
for s, x in S.items():
    pend = {}
    for l in open(ROOT + '/' + s + '.jsonl', errors='replace'):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get('timestamp'); m = r.get('message') or {}; c = m.get('content')
        if not t or T(t) < x[0] - 1 or T(t) > x[1] + 1 or not isinstance(c, list): continue
        for b in c:
            if not isinstance(b, dict): continue
            if b.get('type') == 'tool_use' and b.get('name') == 'AskUserQuestion': pend[b['id']] = (T(t), b['input'])
            elif b.get('type') == 'tool_result' and b.get('tool_use_id') in pend:
                t0, inp = pend.pop(b['tool_use_id'])
                if b.get('is_error'): continue
                asks.append((t0, T(t), s, x[3], inp, str(b.get('content'))))
    for k, v in pend.items(): asks.append((v[0], None, s, x[3], v[1], 'UNANSWERED'))
asks.sort(key=lambda a: a[0])
print('executed AskUserQuestion calls:', len(asks))
rec = 0; other = 0
for t0, t1, s, bk, inp, res in asks:
    qs = inp.get('questions') or []
    pairs = []
    for q in qs:
        m = re.search(re.escape('"' + q['question']) + r'"\s*=\s*"(.*?)"', res, re.S)
        labels = [o['label'] for o in q.get('options', [])]
        ans = m.group(1) if m else None
        pairs.append(('rec' if ans and '(Recommended)' in ans else ('?' if ans is None else 'OTHER:' + ans[:80])))
    print(' %s %s %6s min %s %s q=%d %s | %s' % (I(t0), s[:8], '%.0f' % ((t1 - t0) / 60) if t1 else 'open', bk[:4], '', len(qs), pairs, qs[0].get('header') if qs else ''))
    if t1: tot += t1 - t0
print('total ask wall h %.2f' % (tot / 3600))
