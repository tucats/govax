JSONRTL, the JSON library
=========================

This directory holds the sources of SYS$SHARE:JSONRTL.EXE, a shareable
image of routines that parse a JSON text and read the parsed document,
and a sample program that calls it, written in MACRO-32, in Fortran, and
in PL/I.

The library is written in MACRO-32. A program in any language that
follows the VAX calling standard can call it, and LINK finds it without
an options file.

The guide to the library is docs/JSON-LIBRARY.md, one of the govax
documents. This file describes the files in the directory and how to
use them.

The routines
------------

Every routine returns a condition value: odd for success, even for
failure. An item is a longword that stands for one value of a parsed
document.

  JSON$PARSE (text, item [, position])
        parses a text and returns the item of the whole document.
        When the text is not JSON, the status is JSON$_SYNTAX and
        position is the number of the character that is wrong. The
        first character is 1.
  JSON$PARSE_FILE (file, item [, line [, column]])
        does the same for the text in a file. The default file type
        is .JSON.
  JSON$FREE (item)
        releases a document. The item is the one that the parse
        returned.
  JSON$TYPE (item, type)
        returns the type of an item: 1 integer, 2 string, 3 boolean,
        4 array, 5 object, 6 null, 7 real (JSON$K_INTEGER and so on).
  JSON$INTEGER (item, value)
        returns the value of an integer, a longword.
  JSON$REAL (item, value)
        returns the value of a number, D_floating.
  JSON$BOOLEAN (item, value)
        returns 1 for true and 0 for false.
  JSON$STRING (item, string [, length])
        returns the characters of a string, or of a number as it was
        written.
  JSON$COUNT (item, count)
        returns the number of elements of an array or members of an
        object.
  JSON$ELEMENT (item, index, element)
        returns element index of an array, or the value of member
        index of an object. The first is 1.
  JSON$KEY (item, index, key [, length])
        returns the key of member index of an object.
  JSON$MEMBER (item, key, element)
        returns the value of the member of an object that has the
        key. When no member has it, the status is JSON$_NOMEMBER.

The messages
------------

The library has conditions of its own, such as JSON$_SYNTAX, and a
message for each. The messages are in the library: JSONMSG.MSG is
compiled by the Message utility and linked into JSONRTL.EXE. A program
that uses the library therefore displays them with no more work. For
example, LIB$SIGNAL of JSON$_SYNTAX prints

  %JSON-E-SYNTAX, text is not valid JSON

When the program has ended, its messages have gone with it. DCL then
shows a JSON status that the program left in $STATUS by its number:

  $ WRITE SYS$OUTPUT F$MESSAGE($STATUS)
  %NONAME-E-NOMSG, Message number 0FF9800A

SYS$MESSAGE:JSONMSG.EXE is the same messages as a message file. Name
it with SET MESSAGE, and DCL has the text too:

  $ SET MESSAGE SYS$MESSAGE:JSONMSG
  $ WRITE SYS$OUTPUT F$MESSAGE($STATUS)
  %JSON-E-SYNTAX, text is not valid JSON

The sample program
------------------

  SAMPLE.JSON        a JSON file: a list of computer systems
  JSONDEMO.MAR       the sample program in MACRO-32
  JSONDEMO.F90       the same program in Fortran
  JSONDEMO.PLI       the same program in PL/I
  JSONDEMO.COM       the procedure that builds and runs them

Each program reads SAMPLE.JSON, prints a report of it, and uses every
routine of the library. The three print the same lines. The comments at
the top of each describe how to call the library from that language.

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO

builds and runs all three, one after another, in your default
directory. A parameter, MACRO, FORTRAN, or PLI, chooses one of them:

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO PLI

To build one by hand, copy the program and the file to a directory of
your own:

  $ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO.F90,SAMPLE.JSON []
  $ FORTRAN JSONDEMO
  $ LINK JSONDEMO
  $ RUN JSONDEMO

The library's sources
---------------------

  JSONMAC.MAR        the library's own macros and definitions: the layout
                     of an item, the type codes, and the conditions
  JSON_VECTOR.MAR    the transfer vector: one entry per routine, at
                     offsets that never change, so a program linked
                     against one JSONRTL.EXE runs with a later one
  JSON_PARSE.MAR     JSON$PARSE and JSON$FREE: the parser, and the
                     memory that a document is kept in
  JSON_TEXT.MAR      the parser's strings and numbers
  JSON_QUERY.MAR     the routines that read an item
  JSON_FILE.MAR      JSON$PARSE_FILE
  JSONMSG.MSG        the library's messages: the text of each JSON
                     condition, which the Message utility compiles
  JSONRTL.OPT        LINK's options for JSONRTL.EXE
  BUILDJSONRTL.COM   the procedure that builds the library

Building the library
--------------------

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL

builds JSONRTL.EXE and JSONMSG.EXE in this directory. With INSTALL as
its parameter, the procedure also copies JSONRTL.EXE to SYS$SHARE, where
RUN and LINK find it, and JSONMSG.EXE to SYS$MESSAGE:

  $ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL INSTALL

To change the library, copy the directory's files to a directory of
your own, change them there, and run the copy of BUILDJSONRTL.COM. The
procedure builds in the directory that it is in.
