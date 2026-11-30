# step-impl-build scratch
- run_extract.sh -> lead_<sess>.jsonl (lead calls per impl session, via b261 extract_lead.py)
- story_tl.py -> story_tl.out, story_agent_calls.json (first dispatch per story/role)
- devstory.py -> devstory.out (dev spawns per story, s321-s324)
- tl2.py -> tl2.out (dispatch/devdone/g1/merge per story)
- anc.sh -> anc.out (merge time by ancestry)
- adm.py/adm2.py/adm3.py -> adm324.out, adm323.out, adm2.out (admission refusals)
- gaps.py -> gaps.out (dev idle gaps); lastact.py, hand.py, seatuse.py, usage.py -> dev/lead tool use counts
- grepx.py, win.py: transcript text/window helpers
- findings.md: full findings. Figures from inline Bash/ctx runs of usage/hand/lastact were re-run from files; all reproduce.
