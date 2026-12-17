$ ! GT190.COM - sets up Phase 190's probe (README.md) in its directory
$ ! on the exchange volume, the default directory when "govax probe"
$ ! runs get190.script: GT190 and TRMVAL assembled and linked, and the
$ ! foreign command GT for GT190. get190.script's first case runs it:
$ ! @GT190
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ MACRO/NOLIST/OBJECT='HERE'GT190.OBJ 'HERE'GT190.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'GT190.EXE 'HERE'GT190.OBJ
$ MACRO/NOLIST/OBJECT='HERE'TRMVAL.OBJ 'HERE'TRMVAL.MAR
$ LINK/NOMAP/EXECUTABLE='HERE'TRMVAL.EXE 'HERE'TRMVAL.OBJ
$ GT :== $'HERE'GT190
$ EXIT
