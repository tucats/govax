$ ! DCL211.COM - sets up Phase 211's DCL probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs dcl211.script: the terminal, the symbol ST, D211
$ ! assembled and linked twice (D211D with the debugger), and the
$ ! foreign commands D2 and D2D for them. dcl211.script's first case
$ ! runs it: @DCL211
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "SHOW SYMBOL $STATUS"
$ MACRO/NOLIST/OBJECT='HERE'D211.OBJ 'HERE'D211.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'D211.EXE 'HERE'D211.OBJ
$ MACRO/NOLIST/DEBUG/OBJECT='HERE'D211D.OBJ 'HERE'D211.MAR
$ LINK/NOMAP/DEBUG/EXECUTABLE='HERE'D211D.EXE 'HERE'D211D.OBJ
$ D2 :== $'HERE'D211
$ D2D :== $'HERE'D211D
$ DIRECTORY/SIZE 'HERE'*.EXE
$ EXIT
