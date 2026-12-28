### Rule 22 -- Pause-point resume MUST re-read the step file

This file is the full text of Rule 22 of `SKILL.md`; the stub in that file is the load pointer. It ships with the skill and is audited as rule prose under the same standard as the stub.

When a pipeline pause point (Rule 3(a)-(d)) receives human input, or the timed decision it
waited on is released, and the lead resumes execution, the lead's FIRST action MUST be to run
`scripts/ai-dlc/go/ai-dlc session resume-ranges '<sub_step>' <step file path> --headings`,
where `<sub_step>` is the snapshot's whole `sub_step` value (`<file>.md#<value>`).
The lead MUST then `Read` the line ranges it prints first. When it prints no
range, or the snapshot carries no `sub_step` to run it on, the lead MUST
`Read` the whole step file. The lead MUST then enumerate the remaining
numbered sections in output, from the headings printed or read, before
executing any of them.

This rule generalizes Rule 21's principle to mid-step resume. The
step file is the authority for what remains, not the lead's memory.
"Proceed" after human commentary means "continue the step sequence,"
not "skip to completion." Violation: Rule 4 (every section must
complete). Gate FAILS on detection at retro.
