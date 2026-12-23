exec(open(__file__.replace('chk.py', 'lead.py')).read().split("bound = [c[0]")[0])
import json, glob, os, re, collections
print('--- TaskStop / Agent / cycle-state around the p3 cap')
for ts, uses, s, d in events:
    t = ts.strftime('%d %H:%M:%S')
    for u in uses:
        if '13 21:50' <= t <= '13 23:40':
            a = json.dumps(u['input'])
            if u['name'] in ('TaskStop', 'AskUserQuestion') or (u['name'] == 'Agent' and re.search('p4', a) and re.search('cross|part 1', a)) or 'cycle-state' in a:
                print(t, u['name'], a[:110], '=>', results.get(u['id'], (0, ''))[1][:150].replace('\n', ' '))
print('--- p4 record')
r = open('/Users/n8/git/graph/_bmad-output/planning-artifacts/s327/requirements-adversarial-p4.md').read()
for m in re.finditer(r'(?im)^.*(first p4|discard|superseded|supersede|verification pass|re-run|STOPPED).*$', r[:6000]):
    print('  ', m.group(0)[:220])
print('--- p5 CUT-caused bodies')
r = open('/Users/n8/git/graph/_bmad-output/planning-artifacts/s327/requirements-adversarial-p5.md').read()
for m in re.finditer(r'(?ms)^#{3,4} [^\n]*F-\d+[^\n]*MAJOR[^\n]*\n.*?(?=^#{2,4} |\Z)', r):
    if 'CUT' in m.group(0)[:200]:
        print(m.group(0)[:700])
print('--- discovery.md call')
for ts, uses, s, d in events:
    for u in uses:
        if 'steps/discovery.md' in json.dumps(u['input']):
            print(ts.strftime('%d %H:%M'), u['name'], json.dumps(u['input'])[:200])
print('--- API error / gap before 16:07Z on 13')
prev = None
for ts, uses, s, d in events:
    if prev and (ts - prev).total_seconds() > 900:
        print(prev.strftime('%d %H:%M'), '->', ts.strftime('%d %H:%M'), round((ts - prev).total_seconds() / 60), 'min')
    prev = ts
