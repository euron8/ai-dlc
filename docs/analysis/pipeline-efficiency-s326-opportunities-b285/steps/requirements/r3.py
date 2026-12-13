import json,glob,os,collections,sys
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
LO='2026-12-02T09:05:00Z'; HI='2026-12-08T00:28:00Z'
names=['changelog-requirements','requirements-context','requirements-subject','requirements-adversarial-p','requirements-elicitation','requirements-party-repair','requirements-repair-p','requirements-serial-repair','locked-requirements','SPEC.md','.memlog','requirements-render-repair','requirements-party-serial']
cnt=collections.Counter(); ctrl=collections.Counter()
files=glob.glob(P+'*.jsonl')+glob.glob(P+'*/subagents/*.jsonl')
scanned=0
for f in files:
    uses={};
    try: fh=open(f)
    except: continue
    for l in fh:
        if 's325' not in l and 'locked-requirements' not in l and 'SPEC.md' not in l and 'changelog-requirements' not in l:
            # tool_results may lack path; keep scanning cheaply
            pass
        try: o=json.loads(l)
        except: continue
        ts=o.get('timestamp') or ''
        if not (LO<=ts<=HI): continue
        c=(o.get('message') or {}).get('content')
        if not isinstance(c,list): continue
        for b in c:
            if not isinstance(b,dict): continue
            if b.get('type')=='tool_use': uses[b['id']]=(b['name'],json.dumps(b['input']))
            if b.get('type')=='tool_result':
                u=uses.get(b.get('tool_use_id'))
                if not u or b.get('is_error'): continue
                nm,inp=u
                if nm not in('Read','Bash','Grep'): continue
                if '/s325/' not in inp and 'SPEC.md' not in inp and 'locked-requirements' not in inp: continue
                scanned+=1
                for n in names:
                    if n in inp and ('s325' in inp or n in('locked-requirements','SPEC.md')):
                        kind='sub' if '/subagents/' in f else 'lead'
                        cnt[(n,nm,kind)]+=1
                        if n in('changelog-requirements','requirements-context','requirements-subject'): print(ts[:16],kind,nm,inp[:260])
                if 'zzqx-nope' in inp: ctrl['x']+=1
print('executed s325-ish calls scanned',scanned,'control zzqx',ctrl['x'])
for k,v in sorted(cnt.items()): print(k,v)
