import subprocess,re
T='/private/tmp/claude-501/s/993211726063/scratchpad/eff'; G='/Users/n8/git/graph'
def g(r,*a): return subprocess.run(['git','-C',r]+list(a),capture_output=True,text=True,errors='replace').stdout
def inst(p):
    for a,b in [('core/scripts/','scripts/ai-dlc/'),('core/hooks/','.claude/hooks/'),('core/skills/','.claude/skills/'),('core/schemas/','.claude/schemas/'),('core/team-roles/','.claude/team-roles/')]:
        if p.startswith(a): return b+p[len(a):]
S='core/scripts/';K='core/skills/ai-dlc/';ST=K+'steps/';H='core/hooks/'
def first(tok,path):
    o=g(T,'log','--reverse','--format=%s','-S'+tok,'32812dc6d','--',path).strip().split('\n')[0]
    return o[:8].strip()
print('## rekey')
for n,p,t in [('972.10a',H+'ai-dlc-ask-shape.sh','No premise'),('972.10b',H+'ai-dlc-ask-shape.sh','UNBADGED'),('972.14',ST+'deploy-validate.md','Disposition asks known at the same point'),('819.24',ST+'requirements.md','clauses 2, 5'),('819.28',ST+'carry-over-evaluation.md','An operator answer is in the evaluation before'),('819.29',ST+'carry-over-evaluation.md','in the tu'),('819.29b',ST+'requirements.md','operator-owned question'),('819.29c',ST+'carry-over-evaluation.md','operator-owned'),('819.33a',ST+'route.md','owed-derivations.last'),('819.33b',S+'retro-close.sh','LAND HOOK DIRT'),('1186.17',S+'gate_run.py','rows the lead must record'),('1186.17b',S+'gate-run.sh','rows the lead'),('2d',K+'rule-bodies/rule-11.md','refusal the lead cannot clear'),('5d',ST+'deploy-validate.md','beside smoke'),('9b',S+'render-agent-definitions.sh','base')]:
    head=g(T,'show','32812dc6d:'+p).split('\n'); hits=[i+1 for i,l in enumerate(head) if t in l]
    gh=[i+1 for i,l in enumerate(g(G,'show','7b64668ce:'+inst(p)).split('\n')) if t in l]
    print(n,repr(t),'HEAD',hits[:3],len(hits),'first',first(t,p),'graph',len(gh),gh[:2], '2b75=',sum(t in l for l in g(T,'show','2b7522bff:'+p).split('\n')))
print('## removals 2b7->HEAD')
for p,t in [(S+'deploy-validate-run.sh','precheck'),(ST+'sprint-review.md','re-stag'),(ST+'implementation.md','PERSISTED <')]:
    print(p.split('/')[-1],t,*[g(T,'show',r+':'+p).count(t) for r in ['2b7522bff','32812dc6d']],'graph',g(G,'show','7b64668ce:'+inst(p)).count(t))
print('## bytecompare 4b24df9fa vs graph 7b64668ce')
paths="""core/hooks/ai-dlc-ask-shape.sh core/hooks/ai-dlc-continue.sh core/hooks/ai-dlc-listagents-poll.sh core/hooks/ai-dlc-commit-inflight-guard.sh core/skills/ai-dlc/SKILL.md core/skills/ai-dlc/rule-bodies/rule-11.md core/skills/ai-dlc/steps/deploy-validate.md core/skills/ai-dlc/steps/requirements.md core/skills/ai-dlc/steps/carry-over-evaluation.md core/skills/ai-dlc/steps/route.md core/skills/ai-dlc/steps/implementation.md core/skills/ai-dlc/steps/sprint-review.md core/skills/ai-dlc/steps/retro.md core/skills/ai-dlc/steps/gate-validation.md core/skills/ai-dlc/steps/_gate-procedures.md core/skills/ai-dlc/steps/_dispatch-protocol.md core/skills/ai-dlc/steps/bug-investigation.md core/scripts/validate-held-stories.sh core/scripts/gate-run.sh core/scripts/gate_run.py core/scripts/gen-round-briefs.sh core/scripts/requirements-bookkeeping.sh core/scripts/snapshot-update.sh core/scripts/handoff-run.sh core/scripts/retro-close.sh core/scripts/sprint-integration-check.sh core/scripts/deploy-validate-run.sh core/scripts/render-agent-definitions.sh core/scripts/dispatch-story.sh core/team-roles/dev.md""".split()
paths+=g(T,'ls-tree','--name-only','4b24df9fa','core/team-roles/').split()
diff=[];same=0
for p in sorted(set(paths)):
    a=g(T,'rev-parse','4b24df9fa:'+p).strip(); b=g(G,'rev-parse','7b64668ce:'+inst(p)).strip()
    if a==b and len(a)==40: same+=1
    else: diff.append((p,a[:8],b[:8]))
print('same',same,'differ',diff)
print('## overrides heads')
for f in g(G,'ls-tree','--name-only','7b64668ce','.claude/skills/ai-dlc/overrides/').split():
    t=g(G,'show','7b64668ce:'+f); print(f.split('/')[-1],len(t),[l for l in t.split('\n') if re.match(r'(replaces|overrides|target|extends|anchor)',l)][:3])
print('## rendered agents / consult')
for f in ['remediator','tea']:
    t=g(G,'show','7b64668ce:.claude/agents/%s.md'%f); print(f,len(t),[l for l in t.split('\n')[:12] if 'disallowedTools' in l])
for r,repo,pre in [('32812dc6d',T,'core/team-roles/'),('7b64668ce',G,'.claude/team-roles/')]:
    fs=g(repo,'ls-tree','--name-only',r,pre).split()
    print(r,'roles',len(fs),'with consult record',sum('After each `advisor`' in g(repo,'show',r+':'+f) for f in fs))
print('## 1265')
for tok in ['ROLL_PRICE_FIX','ROLL_ADVISOR','EXTRACT_ADVISOR_TOOL','LEAD_TIME_EDGES','EXTRACT_TYPED_RESUME','STORY_ROW']:
    o=g(T,'grep','-n',tok,'32812dc6d','--','docs/analysis').split('\n')
    o=[x for x in o if re.search(r'\.py:\d+:',x)]
    print(tok,len(o),[x[10:110] for x in o[:2]])
print('switch names:',sorted(set(re.findall(r'\b(?:ROLL|EXTRACT|LEAD|SPAWNS)_[A-Z_]+',open('/private/tmp/claude-501/s/993211726063/scratchpad/inventory.lCRGVe/bl1265.txt').read()))))
print('## bug-inv old',[i+1 for i,l in enumerate(g(G,'show','7b64668ce:.claude/skills/ai-dlc/steps/bug-investigation.md').split('\n')) if re.search(r'bug-analysis-oneshot\.md|adversarial\S*\.md|s<N>/bug-analysis|planning-artifacts/bug',l)][:6])
print('## file commits in range')
for p in [H+'ai-dlc-continue.sh',ST+'implementation.md',ST+'route.md',S+'look.sh']:
    print(p.split('/')[-1],[x[:8] for x in g(T,'log','--format=%s','2b7522bff..32812dc6d','--',p).split('\n') if x])
