package codegen

// Every compilation these tests run checks the code generator's count of
// the registers each operand holds against what it does (fit.go).
func init() { VerifyRegisters = true }
