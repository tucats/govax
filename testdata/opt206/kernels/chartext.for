      PROGRAM CHARTEXT
C     CHARACTER work: a line taken apart into words by INDEX and
C     substrings, words compared and put in order, strings joined, and
C     characters counted one at a time.
      CHARACTER*72 LINE
      CHARACTER*12 WORDS(16), T
      CHARACTER*40 JOINED
      INTEGER I, J, K, NW, START, STOP, PASS, VOWELS, TOTLEN, ORDER
      INTEGER LENGTH
      VOWELS = 0
      TOTLEN = 0
      ORDER = 0
      DO 90 PASS = 1, 240
         LINE = 'the quick brown fox jumps over the lazy dog and '
     1      // 'runs away to sea'
         LINE(1:1) = CHAR(ICHAR('a') + MOD(PASS, 26))
C        Take the line apart at its blanks.
         NW = 0
         START = 1
   10    IF (START .GT. 72) GO TO 30
         IF (LINE(START:START) .EQ. ' ') THEN
            START = START + 1
            GO TO 10
         END IF
         STOP = INDEX(LINE(START:), ' ')
         IF (STOP .EQ. 0) THEN
            STOP = 72
         ELSE
            STOP = START + STOP - 2
         END IF
         NW = NW + 1
         WORDS(NW) = LINE(START:STOP)
         START = STOP + 1
         IF (NW .LT. 16) GO TO 10
   30    CONTINUE
C        Put the words in order, by exchanging neighbors.
         DO 50 I = 1, NW - 1
            DO 40 J = 1, NW - I
               IF (LGT(WORDS(J), WORDS(J+1))) THEN
                  T = WORDS(J)
                  WORDS(J) = WORDS(J+1)
                  WORDS(J+1) = T
               END IF
   40       CONTINUE
   50    CONTINUE
C        Count the vowels and the words' lengths.
         DO 70 I = 1, NW
            K = LENGTH(WORDS(I))
            TOTLEN = TOTLEN + K
            DO 60 J = 1, K
               IF (INDEX('aeiou', WORDS(I)(J:J)) .NE. 0)
     1            VOWELS = VOWELS + 1
   60       CONTINUE
   70    CONTINUE
C        Join the first, a middle, and the last word.
         JOINED = WORDS(1)(1:LENGTH(WORDS(1))) // '-'
     1      // WORDS(NW/2)(1:LENGTH(WORDS(NW/2))) // '-' // WORDS(NW)
         ORDER = ORDER + ICHAR(JOINED(1:1)) + LENGTH(JOINED)
         IF (JOINED(1:3) .EQ. 'and') ORDER = ORDER + 1000
   90 CONTINUE
      WRITE (*, 900) NW, VOWELS, TOTLEN, ORDER
      WRITE (*, 910) JOINED(1:LENGTH(JOINED))
  900 FORMAT (1X, 4I8)
  910 FORMAT (1X, A)
      END
      INTEGER FUNCTION LENGTH(S)
C     A string's length without its trailing blanks.
      CHARACTER*(*) S
      INTEGER I
      DO 10 I = LEN(S), 1, -1
         IF (S(I:I) .NE. ' ') GO TO 20
   10 CONTINUE
      I = 0
   20 LENGTH = I
      END
