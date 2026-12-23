"""spans.py SPRINT CLASS MINMINUTES: merged spans of per-record class CLASS (o=operator wait, g=long agent wait)
from v_defaults/recs.jsonl (pipeline sessions), with the transcript context that opened and closed each."""
import sys, json, os, collections, datetime as dt, glob, re, pickle
R = os.path.dirname(os.path.abspath(__file__)) + '/'
SP = int(sys.argv[1]); CL = sys.argv[2]; MIN = float(sys.argv[3])
ROOT = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph')
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def I(x): return dt.datetime.fromtimestamp(x, dt.timezone.utc).strftime('%m-%d %H:%M:%S')
rows, usage = pickle.load(open(R + 'v_defaults/rows.pkl', 'rb'))
by = collections.defaultdict(list); tot = 0.0
for r in rows:
    if r['sp'] == SP and r['bk'] == 'pipeline' and r['c'] == CL and r['gap'] > 0:
        e = T(r['t']); by[r['s']].append((e - r['gap'], e, r['step'])); tot += r['gap']
spans = []
for s, L in by.items():
    L.sort(); cur = None
    for a, b, st in L:
        if cur and a - cur[1] <= 120:
            cur[1] = max(cur[1], b); cur[2] += b - a; cur[3][st] += b - a
        else:
            cur = [a, b, b - a, collections.Counter({st: b - a}), s]; spans.append(cur)
spans.sort()
print('sprint', SP, 'class', CL, 'total h %.2f' % (tot / 3600), 'merged spans', len(spans), 'spans > %d min' % MIN,
      sum(1 for x in spans if x[2] > MIN * 60), 'their h %.2f' % (sum(x[2] for x in spans if x[2] > MIN * 60) / 3600))
cache = {}
def load(s):
    if s not in cache:
        out = []
        for l in open(ROOT + '/' + s + '.jsonl', errors='replace'):
            try: r = json.loads(l)
            except Exception: continue
            if r.get('timestamp'): out.append((T(r['timestamp']), r))
        cache[s] = out
    return cache[s]
def brief(r, n=150):
    ty = r.get('type'); m = r.get('message') or {}; c = m.get('content'); o = []
    if ty == 'attachment':
        a = r.get('attachment') or {}
        return 'attach:%s %s %s' % (a.get('type'), (a.get('origin') or ''), str(a.get('prompt') or '')[:n])
    if ty == 'queue-operation': return 'queueop %s %s' % (r.get('operation'), str(r.get('content'))[:n])
    if ty == 'system': return 'system %s %s' % (r.get('subtype'), str(r.get('content'))[:80])
    if isinstance(c, str): o.append('text:' + c[:n])
    elif isinstance(c, list):
        for x in c:
            if x.get('type') == 'text': o.append('text:' + x['text'][:n])
            elif x.get('type') == 'tool_use':
                inp = x.get('input') or {}
                o.append('USE %s %s' % (x.get('name'), json.dumps(inp.get('command') or inp.get('file_path') or inp.get('questions') or inp)[:n]))
            elif x.get('type') == 'tool_result':
                o.append('RESULT%s %s' % ('(err)' if x.get('is_error') else '', str(x.get('content'))[:n]))
            elif x.get('type') == 'thinking': o.append('thinking')
    flags = ''.join(' [%s]' % k for k in ('isMeta', 'isCompactSummary', 'isSidechain') if r.get(k))
    if r.get('origin'): flags += ' origin=%s' % json.dumps(r['origin'])[:60]
    return '%s%s %s' % (ty, flags, ' | '.join(o).replace('\n', ' '))
sel = [x for x in spans if x[2] > MIN * 60]
for k, (a, b, d, sts, s) in enumerate(sel):
    L = load(s)
    print('\n== span %d: %s -> %s  %.0f min (wall %.0f) sess %s step %s' % (k + 1, I(a), I(b), d / 60, (b - a) / 60, s[:8], sts.most_common(1)[0][0]))
    before = [(t, r) for t, r in L if t <= a + 0.5 and r.get('type') in ('assistant', 'user', 'attachment', 'queue-operation')]
    # last pause-flag touch, ask and assistant text before the span
    lasttxt = [(t, r) for t, r in before if r.get('type') == 'assistant' and any(x.get('type') == 'text' for x in (r['message'].get('content') or []) if isinstance(x, dict))]
    uses = [(t, x) for t, r in before if r.get('type') == 'assistant' for x in (r['message'].get('content') or []) if isinstance(x, dict) and x.get('type') == 'tool_use']
    fl = [(t, x) for t, x in uses[-60:] if 'pipeline-paused.flag' in str((x.get('input') or {}).get('command', ''))]
    if fl: print('  lastflagcmd', I(fl[-1][0]), str(fl[-1][1]['input']['command'])[:150].replace('\n', ' '))
    if uses: print('  lasttool', I(uses[-1][0]), uses[-1][1]['name'], json.dumps(uses[-1][1].get('input'))[:160])
    if lasttxt:
        t, r = lasttxt[-1]; tx = ' '.join(x['text'] for x in r['message']['content'] if x.get('type') == 'text').replace('\n', ' ')
        print('  lasttext', I(t), tx[:220], '...', tx[-220:] if len(tx) > 440 else '')
    for t, r in [(t, r) for t, r in before if a - t < 60][-3:]: print('  pre ', I(t), brief(r, 110))
    inside = [(t, r) for t, r in L if a + 0.5 < t <= b + 0.5]
    real = [(t, r) for t, r in inside if r.get('type') in ('assistant', 'user', 'attachment', 'queue-operation')]
    print('  inside records', len(inside))
    for t, r in real[:3]: print('  in  ', I(t), brief(r, 130))
    for t, r in real[-3:] if len(real) > 3 else []: print('  end ', I(t), brief(r, 130))
    post = [(t, r) for t, r in L if t > b + 0.5 and r.get('type') in ('assistant', 'user')][:2]
    for t, r in post: print('  post', I(t), brief(r, 130))
