import pickle
rows, usage = pickle.load(open(open('dump_on.path').read().strip() + '/rows.pkl', 'rb'))
Q = [r for r in rows if r['s'].startswith('d624a92f') and r['sp'] == 324 and r['step'] == 'retro']
print(len(Q), Q[0]['t'], Q[-1]['t'], 'h', round(sum(r['gap'] for r in Q if r['c'] != 'x') / 3600, 3), {c: round(sum(r['gap'] for r in Q if r['c'] == c) / 3600, 3) for c in 'aog'})
