#!/usr/bin/env python3
"""Recover each reader's text verbatim from its transcript (runbook action 6).

Usage: python3 -I recover.py <subagents dir> <out dir>
For every agent-*.jsonl: every assistant text block over 400 characters and every SendMessage it sent,
in order, with the UTC timestamp. One file per transcript, named <name or description>--<agent id>.md.
Prints an index: name, id, records, text blocks, bytes written.
"""
import json, os, re, sys, glob

src, out = sys.argv[1], sys.argv[2]
os.makedirs(out, exist_ok=True)
rows = []
for jf in sorted(glob.glob(os.path.join(src, "agent-*.jsonl"))):
    aid = os.path.basename(jf)[len("agent-"):-len(".jsonl")]
    meta = {}
    mf = jf[:-len(".jsonl")] + ".meta.json"
    if os.path.exists(mf):
        try:
            meta = json.load(open(mf))
        except Exception:
            meta = {}
    name = meta.get("name") or meta.get("agentName") or meta.get("description") or meta.get("agentType") or "unnamed"
    name = re.sub(r"[^A-Za-z0-9._-]+", "-", str(name))[:60]
    parts, nrec = [], 0
    for line in open(jf, errors="replace"):
        nrec += 1
        try:
            r = json.loads(line)
        except Exception:
            continue
        if r.get("type") != "assistant":
            continue
        ts = r.get("timestamp", "")
        for b in (r.get("message", {}).get("content") or []):
            if not isinstance(b, dict):
                continue
            if b.get("type") == "text" and len(b.get("text", "")) > 400:
                parts.append("<!-- reply %s -->\n\n%s\n" % (ts, b["text"]))
            elif b.get("type") == "tool_use" and b.get("name") == "SendMessage":
                m = b.get("input", {}).get("message", "")
                if isinstance(m, str) and len(m) > 200:
                    parts.append("<!-- message to %s %s -->\n\n%s\n" % (b["input"].get("to", "?"), ts, m))
    body = "\n".join(parts)
    fn = os.path.join(out, "%s--%s.md" % (name, aid))
    open(fn, "w").write(body)
    rows.append((name, aid, nrec, len(parts), len(body), json.dumps(meta)[:160]))
for r in sorted(rows):
    print("%-40s %s rec=%d blocks=%d bytes=%d" % r[:5])
print("transcripts:", len(rows))
if rows:
    print("meta sample:", rows[0][5])
