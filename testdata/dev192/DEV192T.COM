$ ! DEV192T.COM - dev192's change of a device template (README.md):
$ ! P1 the template (MAILBOX, TERMINAL), P2 its protection, then the
$ ! templates shown. A procedure, so that the command fits on a line.
$ SET NOON
$ SET SECURITY/CLASS=SECURITY_CLASS/PROFILE=TEMPLATE='P1' -
      /PROTECTION='P2' DEVICE
$ WRITE SYS$OUTPUT "#STATUS ", $STATUS
$ EXIT
