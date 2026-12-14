$ ! EXIT175.COM - sets up Phase 175's exit probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs exit175.script: the terminal, the symbol ST, EX175
$ ! assembled and linked with a full map, and the foreign command EX for
$ ! it. exit175.script's first case runs it: @EXIT175
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ MACRO/NOLIST/OBJECT='HERE'EX175.OBJ 'HERE'EX175.MAR
$ LINK/MAP='HERE'EX175.MAP/FULL/EXECUTABLE='HERE'EX175.EXE 'HERE'EX175.OBJ
$ EX :== $'HERE'EX175
$ DIRECTORY/SIZE 'HERE'
$ EXIT
