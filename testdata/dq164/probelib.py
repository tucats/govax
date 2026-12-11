"""probelib.py - the statements both Phase 164 probe scripts are made of
(genscript.py's dq164.script, genscriptb.py's dq164b.script): DCL steps
that end with MK and wait for ENDMARK, SYSMAN steps that wait for its
prompt, simh's own commands by Ctrl/E, and QUOTA.SYS's dumps. Each
generator emits its statements into `lines` and writes them out.
"""

DISK = "testdata/disks/dq164.dsk"

lines = []


def emit(s=""):
    lines.append(s)


def q(s):
    """A string in the script's double quotes; \\r, \\x1a and the like
    are written as Python escapes, as the driver reads them."""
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


def case(cid, title, needs_ctrl_e=False):
    emit()
    emit(f"CASE {cid} {title}")
    if needs_ctrl_e:
        emit("NEEDS ctrl-e")


def mark(secs=60):
    emit('SEND "MK\\r"')
    emit(f'WAIT "ENDMARK" {secs}')


def do(cmd, secs=60):
    """Types a DCL command, then MK, and waits for MK's line."""
    emit(f"SEND {q(cmd + chr(13))}")
    mark(secs)


def status(cmd, secs=60):
    """Runs a DCL command and shows $STATUS after it."""
    emit(f"SEND {q(cmd + chr(13))}")
    emit('SEND "SHOW SYMBOL $STATUS\\r"')
    mark(secs)


def quota(*users):
    """SHOW QUOTA on DUA1: for each user, $STATUS after each."""
    for u in users:
        status(f"SHOW QUOTA/DISK=DUA1:/USER={u}")


def text_file(name, body):
    """Makes a file from the terminal: CREATE, the lines, Ctrl/Z."""
    emit(f"SEND {q('CREATE ' + name + chr(13))}")
    emit("SLEEP 2")
    emit(f"SEND {q(''.join(l + chr(13) for l in body))}")
    emit("SLEEP 2")
    emit('SEND "\\x1a"')
    mark()


def sysman_start():
    emit(f"SEND {q('RUN SYS$SYSTEM:SYSMAN' + chr(13))}")
    emit('WAIT "SYSMAN> " 60')


def sm(cmd, secs=60, nudge=False):
    """A SYSMAN command; waits for the next prompt. With nudge, a Return
    is typed if the prompt hasn't come in 20 seconds (a command that
    might ask something: a password, a confirmation)."""
    emit(f"SEND {q(cmd + chr(13))}")
    if nudge:
        emit('WAITOR "SYSMAN> " 20 "\\r"')
    else:
        emit(f'WAIT "SYSMAN> " {secs}')


def sysman_exit():
    emit('SEND "EXIT\\r"')
    mark()


def simh(*commands):
    """Stops simh with Ctrl/E, types its commands, and continues it."""
    emit('SEND "\\x05"')
    emit('WAIT "sim> "')
    for c in commands:
        emit(f"SEND {q(c + chr(13))}")
        emit('WAIT "sim> "')
    emit('SEND "continue\\r"')
    emit("SLEEP 2")
    emit('SEND "\\r"')
    mark()


def dumps(title):
    """QUOTA.SYS's header, its directory entry, and its data, as DCL
    shows them; each $STATUS says whether VMS let DUMP open the file
    (the file system holds it open while quotas are on)."""
    emit(f"# QUOTA.SYS: {title}")
    status("DIRECTORY/FULL DUA1:[000000]QUOTA.SYS;*")
    status("DUMP/HEADER/BLOCKS=COUNT:0 DUA1:[000000]QUOTA.SYS;1")
    status("DUMP DUA1:[000000]QUOTA.SYS;1", 120)
    status("DUMP/RECORD DUA1:[000000]QUOTA.SYS;1", 120)


def fdl(name, blocks):
    """An FDL file for a sequential file of a set allocation."""
    text_file(f"DUA1:[FDL]{name}.FDL", [
        "FILE",
        "  ORGANIZATION sequential",
        f"  ALLOCATION {blocks}",
        "  CONTIGUOUS no",
        "RECORD",
        "  FORMAT variable",
        "  SIZE 0",
    ])


def write(path):
    with open(path, "w") as f:
        f.write("\n".join(lines) + "\n")
