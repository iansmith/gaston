package main

// funcframe.go: the frame of a function at each of its instructions, in the
// call frame instructions of DWARF.
//
// The code generator says each step where it makes the code for it: of the
// prologue, of each epilogue, and of an asm statement that saves registers.
// machounwind.go writes them in __eh_frame for macOS, where the system needs
// them, and dwarf5.go in .debug_frame for Linux, with -g only: no C program
// of Linux needs them to run, and a debugger finds the callers by them at any
// instruction.
//
// One thing is not said: __builtin_longjmp and a goto out of a nested function
// load the frame pointer of where they go a few instructions before they jump,
// and there the caller is wrong. To say it would change what an object for
// macOS has.

const (
	// Of an expression of DWARF.
	dwOpDeref = 0x06
	dwOpBreg0 = 0x70
	dwOpBregx = 0x92

	cfaDefCFAExpression = 0x0f
	cfaExpression       = 0x10
	cfaNop              = 0
)

// frameStep is a run of call frame instructions that take effect at a byte
// of the function: after the instruction before that byte has run.
type frameStep struct {
	at   uint64
	code []byte
}

func dwBreg(reg, off int) []byte {
	if reg < 32 {
		return append([]byte{dwOpBreg0 + byte(reg)}, asmLEB(int64(off), true, 0)...)
	}
	return append(uleb(dwOpBregx, int64(reg)), asmLEB(int64(off), true, 0)...)
}

func cfiDefCFA(reg, off int) []byte { return uleb(cfaDefCFA, int64(reg), int64(off)) }

func cfiDefCFAExpr(expr []byte) []byte {
	return append([]byte{cfaDefCFAExpression, byte(len(expr))}, expr...)
}

func cfiExpr(reg int, expr []byte) []byte {
	b := uleb(cfaExpression, int64(reg))
	return append(append(b, byte(len(expr))), expr...)
}

func cfiRestore(reg int) []byte {
	if reg < 64 {
		return []byte{0xc0 | byte(reg)}
	}
	return uleb(cfaRestoreExt, int64(reg))
}

// frameSteps are the steps of a function in the order of its code. At its
// start the caller's stack pointer is the stack pointer; each target's code
// generator appends the steps for its prologue, epilogues and saved registers.
type frameSteps []frameStep

// instructions are the call frame instructions of the function.
func (steps frameSteps) instructions() []byte {
	var b []byte
	var pc uint64
	for _, op := range steps {
		if op.at < pc {
			continue
		}
		b = append(b, cfiAdvance(int64(op.at-pc))...)
		b = append(b, op.code...)
		pc = op.at
	}
	return b
}
