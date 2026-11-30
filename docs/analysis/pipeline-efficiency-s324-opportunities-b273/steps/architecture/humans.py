import json,sys
P,lo,hi=sys.argv[1:4]
with open(P) as f:
    for l in f:
        d=json.loads(l)
        if d.get('type')=='user' and lo<=d['timestamp']<=hi:
            m=d['message']; c=m.get('content')
            if isinstance(c,list):
                if any(b.get('type')=='tool_result' for b in c): continue
                c=' '.join(b.get('text','') for b in c if isinstance(b,dict))
            c=(c or '')
            tag='NOTIF' if c.startswith('<task-notification') else 'HOOK' if c.startswith('Stop hook') else 'COMPACT' if 'continued from a previous conversation' in c[:200] else 'HUMAN?'
            if tag=='NOTIF': continue
            print(d['timestamp'][11:19],tag,d.get('origin'),c[:200].replace('\n',' '))
