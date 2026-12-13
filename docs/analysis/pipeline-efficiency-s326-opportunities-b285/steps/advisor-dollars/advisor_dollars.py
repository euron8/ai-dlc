#!/usr/bin/env python3
"""Advisor-iteration dollars per sprint and seat (lead/subagent), and sonnet-5-5 cache-read tokens.
Usage: python3 -I advisor_dollars.py <graph transcripts dir>
Dedupe by message id. Sprint edges from the batch-285 edges.tsv. Prices: list $/M (claude-api skill, cached 2026-11-03)."""
import json, glob, os, sys, collections
base = sys.argv[1]
E = [('324','2026-11-20T04:17:36','2026-11-29T22:01:02'), ('325','2026-11-29T22:01:02','2026-12-08T00:28:00'),
     ('326','2026-12-08T00:28:00','2026-12-12T19:46:46')]
P = {'claude-opus-5-5': (4, 20, .2, 5), 'claude-fable-5-2': (8, 40, .2, 10), 'claude-fable-5-1': (10, 50, .25, 12.5)}
def sp(ts):
    for n, a, b in E:
        if a <= ts < b: return n
adv = collections.defaultdict(lambda: [0, 0.0, 0, 0, 0, 0]); rd = collections.Counter(); seen = set(); top = collections.Counter()
for f in glob.glob(os.path.join(base, '**', '*.jsonl'), recursive=True):
    who = 'sub' if '/subagents/' in f else 'lead'
    try: fh = open(f, errors='replace')
    except OSError: continue
    for line in fh:
        if '"usage"' not in line: continue
        try: r = json.loads(line)
        except ValueError: continue
        m = r.get('message') or {}; mid = m.get('id')
        if not mid or mid in seen: continue
        n = sp((r.get('timestamp') or '')[:19])
        if not n: continue
        seen.add(mid); u = m.get('usage') or {}
        if m.get('model') == 'claude-sonnet-5-5': rd[(n, who)] += u.get('cache_read_input_tokens', 0) or 0
        its = u.get('iterations') or []
        if any(x.get('type') == 'advisor_message' for x in its):
            top[(n, who, 'top_in')] += u.get('input_tokens', 0) or 0
        for x in its:
            if x.get('type') != 'advisor_message': continue
            p = P.get(x.get('model'), P['claude-opus-5-5'])
            i, o, cr, cw = (x.get(k, 0) or 0 for k in ('input_tokens','output_tokens','cache_read_input_tokens','cache_creation_input_tokens'))
            a = adv[(n, who, x.get('model'))]
            a[0] += 1; a[1] += (i*p[0] + o*p[1] + cr*p[2] + cw*p[3]) / 1e6; a[2] += i; a[3] += o; a[4] += cr; a[5] += cw
print('sprint seat model advisor_iterations usd in_tok out_tok cache_read cache_write')
for k in sorted(adv): a = adv[k]; print(*k, a[0], round(a[1], 1), *a[2:])
print('\nsprint seat top_level_input_tokens_on_advisor_records')
for k in sorted(top): print(*k, top[k])
print('\nsprint seat sonnet-5-5_cache_read_tokens overstatement_usd_at_0.2_vs_0.1')
for k in sorted(rd): print(*k, rd[k], round(rd[k]*0.1/1e6, 1))
