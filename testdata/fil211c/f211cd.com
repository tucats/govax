$ ! F211CD.COM - the second follow-up to Phase 211's files probe
$ ! (README.md): how full a directory file's blocks get. P1 says which
$ ! run, P2 and P3 the size of each entry, and P4 a count:
$ !
$ !   UP     P4 files made in the order of their names
$ !   DOWN   P4 files made in the opposite order
$ !   VERS   eight files made in order, then thirteen more versions of
$ !          file P4 (8, the last entry, or 1, the first)
$ !   EMPTY  twenty-four made in order, the middle block's eight
$ !          deleted, one of them made again, the last block's eight
$ !          deleted, and two more made
$ !
$ ! A file's name is P2 X's and a number of three digits, and its type
$ ! is P3 T's. A directory entry is 14 bytes and the name with its
$ ! type and the dot between, made even: P2 + P3 + 18 bytes, or one
$ ! more.
$ !
$ ! The directory file's end of file and allocation are written, and
$ ! its blocks dumped, at the start, whenever a new file moves the end
$ ! of file, and at the end.
$ SET NOON
$ DIR = "F211CD"
$ PADS = "XXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXXX"
$ TYPES = "TTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTTT"
$ PAD = F$INTEGER(P2)
$ TLEN = F$INTEGER(P3)
$ COUNT = F$INTEGER(P4)
$ CREATE/DIRECTORY [.'DIR']
$ WHAT = "a new directory"
$ GOSUB SHOW
$ GOTO 'P1'
$UP:
$ N = 1
$UP1:
$ GOSUB ONE
$ GOSUB CHANGED
$ N = N + 1
$ IF N .LE. COUNT THEN GOTO UP1
$ GOTO DONE
$DOWN:
$ N = COUNT
$DOWN1:
$ GOSUB ONE
$ GOSUB CHANGED
$ N = N - 1
$ IF N .GE. 1 THEN GOTO DOWN1
$ GOTO DONE
$VERS:
$ N = 1
$VERS1:
$ GOSUB ONE
$ N = N + 1
$ IF N .LE. 8 THEN GOTO VERS1
$ WHAT = "eight files made in order"
$ GOSUB SHOW
$ N = COUNT
$ V = 2
$VERS2:
$ GOSUB ONE
$ LAST = F$FAO("version !UL of !3ZL",V,N)
$ GOSUB CHANGED
$ V = V + 1
$ IF V .LE. 14 THEN GOTO VERS2
$ GOTO DONE
$EMPTY:
$ N = 1
$EMPTY1:
$ GOSUB ONE
$ N = N + 1
$ IF N .LE. 24 THEN GOTO EMPTY1
$ WHAT = "twenty-four files made in order"
$ GOSUB SHOW
$ N = 9
$EMPTY2:
$ GOSUB GONE
$ N = N + 1
$ IF N .LE. 16 THEN GOTO EMPTY2
$ WHAT = "009 to 016 deleted"
$ GOSUB SHOW
$ N = 12
$ GOSUB ONE
$ WHAT = "012 made again"
$ GOSUB SHOW
$ N = 17
$EMPTY3:
$ GOSUB GONE
$ N = N + 1
$ IF N .LE. 24 THEN GOTO EMPTY3
$ WHAT = "017 to 024 deleted"
$ GOSUB SHOW
$ N = 30
$ GOSUB ONE
$ WHAT = "030 made"
$ GOSUB SHOW
$ N = 20
$ GOSUB ONE
$ WHAT = "020 made"
$ GOSUB SHOW
$ GOTO CLEAN
$DONE:
$ WHAT = "at the end"
$ GOSUB SHOW
$CLEAN:
$ DELETE [.'DIR']*.*;*
$ SET FILE/PROTECTION=(OWNER:RWED) 'DIR'.DIR
$ DELETE 'DIR'.DIR;1
$ EXIT
$ !
$ ! NAMED makes NAME, file N's name. ONE makes the file, or its next
$ ! version, and GONE deletes it.
$NAMED:
$ NAME = F$EXTRACT(0,PAD,PADS) + F$FAO("!3ZL",N) + "." + F$EXTRACT(0,TLEN,TYPES)
$ RETURN
$ONE:
$ GOSUB NAMED
$ COPY NL: [.'DIR']'NAME'
$ LAST = F$FAO("!3ZL",N)
$ RETURN
$GONE:
$ GOSUB NAMED
$ DELETE [.'DIR']'NAME';*
$ RETURN
$ !
$ ! CHANGED shows the directory file if its end of file has moved
$ ! since it was last shown.
$CHANGED:
$ IF F$FILE_ATTRIBUTES(DIR+".DIR","EOF") .EQ. EOF THEN RETURN
$ WHAT = "after " + LAST
$ GOSUB SHOW
$ RETURN
$SHOW:
$ EOF = F$FILE_ATTRIBUTES(DIR+".DIR","EOF")
$ WRITE SYS$OUTPUT DIR,".DIR, ",WHAT,": EOF=",EOF, -
	" FFB=",F$FILE_ATTRIBUTES(DIR+".DIR","FFB"), -
	" ALQ=",F$FILE_ATTRIBUTES(DIR+".DIR","ALQ")
$ DUMP 'DIR'.DIR
$ RETURN
