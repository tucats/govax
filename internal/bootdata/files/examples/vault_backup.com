$ ! VAULT_BACKUP.COM -- nightly backups of a disk, run by a batch queue,
$ ! with the vault as the tape operator.
$ !
$ ! Usage:
$ !
$ !   $ SUBMIT/NOPRINTER/AFTER="TOMORROW+01:00" -
$ !       /PARAMETERS=(disk,drive,queue) SYS$EXAMPLES:VAULT_BACKUP.COM
$ !
$ !   P1  the disk to back up (SYS$SYSDEVICE: if omitted)
$ !   P2  the tape drive to use (MUA0: if omitted)
$ !   P3  the batch queue for the next night's run (SYS$BATCH if omitted)
$ !
$ ! Each run submits the next night's run to the queue before it does
$ ! anything else, so that the cycle goes on after a night that fails.
$ ! Run the procedure interactively (@SYS$EXAMPLES:VAULT_BACKUP) to make
$ ! one night's backup with nothing submitted.
$ !
$ ! The strategy
$ ! ------------
$ !
$ ! This is the rotation that VMS sites used for decades, often called
$ ! grandfather-father-son:
$ !
$ !   - Every Sunday, an image backup (BACKUP/IMAGE) saves the whole
$ !     disk.  It is the starting point for rebuilding the disk.
$ !
$ !   - Every other night, an incremental backup saves only the files
$ !     that changed since the night before.  /SINCE=BACKUP selects a
$ !     file whose modification date is later than its backup date, and
$ !     /RECORD gives each file saved the time the save began as its new
$ !     backup date.  Since every run records, each night's save set
$ !     holds one day's changes.
$ !
$ !   - The tapes are reused.  Each weekday has its own set, IMON to
$ !     ISAT, written over a week later.  The Sunday image goes to FUL1
$ !     to FUL5, for the first to the fifth Sunday of the month, so each
$ !     image is kept for about a month.
$ !
$ ! To rebuild the disk, restore the last image save set with
$ ! BACKUP/IMAGE, then each incremental save set made since, newest
$ ! first, with BACKUP/INCREMENTAL (HELP BACKUP /INCREMENTAL).  Each save
$ ! set is named for its first reel, so that BACKUP asks the vault for
$ ! that reel by default.  For example, after Tuesday night's backup,
$ ! with a new disk in DUA2:
$ !
$ !   $ MOUNT/FOREIGN DUA2:
$ !   $ BACKUP/IMAGE MUA0:FUL201.BCK DUA2:
$ !   $ DISMOUNT MUA0:
$ !   $ DISMOUNT/NOUNLOAD DUA2:
$ !   $ MOUNT/OVERRIDE=IDENTIFICATION DUA2:
$ !   $ BACKUP/INCREMENTAL MUA0:ITUE01.BCK DUA2:
$ !   $ DISMOUNT MUA0:
$ !   $ BACKUP/INCREMENTAL MUA0:IMON01.BCK DUA2:
$ !   $ DISMOUNT MUA0:
$ !
$ ! The tapes and the vault
$ ! -----------------------
$ !
$ ! No one has to be there to load the tapes.  BACKUP asks for each
$ ! reel by its label, and the vault (HELP VAULT) loads the reel of
$ ! that label from the user's part of the vault into the drive, or
$ ! creates it the first time.  When a save set fills a reel, BACKUP
$ ! asks for the next one, and the vault loads or creates that reel
$ ! too.  The reels belong to the user that the job runs as.
$ !
$ ! A set's first reel is labeled with its 4-character name and 01:
$ ! IMON01, FUL201.  BACKUP labels the next reels with the first four
$ ! characters of the label and the volume's number: IMON02, IMON03.
$ ! Since each set's name is 4 characters long and unique, no set's
$ ! reels can be confused with another set's.  The vault also checks
$ ! that a reel it loads as a later volume belongs to the same save set.
$ !
$ ! VAULT SHOW lists the reels.  vax.vault.capacity sets their size, and
$ ! vax.vault.limit the number each user can have (HELP CONFIGURATION
$ ! KEYS).  This procedure needs 11 or more: one for each weekday and
$ ! each Sunday's set, and more when a save set fills its first reel.
$ !
$ SET NOON
$ disk = F$EDIT(P1, "UPCASE,TRIM")
$ IF disk .EQS. "" THEN disk = "SYS$SYSDEVICE:"
$ drive = F$EDIT(P2, "UPCASE,TRIM")
$ IF drive .EQS. "" THEN drive = "MUA0:"
$ queue = F$EDIT(P3, "UPCASE,TRIM")
$ IF queue .EQS. "" THEN queue = "SYS$BATCH"
$ !
$ ! Submit the next night's run first.  F$ENVIRONMENT("PROCEDURE") is
$ ! this procedure's own file; without its version number, the newest
$ ! version runs, so an edited procedure takes effect the next night.
$ !
$ IF F$MODE() .EQS. "BATCH"
$ THEN
$     me = F$ENVIRONMENT("PROCEDURE")
$     me = F$ELEMENT(0, ";", me)
$     SUBMIT/NOPRINTER/QUEUE='queue'/AFTER="TOMORROW+01:00" -
          /PARAMETERS=("''disk'","''drive'","''queue'") 'me'
$ ENDIF
$ !
$ ! Choose tonight's backup.  F$CVTIME's WEEKDAY is the day's name, and
$ ! its DAY the day of the month, from which the Sunday's number in the
$ ! month follows.
$ !
$ day = F$CVTIME(, , "WEEKDAY")
$ IF day .EQS. "Sunday"
$ THEN
$     kind = "image"
$     set = "FUL" + F$STRING((F$INTEGER(F$CVTIME(, , "DAY")) - 1) / 7 + 1)
$ ELSE
$     kind = "incremental"
$     set = "I" + F$EXTRACT(0, 3, F$EDIT(day, "UPCASE"))
$ ENDIF
$ label = set + "01"
$ saveset = drive + label + ".BCK"
$ WRITE SYS$OUTPUT "''day': ''kind' backup of ''disk' to ''saveset'"
$ !
$ ! /REWIND starts the save set at the beginning of the reel, which
$ ! writes over last week's, and /LABEL labels it.  Both backups record
$ ! the backup date, so that the next incremental starts from tonight.
$ ! /IGNORE=INTERLOCK saves the files that are open for writing, this
$ ! job's own log among them, as they stand, each with a warning
$ ! (%BACKUP-W-ACCONFLICT), where BACKUP would leave them out.
$ !
$ IF kind .EQS. "image"
$ THEN
$     BACKUP/IMAGE/RECORD/IGNORE=INTERLOCK 'disk' -
          'saveset'/SAVE_SET/REWIND/LABEL='label'
$ ELSE
$     BACKUP/RECORD/IGNORE=INTERLOCK 'disk'[000000...]*.*;*/SINCE=BACKUP -
          'saveset'/SAVE_SET/REWIND/LABEL='label'
$ ENDIF
$ status = $STATUS
$ !
$ ! The low three bits of a status are its severity: 0 a warning, 1
$ ! success, 2 an error, 3 information, 4 a fatal error.  A backup with
$ ! warnings, such as ACCONFLICT's, has still saved the disk.
$ !
$ severity = status .AND. 7
$ failed = severity .EQ. 2 .OR. severity .EQ. 4
$ !
$ ! Dismount the tape, which puts the reel back in the vault.
$ !
$ IF F$GETDVI(drive, "MNT") THEN DISMOUNT 'drive'
$ IF failed
$ THEN
$     WRITE SYS$OUTPUT "''day': the ''kind' backup to ''set' failed"
$ ELSE
$     WRITE SYS$OUTPUT "''day': the ''kind' backup to ''set' is complete"
$ ENDIF
$ EXIT status
