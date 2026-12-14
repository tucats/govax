# script176 — the terminal scripts tutorial

The scripts of `docs/SCRIPTING.md`, "Terminal scripts", whose tutorial
(sections 2 to 5) builds them up one at a time and quotes their runs
(`docs/planning/PHASE-176 - script language.md`, subtask 10; until
Phase 178 the tutorial was USERS-GUIDE.md's chapter 14, 14.1 to 14.4).

| Script | SCRIPTING.md's section | What it shows |
| ------ | --------------------- | ------------- |
| `first.script` | 2 A first script | SYNC on DCL's prompt, TYPE, EXPECT; the capture |
| `cases.script` | 3 A first case | Two cases, one failing; `--script-case`, `--script-rerun` |
| `procedures.script` | 4 A first procedure, and the library | A PROCEDURE of its own, `dcl.inc`'s DCL, a FOR; `--check --expand` |
| `probe.script` | 5 A probe | LOGIN, IF TARGET and WATCH at VMS, SETUP, RECOVER, a case that fails and is recovered |
| `warn.script` | 6 Running and checking scripts | A wait the echo can meet, which `--check` warns of |

## Running them

Copy this directory, and in the copy run, for example,

```sh
govax --script first.script
govax script --check --expand procedures.script
```

Each `--script` run writes its capture beside the script, with the type
`.out`. `probe.script` also runs at VMS, as the chapter shows:
`govax script --connection simh probe.script` by a connection of your
own, or `govax script probe.script` by the built-in `manual` one, which
hands you the keyboard to reach VMS's `Username:` prompt; govax asks
for SYSTEM's password first, and `LOGIN SYSTEM` logs in.

`vax/probe.capture` is such a run (2026-12-13, Phase 177's subtask 8),
by the `manual` connection at the author's simh VAX: the author reached
`Username:` by hand, the script logged in, its four cases ended as the
chapter says (3 passed, P03 recovered: its failure is the case's
point), and the author shut VMS down at DISCONNECT's INTERACT. No test
reads it; it is the record that the probe runs at VMS as written.

## The checks

`internal/multitest`'s `TestScriptTutorial` runs the four scripts at a
fresh govax each and checks what the chapter says of each: its failures,
how its cases end, and the lines of its capture the chapter quotes.
`TestScriptTutorialCheck` checks the `--check` examples (29 statements
for `procedures.script`, the warning on `warn.script`'s line 3). The
expected values were worked out from the language's rules before the
runs, except one line, `SHOW SYMBOL COUNT`'s output, where the hand
worked out `COUNT = 3` and DCL, as VMS does, shows an integer's hex and
octal values too; the test takes DCL's line. When a change to govax
makes one of these fail, the chapter's quotation is wrong as well: fix
both.
