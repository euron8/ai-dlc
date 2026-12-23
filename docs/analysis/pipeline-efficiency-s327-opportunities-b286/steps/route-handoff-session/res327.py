import json,glob,sys,re
R='/Users/n8/.claude/projects/-Users-n8-git-graph/'
# usage: res327.py <sess8> <HH:MM:SS>... (UTC, day prefix DD) -> tool call + result head
sid=sys.argv[1]; times=sys.argv[2:]
f=glob.glob(R+sid+'*.jsonl')[0]
ids={}
for l in open(f):
    r=json.loads(l); ts=r.get('timestamp','')
    c=(r.get('message') or {}).get('content') if isinstance(r.get('message'),dict) else None
    if not isinstance(c,list): continue
    for b in c:
        if b.get('type')=='tool_use' and any(ts[8:19].replace('T',' ')==t for t in times):
            ids[b['id']]=ts; print('CALL',ts[8:19],b['name'],json.dumps(b['input'])[:400])
        if b.get('type')=='tool_result' and b.get('tool_use_id') in ids:
            cc=b.get('content'); s=cc if isinstance(cc,str) else json.dumps(cc)
            print(' RES',ts[8:19],'ERR' if b.get('is_error') else '',s[:int(1400)])
        if b.get('type')=='advisor_tool_result' and b.get('tool_use_id') in ids:
            print(' ADV',json.dumps(b.get('content'))[:1500])
