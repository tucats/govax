# conn177 — what a connection's dialogs rest on

Phase 177's probe (`docs/planning/PHASE-177 - connections.md`, A.6),
run on VMS 7.1 on the author's simh VAX. It records what the phase's
connections and login dialogs are built on, where neither the manuals
nor the records already in `testdata` settle it:

| Case | What it asks |
| ---- | ------------ |
| C01 | DCL's prompt after `SET PROMPT="GO> "`, and after `SET PROMPT` with no text: is a prompt SET PROMPT gives preceded by the NUL, as DCL's own is (dcl.inc's comments list it as unconfirmed)? |
| C02 | The prompt after Ctrl/Y interrupts DCL's `WAIT`, and after Ctrl/Y at an idle prompt; what Ctrl/Y echoes at DCL |
| C03 | The same for Ctrl/C |
| C04 | LOGOUT's output and what the console does after it; a login typed by the script (`Username:`, `Password:`, DCL's prompt) as the throwaway account C177; LOGOUT again; the operator's own login as SYSTEM |
| C05 | C177 and its directory removed |
| C06 | SYSMAN's `SHUTDOWN NODE/MINUTES_TO_SHUTDOWN=0` to the end of the shutdown; whether the VAX halts to `sim>` by itself or needs Ctrl/E; simh's `EXIT` and its end |

C177's password is made up for the probe and the account is removed in
C05. SYSTEM's password is typed by the person running the probe, at
INTERACTs, and isn't in the record: VMS doesn't echo a password, and
termscript doesn't record the keys typed during an INTERACT.

Before the run on the VAX, cases C01 to C03 and the account commands of
C04 and C05 were tried at govax (`govax --script`, the opening INTERACT
replaced by a SYNC), which found two mistakes in the script and one in
govax: SET PROMPT with no text asked for one, where the DCL Dictionary
says it restores the default prompt.

## Running it

From the repository's top directory, with simh's VAX as you usually
start it:

```sh
mkdir -p testdata/conn177/vax
govax script --command "vax /path/to/your/vax.ini" \
    --output testdata/conn177/vax/conn177.capture testdata/conn177/probe.script
```

1. The script hands you the keyboard at once. Boot VMS as you always do
   (`BOOT CPU` at `sim>`, or however your `.ini` starts it), log in as
   SYSTEM, and at the `$ ` prompt press `Ctrl+\`.
2. The script runs C01 to C04 on its own, typing at 50 ms a key. In C04
   it logs out, logs in as C177, logs out again, and hands you the
   keyboard at `Username:`: log in as SYSTEM and press `Ctrl+\` at the
   `$ ` prompt.
3. C05 and C06 run on their own. C06 shuts VMS down, which takes a
   minute or two, and ends simh. If the shutdown doesn't end as the
   script expects, it hands you the keyboard: take it to `sim>` by hand
   (Ctrl/E stops the VAX), then press `Ctrl+\`, and the script types
   `EXIT`.

If a case goes wrong, the script's RECOVER types Ctrl/Y and waits for
DCL's prompt; if that fails too, you have the keyboard: get back to the
`$ ` prompt and press `Ctrl+\` to go on with the next case. The run
should take about five minutes, most of it the shutdown.

Then, by hand, one more question (A.6, 4): start simh again in a
terminal window and leave it at `sim>`; from another window, send it a
hang-up, `kill -HUP <simh's process id>` (`pgrep vax` gives it). Note
whether simh ends at once, and anything it writes, in the progress log
or here.

## The record

`vax/conn177.capture` is termscript's capture of the run. Nothing in it
comes from VMS's files: it is what the terminal was sent, the script's
own text echoed, and VMS's messages.

## What it found (2026-12-13)

The run passed all six cases, the author logging in at both INTERACTs.

- **C01, C02: the NUL is DCL's.** A prompt SET PROMPT gives has it
  (`<CR><NUL>GO> `), and so does the prompt after Ctrl/Y (`<NUL>$ `);
  SYSMAN's prompt has none (`<CR>SYSMAN> `). SET PROMPT with no text
  restores `$ `, as the DCL Dictionary says.
- **C02, C03: Ctrl/Y and Ctrl/C at DCL** show `<CR>`, then
  `<ESC>7<ESC>[7m Interrupt <ESC>[m<ESC>8`, CR LF, CR LF, and the
  prompt; `$STATUS` is `%X00030001`. govax sends the same, the NUL
  apart.
- **C04: the login dialog** is A.2's: after LOGOUT's line
  (`<CR>  C177         logged out at ...<CR>`) the console waits for a
  Return, then `<BEL><LF>`, the welcome, and `<CR>Username: `; the name
  echoed, `<CR>Password: `, nothing echoed, LOGIN's messages, the
  terminal's inquiries, and `<NUL>$ `.
- **C06: SHUTDOWN NODE** answers `%SYSMAN-I-SHUTDOWN, SHUTDOWN request
  sent to node SIMVAX` and gives `SYSMAN> ` back at once; the shutdown
  runs on, and ends `<HT>SYSTEM SHUTDOWN COMPLETE - use console to halt
  system`. simh then stops the VAX by itself (`Infinite loop, PC:
  8185DAD3 (BRB 8185DAD3)`, `sim> `), so no Ctrl/E was needed; `EXIT`
  at `sim>` answers `Goodbye` and simh ends.
- **SIGHUP, by hand:** simh (V3.12-2, the `vax` on the author's path) at
  `sim>` ended at once (`zsh: hangup vax`). The probe's own simh was
  V4.0-0 (`VAX 8600 simulator`, started by the author's `.conf`); that
  it ends the same way on SIGHUP is assumed, not seen.
