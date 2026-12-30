# The JSON corpus of Phase 213

These files are the hand-written cases of
`docs/planning/PHASE-213 - JSON library.md`: texts that JSONRTL, the JSON
library (`internal/jsonrtl`), must accept, and texts that it must refuse.
JSONRTL is govax's own library, so there is no VMS output to hold it to.
The cases were written from RFC 8259, section by section.

| File | What it holds |
| ---- | ------------- |
| `valid.txt` | Texts that are JSON, one a line, each a Go quoted string |
| `invalid.txt` | Texts that are not JSON, each after the position at which `JSON$PARSE` must report the error |

`internal/jsonrtl`'s `TestCorpus` runs them. It assembles the texts into a
MACRO module, links the module with `internal/jsonrtl/testdata/jsondump.mar`,
and runs the program on govax. The program parses each text and prints
the document through every query routine.

**What holds the expected output.**

- A valid text's expected lines come from a model in the test
  (`dump_test.go`), which reads the text with Go's `encoding/json`. The
  model shares no code with the library. `TestModel` checks the model
  against lines worked by hand.
- An invalid text's expected position is the one in `invalid.txt`,
  worked by hand. The test also checks that the model gives the same
  position, so each position has two independent sources.
- A text with a byte of 128 or more that is not UTF-8 has no model: Go
  replaces such a byte and JSONRTL copies it. `TestRawBytes` has those
  cases, with lines worked by hand.

Nothing here was copied from a run of the library.
