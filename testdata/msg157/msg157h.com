$ ! MSG157H.COM - Phase 157's case H01 (testdata/msg157/README.md): each
$ ! facility's messages, as HELP/MESSAGE/BRIEF lists them, in a file of
$ ! its own in [MSG157.HELP]. The files stay on the exchange volume; they
$ ! aren't typed into the log.
$ !
$ ! If this VMS's HELP/MESSAGE has no /BRIEF (DCL's IVQUAL, %X00038240),
$ ! the lists are made without it. LINK's messages are also searched for
$ ! the word OPENIN (LINK_OPENIN.TXT), in case a facility alone, with no
$ ! search string, doesn't list them all.
$ SET NOON
$ IF F$SEARCH("HELP.DIR") .EQS. "" THEN CREATE/DIRECTORY [.HELP]
$ IF F$SEARCH("[.HELP]*.*") .NES. "" THEN DELETE/NOLOG [.HELP]*.*;*
$ FACS = "LINK,LIBRAR,LBR,ANALYZE,MACRO,CLI,DCL,CDU,SET,SHOW,MOUNT,INIT," + -
	"DISM,DIRECT,COPY,APPEND,DUMP,CONV,SEARCH,DIFF,SUM,RENAME,DELETE," + -
	"PURGE,TYPE,CREATE,BACKUP,IMGACT,SHR,FDL,SUBMIT,JBC,RMS"
$ Q = "/BRIEF"
$ I = 0
$ LOOP:
$ FAC = F$ELEMENT(I, ",", FACS)
$ IF FAC .EQS. "," THEN GOTO DONE
$ HELP/MESSAGE'Q'/FACILITY='FAC'/OUTPUT=[.HELP]'FAC'.TXT
$ S = $STATUS
$ WRITE SYS$OUTPUT F$FAO("!10AS STATUS %X!XL ", FAC, S), F$MESSAGE(S)
$ IF Q .NES. "" .AND. S .EQ. %X00038240 THEN GOTO NOBRIEF
$ I = I + 1
$ GOTO LOOP
$ NOBRIEF:
$ Q = ""
$ GOTO LOOP
$ DONE:
$ HELP/MESSAGE'Q'/FACILITY=LINK/OUTPUT=[.HELP]LINK_OPENIN.TXT OPENIN
$ S = $STATUS
$ WRITE SYS$OUTPUT F$FAO("!10AS STATUS %X!XL ", "OPENIN", S), F$MESSAGE(S)
$ DIRECTORY/SIZE [.HELP]
$ EXIT
