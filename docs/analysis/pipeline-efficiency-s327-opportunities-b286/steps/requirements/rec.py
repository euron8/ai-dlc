exec(open(__file__.replace('rec.py', 'lead.py')).read().split("bound = [c[0]")[0])
q = took = hasrec = 0
for ts, uses, s, d in events:
    for u in uses:
        if u['name'] == 'AskUserQuestion' and u['id'] in results and not results[u['id']][0]:
            c = results[u['id']][1]
            for x in u['input']['questions']:
                q += 1
                first = x['options'][0]['label']
                hasrec += 'Rec' in first
                got = ('="' + first) in c
                took += got
                if not got:
                    print('not-seen-in-result(truncated or other)', ts, first, len(c))
print('questions', q, 'first option badged', hasrec, 'first option chosen', took)
