exec(open(__file__.replace('steps.py','lead.py')).read().split("bound = [c[0]")[0])
import collections, json, re
c=collections.Counter()
for ts,uses,s,d in events:
    for u in uses:
        if u['id'] in results and not results[u['id']][0]:
            a=json.dumps(u.get('input'))
            for k in ('steps/requirements.md','steps/research-requirements.md','steps/discovery.md','steps/_gate-procedures.md'):
                if k in a: c[k]+=1
print(dict(c))
