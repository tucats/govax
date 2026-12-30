$ ! MSG214.COM - Phase 214's probe of the Message utility (README.md),
$ ! in its directory on the exchange volume, the default directory when
$ ! "govax probe" runs msg214.script.
$ !
$ !   @MSG214           sets up: the terminal, and the symbol ST
$ !   @MSG214 E nn      compiles the source Enn.MSG with a listing,
$ !                     shows MESSAGE's status, and, if there is an
$ !                     object module, writes its ANALYZE/OBJECT report
$ !                     to Enn.ANL
$ SET NOON
$ IF P1 .EQS. "E" THEN GOTO SOURCE
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ EXIT
$SOURCE:
$ NAME = "E" + P2
$ MESSAGE/LIST='NAME'.LIS/OBJECT='NAME'.OBJ 'NAME'.MSG
$ ST
$ IF F$SEARCH(NAME + ".OBJ") .EQS. "" THEN GOTO NO_OBJECT
$ ANALYZE/OBJECT/OUTPUT='NAME'.ANL 'NAME'.OBJ
$ ST
$ EXIT
$NO_OBJECT:
$ WRITE SYS$OUTPUT "NO OBJECT FOR ", NAME
$ EXIT
