package console

import "github.com/tucats/govax/internal/pli/codegen"

// Every PL/I compilation these tests run checks the code generator's count
// of the registers each operand holds against what it does (codegen's
// fit.go): the corpora and the random programs are where a miscount would
// show.
func init() { codegen.VerifyRegisters = true }
