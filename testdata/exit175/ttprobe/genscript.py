#!/usr/bin/env python3
"""genscript.py - writes exit175.script, the cases of Phase 175's exit
probe for testdata/tt143/ttprobe.py (testdata/exit175/README.md, "The first run"). Run it
from the repository root after changing it:

    python3 testdata/exit175/ttprobe/genscript.py

Each case types one EX command, then ST, which shows $STATUS and its
F$MESSAGE text, then MK, a global symbol that writes "END"+"MARK"; the
step waits for ENDMARK, which only MK's output holds. EXIT175.COM
defines all three.
"""
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "exit175.script")

lines = []


def emit(s=""):
    lines.append(s)


def q(s):
    """A string in the script's double quotes, with \\r and the like
    written as Python escapes, as the driver reads them."""
    out = []
    for ch in s:
        if ch == "\\":
            out.append("\\\\")
        elif ch == '"':
            out.append('\\"')
        elif ch == "\r":
            out.append("\\r")
        elif ord(ch) < 32:
            out.append("\\x%02x" % ord(ch))
        else:
            out.append(ch)
    return '"' + "".join(out) + '"'


def mark(secs=60):
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def do(cmd, secs=60):
    """Types a DCL command, then MK, and waits for MK's line."""
    emit(f"SEND {q(cmd + chr(13))}")
    mark(secs)


def status(cmd, secs=60):
    """Types a DCL command, then ST for $STATUS, then MK."""
    emit(f"SEND {q(cmd + chr(13))}")
    emit('SEND "ST\\r"')
    mark(secs)


# Each case: its ID, EX's arguments, and what it asks.
CASES = [
    # exit(value) with no DECC$CRTL_INIT: the mapping, and whether exit
    # needs the library set up first.
    ("E00", "E 0", "exit(0)"),
    ("E01", "E 1", "exit(1): EXIT_FAILURE's value under _POSIX_EXIT, SS$_NORMAL's otherwise"),
    ("E02", "E 2", "exit(2)"),
    ("E03", "E 3", "exit(3)"),
    ("E04", "E 4", "exit(4)"),
    ("E05", "E 2C", "exit(SS$_ABORT)"),
    ("E06", "E FF", "exit(255)"),
    ("E07", "E 100", "exit(256)"),
    ("E08", "E 10000001", "exit(%X10000001)"),
    ("E09", "E 10000002", "exit(%X10000002), EXIT_FAILURE's value without _POSIX_EXIT"),
    ("E10", "E 18292", "exit(RMS$_FNF)"),
    ("E11", "E FFFFFFFF", "exit(-1)"),
    # The same after DECC$CRTL_INIT.
    ("E20", "E 0 I", "exit(0) after DECC$CRTL_INIT"),
    ("E21", "E 1 I", "exit(1) after DECC$CRTL_INIT"),
    ("E22", "E 2 I", "exit(2) after DECC$CRTL_INIT"),
    ("E23", "E 10000002 I", "exit(%X10000002) after DECC$CRTL_INIT"),
    # The POSIX exit: the C$_EXITn statuses, if it makes them.
    ("P00", "P 0", "POSIX exit(0)"),
    ("P01", "P 1", "POSIX exit(1)"),
    ("P02", "P 2", "POSIX exit(2)"),
    ("P03", "P FF", "POSIX exit(255)"),
    ("P04", "P 100", "POSIX exit(256)"),
    ("P05", "P 10000002", "POSIX exit(%X10000002)"),
    ("P06", "P 1 I", "POSIX exit(1) after DECC$CRTL_INIT"),
    # _exit: the same mapping, no atexit routines.
    ("U00", "U 0", "_exit(0)"),
    ("U01", "U 1", "_exit(1)"),
    ("U02", "U 2", "_exit(2)"),
    ("U03", "U 2 IA", "_exit(2) with two atexit routines: are they run?"),
    ("Q00", "Q 1", "POSIX _exit(1)"),
    ("Q01", "Q 2", "POSIX _exit(2)"),
    # atexit: the order its routines run in, against the exit handler.
    ("A00", "E 0 A", "exit(0) with two atexit routines, no DECC$CRTL_INIT"),
    ("A01", "E 2 IA", "exit(2) with two atexit routines, after DECC$CRTL_INIT"),
    ("A02", "R 1 IA", "the main routine returns: are the atexit routines run?"),
    # The main routine's own status, for comparison: what SYS$EXIT and
    # DCL do with each value given straight.
    ("R00", "R 0", "the main routine returns 0"),
    ("R01", "R 2", "the main routine returns 2"),
    ("R02", "R 10000002", "the main routine returns %X10000002"),
]

emit("# exit175.script - Phase 175's exit probe, typed by testdata/tt143/ttprobe.py:")
emit("# what VMS 7.1's DEC C run-time library does with exit's status, and")
emit("# what runs on the way out. Written by genscript.py; see README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in at the console, the exchange")
emit("# volume mounted, EXIT175.COM run, at the \"$ \" prompt in EXIT175_DIR.")

emit()
emit("CASE S00 the starting point")
emit('SEND "\\r"')
emit('WAIT "$ "')
mark()
do('WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("NODENAME")')
do("SHOW DEFAULT")

for cid, args, title in CASES:
    emit()
    emit(f"CASE {cid} EX {args}: {title}")
    status(f"EX {args}")

emit()
emit("CASE Z99 the end")
do("SET DEFAULT SYS$LOGIN")
do("DEASSIGN EXIT175_DIR")

emit()
with open(OUT, "w") as f:
    f.write("\n".join(lines))
print("wrote", OUT, len(lines), "lines")
