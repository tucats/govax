$ ! QUO212.COM - sets up Phase 212's quota probe (README.md) in its
$ ! directory on the exchange volume, the default directory when "govax
$ ! probe" runs quo212.script: the terminal, the symbol ST, QU212
$ ! assembled and linked, the foreign command QU for it, QU212.DAT, a
$ ! text file of two lines, the symbols JQ1, JQ2, and JQ3, which show
$ ! the process's counts and limits, and the system logical name
$ ! QU212_DIR, by which a detached process finds the directory.
$ ! quo212.script's first case runs it: @QUO212
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
	F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET TERMINAL/WIDTH=132/PAGE=0
$ ST == "WRITE SYS$OUTPUT ""STATUS "",$STATUS,"" "",F$MESSAGE($STATUS)"
$ DEFINE/SYSTEM QU212_DIR 'HERE'
$ MACRO/NOLIST/OBJECT='HERE'QU212.OBJ 'HERE'QU212.MAR
$ LINK/MAP='HERE'QU212.MAP/FULL/EXECUTABLE='HERE'QU212.EXE 'HERE'QU212.OBJ
$ QU :== $'HERE'QU212
$ OPEN/WRITE QUDAT 'HERE'QU212.DAT
$ WRITE QUDAT "LINE ONE"
$ WRITE QUDAT "LINE TWO"
$ CLOSE QUDAT
$ JQ1 == "WRITE SYS$OUTPUT ""AST "",F$GETJPI("""",""ASTCNT""),""/"",F$GETJPI("""",""ASTLM"")," + -
	""" BIO "",F$GETJPI("""",""BIOCNT""),""/"",F$GETJPI("""",""BIOLM"")," + -
	""" DIO "",F$GETJPI("""",""DIOCNT""),""/"",F$GETJPI("""",""DIOLM"")"
$ JQ2 == "WRITE SYS$OUTPUT ""BYT "",F$GETJPI("""",""BYTCNT""),""/"",F$GETJPI("""",""BYTLM"")," + -
	""" FIL "",F$GETJPI("""",""FILCNT""),""/"",F$GETJPI("""",""FILLM"")"
$ JQ3 == "WRITE SYS$OUTPUT ""TQ "",F$GETJPI("""",""TQCNT""),""/"",F$GETJPI("""",""TQLM"")," + -
	""" ENQ "",F$GETJPI("""",""ENQCNT""),""/"",F$GETJPI("""",""ENQLM"")," + -
	""" PRC "",F$GETJPI("""",""PRCCNT""),""/"",F$GETJPI("""",""PRCLM"")"
$ DIRECTORY/SIZE 'HERE'
$ EXIT
