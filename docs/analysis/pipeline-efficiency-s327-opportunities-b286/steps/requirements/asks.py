exec(open(__file__.replace('asks.py', 'lead.py')).read().split("bound = [c[0]")[0])
times = {}
for ts, uses, s, d in events:
    for u in uses:
        if u['name'] == 'AskUserQuestion':
            times[u['id']] = (ts, u['input'])
    c = (d.get('message') or {}).get('content')
    if isinstance(c, list):
        for b in c:
            if b.get('type') == 'tool_result' and b.get('tool_use_id') in times:
                t0, inp = times.pop(b['tool_use_id'])
                ok, txt = results[b['tool_use_id']]
                print(t0.strftime('%d %H:%M'), 'wait_min', round((ts - t0).total_seconds() / 60, 1), 'err' if ok else '')
                for q in inp.get('questions', []):
                    print('   Q:', q.get('question', '')[:260].replace('\n', ' '))
                    print('     opts:', ' / '.join(o.get('label', '')[:50] for o in q.get('options', [])))
                print('   A:', txt[-350:].replace('\n', ' '))
    if d.get('type') == 'user' and isinstance(c, str) and not d.get('isMeta') and not c.startswith('<'):
        print(ts.strftime('%d %H:%M'), 'HUMAN', c[:200].replace('\n', ' '))
