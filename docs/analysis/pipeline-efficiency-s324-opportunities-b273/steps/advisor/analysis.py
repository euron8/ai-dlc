#!/usr/bin/env python3 -I
"""Final tables: per-touchpoint time/tokens, gate denials, R classes by engine period. In: calls.json tagged.json dossiers.json + raw transcripts."""
import json, glob, re, collections, statistics
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/advisor324/'
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
C = json.load(open(D + 'tagged.json'))
S = json.load(open(D + 'dossiers.json'))
# hand classes of the 94 first-ok post-compaction calls, by k (index among dossiers with an ok advisor), read by the lead of this reader
cls = {}
def put(c, ks, sub=''):
    for k in ks: cls[k] = (c, sub)
put('CAUGHT', [0, 3, 22, 23, 33, 43, 50], 'JUDG'); put('CAUGHT', [2, 12], 'TRUNC'); put('CAUGHT', [13, 16, 37, 70, 75], 'SNAP')
put('CAUGHT', [10, 32, 54, 64, 81, 82], 'OTHER')
put('CAUGHT*', [4, 6, 18, 38, 41, 47, 49, 52, 53, 57, 60, 61, 62, 63, 68, 72, 83, 85, 88, 89, 90, 91, 92, 93])
put('CONFIRMED', [25, 65]); put('IGNORED', [9, 29]); put('UNCLASSIFIABLE', [31, 56])
for k in range(94):
    if k not in cls: cls[k] = ('ADJUSTED', '')
assert len(cls) == 94
tally = collections.Counter(v[0] for v in cls.values()); print('R first-call classes', dict(tally), 'CAUGHT subs', dict(collections.Counter(v[1] for v in cls.values() if v[0] == 'CAUGHT')))
# ---- engine periods (UTC): install moments from engine-timeline.txt (commit time EST+5h)
PER = [('A 0.1177-0.1202 (before 0.1217)', '2026-11-21T20:27:45'), ('B 0.1217-0.1235 (0.1205 carried)', '2026-11-25T14:03:05'),
       ('C 0.1241-0.1256 (digest-to-end credit)', '2026-11-26T15:29:36'), ('D 0.1258-0.1273 (chunked digest/SKILL)', '2026-11-28T02:52:18'), ('E 0.1277-0.1281 (resume backstop)', '9999')]
def per(ts):
    for name, edge in PER:
        if ts[:19] < edge: return name
    return PER[-1][0]
OKS = [r for r in S if 'adv' in r]
byp = collections.defaultdict(collections.Counter); nper = collections.Counter(); allper = collections.Counter(r['cts'] and per(r['cts']) for r in S)
for k, r in enumerate(OKS):
    p = per(r['cts']); nper[p] += 1; byp[p][cls[k][0]] += 1
print('compactions per period (all 100):', dict(allper))
for name, _ in PER:
    c = byp[name]; n = nper[name]
    print('%-42s n=%2d CAUGHT %2d CAUGHT* %2d ADJ %2d CONF %d IGN %d UNC %d  | CAUGHT%% %.0f  C+C* %% %.0f' % (name, n, c['CAUGHT'], c['CAUGHT*'], c['ADJUSTED'], c['CONFIRMED'], c['IGNORED'], c['UNCLASSIFIABLE'], 100 * c['CAUGHT'] / max(n, 1), 100 * (c['CAUGHT'] + c['CAUGHT*']) / max(n, 1)))
# per-session counts for the three longest
sc = collections.Counter(r['sess'][:8] for r in OKS); print('first-ok R calls per session', sc.most_common(6))
# ---- touchpoint time table
print('\nTP table (all %d advisor tool_use in window)' % len(C))
tot = 0
for tp in ['R', 'G1', 'G2', 'I', 'V1', 'V2', 'P', 'OTHER']:
    xs = [c['secs'] for c in C if c['tp'] == tp and c['secs'] is not None]
    er = sum(1 for c in C if c['tp'] == tp and c['err'])
    print('%-5s calls %3d  errors %2d  sum %6.0f s = %.2f h  mean %.1f  median %.1f  max %.0f' % (tp, sum(1 for c in C if c['tp'] == tp), er, sum(xs), sum(xs) / 3600, statistics.mean(xs), statistics.median(xs), max(xs)))
xs = [c['secs'] for c in C if c['secs'] is not None]
print('ALL calls with a result %d  sum %.0f s = %.2f h  mean %.1f median %.1f ; error results %d ; no result %d' % (len(xs), sum(xs), sum(xs) / 3600, statistics.mean(xs), statistics.median(xs), sum(c['err'] for c in C), sum(c['noresult'] for c in C)))
okx = [c['secs'] for c in C if c['secs'] is not None and not c['err']]
print('non-error results %d sum %.2f h' % (len(okx), sum(okx) / 3600))
# first-ok R call per compaction time
print('first-ok call per compaction (94): %.2f h, median %.1f' % (sum(r['adv']['secs'] for r in OKS) / 3600, statistics.median(r['adv']['secs'] for r in OKS)))
# ---- tokens: usage of the lead turn that issued each advisor call
usage = {}
bys = collections.defaultdict(list)
for c in C: bys[c['sess']].append(c)
tokrows = []
for sid, cs in bys.items():
    want = {c['ln']: c for c in cs}
    f = glob.glob(R + sid + '*.jsonl')[0]
    for i, l in enumerate(open(f), 1):
        if i in want:
            u = json.loads(l)['message']['usage']; c = want[i]
            c['ctx'] = (u.get('input_tokens') or 0) + (u.get('cache_read_input_tokens') or 0) + (u.get('cache_creation_input_tokens') or 0)
            c['out'] = u.get('output_tokens') or 0
ctx = [c['ctx'] for c in C if 'ctx' in c]
print('\ncontext tokens at the call turn (the transcript the advisor is forwarded, proxy): n=%d sum %.1f M, median %d, max %d' % (len(ctx), sum(ctx) / 1e6, statistics.median(ctx), max(ctx)))
for tp in ['R', 'G1', 'G2', 'I', 'V1', 'V2', 'P', 'OTHER']:
    cs = [c['ctx'] for c in C if c['tp'] == tp and 'ctx' in c]
    print('  %-5s n %3d  sum %.1f M  median %d' % (tp, len(cs), sum(cs) / 1e6, statistics.median(cs)))
tin = sum(ctx) / 1e6
print('advisor input at opus list $4/M uncached: $%.0f ; at cache-read $0.2/M: $%.0f ; advice text chars median %d => output ~%d tokens/call' % (4 * tin, 0.2 * tin, statistics.median(len(c['text'] or '') for c in C if not c['err']), statistics.median(len(c['text'] or '') for c in C if not c['err']) / 4))
json.dump(C, open(D + 'tagged2.json', 'w'))
# ---- denials: hook errors mentioning advisor / touchpoint in results, paired with tool name
den = collections.Counter(); denp = collections.Counter()
for sid in sorted({c['sess'] for c in C}):
    f = glob.glob(R + sid + '*.jsonl')[0]
    uses = {}; rows = []
    for l in open(f):
        try: r = json.loads(l)
        except Exception: continue
        m = r.get('message', {}); cc = m.get('content') if isinstance(m, dict) else None
        if not isinstance(cc, list): continue
        ts = r.get('timestamp') or ''
        if not ('2026-11-20T04:17:36' <= ts[:19] <= '2026-11-29T21:59:58'): continue
        for b in cc:
            if b.get('type') == 'tool_use': uses[b['id']] = b['name']
            elif b.get('type') == 'tool_result' and b.get('is_error'):
                t = b.get('content'); t = '\n'.join(x.get('text', '') for x in t if isinstance(x, dict)) if isinstance(t, list) else str(t)
                if 'hook error' in t[:120]:
                    nm = uses.get(b.get('tool_use_id'), '?')
                    if 'touchpoint R is owed' in t or 'post-compact recovery' in t: den['R/recovery-gate:' + nm] += 1
                    elif 'advisor' in t.lower() and ('Rule 32' in t or 'touchpoint' in t.lower()): den['advisor-gate(I/G):' + nm] += 1
print('\nhook denials (executed-call pairing, is_error):', dict(den))
