$ ! MSG193.COM - mnt193b's message scan (README.md): P1 is a facility
$ ! number, P2 and P3 the first and last message numbers to try, in
$ ! decimal. Each message F$MESSAGE knows is a line, "#MSG %Xcode text";
$ ! a number it doesn't know (NOMSG) is left out. The codes carry no
$ ! severity (0), so each text shows -W-: the severity is the number's.
$ SET NOON
$ F = F$INTEGER(P1)
$ N = F$INTEGER(P2)
$ E = F$INTEGER(P3)
$LOOP:
$ IF N .GT. E THEN EXIT
$ C = F * 65536 + N * 8
$ T = F$MESSAGE(C)
$ IF F$LOCATE("NOMSG", T) .EQ. F$LENGTH(T) THEN -
      WRITE SYS$OUTPUT "#MSG ", F$FAO("%X!XL", C), " ", T
$ N = N + 1
$ GOTO LOOP
