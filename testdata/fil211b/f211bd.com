$ ! F211BD.COM - the follow-up to Phase 211's files probe (README.md):
$ ! how a directory file's blocks fill. P1 says which run:
$ !
$ !   UP      thirty files made in the order of their names
$ !   DOWN    thirty made in the opposite order
$ !   MIDDLE  eighteen made in order, which fill two blocks, then one
$ !           that belongs in the middle of the first block, one in the
$ !           middle of the second, one before the first, and one after
$ !           the last, the directory file shown after each
$ !   GONE    thirty made in order, then the second block's nine
$ !           deleted, then all of them
$ !
$ ! Every name has 37 characters, so an entry takes 52 bytes and nine
$ ! of them fill a block. SHOW writes the directory file's end of file
$ ! and allocation, and dumps its blocks.
$ SET NOON
$ DIR = "F211B" + F$EXTRACT(0,1,P1)
$ CREATE/DIRECTORY [.'DIR']
$ WHAT = "a new directory"
$ GOSUB SHOW
$ GOTO 'P1'
$UP:
$ FROM = 1
$ TO = 30
$ STEP = 1
$ GOSUB MAKE
$ WHAT = "thirty files made in order"
$ GOSUB SHOW
$ GOTO DONE
$DOWN:
$ FROM = 30
$ TO = 1
$ STEP = -1
$ GOSUB MAKE
$ WHAT = "thirty files made in the opposite order"
$ GOSUB SHOW
$ GOTO DONE
$MIDDLE:
$ FROM = 10
$ TO = 180
$ STEP = 10
$ GOSUB MAKE
$ WHAT = "eighteen files made in order"
$ GOSUB SHOW
$ N = 45
$ GOSUB ONE
$ WHAT = "one in the middle of the first block (045)"
$ GOSUB SHOW
$ N = 135
$ GOSUB ONE
$ WHAT = "one in the middle of the second block (135)"
$ GOSUB SHOW
$ N = 5
$ GOSUB ONE
$ WHAT = "one before the first (005)"
$ GOSUB SHOW
$ N = 185
$ GOSUB ONE
$ WHAT = "one after the last (185)"
$ GOSUB SHOW
$ GOTO DONE
$GONE:
$ FROM = 1
$ TO = 30
$ STEP = 1
$ GOSUB MAKE
$ WHAT = "thirty files made in order"
$ GOSUB SHOW
$ DELETE [.'DIR']A_LONG_NAME_TO_FILL_THE_BLOCK_01%.TMP;*
$ WHAT = "010 to 019 deleted"
$ GOSUB SHOW
$ DELETE [.'DIR']A_LONG_NAME_TO_FILL_THE_BLOCK_*.TMP;*
$ WHAT = "all of them deleted"
$ GOSUB SHOW
$ COPY NL: [.'DIR']A_LONG_NAME_TO_FILL_THE_BLOCK_500.TMP
$ WHAT = "one more made"
$ GOSUB SHOW
$DONE:
$ DELETE [.'DIR']*.*;*
$ SET FILE/PROTECTION=(OWNER:RWED) 'DIR'.DIR
$ DELETE 'DIR'.DIR;1
$ EXIT
$MAKE:
$ N = FROM
$MAKE1:
$ GOSUB ONE
$ IF N .EQ. TO THEN RETURN
$ N = N + STEP
$ GOTO MAKE1
$ONE:
$ COPY NL: [.'DIR']A_LONG_NAME_TO_FILL_THE_BLOCK_'F$FAO("!3ZL",N)'.TMP
$ RETURN
$SHOW:
$ WRITE SYS$OUTPUT DIR,".DIR, ",WHAT,": EOF=",F$FILE_ATTRIBUTES(DIR+".DIR","EOF"), -
	" FFB=",F$FILE_ATTRIBUTES(DIR+".DIR","FFB"), -
	" ALQ=",F$FILE_ATTRIBUTES(DIR+".DIR","ALQ")
$ DUMP 'DIR'.DIR
$ RETURN
