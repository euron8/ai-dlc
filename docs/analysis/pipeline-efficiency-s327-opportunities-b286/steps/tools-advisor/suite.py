import json,re,collections
C=[json.loads(l) for l in open('calls.jsonl')]
B=[c for c in C if c['name']=='Bash']
pats={'ci-local run':r'(^|[\s;&|(])(bash |sh |\./)?scripts/ci-local\.sh(?![^\n]*\|)', 'ci-local any mention':r'ci-local\.sh','pytest run':r'(^|[\s;&|])(python3? -m )?pytest\b','suite wrapper':r'run-test-suite|test-suite\.sh|run_suite|suite-run','run-fixtures':r'core/fixtures|run-fixtures','CONTROL git commit':r'\bgit\b[^\n;&|]*\bcommit\b'}
for k,p in pats.items():
    m=[c for c in B if re.search(p,c['cmd'])]
    print(k,len(m),collections.Counter(c['seat'] for c in m).most_common(4))
    if k in('ci-local run',):
        x=[c for c in m if c['e'] and re.search(r'^(cd [^\n;&]+(&&|;|\n)\s*)?(bash )?(\./)?scripts/ci-local\.sh',c['cmd'])]
        print(' direct-launch',len(x))
        for c in x[:3]: print('  ',c['cmd'][:150].replace('\n',' '), round(c['e']-c['s']))
print('--- 20')
for c in [c for c in B if re.search(pats['ci-local run'],c['cmd'])]:
    i=c['cmd'].find('ci-local.sh'); print(c['seat'], repr(c['cmd'][max(0,i-45):i+40]), round(c['e']-c['s']) if c['e'] else None)
print('max ci-local-run s', max(c['e']-c['s'] for c in B if 'ci-local.sh' in c['cmd'] and c['e']))
