import glob, re
B = '/Users/n8/git/ai-dlc-wt-273-efficiency/'
A = B + 'docs/analysis/pipeline-efficiency-s324-opportunities-b273'
files = {'report': [A + '.md'], 'findings': glob.glob(A + '/findings/*.md'), 'backlog': [B + 'docs/backlog.md']}
toks = ["1,208", "1208", "1,356", "1356", "human-ish", "operator turns", "human turns", "operator events", "149 human", "216 human",
        "131 min", "operator replies", "no operator event", "operator prompt", "human prompt", "2,489", "2489", "41.5 h", "74.7", "3 operator turns",
        "queued_command", "mid-turn", "zq81x7Qv_control"]
for t in toks:
    out = []
    for k, fs in files.items():
        n = 0
        for f in fs:
            for i, l in enumerate(open(f, errors='replace'), 1):
                if t in l:
                    n += 1
        out.append('%s=%d' % (k, n))
    print('%-22s %s' % (t, ' '.join(out)))
