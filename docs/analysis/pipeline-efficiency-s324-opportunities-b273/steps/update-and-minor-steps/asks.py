import json,os
D=os.path.dirname(os.path.abspath(__file__))
rows=json.load(open(D+'/rows.json')); R={r['unit'][:8]:r for r in json.load(open(D+'/sess.json'))}
for r in rows:
    for s in r['sessions']:
        for h in R[s]['askhdr']:
            print(r['name'],s,h[:150])
