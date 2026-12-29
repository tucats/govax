$ ! MAR211.COM - Phase 211's MACRO fixtures (README.md), in their
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs mar211.script.
$ !
$ !   @MAR211           sets up: the terminal, and the symbol ST
$ !   @MAR211 letter    assembles fixture MA211letter.MAR with a
$ !                     listing, shows MACRO's status, and writes the
$ !                     object's ANALYZE/OBJECT report to MA211letter.ANL
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ IF P1 .NES. "" THEN GOTO FIXTURE
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ EXIT
$FIXTURE:
$ NAME = HERE + "MA211" + P1
$ MACRO/LIST='NAME'.LIS/OBJECT='NAME'.OBJ 'NAME'.MAR
$ ST
$ IF F$SEARCH(NAME + ".OBJ") .EQS. "" THEN GOTO NO_OBJECT
$ ANALYZE/OBJECT/OUTPUT='NAME'.ANL 'NAME'.OBJ
$ ST
$ EXIT
$NO_OBJECT:
$ WRITE SYS$OUTPUT "NO OBJECT FOR MA211", P1
$ EXIT
