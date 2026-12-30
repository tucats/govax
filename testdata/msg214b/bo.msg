	.TITLE	MSGO Phase 214 probe: a system message's text replaced
	.IDENT	'V1.0'
!
! BO.MSG - Phase 214's probe of the message services (README.md): a
! text of the probe's own for RMS$_FNF (00018292: facility 1, message
! 82, error). /SYSTEM leaves out the customer bit, so the value is the
! system's. The probe shows which text the process sees.
!
	.FACILITY	RMS,1 /SYSTEM /PREFIX=MSGO_
	.SEVERITY	ERROR
	.BASE	82
FNF	<file not found, as the probe says it>
	.END
