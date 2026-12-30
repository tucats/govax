# The JSON library

JSONRTL is a run-time library that reads JSON. A program passes it a
JSON text, in a string or in a file, and then asks questions about the
parsed text: what type a value has, how many elements an array has, which value
an object holds for a key. The library is the shareable image
`SYS$SHARE:JSONRTL.EXE`, and its routines have the prefix `JSON$`.

The library is written in MACRO-32. It follows the VAX calling standard,
so a program in any language can call it. This guide shows how to call
it from FORTRAN, PL/I, and MACRO-32.

The library checks that a text is syntactically valid JSON, and it does
no other validation. Whether a document has the members that your
program needs, with values of the right types, is for your program to
determine by reading the document with the routines.

JSONRTL is part of govax, not of VMS. Its sources, a sample program in
each of the three languages, and the procedure that builds the library
are in `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]` on the system volume.

## Contents

1. [A first program](#1-a-first-program)
2. [Concepts](#2-concepts)
3. [The JSON that the library accepts](#3-the-json-that-the-library-accepts)
4. [The routines](#4-the-routines)
5. [Condition values](#5-condition-values)
6. [Calling the library from FORTRAN](#6-calling-the-library-from-fortran)
7. [Calling the library from PL/I](#7-calling-the-library-from-pli)
8. [Calling the library from MACRO-32](#8-calling-the-library-from-macro-32)
9. [JSON files](#9-json-files)
10. [Memory and limits](#10-memory-and-limits)
11. [The sample programs](#11-the-sample-programs)
12. [The sources of the library](#12-the-sources-of-the-library)

## 1. A first program

This Fortran program parses a text, reads two members of the object in
it, and releases the document:

<!-- example FIRST.F90 -->
```fortran
program first
  implicit none
  include '($JSONDEF)'
  integer :: sts, doc, item, port
  character(len=20) :: host

  sts = json$parse('{"host": "vax1", "port": 8080}', doc)
  if (iand(sts, 1) == 0) call lib$stop(%val(sts))

  sts = json$member(doc, 'host', item)
  sts = json$string(item, host)
  sts = json$member(doc, 'port', item)
  sts = json$integer(item, port)
  print '(1x,2a,i0)', trim(host), ' port ', port

  sts = json$free(doc)
end program first
```

Compile, link, and run it in the usual way. LINK finds the library
without an options file:

```text
$ FORTRAN FIRST
$ LINK FIRST
$ RUN FIRST
```

<!-- output FIRST -->
```text
vax1 port 8080
```

The program shows the pattern of every use of the library:

1. `JSON$PARSE` (or `JSON$PARSE_FILE`) parses the text and returns an
   **item** that stands for the whole document.
2. `JSON$MEMBER` and `JSON$ELEMENT` return the items inside an object or
   an array.
3. `JSON$INTEGER`, `JSON$STRING`, and the other value routines return
   the value of an item.
4. `JSON$FREE` releases the document.

[Section 7](#7-calling-the-library-from-pli) has the same program in
PL/I, and [section 8](#8-calling-the-library-from-macro-32) has it in
MACRO-32.

## 2. Concepts

### Items

An item is a 32-bit integer that identifies one value of a parsed
document: an object, an array, a string, a number, `true`, `false`, or
`null`. Your program stores an item in a longword variable (`INTEGER` in
FORTRAN, `FIXED BINARY(31)` in PL/I, `.LONG` in MACRO-32) and passes it
back to the library by reference. The program never interprets the
number.

The item that a parse routine returns is the **root item**. It is the
one value of the text, which is usually an object or an array. Every
other item of the document is reached from it with `JSON$MEMBER` and
`JSON$ELEMENT`.

An item belongs to its document. It remains valid until the document is
released, and it needs no release of its own. You can keep as many items
of a document as you like, and you can pass the same variable as both
the item and the result of `JSON$MEMBER` or `JSON$ELEMENT` to step down
into a document.

The library checks every item that it receives. A value that is not an
item (0, for example, or a variable that was never set) returns the
status `JSON$_INVITEM`. It does not cause an access violation.

### Types

Every item has one of 7 types. `JSON$TYPE` returns the type code of an
item:

| Code | Value | JSON |
|---|---|---|
| `JSON$K_INVALID` | 0 | not an item |
| `JSON$K_INTEGER` | 1 | a number with no fraction and no exponent that fits in 32 bits |
| `JSON$K_STRING` | 2 | a string |
| `JSON$K_BOOLEAN` | 3 | `true` or `false` |
| `JSON$K_ARRAY` | 4 | an array |
| `JSON$K_OBJECT` | 5 | an object |
| `JSON$K_NULL` | 6 | `null` |
| `JSON$K_REAL` | 7 | any other number |

### Status values

Every routine is a function that returns a VMS condition value. The
library never signals a condition. A status with its low bit set is a
success, and a status with its low bit clear is a failure. The usual
success status is `SS$_NORMAL`.

[Section 5](#5-condition-values) lists the conditions. Two of them need
attention in a program:

- `JSON$_NOMEMBER` is the status of `JSON$MEMBER` when the object has no
  member with the key. A program that reads optional members tests for
  this value.
- `LIB$_STRTRU` is the status of `JSON$STRING` and `JSON$KEY` when the
  result is truncated. It is a success status, so a test of the low bit
  does not detect it. Compare the status with `LIB$_STRTRU` if
  truncation matters.

### Arguments

The routines follow the conventions of the LIB$ routines:

- A string is passed by descriptor. A string that a routine reads can be
  of any class. A string that a routine writes can be a fixed-length
  string, a varying string, or a dynamic string.
- Every other argument is a longword passed by reference. The one
  exception is the value of `JSON$REAL`, which is a D_floating number
  passed by reference.
- An optional argument is omitted by passing a shorter argument list, or
  by passing 0 in its place.
- Indexes start at 1.

### Documents

A parse allocates memory for the document, and `JSON$FREE` releases all
of it. Release each document when the program has read what it needs.
The memory of a document that is not released stays allocated until the
image exits.

After `JSON$FREE`, every item of that document is invalid. `JSON$FREE`
sets the root item variable to 0. Other variables that hold items of the
document keep their old values, and the program must not use them: the
library usually detects such an item and returns `JSON$_INVITEM`, but it
cannot detect every one.

## 3. The JSON that the library accepts

The library accepts the JSON of RFC 8259, with these rules where the
standard leaves a choice:

- **The top-level value.** A text is one value of any type, with
  optional white space before and after it. An empty or blank text is a
  syntax error, and so is any other character after the value. Trailing
  blanks are white space, so a blank-filled FORTRAN `CHARACTER` variable
  is acceptable as a text.
- **Numbers.** A number with no fraction and no exponent whose value is
  between -2,147,483,648 and 2,147,483,647 is an integer item. Every
  other number is a real item. The parser accepts any number that JSON
  allows, regardless of its size: `1E400` is valid. Each number item
  keeps the characters of the number as they were written, and
  `JSON$STRING` returns them.
- **Strings.** A string item holds the bytes between the quotation
  marks, with the escape sequences decoded. A `\uXXXX` escape becomes
  the UTF-8 encoding of the character, and a surrogate pair becomes one
  4-byte character. A surrogate with no partner becomes U+FFFD. Bytes
  with values of 128 and above are copied unchanged and are not checked.
  An unescaped control character (a byte below 32) is a syntax error. A
  string can contain a NUL byte (`\u0000`), because a string has a
  length and no terminator.
- **Keys.** Keys are compared byte for byte, so case matters and a
  trailing blank matters.
- **Duplicate keys.** When a text has one key twice in an object,
  `JSON$MEMBER` returns the last member with the key. `JSON$COUNT`,
  `JSON$KEY`, and `JSON$ELEMENT` still show every member that was
  written.
- **Order.** The members of an object keep the order in which they were
  written.
- **Nesting.** Arrays and objects can be nested to any depth that
  memory allows.

## 4. The routines

In the formats below, an argument in brackets is optional.

| Routine | Function |
|---|---|
| [`JSON$PARSE`](#jsonparse) | Parses a text in a string |
| [`JSON$PARSE_FILE`](#jsonparse_file) | Parses a text in a file |
| [`JSON$FREE`](#jsonfree) | Releases a document |
| [`JSON$TYPE`](#jsontype) | Returns the type of an item |
| [`JSON$INTEGER`](#jsoninteger) | Returns the value of an integer |
| [`JSON$REAL`](#jsonreal) | Returns the value of a number as D_floating |
| [`JSON$BOOLEAN`](#jsonboolean) | Returns the value of a boolean |
| [`JSON$STRING`](#jsonstring) | Returns the characters of a string or a number |
| [`JSON$COUNT`](#jsoncount) | Returns the size of an array or an object |
| [`JSON$ELEMENT`](#jsonelement) | Returns an element by its index |
| [`JSON$KEY`](#jsonkey) | Returns the key of a member by its index |
| [`JSON$MEMBER`](#jsonmember) | Returns the value of a member by its key |

Every routine that receives an item returns `JSON$_INVITEM` if the value
is not an item, and every routine returns `LIB$_WRONUMARG` if a required
argument is missing. The descriptions do not repeat these two
conditions.

### JSON$PARSE

```text
status = JSON$PARSE (text, item [, position])
```

| Argument | Passed | Use |
|---|---|---|
| `text` | string, by descriptor | The JSON text, of up to 65,535 bytes. |
| `item` | longword, by reference | Receives the root item. Receives 0 if the routine fails. |
| `position` | longword, by reference | Optional. Receives the position of a syntax error, and 0 for any other status. |

`JSON$PARSE` parses the text and creates a document.

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The text is valid. |
| `JSON$_SYNTAX` | The text is not JSON. `position` is the number of the character at which the text stops being JSON. The first character is 1. If the text ends before its value is complete, `position` is the length of the text plus 1. |
| `LIB$_INSVIRMEM` | There is not enough memory for the document. |
| `LIB$_INVSTRDES` | The descriptor of `text` is not valid. |

### JSON$PARSE_FILE

```text
status = JSON$PARSE_FILE (file, item [, line [, column]])
```

| Argument | Passed | Use |
|---|---|---|
| `file` | string, by descriptor | The file specification. The default file type is `.JSON`. Trailing blanks are ignored. |
| `item` | longword, by reference | Receives the root item. Receives 0 if the routine fails. |
| `line` | longword, by reference | Optional. Receives the line of a syntax error, and 0 for any other status. |
| `column` | longword, by reference | Optional. Receives the column of a syntax error, and 0 for any other status. |

`JSON$PARSE_FILE` reads a text file of any length and parses its text.
The file is closed before the routine returns.
[Section 9](#9-json-files) describes the files that the routine reads.

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The text is valid. |
| `JSON$_SYNTAX` | The text is not JSON. `line` and `column` locate the character at which the text stops being JSON. The first line is 1, and the first character of a line is column 1. If the text ends before its value is complete, the position is one column after the end of the last line. |
| an RMS condition | The file cannot be opened or read: `RMS$_FNF` (file not found), `RMS$_DNF` (directory not found), `RMS$_PRV` (no access), and so on. |
| `RMS$_FNM` | The file specification is longer than 255 characters. |
| `LIB$_INSVIRMEM` | There is not enough memory for the text or for the document. |
| `LIB$_INVSTRDES` | The descriptor of `file` is not valid. |

### JSON$FREE

```text
status = JSON$FREE (item)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | The root item of a document. Set to 0. |

`JSON$FREE` releases a document: every item in it and all of their
strings. The item must be the root item, the one that the parse routine
returned. Any other item of the document returns `JSON$_INVITEM`, and
the document stays as it was.

### JSON$TYPE

```text
status = JSON$TYPE (item, type)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | Any item. |
| `type` | longword, by reference | Receives the type code, one of the `JSON$K_` values in [section 2](#types). |

`JSON$TYPE` is the routine to call with a doubtful item. For a value
that is not an item, it stores `JSON$K_INVALID` in `type` and returns
`JSON$_INVITEM`.

### JSON$INTEGER

```text
status = JSON$INTEGER (item, value)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | An integer item. |
| `value` | longword, by reference | Receives the value. |

For an item of any other type, the status is `JSON$_WRONGTYPE`. A real
item is such an item: a number with a fraction or an exponent, or an
integer too large for a longword, is read with `JSON$REAL` or
`JSON$STRING`.

### JSON$REAL

```text
status = JSON$REAL (item, value)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | A real item or an integer item. |
| `value` | D_floating, by reference | Receives the value: `REAL*8` in FORTRAN, `FLOAT BINARY(53)` in PL/I, `.D_FLOATING` in MACRO-32. |

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The value is stored. A number that is too small for D_floating is stored as 0. |
| `JSON$_NUMRANGE` | The number is too large for D_floating, whose largest value is about 1.7E38. |
| `JSON$_WRONGTYPE` | The item is not a number. |

### JSON$BOOLEAN

```text
status = JSON$BOOLEAN (item, value)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | A boolean item. |
| `value` | longword, by reference | Receives 1 for `true` and 0 for `false`. |

A FORTRAN `LOGICAL` variable can receive the value directly, because
FORTRAN tests the low bit of a logical value. For an item of any other
type, the status is `JSON$_WRONGTYPE`.

### JSON$STRING

```text
status = JSON$STRING (item, string [, length])
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | A string item, or a number item. |
| `string` | string, by descriptor | Receives the characters. |
| `length` | longword, by reference | Optional. Receives the length of the whole string. |

For a string item, the characters are the bytes of the string. For an
integer item or a real item, they are the characters of the number as
the text had them. A program can therefore convert a number that fits
neither a longword nor a D_floating number by its own means.

The form of the result depends on the class of the descriptor:

- A fixed-length string is filled with blanks after the characters.
- A varying string has its length set.
- A dynamic string is allocated at the length of the result.

`length` is the length of the whole string, even when the result is
truncated. It tells a program how much of a blank-filled result is the
string, and how large a variable would hold the whole string.

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The whole string is stored. |
| `LIB$_STRTRU` | The string is truncated to the size of `string`. This is a success status. |
| `JSON$_WRONGTYPE` | The item is not a string or a number. |
| `LIB$_INVSTRDES` | The descriptor of `string` is not valid. |

### JSON$COUNT

```text
status = JSON$COUNT (item, count)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | An array item or an object item. |
| `count` | longword, by reference | Receives the number of elements of the array, or of members of the object. |

A key that is written twice in an object is counted twice. For an item
of any other type, the status is `JSON$_WRONGTYPE`.

### JSON$ELEMENT

```text
status = JSON$ELEMENT (item, index, element)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | An array item or an object item. |
| `index` | longword, by reference | The number of the element. The first is 1. |
| `element` | longword, by reference | Receives the item of the element. Receives 0 if the routine fails. |

For an array, `JSON$ELEMENT` returns the element at the index. For an
object, it returns the value of the member at the index, in the order in
which the members were written. `JSON$COUNT`, `JSON$KEY`, and
`JSON$ELEMENT` together visit every member of an object whose keys the
program does not know.

`item` and `element` can be the same variable.

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The item is stored. |
| `JSON$_BADINDEX` | The index is less than 1 or greater than the count. |
| `JSON$_WRONGTYPE` | The item is not an array or an object. |

### JSON$KEY

```text
status = JSON$KEY (item, index, key [, length])
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | An object item. |
| `index` | longword, by reference | The number of the member. The first is 1. |
| `key` | string, by descriptor | Receives the key of the member. |
| `length` | longword, by reference | Optional. Receives the length of the whole key. |

`JSON$KEY` stores the key in the same way that `JSON$STRING` stores a
string, and returns the same statuses, with `JSON$_BADINDEX` for an
index that is less than 1 or greater than the count.

### JSON$MEMBER

```text
status = JSON$MEMBER (item, key, element)
```

| Argument | Passed | Use |
|---|---|---|
| `item` | longword, by reference | An object item. |
| `key` | string, by descriptor | The key of the member. |
| `element` | longword, by reference | Receives the item of the value of the member. Receives 0 if the routine fails. |

`item` and `element` can be the same variable.

| Status | Meaning |
|---|---|
| `SS$_NORMAL` | The item is stored. |
| `JSON$_NOMEMBER` | The object has no member with the key. This status is a warning. |
| `JSON$_WRONGTYPE` | The item is not an object. |
| `LIB$_INVSTRDES` | The descriptor of `key` is not valid. |

## 5. Condition values

The library returns VMS condition values where VMS has one with the
right meaning: `SS$_NORMAL`, `LIB$_STRTRU`, `LIB$_INSVIRMEM`,
`LIB$_INVSTRDES`, `LIB$_WRONUMARG`, and the RMS conditions for a file.
The conditions of the JSON facility are the following:

| Condition | Value | Message |
|---|---|---|
| `JSON$_SYNTAX` | `0FF9800A` | `%JSON-E-SYNTAX, text is not valid JSON` |
| `JSON$_INVITEM` | `0FF98012` | `%JSON-E-INVITEM, invalid JSON item` |
| `JSON$_WRONGTYPE` | `0FF9801A` | `%JSON-E-WRONGTYPE, JSON item is not of the requested type` |
| `JSON$_BADINDEX` | `0FF98022` | `%JSON-E-BADINDEX, index is outside the array or object` |
| `JSON$_NOMEMBER` | `0FF98028` | `%JSON-W-NOMEMBER, object has no member with that key` |
| `JSON$_NUMRANGE` | `0FF98032` | `%JSON-E-NUMRANGE, number is outside the range of the requested type` |

The definition module `$JSONDEF` defines these names and the `JSON$K_`
type codes in each language. The number of the facility,
`JSON$_FACILITY`, is 4089.

### The messages

The messages are part of the library. The source file `JSONMSG.MSG`
defines them, the Message utility compiles the file, and the object
module is linked into `JSONRTL.EXE`. A program that is linked with the
library therefore has the messages while it runs. `$GETMSG` and
`$PUTMSG` find the text, and so do `LIB$SIGNAL` and `LIB$STOP`. A
program that exits with one of these statuses displays its message. The
[MESSAGE](USERS-GUIDE.md#message) section of the user's guide describes
the Message utility, for a library of your own:

```text
$ RUN JSONDEMO
SAMPLE.JSON is not JSON at line 2, column 19
%JSON-E-SYNTAX, text is not valid JSON
```

A program displays the message of a status that it holds with
`$PUTMSG`. The argument is a message vector: a longword that contains
1, the number of longwords that follow, and then the status. The sample
programs end with this step in each language.

When the program ends, its messages go with its image, as on VMS. DCL
then has only the number of a JSON status that is left in `$STATUS`:

```text
$ WRITE SYS$OUTPUT F$MESSAGE(%X0FF9800A)
%NONAME-E-NOMSG, Message number 0FF9800A
```

The file `SYS$MESSAGE:JSONMSG.EXE` contains the same messages as a
message file. SET MESSAGE gives the file to your process, and DCL then
finds the text when no program is running:

```text
$ SET MESSAGE SYS$MESSAGE:JSONMSG
$ WRITE SYS$OUTPUT F$MESSAGE(%X0FF9800A)
%JSON-E-SYNTAX, text is not valid JSON
```

A process has one such file at a time. `SET MESSAGE/DELETE` removes
it.

## 6. Calling the library from FORTRAN

`INCLUDE '($JSONDEF)'` declares everything that a program needs: the
type codes, the conditions, and each routine as an `INTEGER*4` function.
The module works in fixed-form and free-form source, and under
`IMPLICIT NONE`.

| Argument | FORTRAN |
|---|---|
| An item, an index, a count, a length, a type, an integer value | An `INTEGER` variable or expression |
| A boolean value | A `LOGICAL` or an `INTEGER` variable |
| A real value | A `REAL*8` (`DOUBLE PRECISION`) variable |
| A text, a key, a file specification | A `CHARACTER` constant, variable, or expression |
| A string result | A `CHARACTER` variable or substring |
| An omitted optional argument | A shorter argument list |

### Strings in FORTRAN

A `CHARACTER` variable has a fixed length, which has two consequences.

A string result is filled with blanks. The optional `length` argument
of `JSON$STRING` and `JSON$KEY` receives the true length of the string.
If the string is longer than the variable, the result is truncated, the
status is `LIB$_STRTRU`, and `length` is still the length of the whole
string.

A key in a variable has blanks after it, and the blanks are part of the
key. Pass a constant, or the part of the variable that holds the key:
`KEY(:N)` or `TRIM(KEY)`.

<!-- example STRINGS.F90 -->
```fortran
program strings
  implicit none
  include '($JSONDEF)'
  include '($LIBDEF)'
  integer :: sts, doc, item, length
  character(len=8) :: short
  character(len=40) :: long
  character(len=10) :: key

  sts = json$parse('{"title": "VAX/VMS Internals and Data Structures"}', doc)
  sts = json$member(doc, 'title', item)

  ! A result that fits. The rest of the variable is blank, and LENGTH
  ! is the length of the string.
  sts = json$string(item, long, length)
  print '(1x,3a,i0)', '"', long(:length), '" has length ', length

  ! A result that does not fit. The status is LIB$_STRTRU, which is a
  ! success status, and LENGTH is the length of the whole string.
  sts = json$string(item, short, length)
  if (sts == lib$_strtru) then
    print '(1x,3a,i0)', '"', short, '" is truncated from ', length
  end if

  ! A key in a variable has blanks after it, which are part of the key.
  key = 'title'
  sts = json$member(doc, key, item)
  if (sts == json$_nomember) print '(1x,3a)', 'no member "', key, '"'
  sts = json$member(doc, trim(key), item)
  if (iand(sts, 1) == 1) print '(1x,3a)', 'a member "', trim(key), '"'

  sts = json$free(doc)
end program strings
```

<!-- output STRINGS -->
```text
"VAX/VMS Internals and Data Structures" has length 37
"VAX/VMS " is truncated from 37
no member "title     "
a member "title"
```

### Syntax errors

The optional third argument of `JSON$PARSE` receives the position of the
character at which the text stops being JSON:

<!-- example ERRORS.F90 -->
```fortran
program errors
  implicit none
  include '($JSONDEF)'
  integer :: sts, doc, position
  character(len=20) :: text

  text = '[1, 2,, 3]'
  sts = json$parse(text, doc, position)
  if (sts == json$_syntax) then
    print '(1x,a)', trim(text)
    print '(1x,2a)', repeat(' ', position - 1), '^'
    print '(1x,a,i0)', 'not JSON at character ', position
  end if
end program errors
```

<!-- output ERRORS -->
```text
[1, 2,, 3]
      ^
not JSON at character 7
```

### A document of unknown structure

The following program prints every value of a JSON file. It does not
know the structure of the file: it asks for the type of each item, and
for an array or an object it visits each element in turn. `SHOW` calls
itself for the values inside a value.

The program reads this file, `CONFIG.JSON`:

<!-- file CONFIG.JSON -->
```json
{
  "node": "VAX1",
  "port": 8080,
  "timeout": 2.5,
  "debug": false,
  "owner": null,
  "queues": ["SYS$BATCH", "SYS$PRINT"]
}
```

<!-- example WALK.F90 -->
```fortran
program walk
  implicit none
  include '($JSONDEF)'
  integer :: sts, doc, lineno, column

  ! The default file type is .JSON.
  sts = json$parse_file('CONFIG', doc, lineno, column)
  if (sts == json$_syntax) then
    print '(1x,a,i0,a,i0)', 'not JSON at line ', lineno, ', column ', column
  end if
  if (iand(sts, 1) == 0) call sys$exit(%val(sts))

  call show(doc, '', 0)
  sts = json$free(doc)

contains

  ! SHOW prints one value, indented by its depth, and then the values
  ! inside it. LABEL is the key or the index of the value.
  recursive subroutine show(item, label, depth)
    integer, intent(in) :: item, depth
    character(len=*), intent(in) :: label
    integer :: sts, kind, n, i, child, length
    logical :: flag
    character(len=32) :: text
    character(len=60) :: line
    character(len=40) :: indent

    indent = ' '
    n = 0
    sts = json$type(item, kind)
    select case (kind)
    case (json$k_object)
      sts = json$count(item, n)
      write (line, '(a,i0,a)') 'object, ', n, ' members'
    case (json$k_array)
      sts = json$count(item, n)
      write (line, '(a,i0,a)') 'array, ', n, ' elements'
    case (json$k_string)
      sts = json$string(item, text, length)
      line = 'string "' // text(:min(length, len(text))) // '"'
    case (json$k_integer)
      ! JSON$STRING returns a number as it was written.
      sts = json$string(item, text, length)
      line = 'integer ' // text(:min(length, len(text)))
    case (json$k_real)
      sts = json$string(item, text, length)
      line = 'real ' // text(:min(length, len(text)))
    case (json$k_boolean)
      sts = json$boolean(item, flag)
      line = 'boolean false'
      if (flag) line = 'boolean true'
    case default
      line = 'null'
    end select
    print '(1x,3a)', indent(:2*depth), label, trim(line)

    ! JSON$ELEMENT returns the elements of an array, and the values of
    ! the members of an object. JSON$KEY returns the key of a member.
    do i = 1, n
      sts = json$element(item, i, child)
      if (kind == json$k_object) then
        sts = json$key(item, i, text, length)
        length = min(length, len(text))
      else
        write (text, '(i0)') i
        length = len_trim(text)
      end if
      call show(child, text(:length) // ': ', depth + 1)
    end do
  end subroutine show

end program walk
```

<!-- output WALK -->
```text
object, 6 members
  node: string "VAX1"
  port: integer 8080
  timeout: real 2.5
  debug: boolean false
  owner: null
  queues: array, 2 elements
    1: string "SYS$BATCH"
    2: string "SYS$PRINT"
```

## 7. Calling the library from PL/I

`%INCLUDE $JSONDEF;` defines the type codes and the conditions. Each
routine has a module of its own that declares it: `%INCLUDE JSON$PARSE;`,
`%INCLUDE JSON$MEMBER;`, and so on. The modules are in the PL/I
definition library, `SYS$LIBRARY:PLIGSYSDEF.TLB`, which the compiler
searches without being told to.

| Argument | PL/I |
|---|---|
| An item, an index, a count, a length, a type, an integer value, a boolean value | `FIXED BINARY(31)` |
| A real value | `FLOAT BINARY(53)` |
| A text, a key, a file specification | A character constant, a fixed-length `CHARACTER` variable, or an expression |
| A string result | A `CHARACTER(n) VARYING` variable |
| An omitted optional argument | A shorter argument list |

The first program of this guide in PL/I:

<!-- example FIRSTP.PLI -->
```pli
FIRST: PROCEDURE OPTIONS(MAIN);
%INCLUDE $JSONDEF;
%INCLUDE JSON$PARSE;
%INCLUDE JSON$MEMBER;
%INCLUDE JSON$STRING;
%INCLUDE JSON$INTEGER;
%INCLUDE JSON$FREE;
%INCLUDE LIB$STOP;
DECLARE (STS, DOC, ITEM, PORT) FIXED BINARY(31);
DECLARE HOST CHARACTER(20) VARYING;

STS = JSON$PARSE('{"host": "vax1", "port": 8080}', DOC);
IF MOD(STS, 2) = 0 THEN CALL LIB$STOP(STS);

STS = JSON$MEMBER(DOC, 'host', ITEM);
STS = JSON$STRING(ITEM, HOST);
STS = JSON$MEMBER(DOC, 'port', ITEM);
STS = JSON$INTEGER(ITEM, PORT);
PUT SKIP EDIT(HOST, ' port ', PORT) (A, A, F(4));

STS = JSON$FREE(DOC);
END FIRST;
```

<!-- output FIRSTP -->
```text
vax1 port 8080
```

### Strings in PL/I

A string result is declared `CHARACTER(*) VARYING` in the modules of
`JSON$STRING` and `JSON$KEY`. Pass a `VARYING` variable, and the routine
sets its length. If the string is longer than the maximum length of the
variable, the result is truncated and the status is `LIB$_STRTRU`. The
optional `length` argument receives the length of the whole string.

A string that a routine reads (a text, a key, a file specification) is
declared `CHARACTER(*)`. A constant or a fixed-length variable is passed
as it is. To pass a `VARYING` variable, enclose it in parentheses, which
makes it an expression: `JSON$MEMBER(DOC, (KEY), ITEM)`. Without the
parentheses, the compiler issues the warning `%PLIG-W-DUMMYARG`. The
trailing blanks of a fixed-length variable are part of a key, as they
are in FORTRAN.

### A document of unknown structure in PL/I

This program is the PL/I form of the FORTRAN program in
[section 6](#a-document-of-unknown-structure). It reads the same file
and prints the same lines.

<!-- example WALKP.PLI -->
```pli
WALK: PROCEDURE OPTIONS(MAIN);
%INCLUDE $JSONDEF;
%INCLUDE JSON$PARSE_FILE;
%INCLUDE JSON$FREE;
%INCLUDE JSON$TYPE;
%INCLUDE JSON$COUNT;
%INCLUDE JSON$STRING;
%INCLUDE JSON$BOOLEAN;
%INCLUDE JSON$ELEMENT;
%INCLUDE JSON$KEY;
%INCLUDE SYS$EXIT;
DECLARE (STS, DOC, LINENO, COLUMN) FIXED BINARY(31);

/* The default file type is .JSON. */
STS = JSON$PARSE_FILE('CONFIG', DOC, LINENO, COLUMN);
IF STS = JSON$_SYNTAX THEN
    PUT SKIP EDIT('not JSON at line ', TRIM(CHARACTER(LINENO)),
                  ', column ', TRIM(CHARACTER(COLUMN))) (A);
IF MOD(STS, 2) = 0 THEN STS = SYS$EXIT(STS);

CALL SHOW(DOC, '', 0);
STS = JSON$FREE(DOC);

/* SHOW prints one value, indented by its depth, and then the values
   inside it. LABEL is the key or the index of the value. */
SHOW: PROCEDURE(ITEM, LABEL, DEPTH) RECURSIVE;
    DECLARE (ITEM, DEPTH) FIXED BINARY(31);
    DECLARE LABEL CHARACTER(*);
    DECLARE (STS, KIND, N, I, CHILD, FLAG) FIXED BINARY(31);
    DECLARE TEXT CHARACTER(32) VARYING;
    DECLARE LINE CHARACTER(60) VARYING;

    N = 0;
    STS = JSON$TYPE(ITEM, KIND);
    SELECT (KIND);
        WHEN (JSON$K_OBJECT) DO;
            STS = JSON$COUNT(ITEM, N);
            LINE = 'object, ' || TRIM(CHARACTER(N)) || ' members';
        END;
        WHEN (JSON$K_ARRAY) DO;
            STS = JSON$COUNT(ITEM, N);
            LINE = 'array, ' || TRIM(CHARACTER(N)) || ' elements';
        END;
        WHEN (JSON$K_STRING) DO;
            STS = JSON$STRING(ITEM, TEXT);
            LINE = 'string "' || TEXT || '"';
        END;
        WHEN (JSON$K_INTEGER) DO;
            /* JSON$STRING returns a number as it was written. */
            STS = JSON$STRING(ITEM, TEXT);
            LINE = 'integer ' || TEXT;
        END;
        WHEN (JSON$K_REAL) DO;
            STS = JSON$STRING(ITEM, TEXT);
            LINE = 'real ' || TEXT;
        END;
        WHEN (JSON$K_BOOLEAN) DO;
            STS = JSON$BOOLEAN(ITEM, FLAG);
            IF FLAG = 1 THEN LINE = 'boolean true';
            ELSE LINE = 'boolean false';
        END;
        OTHERWISE LINE = 'null';
    END;
    PUT SKIP EDIT(COPY(' ', 2*DEPTH), LABEL, LINE) (A);

    /* JSON$ELEMENT returns the elements of an array, and the values of
       the members of an object. JSON$KEY returns the key of a member. */
    DO I = 1 TO N;
        STS = JSON$ELEMENT(ITEM, I, CHILD);
        IF KIND = JSON$K_OBJECT THEN
            STS = JSON$KEY(ITEM, I, TEXT);
        ELSE
            TEXT = TRIM(CHARACTER(I));
        CALL SHOW(CHILD, TEXT || ': ', DEPTH + 1);
    END;
END SHOW;

END WALK;
```

<!-- output WALKP -->
```text
object, 6 members
  node: string "VAX1"
  port: integer 8080
  timeout: real 2.5
  debug: boolean false
  owner: null
  queues: array, 2 elements
    1: string "SYS$BATCH"
    2: string "SYS$PRINT"
```

Two points of PL/I that the programs use:

- A system service such as `SYS$EXIT` is declared as a function, so a
  program assigns its value: `STS = SYS$EXIT(STS);`. `CALL SYS$EXIT` is
  an error.
- `TRIM(CHARACTER(N))` is an integer as its digits, with no blanks
  before them.

## 8. Calling the library from MACRO-32

The macro `$JSONDEF`, in the system macro library, defines the type
codes and the conditions. Call the routines with `CALLS` or `CALLG`. The
status is in R0.

| Argument | MACRO-32 |
|---|---|
| An item, an index, a count, a length, a type, an integer value, a boolean value | The address of a longword: `PUSHAL` |
| A real value | The address of a D_floating quadword: `PUSHAQ` |
| A text, a key, a file specification | The address of a descriptor of any class: `PUSHAQ` |
| A string result | The address of a descriptor of class S, VS, or D: `PUSHAQ` |
| An omitted optional argument | A shorter argument list, or `PUSHL #0` in its place |

The first program of this guide in MACRO-32. The string result is a
dynamic string, which the library allocates at the length of the result
and which the program releases with `STR$FREE1_DX`:

<!-- example FIRSTM.MAR -->
```macro
	.TITLE	FIRSTM - a JSON text parsed from MACRO-32
	$JSONDEF			; JSON$K_... and JSON$_...
	$DSCDEF				; DSC$K_...

	.MACRO	CHECK ?OK		; return a failing status
	BLBS	R0,OK
	RET
OK:
	.ENDM	CHECK

	.PSECT	DATA,NOEXE,WRT,LONG
DOC:	.LONG	0			; the item of the document
ITEM:	.LONG	0			; the item of a member
PORT:	.LONG	0
HOST:	.WORD	0			; a dynamic string
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_D
	.LONG	0
LINE:	.BLKB	80
D_LINE:	.WORD	80
	.BYTE	DSC$K_DTYPE_T,DSC$K_CLASS_S
	.ADDRESS LINE

	.PSECT	TEXT,NOEXE,NOWRT,LONG
TEXT:	.ASCID	/{"host": "vax1", "port": 8080}/
K_HOST:	.ASCID	/host/
K_PORT:	.ASCID	/port/
CTR:	.ASCID	/!AS port !UL/

	.PSECT	CODE,EXE,NOWRT,LONG
	.ENTRY	FIRSTM,^M<>
	PUSHAL	DOC			; the item, by reference
	PUSHAQ	TEXT			; the text, by descriptor
	CALLS	#2,G^JSON$PARSE
	CHECK

	PUSHAL	ITEM
	PUSHAQ	K_HOST
	PUSHAL	DOC
	CALLS	#3,G^JSON$MEMBER
	CHECK
	PUSHAQ	HOST
	PUSHAL	ITEM
	CALLS	#2,G^JSON$STRING	; the optional length is omitted
	CHECK

	PUSHAL	ITEM
	PUSHAQ	K_PORT
	PUSHAL	DOC
	CALLS	#3,G^JSON$MEMBER
	CHECK
	PUSHAL	PORT
	PUSHAL	ITEM
	CALLS	#2,G^JSON$INTEGER
	CHECK

	$FAO_S	CTRSTR=CTR,OUTLEN=D_LINE,OUTBUF=D_LINE,P1=#HOST,P2=PORT
	PUSHAQ	D_LINE
	CALLS	#1,G^LIB$PUT_OUTPUT

	PUSHAQ	HOST
	CALLS	#1,G^STR$FREE1_DX	; release the dynamic string
	PUSHAL	DOC
	CALLS	#1,G^JSON$FREE		; release the document
	RET				; R0 is the status of the program
	.END	FIRSTM
```

<!-- output FIRSTM -->
```text
vax1 port 8080
```

`JSONDEMO.MAR`, in the examples directory, is a longer MACRO-32 program
that uses every routine ([section 11](#11-the-sample-programs)).

## 9. JSON files

`JSON$PARSE_FILE` opens a file, reads all of its text, closes it, and
parses the text. A string descriptor limits the text of `JSON$PARSE` to
65,535 bytes. A file has no such limit.

### The file specification

The file specification is any that RMS accepts, including a logical
name. The default file type is `.JSON`, so `'CONFIG'` reads
`CONFIG.JSON` in the default directory. Trailing blanks are ignored, so
a FORTRAN program can pass a blank-filled `CHARACTER` variable.

The file is opened for reading, and other programs can read it at the
same time.

### Record formats

The routine reads a file in one of two ways, according to its record
format:

- A file of **stream-LF records**, a file with an **undefined record
  format**, and a file of **fixed-length 512-byte records** are read as
  a stream of bytes. The bytes of the file are the text, and a line can
  be of any length. A JSON file from another system is usually of this
  kind, and is often one very long line.
- A file of any **other record format** (variable-length records, which
  the editors write, and the other stream formats) is read one record at
  a time. Each record is a line of the text, and a record can hold up to
  32,767 bytes.
- A **terminal** or a **mailbox** is also read one record at a time.
  Each line typed, or each message, is a line of the text.

In both cases, a byte order mark (the 3 bytes of U+FEFF in UTF-8) at
the start of the file is skipped. The NUL bytes that fill the last block
of a file read as a stream are ignored.

### Line and column

When the status is `JSON$_SYNTAX`, the optional `line` and `column`
arguments locate the character at which the text stops being JSON. The
first line is 1, and the first character of a line is column 1. A
column counts bytes, so a tab is one column, and a character that
occupies several bytes in UTF-8 is several columns.

### Files of the host

A program reads the files of a volume, not the files of the host
computer. To parse a JSON file that is on the host, copy it to a volume
first. COPY creates a stream-LF file, which `JSON$PARSE_FILE` reads
regardless of the length of its lines:

```text
$ COPY "~/config.json" CONFIG.JSON
$ RUN WALK
```

### Text from a command procedure, a terminal, or a mailbox

`SYS$INPUT` is a file specification like any other. In a command
procedure, the lines after the RUN command are the text:

```text
$ RUN READER
{"node": "VAX1",
 "port": 8080}
$ EXIT
```

When the file specification names a terminal, type the text and end it
with Ctrl/Z. In this example, the program opens `CONFIG`, and the
logical name `CONFIG` points to the terminal:

```text
$ DEFINE/USER_MODE CONFIG TT:
$ RUN WALK
```

When the file specification names a mailbox, each message is a line of
the text, and the end-of-file message that the writer sends ends it.

## 10. Memory and limits

- **Memory.** Each document has a memory zone of its own, which the
  parse creates and `JSON$FREE` deletes. A small document uses a page
  or two. A document uses more memory than its text: each value has a
  block of 32 bytes in addition to its characters. While
  `JSON$PARSE_FILE` runs, the text of the file is also in memory. When
  memory is exhausted, the parse returns `LIB$_INSVIRMEM` and releases
  everything that it allocated.
- **A failed parse** leaves nothing allocated and sets the item to 0.
- **The length of a text.** `JSON$PARSE` accepts up to 65,535 bytes,
  which is the limit of a string descriptor. `JSON$PARSE_FILE` is
  limited only by memory.
- **Nesting.** The parser does not use the stack for nested arrays and
  objects, so a deeply nested text cannot overflow the stack.
- **Integers.** An integer item is between -2,147,483,648 and
  2,147,483,647. A larger whole number is a real item.
- **Real numbers.** `JSON$REAL` returns a D_floating number, which has
  about 16 decimal digits of precision and a largest value of about
  1.7E38. `JSON$STRING` returns the characters of any number.
- **Characters.** The library works in bytes. A string that contains
  characters outside ASCII holds their UTF-8 bytes, and the lengths that
  the routines return are counts of bytes.
- **Reentrancy.** The library has no data of its own, so an AST routine
  and the main program can each parse and read documents. Do not release
  a document while another part of the program is reading it.

## 11. The sample programs

The directory `SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]` contains one sample
program in three languages, with the file that it reads:

| File | Contents |
|---|---|
| `SAMPLE.JSON` | A JSON file: a list of computer systems |
| `JSONDEMO.MAR` | The sample program in MACRO-32 |
| `JSONDEMO.F90` | The same program in Fortran |
| `JSONDEMO.PLI` | The same program in PL/I |
| `JSONDEMO.COM` | A procedure that builds and runs the three programs |
| `README.TXT` | A summary of the routines and of the directory |

Each program reads `SAMPLE.JSON` with `JSON$PARSE_FILE`, prints a report
of it, and uses every routine of the library. The comments at the top of
each program describe how to call the library from that language. The
last step of each program displays the message of a JSON condition with
`$PUTMSG`. The three programs print the same lines:

<!-- report -->
```text
Site: Computer Center, updated 1985-06-01
3 systems

VAX-11/780    1977  1.0 MIPS  in the cluster  disks: RP06 RM03
VAX 8600      1984  4.2 MIPS  in the cluster  disks: RA81 RA81 RA60
MicroVAX II   1985  0.9 MIPS  standalone      disks: RD53
              note: office system

Total: 6.1 MIPS

The members of the first system:
  name     string
  year     integer
  mips     real
  cluster  boolean
  disks    array

A text in the program: [10, 20, 12] adds up to 42

A status and its message:
%JSON-E-WRONGTYPE, JSON item is not of the requested type
```

To build and run all three in your default directory, run the
procedure. A parameter of `MACRO`, `FORTRAN`, or `PLI` selects one
language:

```text
$ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO
$ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO PLI
```

To work with one of the programs, copy it and the file to a directory of
your own:

```text
$ COPY SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]JSONDEMO.F90,SAMPLE.JSON []
$ FORTRAN JSONDEMO
$ LINK JSONDEMO
$ RUN JSONDEMO
```

## 12. The sources of the library

The same directory contains the MACRO-32 sources of the library. They
are commented for a reader who is learning MACRO-32 and how a shareable
image is written.

| File | Contents |
|---|---|
| `JSONMAC.MAR` | The macros and definitions of the library: the layout of an item, the type codes, and the conditions |
| `JSON_VECTOR.MAR` | The transfer vector, which has one entry for each routine at an offset that never changes |
| `JSON_PARSE.MAR` | `JSON$PARSE` and `JSON$FREE`: the parser and the memory of a document |
| `JSON_TEXT.MAR` | The strings and numbers of the parser |
| `JSON_QUERY.MAR` | The routines that read an item |
| `JSON_FILE.MAR` | `JSON$PARSE_FILE` |
| `JSONMSG.MSG` | The messages: the name, severity, and text of each JSON condition, in the language of the Message utility |
| `JSONRTL.OPT` | The LINK options for `JSONRTL.EXE` |
| `BUILDJSONRTL.COM` | The procedure that builds the library |

`BUILDJSONRTL.COM` builds `JSONRTL.EXE` and the message file
`JSONMSG.EXE` in the directory that the procedure is in. With the
parameter `INSTALL`, it also copies the library to `SYS$SHARE`, where
RUN and LINK find it, and the message file to `SYS$MESSAGE`:

```text
$ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL
JSONRTL.EXE built
$ @SYS$SYSROOT:[SYSHLP.EXAMPLES.JSON]BUILDJSONRTL INSTALL
JSONRTL.EXE built
```

To change the library, copy the files of the directory to a directory
of your own, change them there, and run the copy of the procedure. When
you add a routine, add its entry at the end of the transfer vector and
add 1 to the minor number of `GSMATCH` in `JSONRTL.OPT`. Programs that
were linked with the earlier library then run with the new one.

When you add a condition, add its message at the end of `JSONMSG.MSG`,
so that the values of the other conditions stay as they are. The
Message utility defines the symbol `JSON$_` and the message's name with
the condition's value. Add the same name and value to `$JSONDEF` in
`JSONMAC.MAR`, which the modules of the library take their definitions
from.

When `SYS$SHARE` has no `JSONRTL.EXE`, RUN and LINK use the copy that is
built into govax. To return to that copy after you install a library of
your own, delete the versions that you installed.
