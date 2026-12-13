import json,sys,re,collections
f,t0,t1=sys.argv[1:4]
c=collections.Counter(); tools=collections.Counter(); calls=0
for l in open(f):
    d=json.loads(l); ts=d.get('timestamp','')
    if not(t0<=ts<=t1): continue
    m=d.get('message')
    if not isinstance(m,dict): continue
    cont=m.get('content')
    s=json.dumps(cont)
    if d.get('type')=='user':
        if 'Stop hook feedback' in s: c['stophook']+=1
        if 'task-notification' in s: c['tasknotif']+=1
        if 'continued from a previous conversation' in s: c['compact_resume']+=1
    if d.get('type')=='assistant' and isinstance(cont,list):
        calls+=1
        for b in cont:
            if b.get('type')=='tool_use': tools[b['name']]+=1
print(dict(c),'assistant msgs',calls,dict(tools.most_common(12)))
