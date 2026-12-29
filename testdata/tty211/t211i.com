$ ! T211I.COM - Phase 211's terminal probe (README.md): INQUIRE and
$ ! READ in a procedure, which read the terminal.
$ INQUIRE T211A "In a procedure"
$ INQUIRE/NOPUNCTUATION T211B "No punctuation? "
$ READ/PROMPT="Read in a procedure> " SYS$COMMAND T211C
$ READ SYS$COMMAND T211D
$ WRITE SYS$OUTPUT "A=>",T211A,"< B=>",T211B,"< C=>",T211C,"< D=>",T211D,"<"
$ EXIT
