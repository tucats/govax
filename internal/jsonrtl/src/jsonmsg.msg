	.TITLE	JSONMSG The messages of JSONRTL, the JSON library
	.IDENT	'V1.0'
!
! JSONMSG.MSG - the conditions that only a JSON library can report, and
! the text of each. The Message utility compiles this file:
!
!	$ MESSAGE JSONMSG
!
! BUILDJSONRTL.COM links the object module into JSONRTL.EXE, so that a
! program that uses the library has the messages with it: $GETMSG,
! $PUTMSG, and LIB$SIGNAL find the text while the program runs. The
! procedure also links the module alone as JSONMSG.EXE, a message file.
! After
!
!	$ SET MESSAGE SYS$MESSAGE:JSONMSG
!
! DCL has the text too, for a status that a program left in $STATUS.
!
! The facility is JSON, number 2041. The Message utility sets the
! customer bit in the condition values of a facility that is not
! DIGITAL's, so the facility field of each value is ^XFF9. Each message
! defines a global symbol, JSON$_ and the message's name, whose value is
! the condition value:
!
!	JSON$_SYNTAX	^X0FF9800A	JSON$_BADINDEX	^X0FF98022
!	JSON$_INVITEM	^X0FF98012	JSON$_NOMEMBER	^X0FF98028
!	JSON$_WRONGTYPE	^X0FF9801A	JSON$_NUMRANGE	^X0FF98032
!
! The values must not change: programs are compiled with them. Add a new
! message at the end, so that the numbers of the others stay as they
! are.
!
! NOMEMBER is a warning, and not an error, because a missing member is
! an answer that a caller expects, as STR$_NOMATCH is.
!
	.FACILITY	JSON,2041 /PREFIX=JSON$_
	.SEVERITY	ERROR
SYNTAX		<text is not valid JSON>
INVITEM		<invalid JSON item>
WRONGTYPE	<JSON item is not of the requested type>
BADINDEX	<index is outside the array or object>
	.SEVERITY	WARNING
NOMEMBER	<object has no member with that key>
	.SEVERITY	ERROR
NUMRANGE	<number is outside the range of the requested type>
	.END
