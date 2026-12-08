/* RMSBLOCKS.INC - the RMS control blocks DCLSHR and TYPE use, as PL/I
 * structures.
 *
 * A program asks RMS, VMS's Record Management Services, to find, open,
 * and read files by filling in control blocks and passing their
 * addresses to the RMS services ($PARSE, $SEARCH, $OPEN, $GET, ...):
 *
 *   FAB  the file access block: one file, its name, how it is to be
 *        opened, and what RMS found out about it;
 *   NAM  the name block: the file's name, taken apart and filled in,
 *        and where a wildcard search has got to;
 *   RAB  the record access block: a stream of records in an open file,
 *        and the record just read;
 *   XAB  extended attribute blocks, chained to a FAB: XABDAT gives the
 *        file's dates, XABPRO its owner and protection.
 *
 * Each block has a fixed layout, a field at each offset, which the RMS
 * Reference Manual gives (FAB$L_FOP is the longword at offset 4 of a
 * FAB). A MACRO program gets the offsets from the $FABDEF macros. A PL/I
 * program declares a structure whose members fall at those offsets:
 * govax's PL/I, like VAX-11 PL/I, lays out a structure's members one
 * after another with no gaps between them, so the members below are in
 * offset order, each the size of its field, with FILL members for the
 * bytes this program doesn't use. The offset of each member is in its
 * comment. The modules $FABDEF, $NAMDEF, $RABDEF, and $XABDEF (in
 * SYS$LIBRARY:PLIGSYSDEF.TLB) give the fields' values (FAB$C_BID,
 * FAB$M_NAM, ...) but not these structures, so a program declares the
 * structures itself, as here.
 *
 * Each structure is BASED, with no pointer: a template that takes no
 * storage. A program declares its own blocks LIKE them,
 *
 *     DECLARE 1 MY_FAB LIKE FAB_BLOCK;
 *
 * and refers to a field as MY_FAB.FOP. The members' names are the field
 * names without their FAB$L_ prefixes, because %INCLUDE $FABDEF defines
 * FAB$L_FOP as the number 4 (its offset), which would replace a member
 * named FAB$L_FOP.
 *
 * Clearing a block. A block starts as all zeros, as RMS's $FAB macro
 * makes one: a field the program doesn't set is 0, RMS's default. PL/I
 * has no statement that clears a whole structure (UNSPEC takes only a
 * scalar), so each block has a bit string of its size declared over it,
 * BASED, which is assigned '0'B, padded with zero bits to its length:
 *
 *     ADDR(MY_FAB)->FAB_BITS = '0'B;
 *
 * The types:
 *
 *   FIXED BINARY(7)   a byte (FAB$B_...). PL/I's is signed, -128 to 127,
 *                     but some byte fields hold up to 255 (a string's
 *                     length). Those are read with POSINT(field), which
 *                     reads the byte's bits as an unsigned number, and set
 *                     with POSINT(field) = n, which stores n's low 8 bits.
 *   FIXED BINARY(15)  a word (FAB$W_...).
 *   FIXED BINARY(31)  a longword (FAB$L_...). A field of option bits,
 *                     such as FOP, is set to the sum of its masks
 *                     (FAB$M_NAM + FAB$M_SQO), each a different bit.
 *   POINTER           an address (FAB$L_NAM, the NAM's address): set with
 *                     ADDR(variable).
 *   BIT(64) ALIGNED   a quadword time (XAB$Q_CDT), as the system services
 *                     declare a time.
 */

/* The FAB, FAB$C_BLN (80) bytes. */
DECLARE 1 FAB_BLOCK BASED,
          2 BID     FIXED BINARY(7),    /*  0 FAB$B_BID: FAB$C_BID, "a FAB" */
          2 BLN     FIXED BINARY(7),    /*  1 FAB$B_BLN: FAB$C_BLN, its length */
          2 IFI     FIXED BINARY(15),   /*  2 RMS's number for the open file */
          2 FOP     FIXED BINARY(31),   /*  4 file processing options */
          2 STS     FIXED BINARY(31),   /*  8 the last service's status */
          2 STV     FIXED BINARY(31),   /* 12 and its status value */
          2 ALQ     FIXED BINARY(31),   /* 16 allocation quantity */
          2 DEQ     FIXED BINARY(15),   /* 20 default extension */
          2 FAC     FIXED BINARY(7),    /* 22 file access: FAB$M_GET to read */
          2 SHR     FIXED BINARY(7),    /* 23 what others may do meanwhile */
          2 CTX     FIXED BINARY(31),   /* 24 the user's own */
          2 RTV     FIXED BINARY(7),    /* 28 retrieval window size */
          2 ORG     FIXED BINARY(7),    /* 29 organization: FAB$C_SEQ, _REL, _IDX */
          2 RAT     FIXED BINARY(7),    /* 30 record attributes: carriage control */
          2 RFM     FIXED BINARY(7),    /* 31 record format: FAB$C_VAR, _FIX, ... */
          2 JOURNAL FIXED BINARY(7),    /* 32 */
          2 RU_FAC  FIXED BINARY(7),    /* 33 */
          2 FILL1   FIXED BINARY(15),   /* 34 */
          2 XAB     POINTER,            /* 36 the first XAB of a chain */
          2 NAM     POINTER,            /* 40 the NAM */
          2 FNA     POINTER,            /* 44 the file name's text */
          2 DNA     POINTER,            /* 48 the default name's text */
          2 FNS     FIXED BINARY(7),    /* 52 the file name's length (POSINT) */
          2 DNS     FIXED BINARY(7),    /* 53 the default name's length (POSINT) */
          2 MRS     FIXED BINARY(15),   /* 54 maximum record size */
          2 MRN     FIXED BINARY(31),   /* 56 maximum record number */
          2 BLS     FIXED BINARY(15),   /* 60 block size */
          2 BKS     FIXED BINARY(7),    /* 62 bucket size */
          2 FSZ     FIXED BINARY(7),    /* 63 a VFC record's fixed control size */
          2 DEV     FIXED BINARY(31),   /* 64 device characteristics */
          2 SDC     FIXED BINARY(31),   /* 68 spooling device characteristics */
          2 GBC     FIXED BINARY(15),   /* 72 global buffer count */
          2 ACMODES FIXED BINARY(7),    /* 74 */
          2 RCF     FIXED BINARY(7),    /* 75 */
          2 FILL2   FIXED BINARY(31);   /* 76 */

/* The NAM, NAM$C_BLN (96) bytes. RMS writes the expanded name ($PARSE)
 * and the resultant name ($SEARCH, $OPEN) into buffers the program
 * gives it (ESA, ESS; RSA, RSS) and sets their lengths (ESL, RSL). */
DECLARE 1 NAM_BLOCK BASED,
          2 BID       FIXED BINARY(7),  /*  0 NAM$B_BID: NAM$C_BID, "a NAM" */
          2 BLN       FIXED BINARY(7),  /*  1 NAM$B_BLN: NAM$C_BLN */
          2 RSS       FIXED BINARY(7),  /*  2 the resultant buffer's size (POSINT) */
          2 RSL       FIXED BINARY(7),  /*  3 the resultant name's length (POSINT) */
          2 RSA       POINTER,          /*  4 the resultant buffer */
          2 NOP       FIXED BINARY(7),  /*  8 name options */
          2 RFS       FIXED BINARY(7),  /*  9 */
          2 ESS       FIXED BINARY(7),  /* 10 the expanded buffer's size (POSINT) */
          2 ESL       FIXED BINARY(7),  /* 11 the expanded name's length (POSINT) */
          2 ESA       POINTER,          /* 12 the expanded buffer */
          2 RLF       POINTER,          /* 16 the related file's NAM */
          2 DVI       CHARACTER(16),    /* 20 device identification */
          2 FID(3)    FIXED BINARY(15), /* 36 file identification */
          2 DID(3)    FIXED BINARY(15), /* 42 directory identification */
          2 WCC       FIXED BINARY(31), /* 48 where a wildcard search is */
          2 FNB       FIXED BINARY(31), /* 52 file name status bits: NAM$M_WILDCARD, ... */
          2 NODE_SIZE FIXED BINARY(7),  /* 56 the lengths of the name's parts */
          2 DEV_SIZE  FIXED BINARY(7),  /* 57 */
          2 DIR_SIZE  FIXED BINARY(7),  /* 58 */
          2 NAME_SIZE FIXED BINARY(7),  /* 59 */
          2 TYPE_SIZE FIXED BINARY(7),  /* 60 */
          2 VER_SIZE  FIXED BINARY(7),  /* 61 */
          2 FILL1     FIXED BINARY(15), /* 62 */
          2 NODE      POINTER,          /* 64 where each part starts */
          2 DEV       POINTER,          /* 68 */
          2 DIR       POINTER,          /* 72 */
          2 NAME      POINTER,          /* 76 */
          2 TYPE      POINTER,          /* 80 */
          2 VER       POINTER,          /* 84 */
          2 FILL2(2)  FIXED BINARY(31); /* 88 */

/* The RAB, RAB$C_BLN (68) bytes. */
DECLARE 1 RAB_BLOCK BASED,
          2 BID    FIXED BINARY(7),     /*  0 RAB$B_BID: RAB$C_BID, "a RAB" */
          2 BLN    FIXED BINARY(7),     /*  1 RAB$B_BLN: RAB$C_BLN */
          2 ISI    FIXED BINARY(15),    /*  2 RMS's number for the stream */
          2 ROP    FIXED BINARY(31),    /*  4 record processing options */
          2 STS    FIXED BINARY(31),    /*  8 the last service's status */
          2 STV    FIXED BINARY(31),    /* 12 and its status value */
          2 RFA(3) FIXED BINARY(15),    /* 16 the record's file address */
          2 FILL1  FIXED BINARY(15),    /* 22 */
          2 CTX    FIXED BINARY(31),    /* 24 the user's own */
          2 FILL2  FIXED BINARY(15),    /* 28 */
          2 RAC    FIXED BINARY(7),     /* 30 record access: RAB$C_SEQ */
          2 TMO    FIXED BINARY(7),     /* 31 time-out */
          2 USZ    FIXED BINARY(15),    /* 32 the user buffer's size */
          2 RSZ    FIXED BINARY(15),    /* 34 the record's size, after $GET */
          2 UBF    POINTER,             /* 36 the user buffer */
          2 RBF    POINTER,             /* 40 the record, after $GET */
          2 RHB    POINTER,             /* 44 a VFC record's fixed control */
          2 KBF    POINTER,             /* 48 key buffer, or prompt buffer */
          2 KSZ    FIXED BINARY(7),     /* 52 key size, or prompt size */
          2 KRF    FIXED BINARY(7),     /* 53 key of reference */
          2 MBF    FIXED BINARY(7),     /* 54 multibuffer count */
          2 MBC    FIXED BINARY(7),     /* 55 multiblock count */
          2 BKT    FIXED BINARY(31),    /* 56 bucket number */
          2 FAB    POINTER,             /* 60 the FAB of the open file */
          2 XAB    POINTER;             /* 64 */

/* The XABDAT, XAB$C_DATLEN (60) bytes: a file's dates, which $OPEN fills
 * in when the XAB is on the FAB's chain. A date never set (a file never
 * backed up) is 0. */
DECLARE 1 XABDAT_BLOCK BASED,
          2 COD   FIXED BINARY(7),      /*  0 XAB$B_COD: XAB$C_DAT, "a XABDAT" */
          2 BLN   FIXED BINARY(7),      /*  1 XAB$B_BLN: XAB$C_DATLEN */
          2 FILL1 FIXED BINARY(15),     /*  2 */
          2 NXT   POINTER,              /*  4 the next XAB of the chain */
          2 RVN   FIXED BINARY(15),     /*  8 revision number */
          2 FILL2 FIXED BINARY(15),     /* 10 */
          2 RDT   BIT(64) ALIGNED,      /* 12 revised (modified) */
          2 CDT   BIT(64) ALIGNED,      /* 20 created */
          2 EDT   BIT(64) ALIGNED,      /* 28 expires */
          2 BDT   BIT(64) ALIGNED,      /* 36 backed up */
          2 RCD   BIT(64) ALIGNED,      /* 44 recorded */
          2 EFF   BIT(64) ALIGNED;      /* 52 effective */

/* The XABPRO, XAB$C_PROLEN (88) bytes: a file's owner and protection. */
DECLARE 1 XABPRO_BLOCK BASED,
          2 COD      FIXED BINARY(7),   /*  0 XAB$B_COD: XAB$C_PRO, "a XABPRO" */
          2 BLN      FIXED BINARY(7),   /*  1 XAB$B_BLN: XAB$C_PROLEN */
          2 FILL1    FIXED BINARY(15),  /*  2 */
          2 NXT      POINTER,           /*  4 the next XAB of the chain */
          2 PRO      FIXED BINARY(15),  /*  8 the protection mask */
          2 MTACC    FIXED BINARY(7),   /* 10 */
          2 PROT_OPT FIXED BINARY(7),   /* 11 */
          2 MBM      FIXED BINARY(15),  /* 12 the owner's member number */
          2 GRP      FIXED BINARY(15),  /* 14 and group number: the UIC */
          2 FILL2(18) FIXED BINARY(31); /* 16 to 88: the ACL's fields, unused */

/* Bit strings the size of each block, for clearing it (above). */
DECLARE FAB_BITS    BIT(640) BASED,     /* 80 bytes */
        NAM_BITS    BIT(768) BASED,     /* 96 bytes */
        RAB_BITS    BIT(544) BASED,     /* 68 bytes */
        XABDAT_BITS BIT(480) BASED,     /* 60 bytes */
        XABPRO_BITS BIT(704) BASED;     /* 88 bytes */
