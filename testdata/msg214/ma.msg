	.TITLE	MSGA Phase 214 probe: three messages
	.IDENT	'V1.0'
!
! MA.MSG - the smallest source of Phase 214's probe (README.md): one
! facility and three messages. The probe compiles it four ways and
! links it three ways, to show what the files hold.
!
	.FACILITY	MSGA,1001 /PREFIX=MSGA_
	.SEVERITY	ERROR
ONE	<the first message>
TWO	<the second message, with !AS and !UL>/FAO_COUNT=2
	.SEVERITY	WARNING
THREE	<the third message>
	.END
