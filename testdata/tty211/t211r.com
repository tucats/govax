$ ! T211R.COM - Phase 211's terminal probe (README.md): REPLY with
$ ! control characters in its text, to the terminal that runs it. P1 is
$ ! the terminal. Each message says which character it holds.
$ SET NOON
$ C = ""
$ C[0,8] = 7
$ REPLY/TERMINAL='P1' "r a bell >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 27
$ REPLY/TERMINAL='P1' "r an escape sequence >''C'[7mreverse''C'[0m<"
$ WAIT 00:00:02
$ C[0,8] = 10
$ REPLY/TERMINAL='P1' "r a line feed >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 13
$ REPLY/TERMINAL='P1' "r a return >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 12
$ REPLY/TERMINAL='P1' "r a form feed >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 9
$ REPLY/TERMINAL='P1' "r a tab >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 0
$ REPLY/TERMINAL='P1' "r a null >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 127
$ REPLY/TERMINAL='P1' "r a delete >''C'<"
$ WAIT 00:00:02
$ C[0,8] = 155
$ REPLY/TERMINAL='P1' "r an 8-bit CSI >''C'7mreverse''C'0m<"
$ WAIT 00:00:02
$ C[0,8] = 233
$ REPLY/TERMINAL='P1' "r an e acute >''C'<"
$ WAIT 00:00:02
$ SHOW SYMBOL $STATUS
$ EXIT
