import json, glob, datetime as dt
R = '/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/reconcile.1TwBiS/'
tops = json.load(open(R + 'top_waits.json'))[:12]
def T(s): return dt.datetime.fromisoformat(s.replace('Z', '+00:00')).timestamp()
def txt(c):
    if isinstance(c, str): return c
    return ' '.join((x.get('text') or '') if x.get('type') == 'text' else '' for x in (c or []) if isinstance(x, dict))
for w in tops:
    p = glob.glob('/Users/n8/.claude/projects/-Users-n8-git-graph/' + w['sess'] + '*.jsonl')[0]
    b, e = w['start'], w['end']
    last_ask = None; last_text = ''; after = ''; touch = None
    for l in open(p, errors='replace'):
        try: r = json.loads(l)
        except Exception: continue
        t = r.get('timestamp')
        if not t: continue
        tt = T(t)
        m = r.get('message') or {}; c = m.get('content')
        if tt <= b + 1:
            if r.get('type') == 'assistant' and isinstance(c, list):
                for x in c:
                    if isinstance(x, dict) and x.get('type') == 'text' and x.get('text', '').strip(): last_text = x['text'].strip()
                    if isinstance(x, dict) and x.get('type') == 'tool_use':
                        if x.get('name') == 'AskUserQuestion':
                            qs = (x.get('input') or {}).get('questions') or []
                            last_ask = ' || '.join(str((q or {}).get('question') or '')[:230] for q in qs[:2])
                        elif x.get('name') == 'Bash' and 'pipeline-paused.flag' in str((x.get('input') or {}).get('command') or ''):
                            touch = t[11:19]
        elif tt >= e - 1 and not after:
            if r.get('type') == 'user':
                if isinstance(c, list):
                    for x in c:
                        if isinstance(x, dict) and x.get('type') == 'tool_result':
                            after = 'TOOL_RESULT ' + txt(x.get('content'))[:110].replace('\n', ' ')
                    if not after: after = 'PROMPT ' + txt(c)[:110].replace('\n', ' ')
                else: after = 'PROMPT ' + str(c)[:110].replace('\n', ' ')
    print(f"#{w['rank']} {w['why']} {w['gap']/3600:.2f}h {dt.datetime.fromtimestamp(w['start'], dt.timezone.utc):%m-%d %H:%M}Z..{dt.datetime.fromtimestamp(w['end'], dt.timezone.utc):%H:%M}Z {w['sess'][:8]} {w['step']}")
    if w['why'] == 'ask': print('   ASK:', (last_ask or '(none found)')[:300])
    else: print('   LAST LEAD TEXT:', last_text[:260].replace('\n', ' '), '| touch', touch)
    print('   NEXT:', after[:140])
