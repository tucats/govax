$ ! FIL211B.COM - sets up the follow-up to Phase 211's files probe
$ ! (README.md) in its directory on the exchange volume: the terminal
$ ! and the symbol ST. fil211b.script's first case runs it: @FIL211B
$ SET NOON
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "SHOW SYMBOL $STATUS"
$ EXIT
