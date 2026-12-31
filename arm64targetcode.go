// arm64targetcode.go — the code generator of AArch64 as target.go wants it (codeArch),
// in terms of the code that there is.
package main

import (
	"fmt"
	"io"
)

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
	cb := newCodeBuilder(in.irp.Globals)
	cb.refs = in.refs
	gen := &elfGen{
		cb: cb, frames: in.frames,
		pendingParams: make([]paramArg, 0, 8),
		globalKind:    globalKinds(in.irp),
		isObjMode:     true,
		localFuncs:    in.local,
		structDefs:    in.irp.StructDefs,
		unit:          in.unit,
		asms:          in.irp.Asms,
	}
	for _, fn := range in.funcs {
		if err := gen.genFunc(fn); err != nil {
			return nil, err
		}
	}
	if err := cb.applyFixups(); err != nil {
		where := "genObjectFile"
		if len(in.funcs) > 0 && in.funcs[0].SectionName != "" {
			where = fmt.Sprintf("genObjectFile custom section %q", in.funcs[0].SectionName)
		}
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	res := cb.result()
	res.align = sectionAlign(in.funcs)
	return res, nil
}
