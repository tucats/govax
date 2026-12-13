#!/usr/bin/env python3
"""genscript.py - writes rtl175.script, the Phase 175 probe's cases for
testdata/tt143/ttprobe.py (testdata/rtl175/README.md). Run it from the
repository root after changing it:

    python3 testdata/rtl175/genscript.py

Each DCL command is followed by MK, a global symbol that writes
"END"+"MARK", and the step waits for ENDMARK, which only MK's output
holds; ST shows $STATUS as "STATUS %Xnnnnnnnn". RTL175.COM defines both,
and the foreign commands TB (TB175.EXE) and TBD (TB175D.EXE, with the
debugger). A debugger command waits for the next "DBG> ".
"""
import os

HERE = os.path.dirname(os.path.abspath(__file__))
OUT = os.path.join(HERE, "rtl175.script")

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


def case(cid, title):
    emit()
    emit(f"CASE {cid} {title}")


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


def dbg(cmd, secs=60):
    """Types a command at DBG> and waits for the next DBG>."""
    emit(f"SEND {q(cmd + chr(13))}")
    emit(f'WAIT "DBG> " {secs}')


def debug_session(part, commands):
    """Runs TBD with part under the debugger, the commands at its
    prompts, then EXIT back to DCL."""
    emit(f"SEND {q('TBD ' + part + chr(13))}")
    emit('WAIT "DBG> " 120')
    for c in commands:
        dbg(c)
    emit(f"SEND {q('EXIT' + chr(13))}")
    mark()


LIBS = ["LIBRTL", "LIBRTL2", "MTHRTL", "UVMTHRTL", "LBRSHR", "SECURESHR",
        "SECURESHRP", "DECC$SHR", "CMA$TIS_SHR"]

emit("# rtl175.script - Phase 175's probe, typed by testdata/tt143/ttprobe.py:")
emit("# how VMS 7.1 reports a condition raised inside a run-time library's")
emit("# routine (traceback, a handler's signal and mechanism arrays, the")
emit("# debugger), where the libraries are mapped, LIB$FIND_IMAGE_SYMBOL's")
emit("# values, and how the libraries are installed. Written by genscript.py;")
emit("# see README.md.")
emit("#")
emit("# Before Ctrl/\\ starts it: logged in as SYSTEM at the console, the")
emit("# exchange volume mounted, RTL175.COM run, at the \"$ \" prompt in")
emit("# RTL175_DIR.")

case("S00", "the starting point: the system, the libraries' logical names and files")
emit('SEND "\\r"')
emit('WAIT "$ "')
mark()
do('WRITE SYS$OUTPUT F$GETSYI("VERSION"), " ", F$GETSYI("NODENAME")')
do("SHOW DEFAULT")
for lib in LIBS:
    do(f"SHOW LOGICAL/FULL {lib}")
do("DIRECTORY/SIZE=ALL/DATE SYS$SHARE:" + ".EXE,".join(LIBS) + ".EXE,VMTHRTL.EXE")

case("I01", "the libraries as INSTALL lists them")
for lib in LIBS:
    do(f"INSTALL LIST/FULL SYS$SHARE:{lib}.EXE")

case("T01", "TB M: the libraries' addresses, FREP0VA, LIB$FIND_IMAGE_SYMBOL's values; no condition")
status("TB M")

case("T02", "TB A: an access violation inside LIB$MOVC3")
status("TB A")

case("T03", "TB B: MTH$SQRT signals MTH$_SQUROONEG itself")
status("TB B")

case("T04", "TB C: MTH$SQRT_R3, reached by JSB, signals it")
status("TB C")

case("T05", "TB D: STR$COPY_DX signals STR$_ILLSTRCLA")
status("TB D")

case("T06", "TB E: an access violation in a routine LIB$CALLG called")
status("TB E")

case("T07", "TB G: LBR$INI_CONTROL told to store in page 0")
status("TB G")

case("T08", "TB H: DECC$STRLEN of an address in page 0")
status("TB H")

case("D01", "the debugger at the access violation inside LIB$MOVC3")
debug_session("A", [
    "SHOW IMAGE",
    "SET BREAK/EXCEPTION",
    "GO",
    "SHOW CALLS",
    "EXAMINE %PC",
    "SHOW IMAGE",
    "SET IMAGE LIBRTL",
    "SHOW CALLS",
    "SHOW SYMBOL/ADDRESS LIB$MOVC3",
])

case("D02", "the debugger at a breakpoint on MTH$SQRT, then at its signal")
debug_session("B", [
    "SET BREAK MTH$SQRT",
    "SET IMAGE MTHRTL",
    "SET BREAK MTH$SQRT",
    "GO",
    "SHOW CALLS",
    "EXAMINE %PC",
    "SET BREAK/EXCEPTION",
    "GO",
    "SHOW CALLS",
])

case("D03", "the debugger in a routine LIB$CALLG called")
debug_session("E", [
    "SET BREAK FAULT",
    "GO",
    "SHOW CALLS",
    "SET BREAK/EXCEPTION",
    "GO",
    "SHOW CALLS",
])

case("X01", "TB175.EXE as ANALYZE/IMAGE shows it (the libraries' global sections)")
do("ANALYZE/IMAGE/OUTPUT=TB175.ANL TB175.EXE")
do("DIRECTORY/SIZE")

case("Z99", "the end")
do("SET DEFAULT SYS$LOGIN")
do("DEASSIGN RTL175_DIR")

emit()
with open(OUT, "w") as f:
    f.write("\n".join(lines))
print("wrote", OUT, len(lines), "lines")
