$ ! FIL211C.COM - sets up the second follow-up to Phase 211's files
$ ! probe (README.md) in its directory on the exchange volume: the
$ ! terminal and the symbol ST. fil211c.script's first case runs it:
$ ! @FIL211C
$ SET NOON
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "SHOW SYMBOL $STATUS"
$ EXIT
