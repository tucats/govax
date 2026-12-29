$ ! F211R.COM - Phase 211's files probe (README.md): what revises a
$ ! directory file, and a file. SHOW writes the revision count of
$ ! F211D.DIR, a new directory, after each thing done in it, with its
$ ! end of file and its allocation. FSHOW writes a file's count.
$ SET NOON
$ CREATE/DIRECTORY [.F211D]
$ WHAT = "a new directory"
$ GOSUB SHOW
$ COPY NL: [.F211D]A.TMP
$ WHAT = "a file made in it"
$ GOSUB SHOW
$ COPY NL: [.F211D]B.TMP
$ WHAT = "a second file made"
$ GOSUB SHOW
$ COPY NL: [.F211D]A.TMP
$ WHAT = "a second version of the first file"
$ GOSUB SHOW
$ RENAME [.F211D]B.TMP [.F211D]C.TMP
$ WHAT = "a file renamed within it"
$ GOSUB SHOW
$ RENAME [.F211D]C.TMP []F211C.TMP
$ WHAT = "a file renamed out of it"
$ GOSUB SHOW
$ RENAME F211C.TMP [.F211D]C.TMP
$ WHAT = "a file renamed into it"
$ GOSUB SHOW
$ DELETE [.F211D]A.TMP;2
$ WHAT = "a version deleted"
$ GOSUB SHOW
$ DELETE [.F211D]C.TMP;*
$ WHAT = "a file deleted"
$ GOSUB SHOW
$ OPEN/WRITE X [.F211D]W.TMP
$ WRITE X "a line"
$ CLOSE X
$ WHAT = "a file made by OPEN/WRITE"
$ GOSUB SHOW
$ DIRECTORY/OUTPUT=NL: [.F211D]
$ WHAT = "a DIRECTORY of it"
$ GOSUB SHOW
$ SET FILE/PROTECTION=(WORLD:R) F211D.DIR
$ WHAT = "its protection changed"
$ GOSUB SHOW
$ SET DIRECTORY/VERSION_LIMIT=3 [.F211D]
$ WHAT = "SET DIRECTORY/VERSION_LIMIT"
$ GOSUB SHOW
$ ! Enough files that the directory file grows past its first block.
$ N = 0
$MANY:
$ N = N + 1
$ COPY NL: [.F211D]A_LONG_NAME_TO_FILL_THE_BLOCK_'F$FAO("!3ZL",N)'.TMP
$ IF N .LT. 30 THEN GOTO MANY
$ WHAT = "thirty more files made"
$ GOSUB SHOW
$ DELETE [.F211D]A_LONG_NAME_*.TMP;*
$ WHAT = "the thirty deleted"
$ GOSUB SHOW
$ ! A file's own count.
$ COPY F211S1.TXT F211R1.TMP
$ F = "F211R1.TMP"
$ WHAT = "a new file, by COPY"
$ GOSUB FSHOW
$ APPEND F211S1.TXT F211R1.TMP
$ WHAT = "after APPEND to it"
$ GOSUB FSHOW
$ OPEN/APPEND X F211R1.TMP
$ CLOSE X
$ WHAT = "after OPEN/APPEND and CLOSE"
$ GOSUB FSHOW
$ OPEN/READ X F211R1.TMP
$ CLOSE X
$ WHAT = "after OPEN/READ and CLOSE"
$ GOSUB FSHOW
$ SET FILE/PROTECTION=(WORLD:R) F211R1.TMP
$ WHAT = "after SET FILE/PROTECTION"
$ GOSUB FSHOW
$ RENAME F211R1.TMP F211R2.TMP
$ F = "F211R2.TMP"
$ WHAT = "after RENAME"
$ GOSUB FSHOW
$ APPEND/NEW_VERSION F211S1.TXT F211R3.TMP
$ F = "F211R3.TMP"
$ WHAT = "a new file, by APPEND/NEW_VERSION"
$ GOSUB FSHOW
$ APPEND/NEW_VERSION F211S1.TXT,F211S1.TXT F211R4.TMP
$ F = "F211R4.TMP"
$ WHAT = "a new file, by APPEND/NEW_VERSION of two inputs"
$ GOSUB FSHOW
$ OPEN/WRITE X F211R5.TMP
$ WRITE X "a line"
$ CLOSE X
$ F = "F211R5.TMP"
$ WHAT = "a new file, by OPEN/WRITE"
$ GOSUB FSHOW
$ EXIT
$SHOW:
$ WRITE SYS$OUTPUT "F211D.DIR, ",WHAT,": RVN=",F$FILE_ATTRIBUTES("F211D.DIR","RVN"), -
	" EOF=",F$FILE_ATTRIBUTES("F211D.DIR","EOF"), -
	" ALQ=",F$FILE_ATTRIBUTES("F211D.DIR","ALQ")
$ RETURN
$FSHOW:
$ WRITE SYS$OUTPUT F,", ",WHAT,": RVN=",F$FILE_ATTRIBUTES(F,"RVN")
$ RETURN
