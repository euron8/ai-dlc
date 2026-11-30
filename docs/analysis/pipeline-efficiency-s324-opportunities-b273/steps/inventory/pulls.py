#!/usr/bin/env python3
"""For each distinct graph pull target (merged ai-dlc-update PRs, updates-all.txt) list the releases it carried
(releases.txt versions > previous target, <= target) and how many of them are class P (pipeline-efficiency).
Class sets are the hand classification of release subjects (inventory report)."""
import re, os, datetime
here = os.path.dirname(os.path.abspath(__file__))
def v(x): return tuple(int(p) for p in x.split('.'))
P = "1178 1181 1188 1189 1190 1191 1192 1194 1195 1199 1200 1205 1216 1218 1219 1234 1246 1261 1268 1270 1273 1275 1276 1280 1281".split()
C = "1184 1187 1193 1196 1197 1198 1201 1202 1213 1217 1223 1225 1228 1229 1230 1231 1232 1235 1236 1237 1238 1239 1240 1241 1242 1243 1244 1248 1249 1250 1253 1254 1256 1257 1260 1262 1264 1272 1278".split()
rel = []
for l in open(os.path.join(here, 'releases.txt')):
    m = re.match(r'(\w+) (0\.(\d+)\.0)', l)
    if m and int(m.group(3)) >= 1177: rel.append(m.group(3))
print('releases >=0.1177.0:', len(rel), 'P', len(P), 'C', len(C), 'I', len(rel) - len(P) - len(C))
assert set(P) <= set(rel) and set(C) <= set(rel) and not set(P) & set(C)
first = {}
for l in open(os.path.join(here, 'updates-all.txt')):
    t, sha, s = l.rstrip('\n').split('|', 2)
    m = re.search(r'(self-update|reconcile distribution) \S+ \S+ (0\.(\d+)\.0).*\(#(\d+)\)$', s)
    if not m: continue
    d = datetime.datetime.fromisoformat(t).astimezone(datetime.timezone.utc)
    first.setdefault(m.group(3), d)   # earliest merge to that target
targets = sorted(first, key=int)
print('distinct pull targets:', len(targets))
prev = 1174; withP = 0; withPorC = 0
for t in targets:
    carried = [r for r in rel if prev < int(r) <= int(t)]
    p = [r for r in carried if r in P]
    c = [r for r in carried if r in C]
    withP += bool(p); withPorC += bool(p or c)
    print(f"-> 0.{t}.0 {first[t]:%m-%dT%H:%MZ} carried {len(carried)} releases, P={len(p)} {p} C={len(c)}")
    prev = int(t)
print('pulls carrying >=1 class P release:', withP, 'of', len(targets), '; carrying P or C:', withPorC)
