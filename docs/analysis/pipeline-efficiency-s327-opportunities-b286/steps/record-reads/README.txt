Lead reads of finding and repair records, s327 (reader eff-recordreads, 2026-12-23).
Run load.py first (it builds the executed-call table of the five s327 pipeline lead sessions to the pin), then:
q12.py  record reads by kind and tool; search patterns (items 1, 2)
fix.py, mj2.py, q3.py  merge and join invocation classes; reads up to the next action (item 3)
q4.py   the round-and-shard-listings bucket (item 4)
q5b.py  read-only calls from a compaction to the first productive call (item 5)
pop.py  population control
These are the instrument for a later sprint's comparison under BL-819. Paths inside name the measuring
machine's scratch and the consumer's transcripts, which are not in this repository.
