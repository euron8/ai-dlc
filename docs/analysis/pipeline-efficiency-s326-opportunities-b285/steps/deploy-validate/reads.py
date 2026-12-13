import re, sys, collections
f = sys.argv[1]; t0 = sys.argv[2]; t1 = sys.argv[3]
c = collections.Counter(); byt = collections.Counter()
rows = []
for l in open(f):
    p = l.rstrip("\n").split("\t")
    if len(p) < 7 or not (t0 <= p[0] <= t1):
        continue
    if p[3] == "Read":
        m = re.search(r'"file_path": "([^"]+)"', p[5])
        if m:
            c[m.group(1).split("/graph/")[-1]] += 1
    elif p[3].endswith("ctx_execute") or p[3] == "Bash":
        for m in re.finditer(r'(deploy-validate[a-z-]*\.md|manual-operator-ac-domain\.md|deploy-protocol\.md)', p[5]):
            c["[sh/ctx] " + m.group(1)] += 1
for k, v in c.most_common(40):
    print(v, k)
