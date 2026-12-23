import json,glob,os,re,datetime
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
def p(x): return datetime.datetime.fromisoformat(x.replace('Z','+00:00')).timestamp()
# (label, session, window start, window end, regex for the refusal/defect text)
C=[('subject-axis','fb59fa3a','12-13T16:00','12-13T17:30',r'--axis subject'),
('inflight-regex','fb59fa3a','12-13T22:00','12-13T23:40',r'--row-add|stopped row|hyphen'),
('focus-glob','4eb4a9a3','12-14T21:00','12-14T23:20',r'focus\.txt|cycle-state'),
('serial-opener','4eb4a9a3','12-15T11:30','12-15T13:00',r'serial opener|serial-repair|--escalations'),
('mark-heading','3616ea71','12-15T16:30','12-15T17:40',r'findings=4|quoted the label|unquoted'),
('keep-sections','3616ea71','12-15T17:40','12-15T18:50',r'UNWRITTEN|split a dir'),
('gate-idempotence','3616ea71','12-15T20:30','12-15T21:20',r'gate-passed|already'),
('cross-dir','3616ea71','12-16T00:00','12-16T01:00',r'ONE DISPATCH|one shard dir|misfire|REFUSED.*shard'),
('spec-join','3616ea71','12-16T00:50','12-16T01:30',r'never mapped|spec-join'),
('cap-deny','3616ea71','12-18T18:00','12-18T19:55',r'CAPPED|artifact_sha_after'),
('empty-lanes','3616ea71','12-20T22:00','12-20T22:58',r'no shard records|no-parts|no parts')]
for lab,s,a,b,rx in C:
    f=glob.glob(P+s+'*.jsonl')[0]
    first=None;n=0;uses={}
    for l in open(f,errors='replace'):
        try:r=json.loads(l)
        except:continue
        t=r.get('timestamp','')
        if not (a<=t[5:16]<=b):continue
        c=(r.get('message') or {}).get('content')
        if not isinstance(c,list):continue
        for x in c:
            if not isinstance(x,dict):continue
            if x.get('type')=='tool_use': uses[x['id']]=x
            elif x.get('type')=='tool_result':
                v=x.get('content')
                if isinstance(v,list): v=' '.join(y.get('text','') for y in v if isinstance(y,dict))
                m=re.search(rx,v or '')
                u=uses.get(x['tool_use_id'],{})
                cmd=json.dumps(u.get('input'))
                if m and (x.get('is_error') or re.search(r'REFUS|refus|FAIL|deny|BLOCK|Error',v)) and not re.search(r'^"?\{"file_path": ".*steps/',cmd):
                    n+=1
                    if first is None: first=(t[5:19],u.get('name'),cmd[:110],v[max(0,m.start()-80):m.start()+90].replace('\n',' '))
    print(lab,'refusal-hits',n,'first',first)
