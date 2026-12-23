import json,glob,os,re,subprocess,collections
P=os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
E='/private/tmp/claude-501/s/993211726063/scratchpad/eff'
F=['artifact-consolidation','bug-investigation','codebase-inventory','deep-codebase-analysis','doc-reconciliation','doc-repair-backfill','discovery','research-requirements','ui-direction','stories-test-strategy','carry-over-evaluation']
S=['fb59fa3a','4eb4a9a3','3616ea71','41f7cec6','e295338f','3b0d6a60','fd75c98a','a7434904','5887f9ab','5f81c28a','27964268','7b562f0e','81b2c807','6611cc51','123d82dd']
rd=collections.defaultdict(set);st=collections.defaultdict(set)
for s in S:
    files=glob.glob(P+s+'*.jsonl')+glob.glob(P+s+'*/subagents/*.jsonl')
    for f in files:
        for l in open(f,errors='replace'):
            if '.md' not in l and 'current_step_file' not in l: continue
            try:r=json.loads(l)
            except:continue
            if r.get('timestamp','')>'2026-12-23T06:00' or r.get('type')!='assistant':continue
            for x in (r.get('message') or {}).get('content') or []:
                if not isinstance(x,dict) or x.get('type')!='tool_use':continue
                i=x.get('input') or {}
                for n in F:
                    if x['name']=='Read' and i.get('file_path','').endswith('steps/%s.md'%n): rd[n].add(s)
                    c=i.get('command','')
                    if re.search(r'--set\s+[\'"]?current_step_file[= ][^;&|]*'+n+r'\.md',c): st[n].add(s)
def sha(v):
    for l in subprocess.check_output(['git','-C',E,'log','--format=%H %s']).decode().split('\n'):
        if re.match(r'\S+ %s[ :]'%re.escape(v),l): return l.split()[0]
a=sha('0.1350.0');b=sha('0.1368.0') or 'HEAD'
def size(ref,n):
    try:return int(subprocess.check_output(['git','-C',E,'cat-file','-s',f'{ref}:core/skills/ai-dlc/steps/{n}.md'],stderr=subprocess.DEVNULL))
    except:return None
for n in F:
    log=subprocess.check_output(['git','-C',E,'log','--format=%s','0'and f'{sha("0.1342.0")}..HEAD','--',f'core/skills/ai-dlc/steps/{n}.md']).decode().split('\n')
    print(n,'read',len(rd[n]),sorted(rd[n])[:4],'set',len(st[n]),'bytes',size(a,n),size(b,n),'changed',[x[:9] for x in log if x])
