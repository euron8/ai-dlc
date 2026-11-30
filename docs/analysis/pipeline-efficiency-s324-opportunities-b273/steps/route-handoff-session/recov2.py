#!/usr/bin/env python3 -I
"""Per compaction in s323/s324 pipeline sessions: the recover hook block (length, step file named, narrowed or whole), then the step-file Reads
in the first 30 tool calls (file, bytes, count), and whether they exceed the mandate. Input: graph transcripts via ev.jsonl session list. Output recov2.json + summary."""
import json, re, glob, collections, statistics as S
D = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-route.LoGyrc/'
R = '/Users/n8/.claude/projects/-Users-n8-git-graph/'
T = lambda s: __import__('datetime').datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
ses = [json.loads(l) for l in open(D + 'ev.jsonl')]
out = []
for s in ses:
    if s['sprint'] not in (323, 324) or 'ai-dlc' not in s['skills']: continue
    f = glob.glob(R + s['sess'] + '.jsonl')[0]
    rows = []
    for l in open(f):
        try: rows.append(json.loads(l))
        except Exception: pass
    cbs = [i for i, r in enumerate(rows) if r.get('subtype') == 'compact_boundary']
    for ci, i in enumerate(cbs):
        end = cbs[ci + 1] if ci + 1 < len(cbs) else len(rows)
        hook = None; pend = {}; k = 0; reads = []
        for r in rows[i:end]:
            a = r.get('attachment')
            if isinstance(a, dict) and a.get('type') == 'hook_success' and hook is None:
                txt = json.dumps(a)
                if 'POST-COMPACT RECOVERY' in txt:
                    m = re.search(r'additionalContext"\s*:\s*"((?:[^"\\]|\\.)*)"', txt.replace('\\"', '"') if False else txt)
                    hook = txt
            m = r.get('message', {}); c = m.get('content') if isinstance(m, dict) else None
            if not isinstance(c, list): continue
            for b in c:
                if b.get('type') == 'tool_use':
                    k += 1
                    if b['name'] == 'Read' and k <= 30:
                        pend[b['id']] = (k, b['input'].get('file_path', ''), b['input'].get('offset'), b['input'].get('limit'))
                elif b.get('type') == 'tool_result' and b.get('tool_use_id') in pend:
                    kk, fp, off, lim = pend[b['tool_use_id']]
                    reads.append((kk, fp, off, lim, len(json.dumps(b.get('content')))))
        hl = len(hook) if hook else 0
        nar = bool(hook and re.search(r'offset=1 limit=', hook))
        stepnamed = re.search(r'steps/([A-Za-z0-9_\-]+\.md)', hook or '')
        out.append(dict(sess=s['sess'][:8], sprint=s['sprint'], t=T(rows[i]['timestamp']), hook_len=hl, narrowed=nar, step=stepnamed.group(1) if stepnamed else None,
                        reads=[(kk, fp.split('/skills/ai-dlc/')[-1][:60], off, lim, nb) for kk, fp, off, lim, nb in reads]))
json.dump(out, open(D + 'recov2.json', 'w'))
for sp in (323, 324):
    x = [o for o in out if o['sprint'] == sp]
    hk = [o for o in x if o['hook_len']]
    nar = [o for o in hk if o['narrowed']]
    stepb = [sum(nb for kk, fp, off, lim, nb in o['reads'] if '/steps/' in fp or fp.startswith('steps/')) for o in x]
    stepb_n = [sum(nb for kk, fp, off, lim, nb in o['reads'] if fp.startswith('steps/')) for o in nar]
    stepb_w = [sum(nb for kk, fp, off, lim, nb in o['reads'] if fp.startswith('steps/')) for o in hk if not o['narrowed']]
    print(sp, 'compactions', len(x), 'with hook block', len(hk), 'hook len median', S.median([o['hook_len'] for o in hk]) if hk else 0, 'narrowed', len(nar),
          '| step-file read KB first30: narrowed-mandate mean %.1f (n %d), whole-mandate mean %.1f (n %d)' % (S.mean(stepb_n) / 1024 if stepb_n else 0, len(stepb_n), S.mean(stepb_w) / 1024 if stepb_w else 0, len(stepb_w)))
