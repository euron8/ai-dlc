import json,glob,os,subprocess
a=json.load(open('asks.json'))
x=[y for y in a if y['id'].endswith('OFJAou')][0]
for f in glob.glob(os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/3616ea71*.jsonl')):
    for l in open(f):
        y=json.loads(l);t=y.get('timestamp') or ''
        if x['t']<t<x['r_t'] and (y.get('type')=='queue-operation' or (y.get('attachment') or {}).get('type')=='queued_command'):
            print(t,y.get('type'),y.get('operation'),str(y.get('content') or (y.get('attachment') or {}).get('prompt'))[:200].replace('\n',' '))
# hook jq on A12
i=[y for y in a if y['id'].endswith('TCQDmM')][0]['input']
for n,b in (('asked',i),('control_nolocator',{'questions':[{'question':'q','header':'h','options':[{'label':'x (Recommended)','description':'no locator here'}]}]})):
    p=subprocess.run(['bash','/private/tmp/claude-501/s/993211726063/scratchpad/eff/core/hooks/ai-dlc-ask-shape.sh'],input=json.dumps({'tool_name':'AskUserQuestion','tool_input':b}),capture_output=True,text=True,env={**os.environ,'CLAUDE_PROJECT_DIR':os.getcwd()})
    print(n,'denied' if 'deny' in p.stdout else 'allowed',p.stdout[:120])
