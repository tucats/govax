$ ! CLI142R2T.COM - Phase 142's probe, round 2's terminal part. Written by
$ ! testdata/cli142/gen.go. Run it as SYSTEM at a terminal, after
$ ! CLI142R2.COM (which builds CLIP):
$ !
$ !     @DUA1:[000000]CLI142R2T
$ !
$ ! Keep everything the terminal shows, from this procedure's list to the
$ ! last command, for testdata/cli142/vax/terminal2.log.
$ !
$ TOP = F$PARSE(F$ENVIRONMENT("PROCEDURE"),,,"DEVICE")
$ DEFINE CLI142$DIR 'TOP'[CLI142]
$ CLIQ_ITEMS == "$VERB,$LINE,FILESPEC,EDIT"
$ CLIQ_LOCAL == ""
$ TYPE SYS$INPUT
Type each command after its number, and answer each prompt as listed.

 1. RUN CLI142$DIR:CLIP
    a. SEND X -      (a command typed ending in a hyphen): at the
                     continuation prompt, if there is one, /EDIT
    b. *NULLDEF      (no prompt string: CLI$DCL_PARSE's default prompt)
                     at the prompt: SEND Z
    c. *NULLDEF      at the prompt: SEND X -, then at the continuation
                     prompt: /EDIT
    d. press Ctrl/Z  (CLIP ends)

Then type: WRITE SYS$OUTPUT "CLI142R2T FINISHED"
$ EXIT
