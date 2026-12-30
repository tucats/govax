	.TITLE	MSGF Every statement of the language
	.IDENT	'V1.0-214'
!
! MF.MSG - Phase 214's probe (README.md): every statement and qualifier
! of the message source language, each once, in forms that the manual
! says are valid. The listing and the object module show the values.
!
	.FACILITY	MSGF,1002 /PREFIX=MF$_
	.SEVERITY	SUCCESS
OK	<success text>
	.SEVERITY	INFORMATIONAL
NOTE	<informational text>
	.SEVERITY	WARNING
WARN	<warning text>
	.SEVERITY	ERROR
ERR	<error text>
	.SEVERITY	SEVERE
SEV	<severe text>
	.SEVERITY	FATAL
FAT	<fatal text>
! A severity qualifier in place of the directive's level.
QS	<qualified success>/SUCCESS
QI	<qualified informational>/INFORMATIONAL
QW	<qualified warning>/WARNING
QE	<qualified error>/ERROR
QV	<qualified severe>/SEVERE
QF	<qualified fatal>/FATAL
	.SEVERITY	ERROR
FAO1	<one argument, !AS>/FAO_COUNT=1
FAO3	<three arguments, !AS !UL !XL>/FAO_COUNT=3
IDENT	<an identification of its own>/IDENTIFICATION=OTHERID
USER	<a user value of 200>/USER_VALUE=200
ALL	"quotation marks, !UL argument" /FAO_COUNT=1 /IDENTIFICATION=ALLID /USER_VALUE=7 /WARNING
BEFORE/INFORMATIONAL/FAO_COUNT=2	<qualifiers before the text, !UL !UL>
TRAIL	<a comment after the definition>	! this is the comment
	.BASE	100
B100	<number 100>
B101	<number 101>
	.BASE	50
B50	<number 50, defined after 101>
	.PAGE
	.BASE	^X200
BHEX	<number hexadecimal 200>
	.BASE	(2@4)+3
BEXPR	<number 35 by an expression>
	.LITERAL	LIT_A,LIT_B,LIT_C
	.LITERAL	LIT_TEN=10,LIT_NEXT
	.LITERAL	LIT_HEX=^X1F,LIT_OCT=^O17,LIT_DEC=^D19
	.LITERAL	LIT_SUM=LIT_TEN+5,LIT_DIF=LIT_TEN-3
	.LITERAL	LIT_MUL=LIT_TEN*4,LIT_DIV=LIT_TEN/3
	.LITERAL	LIT_SHL=1@4,LIT_SHR=256@-4,LIT_NEG=-5
	.LITERAL	LIT_PAR=(2+3)*4,LIT_PREC=2+3*4
	.LITERAL	LIT_LAST=MF$_BEXPR
	.LITERAL	LIT_COUNT=(MF$_B101@-3)-(MF$_B100@-3)
	.LITERAL	LIT_FAC=MSGF$_FACILITY
	.END
