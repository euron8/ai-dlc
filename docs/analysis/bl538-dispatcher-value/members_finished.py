"""BL-538: in each lead-run round of 15 or more members in which the lead compacted, how many members' transcripts
end on a normal text reply (not an API error, not a tool call). It does not show that a deliverable was accepted, and
it cannot see a seat that was never launched.
Usage: members_finished.py OUT  (needs OUT/spawns.json and OUT/rounds.json; same EXTRACT_WIN_END as rounds.py)"""
import json,os,sys
src=open(os.path.join(os.path.dirname(os.path.abspath(__file__)),'rounds.py')).read().split("rows.sort(")[0]
exec(src)
R2=json.load(open(os.path.join(sys.argv[1],'rounds.json')))
big=[r for r in R2 if r['k']=='L' and r['sprint']>=321 and r['n']>=15]
print('lead-run rounds of 15 or more',len(big),'with a compaction',sum(r['comp']>0 for r in big))
for r in big:
    if not r['comp']:continue
    cur=[]
    for c in lc:
        if c['owner'][:8]!=r['s'] or not c['agent'] or c['agent'] in disp or not key(c) or c['ts']<r['ts']:continue
        if cur and T(c['ts'])-T(cur[-1]['ts'])>150:break
        cur.append(c)
    a=T(r['ts']);b=a+r['wall']*60;done=0
    at=[dt.datetime.fromtimestamp(x[0],dt.timezone.utc).strftime('%H:%M:%SZ') for x in L(cur[0]['owner']) if x[1]=='c' and a<=x[0]<=b]
    for m in cur:
        last=None
        for l in open(meta[m['agent']]['path'],errors='replace'):
            try:d=json.loads(l)
            except Exception:continue
            if (d.get('timestamp') or '')<=WIN_END and d.get('type')=='assistant':last=d
        done+=bool(last and not last.get('isApiErrorMessage') and any(x.get('type')=='text' for x in last['message']['content']))
    print('s%d'%r['sprint'],r['s'],r['ts'][:19]+'Z','members',len(cur),'ended on a text reply',done,'compaction',' '.join(at),'|',r['desc'][:44])
