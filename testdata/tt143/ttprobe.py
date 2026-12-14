#!/usr/bin/env python3
"""ttprobe.py - Phase 143's probe driver: types a script of keys at a
VAX console and records every byte the terminal receives.

Retired (Phase 178): it is kept for the probes whose records it made,
whose READMEs say how they were run. A new probe is a directory with a
NAME.probe, a script in the terminal scripts' language, and its files,
run by "govax probe" (USERS-GUIDE.md's chapter 14); tools/ttconvert
turns a script of this driver's into that language.

It runs the command that starts the VAX (simh, or govax for a dry run) on
a pseudo-terminal, between it and the terminal window you started it in:

    python3 testdata/tt143/ttprobe.py -- vax780 vax.ini

Until you press Ctrl/\\, it passes keys and output through, so you boot,
log in, and set up by hand. Ctrl/\\ starts the script (tt143.script): it
types each case's keys, a key every --gap seconds, waits for what each
case waits for, and logs every byte received to --log, with a marker
line before each case and each run of keys:

    \\n#### CASE id title\\n
    \\n#### SEND 'repr of the keys'\\n
    \\n#### TIMEOUT 'what it waited for'\\n

What the VAX sends is shown in the window too. When a WAIT times out, the
script stops at that case and passes keys through again: put things right
by hand, then Ctrl/\\ goes on with the next case. --start id begins with
the case named id. Ctrl/\\ while the script runs stops it. The script's
end is logged as "#### END", and the driver passes keys through again;
leave the VAX as you would, and the driver ends with it.

The script, a line at a time ('#' starts a comment):

    CASE id title       a case begins
    NEEDS ctrl-e        skip the case unless --ctrl-e (simh's default
                        WRU character is Ctrl/E, which would stop simh)
    SEND "keys"         type keys; Python string escapes (\\r, \\x1b, ...);
                        an escape sequence is typed as one key
    WAIT "text" [secs]  wait for text in what the VAX sends after the
                        last WAIT's match (default 20 seconds)
    WAITOR "text" secs "keys"
                        wait for text; if it hasn't come in secs, type
                        keys and wait for it again
    WAITRE "regex" [secs]
                        wait for a match of a Python regular expression
                        (over the bytes as Latin-1), and keep its groups
                        for SENDF (Phase 150's probe: OPCOM's request
                        number)
    SENDF "keys"        SEND, with {1} to {9} replaced by the groups of
                        the last WAITRE's match
    SLEEP secs          wait

Phase 150's probe (testdata/opr150) runs this driver with its own
--script and --log.
"""

import argparse
import ast
import os
import pty
import re
import select
import signal
import sys
import termios
import time
import tty

HERE = os.path.dirname(os.path.abspath(__file__))
CTRL_BACKSLASH = 0x1C

# A statement's argument: a string in double quotes, or a number.
TOKEN = re.compile(r'"(?:\\.|[^"\\])*"|\S+')


class Stop(Exception):
    """The script stops at this case (a timeout, or Ctrl/\\)."""


class Driver:
    def __init__(self, fd, log, gap, ctrl_e):
        self.fd = fd          # the pseudo-terminal's master side
        self.log = log        # the log, binary
        self.gap = gap
        self.ctrl_e = ctrl_e
        self.seen = b""       # received since the last WAIT's match
        self.done = False     # the VAX's command has ended
        self.groups = ()      # the last WAITRE's groups, for SENDF

    # --- moving bytes ---

    def received(self, data):
        os.write(sys.stdout.fileno(), data)
        self.log.write(data)
        self.log.flush()
        self.seen += data

    def pump(self, seconds, keys_ok=False):
        """Moves output for seconds. With keys_ok, the user's keys go to
        the VAX (passthrough); otherwise Ctrl/\\ stops the script, the
        terminal's reports go through, and other keys are dropped.
        Returns True if Ctrl/\\ was pressed."""
        end = time.time() + seconds
        while not self.done:
            left = end - time.time()
            if left <= 0:
                return False
            r, _, _ = select.select([self.fd, sys.stdin.fileno()], [], [], min(left, 0.05))
            if self.fd in r:
                try:
                    data = os.read(self.fd, 65536)
                except OSError:
                    data = b""
                if not data:
                    self.done = True
                    return False
                self.received(data)
            if sys.stdin.fileno() in r:
                keys = os.read(sys.stdin.fileno(), 1024)
                if CTRL_BACKSLASH in keys:
                    if keys_ok:
                        before = keys[:keys.index(CTRL_BACKSLASH)]
                        if before:
                            os.write(self.fd, before)
                    return True
                # While the script runs, only the terminal's answers to
                # the VAX's questions (a cursor position report, a device
                # attributes report: escape sequences) go through.
                if keys_ok or keys.startswith(b"\x1b"):
                    os.write(self.fd, keys)
        return False

    def mark(self, text):
        line = "\n#### " + text + "\n"
        os.write(sys.stdout.fileno(), line.replace("\n", "\r\n").encode())
        self.log.write(line.encode())
        self.log.flush()

    # --- the script's statements ---

    def send(self, keys):
        self.mark("SEND " + repr(keys))
        for key in split_keys(keys):
            os.write(self.fd, key.encode("latin-1"))
            if self.pump(self.gap):
                raise Stop("Ctrl/\\")

    def wait(self, text, seconds):
        want = text.encode("latin-1")
        end = time.time() + seconds
        while time.time() < end and not self.done:
            at = self.seen.find(want)
            if at >= 0:
                self.seen = self.seen[at + len(want):]
                return True
            if self.pump(0.05):
                raise Stop("Ctrl/\\")
        at = self.seen.find(want)
        if at >= 0:
            self.seen = self.seen[at + len(want):]
            return True
        return False

    def wait_re(self, pattern, seconds):
        want = re.compile(pattern)
        end = time.time() + seconds
        while True:
            m = want.search(self.seen.decode("latin-1"))
            if m:
                self.groups = m.groups()
                self.seen = self.seen[m.end():]
                return True
            if time.time() >= end or self.done:
                return False
            if self.pump(0.05):
                raise Stop("Ctrl/\\")

    def fill(self, keys):
        """keys with {1} to {9} replaced by the last WAITRE's groups."""
        for i, g in enumerate(self.groups, 1):
            keys = keys.replace("{%d}" % i, g or "")
        return keys


def split_keys(keys):
    """Splits keys into what a key sends: an escape sequence (ESC [ or
    ESC O, its parameters, and its final character) is one key."""
    out = []
    i = 0
    while i < len(keys):
        c = keys[i]
        if c == "\x1b" and i + 1 < len(keys) and keys[i + 1] in "[O":
            j = i + 2
            while j < len(keys) and "\x20" <= keys[j] <= "\x3f":
                j += 1
            out.append(keys[i:j + 1])
            i = j + 1
        else:
            out.append(c)
            i += 1
    return out


def parse(path):
    """The script, as a list of cases: (id, title, needs, statements)."""
    cases = []
    with open(path, encoding="utf-8") as f:
        for number, raw in enumerate(f, 1):
            line = raw.strip()
            if not line or line.startswith("#"):
                continue
            word, _, rest = line.partition(" ")
            word = word.upper()
            rest = rest.strip()
            if word == "CASE":
                cid, _, title = rest.partition(" ")
                cases.append([cid, title.strip(), set(), []])
                continue
            if not cases:
                sys.exit(f"{path}:{number}: a statement before the first CASE")
            if word == "NEEDS":
                cases[-1][2].add(rest.lower())
            elif word in ("SEND", "SENDF", "WAIT", "WAITRE", "WAITOR", "SLEEP"):
                cases[-1][3].append((number, word, args(path, number, word, rest)))
            else:
                sys.exit(f"{path}:{number}: not a statement: {word}")
    return cases


def args(path, number, word, rest):
    """A statement's arguments: strings in Python's quotes, and numbers."""
    try:
        if word == "SLEEP":
            return [float(rest)]
        values = [ast.literal_eval(t) for t in TOKEN.findall(rest)]
    except (ValueError, SyntaxError) as e:
        sys.exit(f"{path}:{number}: {word}: {e}")
    if word in ("SEND", "SENDF") and len(values) == 1 and isinstance(values[0], str):
        return values
    if any(not isinstance(v, (str, int, float)) for v in values):
        sys.exit(f"{path}:{number}: {word}: wrong arguments")
    if word in ("WAIT", "WAITRE") and 1 <= len(values) <= 2 and isinstance(values[0], str):
        return values if len(values) == 2 else values + [20]
    if word == "WAITOR" and len(values) == 3 and isinstance(values[0], str) and isinstance(values[2], str):
        return values
    sys.exit(f"{path}:{number}: {word}: wrong arguments")


def run_cases(drv, cases, first):
    """Runs cases from index first; returns the index to go on from."""
    for i in range(first, len(cases)):
        cid, title, needs, statements = cases[i]
        if "ctrl-e" in needs and not drv.ctrl_e:
            drv.mark(f"SKIP {cid} (needs --ctrl-e)")
            continue
        drv.mark(f"CASE {cid} {title}")
        drv.seen = b""
        try:
            for number, word, a in statements:
                if word == "SEND":
                    drv.send(a[0])
                elif word == "SENDF":
                    drv.send(drv.fill(a[0]))
                elif word == "SLEEP":
                    if drv.pump(a[0]):
                        raise Stop("Ctrl/\\")
                elif word == "WAIT":
                    if not drv.wait(a[0], a[1]):
                        drv.mark("TIMEOUT " + repr(a[0]))
                        raise Stop(f"line {number}: no {a[0]!r} in {a[1]} seconds")
                elif word == "WAITRE":
                    if not drv.wait_re(a[0], a[1]):
                        drv.mark("TIMEOUT " + repr(a[0]))
                        raise Stop(f"line {number}: no match of {a[0]!r} in {a[1]} seconds")
                elif word == "WAITOR":
                    if not drv.wait(a[0], a[1]):
                        drv.send(a[2])
                        if not drv.wait(a[0], 20):
                            drv.mark("TIMEOUT " + repr(a[0]))
                            raise Stop(f"line {number}: no {a[0]!r}")
                if drv.done:
                    raise Stop("the VAX's command ended")
        except Stop as e:
            drv.mark(f"STOPPED in {cid}: {e}; Ctrl/\\ goes on with the next case")
            return i + 1
    drv.mark("END")
    return len(cases)


def main():
    p = argparse.ArgumentParser(description="Phase 143's probe driver.")
    p.add_argument("--script", default=os.path.join(HERE, "tt143.script"))
    p.add_argument("--log", default=os.path.join(HERE, "vax", "tt143.raw"))
    p.add_argument("--gap", type=float, default=0.05, help="seconds between keys")
    p.add_argument("--start", help="the case to begin with")
    p.add_argument("--ctrl-e", action="store_true", help="type the cases with Ctrl/E")
    p.add_argument("command", nargs="+", help="the command that starts the VAX")
    a = p.parse_args()

    cases = parse(a.script)
    first = 0
    if a.start:
        ids = [c[0] for c in cases]
        if a.start not in ids:
            sys.exit(f"no case {a.start}")
        first = ids.index(a.start)

    os.makedirs(os.path.dirname(os.path.abspath(a.log)), exist_ok=True)
    log = open(a.log, "ab")

    pid, fd = pty.fork()
    if pid == 0:
        os.execvp(a.command[0], a.command)

    stdin = sys.stdin.fileno()
    saved = termios.tcgetattr(stdin) if os.isatty(stdin) else None
    if saved:
        tty.setraw(stdin)
    try:
        drv = Driver(fd, log, a.gap, a.ctrl_e)
        drv.mark(f"START {time.strftime('%Y-%m-%d %H:%M:%S')} {' '.join(a.command)}")
        while not drv.done:
            if drv.pump(3600, keys_ok=True) and first < len(cases):
                first = run_cases(drv, cases, first)
    finally:
        if saved:
            termios.tcsetattr(stdin, termios.TCSADRAIN, saved)
        log.close()
        try:
            os.kill(pid, signal.SIGHUP)
        except OSError:
            pass
        os.waitpid(pid, 0)


if __name__ == "__main__":
    main()
