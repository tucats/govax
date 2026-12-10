#!/usr/bin/env python3
"""genscript.py - writes io162b.script from brk162.mar (testdata/io162/
README.md, "The second run"): the program is typed at the VAX with
CREATE, a SEND a line, so the script and the source can't differ.

Run it from anywhere after changing brk162.mar:

    python3 testdata/io162/genscript.py
"""

import os

HERE = os.path.dirname(os.path.abspath(__file__))

HEAD = r'''# io162b.script - Phase 162's subtask 2b, typed by tt143's ttprobe.py
# (testdata/io162/README.md, "The second run"): what $BRKTHRUW adds to
# its caller's buffered and direct I/O counts, the message shown and
# refused. Written by genscript.py from brk162.mar: change those, not
# this.
#
# Before Ctrl/\ starts it: logged in as SYSTEM at the console, in
# SYS$LOGIN, at the "$ " prompt. S00 types BRK162.MAR with CREATE, and
# assembles and links it; each case runs it and waits for its last line,
# "BRK162 ENDBRK". The program finds its terminal itself, and measures
# with $GETJPIW around its $BRKTHRUWs, so nothing DCL does counts.
#
# No line typed or written holds "$ " but the prompts: the program's
# source has no dollar sign followed by a blank.

CASE S00 setup: broadcasts on, the terminal's name, BRK162 typed, assembled, linked
SEND "\r"
WAIT "$ "
SEND "SET TERMINAL/BROADCAST\r"
WAIT "$ "
SEND "SET BROADCAST=ALL\r"
WAIT "$ "
SEND "TT0 = F$GETDVI(\"TT\",\"DEVNAM\") - \"_\" - \":\"\r"
WAIT "$ "
SEND "SHOW SYMBOL TT0\r"
WAIT "$ "
SEND "CREATE BRK162.MAR\r"
SLEEP 2
'''

TAIL = r'''SLEEP 2
SEND "\x1a"
WAIT "$ " 60
SEND "MACRO BRK162\r"
WAIT "$ " 120
SEND "LINK BRK162\r"
WAIT "$ " 60

CASE B01 the terminal set BROADCAST: the messages shown
SEND "RUN BRK162\r"
WAIT "ENDBRK" 60
WAIT "$ "

CASE B02 the terminal set NOBROADCAST: the messages refused
SEND "SET TERMINAL/NOBROADCAST\r"
WAIT "$ "
SEND "RUN BRK162\r"
WAIT "ENDBRK" 60
WAIT "$ "
SEND "SET TERMINAL/BROADCAST\r"
WAIT "$ "

CASE B03 SET BROADCAST=NOGENERAL: the messages' class refused
SEND "SET BROADCAST=NOGENERAL\r"
WAIT "$ "
SEND "RUN BRK162\r"
WAIT "ENDBRK" 60
WAIT "$ "
SEND "SET BROADCAST=ALL\r"
WAIT "$ "

CASE B04 BROADCAST again, to see the counts repeat
SEND "RUN BRK162\r"
WAIT "ENDBRK" 60
WAIT "$ "

CASE Z99 tidy up: the program's files
SEND "DELETE BRK162.MAR;*,BRK162.OBJ;*,BRK162.EXE;*\r"
WAIT "$ "
SEND "SHOW BROADCAST\r"
SLEEP 3
'''


def main():
    with open(os.path.join(HERE, "brk162.mar"), encoding="ascii") as f:
        lines = f.read().splitlines()
    for number, line in enumerate(lines, 1):
        # A typed line may not hold what the script's WAITs or strings
        # would trip on.
        for bad in ("$ ", '"', "\\", "\t"):
            if bad in line:
                raise SystemExit(f"brk162.mar:{number}: holds {bad!r}: {line}")
        # Nor wrap on an 80-column terminal as it is typed.
        if len(line) > 78:
            raise SystemExit(f"brk162.mar:{number}: {len(line)} columns, over 78")
    sends = "".join(f'SEND "{line}\\r"\n' for line in lines)
    with open(os.path.join(HERE, "io162b.script"), "w", encoding="ascii") as f:
        f.write(HEAD + sends + TAIL)


if __name__ == "__main__":
    main()
