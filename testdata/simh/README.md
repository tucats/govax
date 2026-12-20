# simh: problems found in simh while probing VMS

govax's probes run on simh's VAX (docs/SCRIPTING.md). Now and then a
probe trips over simh itself rather than VMS. Each such problem gets a
directory here with a small program that reproduces it, and a README
written for simh's developers, ready to submit.

Everything here is from what simh was seen to do. simh's source is
never opened (docs/planning/TAPE-FORMAT.md, section 0). A finding that
affects how govax reads or writes tape images is also recorded in
TAPE-FORMAT.md.

| Directory | Problem | Found by |
| --------- | ------- | -------- |
| `tqeof` | A TQ forward space from the end of a tape image's data stops the simulator with an internal I/O error | drv198's first run, K01 (2026-12-20) |
