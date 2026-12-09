package librtl

import (
	"encoding/binary"
	"errors"
	"strings"

	"github.com/tucats/govax/internal/corevms"
	"github.com/tucats/govax/internal/cpu"
	"github.com/tucats/govax/internal/disasm"
	"github.com/tucats/govax/internal/registers"
	"github.com/tucats/govax/internal/vm"
	"github.com/tucats/govax/internal/vmsdef"
)

// LIB$DECODE_FAULT (LIBRTL2):
//
//	LIB$DECODE_FAULT signal-args ,mechanism-args ,user-procedure
//	                 [,user-arg] [,instruction-definitions]
//
// A tool for a condition handler that wants to finish, or redo, the
// instruction that faulted. Called from the handler, it decodes the
// instruction, works out where each operand is, and calls the program's
// action routine (user-procedure) with all of it; when the routine returns,
// it puts back the registers and PSL the routine left and continues the
// program. It doesn't return to the handler that called it (the VSI
// manual; docs/planning/PHASE-158, S.6, V.25 to V.28, D.15; testdata/lib158's
// LIB158E).
//
// It takes the faults ACCVIO, BREAK (a BPT), FLTDIV_F, FLTOVF_F, FLTUND_F,
// OPCCUS, OPCDEC, ROPRAND, and TBIT (a trace fault), from an instruction it
// can decode. Anything else (a trap, a condition LIB$SIGNAL signaled, a
// reserved opcode) is SS$_RESIGNAL, returned.
//
// The action routine comes by descriptor: one of type DSC$K_DTYPE_BPV
// points to a bound procedure value (the routine's address and an
// environment, which R1 holds when the routine starts), any other to the
// routine's entry mask. It is called with thirteen arguments:
//
//	opcode         the opcode, by reference (two bytes: the escape first)
//	instr-PC       the instruction's address, by reference
//	PSL            the PSL at the fault, by reference; TP set if T is
//	registers      R0 to R15 after the operands' specifiers (R15 the
//	               address past the instruction, or for CASEx past its
//	               three operands, at the displacement table)
//	operand-count  by reference
//	operand-types  a longword each: the data type times 8 plus the access
//	               (1 read, 2 modify, 3 write, 4 address, 5 field, 6 branch)
//	read locations a longword each: a memory operand's address; a register,
//	               literal, or immediate operand's value copied elsewhere;
//	               a branch's destination; 0 for a write operand
//	write locations a longword each: a memory operand's address, a register
//	               operand's longword in registers; 0 for a read operand
//	signal-arguments a copy of the signal array
//	signal-procedure a routine to signal a condition in the fault's place
//	context        to pass the signal procedure
//	user-arg       by value, 0 if not given
//	original-registers R0 to R15 at the fault, before the specifiers (R15
//	               the instruction's address)
//
// What the routine returns says what happens next:
//
//   - SS$_CONTINUE (any success): the program goes on at registers' R15,
//     with registers' R0 to R11 and the PSL's condition codes, trap
//     enables, T, and TP. What the routine stored through the write
//     locations stays.
//   - LIB$_RESTART: the instruction runs again, with original-registers'
//     R0 to R11 and the PSL.
//   - SS$_RESIGNAL (any failure): the search goes on to the handler after
//     the one that called DECODE_FAULT, as though it had resignaled, with
//     registers' R0 and R1, original-registers' others, and the PSL.
//
// Before calling the routine it checks, unless the fault was ACCVIO, that
// every memory operand can be read or written as the instruction would,
// and signals SS$_ACCVIO in the fault's place if not; and unless it was
// ROPRAND, that no floating operand it reads is a reserved operand, and
// signals SS$_ROPRAND if one is. With the PSL's FPD bit set it decodes no
// operands, as the manual says.
//
// instruction-definitions, if given, are the program's own definitions of
// opcodes, searched before the standard ones: for each, the opcode (one
// byte, or two after ^XFD, ^XFE, or ^XFF), up to 16 operand bytes (the
// operand-types codes), and a zero byte; two ^XFF bytes end the list. A
// definition with an access or data type code no operand has, or more than
// 16 operands, is LIB$_INVARG, returned: VMS 7.1 crashed (D20), and the
// manual has it signaled, after the frames are unwound. XFC (^XFC) is
// defined with no operands, as the manual says.
//
// The signal procedure, called (fault-flag, context, signal-arguments)
// with fault-flag and signal-arguments by reference (the arguments a count,
// a condition, and its arguments), signals that condition from the frame
// the fault happened in: with fault-flag's low bit set as a fault, at the
// instruction, with original-registers; clear as a trap, at registers'
// R15, with registers. The PSL is the routine's. It doesn't return.
// govax's takes context by value, as the action routine got it and as
// VMS 7.1 took it (D22, D23), or by reference, as the VSI manual says;
// anything else is LIB$_INVARG, returned (VMS 7.1 crashed, D24).
//
// Unconfirmed: that a resignal's PC is the instruction's (the manual lists
// PC among what the routine may change, without saying from which array),
// that a status other than these three acts as a handler's would (success
// continues, failure resignals), that AP, FP, and SP in registers are
// ignored, and that an immediate operand's read location is a copy, as a
// literal's is, rather than its place in the instruction stream.

// Shim codes. The signal procedure has no place in LIBRTL2's transfer
// vector: the action routine gets its address, a stub in DECODE_FAULT's
// frame.
const dcfSignalCode = 910

// The operand definition codes' fields (LIB$V_DCFACC, LIB$V_DCFTYP).
const (
	dcfAccessMask = 7
	dcfTypeShift  = 3
	dcfMaxOps     = 16
)

// dcfAccess maps an operand-types access code to the instruction table's,
// and back.
var dcfAccess = map[uint32]cpu.AccessKind{
	1: cpu.AccessRead,
	2: cpu.AccessModify,
	3: cpu.AccessWrite,
	4: cpu.AccessAddress,
	5: cpu.AccessVarField,
	6: cpu.AccessBranch,
}

func dcfAccessCode(a cpu.AccessKind) uint32 {
	for code, kind := range dcfAccess {
		if kind == a {
			return code
		}
	}

	return 1 // an implied immediate is read
}

// decodeFaults are the conditions DECODE_FAULT takes.
var decodeFaults = map[uint32]bool{}

func init() {
	for _, name := range []string{
		"SS$_ACCVIO", "SS$_BREAK", "SS$_FLTDIV_F", "SS$_FLTOVF_F", "SS$_FLTUND_F",
		"SS$_OPCCUS", "SS$_OPCDEC", "SS$_ROPRAND", "SS$_TBIT",
	} {
		decodeFaults[vmsdef.Symbols[name]&condIDMask] = true
	}
}

// dtypeBPV is DSC$K_DTYPE_BPV, a bound procedure value's descriptor type.
const dtypeBPV = 32

var (
	libRestart = vmsdef.Symbols["LIB$_RESTART"]
)

// PSL bits DECODE_FAULT looks at.
const (
	pslT   = 1 << 4
	pslFPD = 1 << 27
	pslTP  = 1 << 30
)

// The block DECODE_FAULT lays out below SP for the action routine: the
// arguments it passes by reference, the copies of register and literal
// operands, the signal procedure's stub, and the context, then the copy
// of the signal array.
const (
	dcfOpcode   = 0
	dcfPC       = 4
	dcfPSL      = 8
	dcfCount    = 12
	dcfRegs     = 16
	dcfOrigRegs = dcfRegs + 64
	dcfTypes    = dcfOrigRegs + 64
	dcfReads    = dcfTypes + 4*dcfMaxOps
	dcfWrites   = dcfReads + 4*dcfMaxOps
	dcfCopies   = dcfWrites + 4*dcfMaxOps
	dcfStub     = dcfCopies + 16*dcfMaxOps
	dcfContext  = dcfStub + 16
	dcfSigCopy  = dcfContext + 8
)

// dcfCall is one DECODE_FAULT call whose action routine is running, as its
// signal procedure finds it by context.
type dcfCall struct {
	fault *corevms.FaultContext
	base  uint32
}

// dcfCallsKey is the image data key of the running calls, by context.
type dcfCallsKey struct{}

func dcfCalls(env *corevms.Environment) map[uint32]*dcfCall {
	return env.ImageData(dcfCallsKey{}, func() any { return map[uint32]*dcfCall{} }).(map[uint32]*dcfCall)
}

// dcfOperand is one decoded operand, as the action routine sees it: its
// type code and its read and write locations. A location in the registers
// array is marked by readsReg or writesReg (its register reg), since the
// array's address isn't known until storeDCFBlock lays it out; one in a
// copy by copied, the value copied.
type dcfOperand struct {
	code                uint32
	read, write         uint32
	readsReg, writesReg bool
	reg                 int
	copied              []byte
}

func libDecodeFault(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) < 3 {
		return libWroNumArg, nil
	}

	mem, c := env.Memory(), env.CPU()

	count, err1 := mem.LoadLongword(c, argv[0])
	cond, err2 := mem.LoadLongword(c, argv[0]+4)

	if err := errors.Join(err1, err2); err != nil {
		return memoryFault(env, err)
	}

	if !decodeFaults[cond&condIDMask] || count < 3 {
		return ssResignal, nil
	}

	f, ok := env.FaultContext(argv[0])
	if !ok {
		return ssResignal, nil
	}

	var defs map[uint16][]disasm.OperandSpec

	if len(argv) > 4 && argv[4] != 0 {
		var status uint32

		if defs, status = readDefinitions(env, argv[4]); status != 0 {
			return status, nil
		}
	}

	orig, err1 := f.Registers()
	psl, err2 := f.PSL()
	sig, err3 := loadLongwords(env, argv[0], count+1)

	if err := errors.Join(err1, err2, err3); err != nil {
		return memoryFault(env, err)
	}

	inst, opcode, ok := decodeFaulting(env, orig[15], defs)
	if !ok {
		return ssResignal, nil
	}

	if psl&pslT != 0 {
		psl |= pslTP
	}

	e := operandEval{env: env, regs: orig}

	var ops []dcfOperand

	if psl&pslFPD == 0 {
		var failure []uint32

		ops, failure = locateOperands(&e, inst, cond)
		if failure == nil && cond&condIDMask != ssRoprand&condIDMask {
			failure = reservedFloat(&e, inst, ops)
		}

		if failure != nil {
			return 0, f.Signal(failure, orig, psl)
		}
	}

	e.regs[15] = orig[15] + inst.Length

	// The action routine: by a bound procedure value's descriptor, its
	// address and environment, or by any other, its entry mask.
	desc, err := loadLongwords(env, argv[2], 2)
	if err != nil {
		return memoryFault(env, err)
	}

	routine, environment := desc[1], c.GPR(registers.R1)

	if byte(desc[0]>>16) == dtypeBPV {
		bpv, err := loadLongwords(env, desc[1], 2)
		if err != nil {
			return memoryFault(env, err)
		}

		routine, environment = bpv[0], bpv[1]
	}

	var user uint32
	if len(argv) > 3 {
		user = argv[3]
	}

	// The block, below SP and aligned.
	size := uint32(dcfSigCopy + 4*len(sig))
	base := (c.GPR(registers.SP) - size) &^ 7

	if err := storeDCFBlock(env, base, opcode, psl, orig, e.regs, ops, sig); err != nil {
		return memoryFault(env, err)
	}

	c.SetGPR(registers.SP, base)

	calls := dcfCalls(env)
	context := base + dcfContext
	calls[context] = &dcfCall{fault: f, base: base}

	defer delete(calls, context)

	c.SetGPR(registers.R1, environment)

	r0, err := env.Callback(routine,
		base+dcfOpcode, base+dcfPC, base+dcfPSL, base+dcfRegs, base+dcfCount,
		base+dcfTypes, base+dcfReads, base+dcfWrites, base+dcfSigCopy,
		base+dcfStub, context, user, base+dcfOrigRegs)
	if err != nil {
		return memoryFault(env, err)
	}

	psl, regs, original, err := loadDCFState(env, base)
	if err != nil {
		return memoryFault(env, err)
	}

	switch {
	case r0 == libRestart:
		return f.Resume(original, psl), nil

	case r0&1 != 0:
		return f.Resume(regs, psl), nil
	}

	original[0], original[1] = regs[0], regs[1]

	return f.Resignal(original, psl)
}

// decodeFaulting decodes the instruction at pc, by the program's
// definitions if they have its opcode, else by the standard ones. opcode is
// its opcode as the action routine gets it, the escape byte low. ok is false
// for an opcode neither has, or one reserved.
func decodeFaulting(env *corevms.Environment, pc uint32, defs map[uint16][]disasm.OperandSpec) (inst disasm.Decoded, opcode uint32, ok bool) {
	r := streamReader{env}

	opcode = uint32(r.ByteAt(pc))
	if opcode > 0xFC {
		opcode |= uint32(r.ByteAt(pc+1)) << 8
	}

	specs, defined := defs[uint16(opcode)]

	switch {
	case defined:
	case opcode == 0xFC:
		// XFC: no operands (the manual).
		defined = true
	}

	var err error

	if defined {
		inst, err = disasm.DisassembleWith(r, pc, "", specs)
	} else {
		inst, err = disasm.Disassemble(r, pc)
	}

	// The table has the reserved opcodes too, as RSVD_xx, so that the
	// engine can fault on them: DECODE_FAULT can't decode one.
	return inst, opcode, err == nil && !strings.HasPrefix(inst.Mnemonic, "RSVD")
}

// readDefinitions reads instruction-definitions at addr. status is
// LIB$_INVARG for a definition no instruction could have, or a memory
// error's.
func readDefinitions(env *corevms.Environment, addr uint32) (map[uint16][]disasm.OperandSpec, uint32) {
	const maxBytes = 1 << 16 // a list longer than this has lost its end

	mem, c := env.Memory(), env.CPU()
	defs := map[uint16][]disasm.OperandSpec{}

	next := func() (uint32, uint32) {
		b, err := mem.LoadByte(c, addr)
		if err != nil {
			status, _ := memoryFault(env, err)

			return 0, status
		}

		addr++

		return uint32(b), 0
	}

	for range maxBytes {
		first, status := next()
		if status != 0 {
			return nil, status
		}

		opcode := first

		if first > 0xFC {
			second, status := next()
			if status != 0 {
				return nil, status
			}

			if first == 0xFF && second == 0xFF {
				return defs, 0
			}

			opcode |= second << 8
		}

		var specs []disasm.OperandSpec

		for {
			code, status := next()
			if status != 0 {
				return nil, status
			}

			if code == 0 {
				break
			}

			access, ok := dcfAccess[code&dcfAccessMask]
			dtype := code >> dcfTypeShift

			if !ok || dtype < 1 || dtype > 9 || access == cpu.AccessBranch && dtype > 3 || len(specs) == dcfMaxOps {
				return nil, libInvArg
			}

			specs = append(specs, disasm.OperandSpec{Access: access, Type: cpu.DataType(dtype)})
		}

		defs[uint16(opcode)] = specs
	}

	return nil, libInvArg
}

// locateOperands works out where each of inst's operands is (dcfOperand),
// making its specifiers' register changes in e. failure, if not nil, is an
// access violation's signal array (condition, reason mask, address) for a
// memory operand the instruction couldn't read or write, unless the fault
// was itself an access violation.
func locateOperands(e *operandEval, inst disasm.Decoded, cond uint32) (ops []dcfOperand, failure []uint32) {
	checking := cond&condIDMask != ssAccVio&condIDMask

	for _, op := range inst.Operands {
		d := dcfOperand{code: uint32(op.Type)<<dcfTypeShift | dcfAccessCode(op.Access)}

		switch op.Mode {
		case disasm.ModeRegister:
			d.reg = op.Register

			if op.Access == cpu.AccessVarField {
				d.readsReg, d.writesReg = true, true

				break
			}

			if reads(op.Access) {
				d.copied = e.inRegisters(op)
			}

			d.writesReg = writes(op.Access)

		case disasm.ModeLiteral:
			d.copied = literalValue(op)

		case disasm.ModeImmediate, disasm.ModeInline:
			d.copied = append([]byte(nil), op.Bytes...)

		case disasm.ModeBranch:
			d.read = op.Target

		default:
			addr, err := e.address(op)
			if err != nil {
				if checking && failure == nil {
					failure = accessFailure(err, false)
				}

				break
			}

			whole := op.Access == cpu.AccessAddress || op.Access == cpu.AccessVarField
			if reads(op.Access) || whole {
				d.read = addr
			}

			if writes(op.Access) || whole {
				d.write = addr
			}

			if checking && failure == nil && !whole {
				failure = probeOperand(e.env, addr, op)
			}
		}

		ops = append(ops, d)
	}

	return ops, failure
}

// probeOperand checks that the operand at addr can be read and written as
// its access says, returning the access violation's signal array if not.
func probeOperand(env *corevms.Environment, addr uint32, op disasm.Operand) []uint32 {
	mem, c := env.Memory(), env.CPU()
	last := addr + uint32(max(op.Size, 1)) - 1

	for _, a := range []uint32{addr, last} {
		if reads(op.Access) {
			if _, err := mem.ProbeTranslate(c, a, vm.AccessRead); err != nil {
				return accessFailure(err, false)
			}
		}

		if writes(op.Access) {
			if _, err := mem.ProbeTranslate(c, a, vm.AccessWrite); err != nil {
				return accessFailure(err, true)
			}
		}
	}

	return nil
}

// accessFailure is SS$_ACCVIO's signal array for the memory error err.
func accessFailure(err error, write bool) []uint32 {
	va, reason, _ := faultParameters(err)
	if write {
		reason |= 4
	}

	return []uint32{ssAccVio, reason, va}
}

// reservedFloat returns SS$_ROPRAND's signal array if a floating operand
// inst reads is a reserved operand: in its copy (a register or a literal),
// or at its address.
func reservedFloat(e *operandEval, inst disasm.Decoded, ops []dcfOperand) []uint32 {
	mem, c := e.env.Memory(), e.env.CPU()

	for i, op := range inst.Operands {
		if !op.Type.IsFloat() || !reads(op.Access) {
			continue
		}

		var word uint16

		switch {
		case ops[i].copied != nil:
			word = binary.LittleEndian.Uint16(ops[i].copied)
		case ops[i].read != 0:
			w, err := mem.LoadWord(c, ops[i].read)
			if err != nil {
				continue
			}

			word = w
		default:
			continue
		}

		if isReserved(op.Type, word) {
			return []uint32{ssRoprand}
		}
	}

	return nil
}

// storeDCFBlock writes the action routine's block at base (see dcfOpcode).
func storeDCFBlock(env *corevms.Environment, base, opcode, psl uint32, orig, regs [16]uint32, ops []dcfOperand, sig []uint32) error {
	mem, c := env.Memory(), env.CPU()

	block := make([]byte, dcfSigCopy, dcfSigCopy+4*len(sig))
	put := func(off int, v uint32) { binary.LittleEndian.PutUint32(block[off:], v) }

	put(dcfOpcode, opcode)
	put(dcfPC, orig[15])
	put(dcfPSL, psl)
	put(dcfCount, uint32(len(ops)))

	for n := range 16 {
		put(dcfRegs+4*n, regs[n])
		put(dcfOrigRegs+4*n, orig[n])
	}

	for i, d := range ops {
		read, write, slot := d.read, d.write, base+dcfRegs+4*uint32(d.reg)

		switch {
		case d.copied != nil:
			read = base + dcfCopies + uint32(16*i)
			copy(block[dcfCopies+16*i:dcfCopies+16*i+16], d.copied)
		case d.readsReg:
			read = slot
		}

		if d.writesReg {
			write = slot
		}

		put(dcfTypes+4*i, d.code)
		put(dcfReads+4*i, read)
		put(dcfWrites+4*i, write)
	}

	copy(block[dcfStub:], corevms.ShimStub(dcfSignalCode))
	put(dcfContext, dcfContextMark)

	for _, w := range sig {
		block = binary.LittleEndian.AppendUint32(block, w)
	}

	for i, b := range block {
		if err := mem.StoreByte(c, base+uint32(i), b); err != nil {
			return err
		}
	}

	return nil
}

// dcfContextMark is the context's first longword, "DCF$".
const dcfContextMark = 0x24464344

// loadLongwords reads n longwords at addr.
func loadLongwords(env *corevms.Environment, addr, n uint32) ([]uint32, error) {
	mem, c := env.Memory(), env.CPU()
	words := make([]uint32, n)

	for i := range words {
		v, err := mem.LoadLongword(c, addr+uint32(4*i))
		if err != nil {
			return nil, err
		}

		words[i] = v
	}

	return words, nil
}

// libDecodeFaultSignal is the signal procedure DECODE_FAULT gives its
// action routine (see libDecodeFault's comment).
func libDecodeFaultSignal(env *corevms.Environment, argv []uint32) (uint32, error) {
	if len(argv) < 3 {
		return libWroNumArg, nil
	}

	mem, c := env.Memory(), env.CPU()
	calls := dcfCalls(env)

	// The context by value, or by reference.
	context := argv[1]
	call := calls[context]

	if call == nil {
		if v, err := mem.LoadLongword(c, argv[1]); err == nil {
			context, call = v, calls[v]
		}
	}

	if call == nil {
		return libInvArg, nil
	}

	flag, err := mem.LoadLongword(c, argv[0])
	if err != nil {
		return memoryFault(env, err)
	}

	n, err := mem.LoadLongword(c, argv[2])
	if err != nil {
		return memoryFault(env, err)
	}

	if n < 1 || n > 255 {
		return libInvArg, nil
	}

	words, err1 := loadLongwords(env, argv[2]+4, n)
	psl, regs, original, err2 := loadDCFState(env, call.base)

	if err := errors.Join(err1, err2); err != nil {
		return memoryFault(env, err)
	}

	// A fault is signaled with the original registers, a trap with the
	// registers after the specifiers.
	if flag&1 != 0 {
		regs = original
	}

	delete(calls, context)

	return 0, call.fault.Signal(words, regs, psl)
}

// loadDCFState reads back what the action routine may have changed in the
// block at base: the PSL, the registers, and the original registers.
func loadDCFState(env *corevms.Environment, base uint32) (psl uint32, regs, original [16]uint32, err error) {
	words, err := loadLongwords(env, base+dcfRegs, 32)
	if err != nil {
		return 0, regs, original, err
	}

	copy(regs[:], words[:16])
	copy(original[:], words[16:])

	psl, err = env.Memory().LoadLongword(env.CPU(), base+dcfPSL)

	return psl, regs, original, err
}
