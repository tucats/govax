$ ! CLI142T.COM - Phase 142's probe: the terminal part. Written by
$ ! testdata/cli142/gen.go. Run it as SYSTEM at a terminal, after
$ ! CLI142.COM (which builds CLIQ and CLIP):
$ !
$ !     @DUA1:[000000]CLI142T
$ !
$ ! It sets the probe's verbs up in the process and lists what to type:
$ ! DCL prompts for a command's parameters only when the command was
$ ! typed, and the prompts CLI$DCL_PARSE writes are seen only at a
$ ! terminal. Keep everything the terminal shows, from this procedure's
$ ! list to the last command, for testdata/cli142/vax/terminal.log.
$ !
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ SET COMMAND CLI142$DIR:CLI142A
$ SET COMMAND CLI142$DIR:CLI142K
$ SET COMMAND CLI142$DIR:CLI142C
$ CLIQ_ITEMS == "$VERB,$LINE,WHAT,TARGET,FIRST"
$ CLIQ_LOCAL == ""
$ TYPE SYS$INPUT
Type each command after its number, and answer each prompt as listed.
When a command asks fewer questions than listed, go on to the next
command; when it asks more, press RETURN.

 1. QK               at "What": ALPHA, then RETURN at any further prompt
 2. QK               at "What": press Ctrl/Z
 3. QK               at "What": RETURN, then BETA
 4. QC               at "First": X
 5. QA               (P1 has a prompt but isn't required)
 6. QK -             at the continuation prompt: ALPHA Y
 7. RUN CLI142$DIR:CLIP
    a. SEND X -      at the continuation prompt: /EDIT
    b. SEARCH        at "String": FOUND, then at "More": RETURN
    c. SEARCH        at "String": press Ctrl/Z
    d. SEARCH        at "String": RETURN, then ABC, then at "More": DEF
    e. *NULL         at the prompt: SEND Y
    f. *NULLDEF      at the prompt: SEND Z
    g. *NULLDEF      at the prompt: RETURN
    h. *NULL         at the prompt: press Ctrl/Z
    i. press Ctrl/Z  (CLIP ends)
 8. @CLI142$DIR:CLI142N.CLD    (a CLD isn't a procedure: what DCL says)

Then type: WRITE SYS$OUTPUT "CLI142T FINISHED"
$ EXIT
