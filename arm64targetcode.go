// arm64targetcode.go — the code generator of AArch64 as target.go wants it (codeArch),
// in terms of the code that there is.
package main

import "io"

type arm64Code struct{}

func (arm64Code) checkText(irp *IRProgram) error { return checkPlan9(irp) }

func (arm64Code) genText(irp *IRProgram, w io.Writer) error {
	genARM64(irp, w)
	return nil
}

func (arm64Code) vectorText(op string, elem TypeKind, bytes int) (string, int) {
	width := min(bytes, 16)
	if op == "splat" {
		return splatText(elem, width), width
	}
	return simdOperator(op, elem, width), width
}

func (arm64Code) genCode(in *codeInput) (*codeResult, error) {
	tables := in.program()
	cb := newCodeBuilder(tables.threadLocal)
	cb.refs = in.refs
	gen := &elfGen{
		cb:             cb,
		record:         in.record,
		pendingParams:  make([]paramArg, 0, 8),
		functionLayout: functionLayout{globalKind: tables.globalKind},
		isObjMode:      true,
		localFuncs:     in.local,
		structDefs:     in.irp.StructDefs,
		unit:           in.unit,
		asms:           in.irp.Asms,
	}
	return in.generate(gen)
}

func (g *elfGen) finishSection() (*codeResult, error) {
	if err := g.cb.applyFixups(); err != nil {
		return nil, err
	}
	return g.cb.result(), nil
}
