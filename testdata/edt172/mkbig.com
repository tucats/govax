$ OPEN/WRITE F BIG.TXT
$ I = 1
$ B1:
$ L = "Line " + F$FAO("!3ZL",I) + " of BIG.TXT"
$ IF I .EQ. 100 THEN L = L + F$FAO("!280*-")
$ WRITE F L
$ I = I + 1
$ IF I .LE. 200 THEN GOTO B1
$ CLOSE F
