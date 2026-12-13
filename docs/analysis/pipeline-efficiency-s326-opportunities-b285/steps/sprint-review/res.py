import json,re,sys
f=sys.argv[1]
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not('2026-12-12T06:55'<=ts<='2026-12-12T10:35'): continue
    s=json.dumps(d.get('message',''))
    for m in re.finditer(r'RESULT (PASS|FAIL)[^"\\]{0,160}',s):
        print(ts[11:19],d.get('type'),m.group(0)[:170])
