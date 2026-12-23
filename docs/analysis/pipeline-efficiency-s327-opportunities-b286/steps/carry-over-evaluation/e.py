import json,glob,os,statistics as st
B=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
paths={os.path.basename(p)[:-6]:p for p in glob.glob(B+'*/subagents/*.jsonl')}
P=[json.loads(l) for l in open('/private/tmp/claude-501/s/993211726063/scratchpad/out/spawns.jsonl')]
for role in ('remediator','tea','pm','dev','architect'):
    for sp in (325,327):
        v=[];sk=0;miss=0
        for p in P:
            if p['sprint'] not in(sp,'s%d'%sp) or p['role']!=role or 'carry-over' not in p['step']: continue
            f=paths.get(p['unit']) or paths.get('agent-'+p['unit'])
            if not f: miss+=1;continue
            t=open(f,errors='replace').read()
            sk+='skills are available for use with the Skill tool' in t or 'skill_listing' in t
            for l in t.splitlines():
                r=json.loads(l)
                if r.get('type')=='assistant':
                    u=r['message']['usage'];v.append(u.get('input_tokens',0)+u.get('cache_creation_input_tokens',0)+u.get('cache_read_input_tokens',0));break
        print(role,sp,'n',len(v),'median first-call ctx',st.median(v) if v else None,'with skill list',sk,'missing',miss)
