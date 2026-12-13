import json, glob, collections, re, os
R = os.path.expanduser('~/.claude/projects/-Users-n8-git-graph/')
den = {325:collections.Counter(),326:collections.Counter()}; ex = {}
import datetime as dt
def T(s): return dt.datetime.fromisoformat(s.replace("Z","+00:00")).timestamp()
ED=[(T(l.split("\t")[1]),int(l.split("\t")[0])) for l in open("/private/tmp/claude-501/s/585330788598/scratchpad/out/edges.tsv") if l[0].isdigit()]
def sp(t):
    x=T(t)
    for e,n in ED:
        if x<e: return n
tot=collections.Counter(); control=0
for f in glob.glob(R+'*.jsonl'):
    uses = {}
    for l in open(f,errors="replace"):
        if '"timestamp"' not in l or ('tool_use' not in l and 'is_error' not in l): continue
        try: r = json.loads(l)
        except Exception: continue
        ts = r.get('timestamp') or ''
        if not ('2026-11-29T22:01:02' <= ts[:19] <= '2026-12-12T19:46:46'): continue
        s=sp(ts)
        m = r.get('message', {}); cc = m.get('content') if isinstance(m, dict) else None
        if not isinstance(cc, list): continue
        for b in cc:
            if b.get('type') == 'tool_use': uses[b['id']] = (b['name'], json.dumps(b.get('input'))[:200])
            elif b.get('type') == 'tool_result':
                t = b.get('content'); t = '\n'.join(x.get('text', '') for x in t if isinstance(x, dict)) if isinstance(t, list) else str(t)
                if b.get('is_error') and 'hook error' in t[:120]: tot[s]+=1
                if not b.get('is_error'): continue
                if 'hook error' not in t[:120]: continue
                nm, inp = uses.get(b.get('tool_use_id'), ('?', ''))
                if 'touchpoint R is owed' in t: k = 'R-owed:' + nm
                elif 'ai-dlc-advisor-gate' in t and 'DENIED' in t:
                    k = 'gate:' + ('push/merge' if re.search(r'git push|gh pr merge|git merge', inp) else 'gate-ckpt' if 'gate-checkpoint' in inp else nm)
                else: continue
                den[s][k] += 1; ex.setdefault(k, t[:230].replace('\n', ' '))
print("hook-error results total by sprint (control, must be >0):",dict(tot))
for s in den:
    print("s",s,dict(den[s]), "sum",sum(den[s].values()))
for k, v in ex.items(): print(k, '=>', v)
