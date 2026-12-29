$ ! DCL211B.COM - sets up the second round of Phase 211's DCL probe
$ ! (README.md) in its directory on the exchange volume, the default
$ ! directory when "govax probe" runs dcl211b.script: the terminal, the
$ ! symbol ST, D211 assembled and linked, and the foreign command D2
$ ! for it. dcl211b.script's first case runs it: @DCL211B
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "SHOW SYMBOL $STATUS"
$ MACRO/NOLIST/OBJECT='HERE'D211.OBJ 'HERE'D211.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'D211.EXE 'HERE'D211.OBJ
$ D2 :== $'HERE'D211
$ DIRECTORY/SIZE 'HERE'*.EXE
$ EXIT
