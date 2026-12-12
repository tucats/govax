# Phase 172 — EDT: the milestone and close-out

**Status:** planned 2026-12-11; not started.

This phase is part of the EDT program (Phases 166 to 172). The program's
plan, survey, and decisions are in
[Phase 166](PHASE-166%20-%20EDT%20plan%20and%20core.md); this doc
refines that plan's entry for Phase 172. Where the two differ, this doc
wins, and its progress log says why. The program's "Rules for every
commit" apply to every subtask here. Be sure to consult the
[Style Guide](docs/planning/STYLE-GUIDE.md) when writing the user-facing
documentation.

Subtask 1 is a survey. It takes the program as it stands, gathers every
earlier phase's "Where things stand", and rewrites the subtasks before
any other work starts.

## Goal

The program's milestone (Phase 166, Goal) is met and shown, the
remaining differences from VMS are either fixed or listed, and the
documents describe EDT for its users and its developers.

## Subtasks (as now seen)

1. **The survey of what remains**: the earlier phases' follow-up lists,
   the deviations logged as unconfirmed, and the author's answers to
   any open question; a decision on each item (this phase, a later
   phase, or a deviation). Rewrite subtasks 2 to 8.
2. **The milestone scripts** (`testdata/edt172`): the keypad session of
   milestone 1 against govax and the simh VAX; the same session at
   132 × 50 and 100 × 30 with hand-worked screens; the line-mode
   session of milestone 3.
3. **The probe round**: the earlier probes run again against the
   finished EDT, and any new differences fixed or logged.
4. **Concurrency**: two users editing over SSH while a third runs
   commands (milestone 5), on multitest's lines; the recovery after a
   hung-up line (milestone 4).
5. **USERS-GUIDE.md's EDT chapter**: the modes, the commands, the
   keypad with the Mac's keyboard recipe (Phase 165's follow-up), the
   sizes, the journal, and EDIT's two editors side by side. HELP EDIT
   updated.
6. **The developers' documents**: VAX-VMS-INTERNALS.md (how a Go utility
   reads a terminal key by key), DEVIATIONS.md, PLAN.md's summary of
   the program, CLAUDE.md's map.
7. **EDT as the default editor** (Phase 166, Decision 14): the default
   of `vax.editor.default` becomes `EDT`, so a bare EDIT runs EDT as on
   VMS; `HOST` still chooses the host editor, and EDIT/HOST and
   EDIT/EDT are unchanged. Its help, SHOW EDITOR, USERS-GUIDE.md, and
   the tests that relied on a bare EDIT running the host editor change
   with it.
8. **The author's hands-on check**: real files edited at a real
   terminal, at more than one size; the results logged.

## Where things stand

Not started.

## Progress log

### 2026-12-11

- Planned with the program (Phase 166's doc).
- After the author's review of Phase 166: subtask 7, the change of
  `vax.editor.default`'s default to `EDT`.
