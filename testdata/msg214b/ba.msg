	.TITLE	MSGA Phase 214 probe: the messages of the image
	.IDENT	'V1.0'
!
! BA.MSG - Phase 214's probe of the message services (README.md): seven
! messages, one of each severity, one with FAO arguments, and one with a
! user value. The probe's program asks for them by value:
!
!   ONE    0BE9800A   TWO   0BE98012   THREE 0BE98018   FOUR 0BE98021
!   FIVE   0BE9802B   SIX   0BE98034   USER  0BE9803A
!
	.FACILITY	MSGA,1001 /PREFIX=MSGA_
	.SEVERITY	ERROR
ONE	<the first message>
TWO	<the second message, with !AS and !UL>/FAO_COUNT=2
	.SEVERITY	WARNING
THREE	<the third message>
	.SEVERITY	SUCCESS
FOUR	<the fourth message>
	.SEVERITY	INFORMATIONAL
FIVE	<the fifth message>
	.SEVERITY	SEVERE
SIX	<the sixth message>
	.SEVERITY	ERROR
USER	<a user value of 200>/USER_VALUE=200
	.END
