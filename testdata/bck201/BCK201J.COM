$ ! BCK201J.COM - bck201's batch job (README.md), case M04: BACKUP in a
$ ! batch job, where /ASSIST is the only way: a save set longer than the
$ ! reel in MUA1:, so that BACKUP asks the operator for the next volume
$ ! through OPCOM, then its listing, which asks for each volume in turn.
$ ! The operator at OPA0: loads the reels (bck201.script's SERVE).
$ SET NOON
$ HERE = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE") + -
         F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DIRECTORY")
$ SET DEFAULT 'HERE'
$ BACKUP/LOG BIG1.DAT,BIG2.DAT MUA1:AS.BCK/REWIND/LABEL=AS0001
$ SHOW SYMBOL $STATUS
$ BACKUP/LIST MUA1:AS.BCK/REWIND
$ SHOW SYMBOL $STATUS
$ SHOW DEVICE MUA1:
