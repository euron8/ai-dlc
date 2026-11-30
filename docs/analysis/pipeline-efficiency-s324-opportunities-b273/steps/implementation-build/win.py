import json,sys
D='/private/tmp/claude-501/-Users-n8-git-ai-dlc/b71f9d38-1b86-4ecc-ae15-89de6ec3f1f2/scratchpad/step-impl-build.xdj9Ov/'
s,a,b,w=sys.argv[1],sys.argv[2],sys.argv[3],int(sys.argv[4]) if len(sys.argv)>4 else 160
for l in open(D+'lead_%s.jsonl'%s):
    r=json.loads(l)
    t=r.get('ts','')
    if r.get('ev'):
        if a<=t<=b: print(t[11:19],'EV',r['ev'],(r.get('head') or '')[:w].replace('\n',' '))
        continue
    if a<=t<=b: print(t[11:19],(r.get('rts') or '')[11:19],r['name'],'ERR' if r.get('err') else '',(r.get('desc') or '')[:40] if r['name']=='Agent' else '',(r.get('inp') or '')[:w].replace('\n',' '))
