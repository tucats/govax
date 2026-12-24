package opt

import "github.com/tucats/govax/internal/pli/codegen"

// Every compilation these tests run checks the code generator's count of
// the registers each operand holds against what it does (codegen's fit.go).
func init() { codegen.VerifyRegisters = true }
