package main

import (
	"fmt"
	"strings"
)

// codeTables depends only on the translation unit, never on a section.
type codeTables struct {
	globalKind  map[string]TypeKind
	threadLocal map[string]bool
}

func newCodeTables(irp *IRProgram) *codeTables {
	tables := &codeTables{globalKind: globalKinds(irp), threadLocal: map[string]bool{}}
	for _, v := range irp.Globals {
		if v.IsThread {
			tables.threadLocal[v.Name] = true
		}
	}
	return tables
}

func (in *codeInput) program() *codeTables {
	if in.tables == nil {
		in.tables = newCodeTables(in.irp)
	}
	return in.tables
}

// globalKinds returns the declared kind of each global that is a scalar held in
// a register. Aggregates and 16-byte scalars but the default long double are left out.
func globalKinds(irp *IRProgram) map[string]TypeKind {
	kinds := make(map[string]TypeKind)
	for _, gbl := range irp.Globals {
		if _, scalar := scalarSize(gbl.Type); scalar && !isWide(gbl.Type) {
			kinds[gbl.Name] = gbl.Type
		}
	}
	return kinds
}

// functionLayout is the state needed to locate a variable. Only the backend
// knows which instructions and registers yield the address.
type functionLayout struct {
	fn          *IRFunc
	fr          *frame
	globalKind  map[string]TypeKind
	outerFrames map[*IRFunc]*frame
}

type location struct {
	outer  *nestInfo
	offset int
	kind   TypeKind
}

func (g *functionLayout) locate(addr IRAddr, def TypeKind) location {
	var l location
	kinds := g.globalKind
	if addr.Kind != AddrGlobal {
		f := g.fr
		if !f.has(addr.Name) {
			l.outer, f = g.outerFrame(addr.Name)
			if f == nil {
				panic(fmt.Sprintf("codegen: no frame slot for %q in %s", addr.Name, g.fn.Name))
			}
		}
		l.offset = f.offsets[addr.Name]
		kinds = f.kind
	}
	var ok bool
	if l.kind, ok = kinds[addr.Name]; !ok {
		l.kind = def
	}
	return l
}

func (g *functionLayout) inlineAggregate(addr IRAddr) bool {
	switch addr.Kind {
	case AddrGlobal:
		_, scalar := g.globalKind[addr.Name]
		return !scalar
	case AddrLocal, AddrTemp:
		if g.fr.has(addr.Name) {
			return g.fr.isArrBase[addr.Name]
		}
		_, outer := g.outerFrame(addr.Name)
		return outer != nil && outer.isArrBase[addr.Name]
	}
	return false
}

// walkChain visits the offset of each link starting in this function's frame.
func (g *functionLayout) walkChain(to *nestInfo, load func(int)) {
	for in := g.fn.nest; in != to; in = in.parent {
		load(g.frameOf(in).offsets[nestChain])
	}
}

// irLabel returns the label for an IR-level named label within a function.
func (g *functionLayout) irLabel(extra string) string {
	return codeLabel(g.fn.Name, extra)
}

// frameOf returns the frame of the function in, laid out.
func (g *functionLayout) frameOf(in *nestInfo) *frame {
	if in.fn == g.fn {
		return g.fr
	}
	f := g.outerFrames[in.fn]
	if f == nil {
		f = buildFrame(in.fn)
		if g.outerFrames == nil {
			g.outerFrames = make(map[*IRFunc]*frame)
		}
		g.outerFrames[in.fn] = f
	}
	return f
}

// outerFrame returns the enclosing function that has the variable name, and its
// frame.
func (g *functionLayout) outerFrame(name string) (*nestInfo, *frame) {
	if g.fn.nest != nil {
		for in := g.fn.nest.parent; in != nil; in = in.parent {
			if f := g.frameOf(in); f.has(name) {
				return in, f
			}
		}
	}
	return nil, nil
}

// nestOf returns the nestInfo of the nested function name if it needs a chain.
func (g *functionLayout) nestOf(name string) *nestInfo {
	for in := g.fn.nest; in != nil; in = in.parent {
		for _, c := range in.children {
			if c.chained && c.fn.Name == name {
				return c
			}
		}
	}
	return nil
}

// labelOf returns the code label of the user label whose IR label is extra: one
// of this function or of one around it.
func (g *functionLayout) labelOf(extra string) string {
	if in := g.fn.nest; in != nil {
		if to := in.outer[strings.TrimPrefix(extra, "user_")]; to != nil {
			if to.fn.SectionName != g.fn.SectionName {
				panic(encError("the address of a label of the enclosing function, which is in another section"))
			}
			return codeLabel(to.fn.Name, extra)
		}
	}
	return g.irLabel(extra)
}

// encError is the panic value of an encoder whose operand does not fit.
type encError string

func (e encError) Error() string { return string(e) }

// A sectionEmitter emits one function at a time. On a request to retry
// it has undone that function, including labels and references.
type sectionEmitter interface {
	emitFunction(fn *IRFunc, label string, align int, far bool) (retry bool, err error)
	finishSection() (*codeResult, error)
}

func (in *codeInput) generate(g sectionEmitter) (*codeResult, error) {
	for _, fn := range in.funcs {
		if err := generateFunction(g, fn); err != nil {
			return nil, err
		}
	}
	res, err := g.finishSection()
	if err != nil {
		where := "genObjectFile"
		if len(in.funcs) > 0 && in.funcs[0].SectionName != "" {
			where = fmt.Sprintf("genObjectFile custom section %q", in.funcs[0].SectionName)
		}
		return nil, fmt.Errorf("%s: %w", where, err)
	}
	res.align = max(res.align, sectionAlign(in.funcs))
	return res, nil
}

func generateFunction(g sectionEmitter, fn *IRFunc) (err error) {
	defer func() {
		if r := recover(); r != nil {
			e, ok := r.(encError)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("function '%s': cannot encode an instruction: %s", fn.Name, e)
		}
	}()

	label, align := funcLabel(fn.Name), max(fn.Align, leastAlign())
	retry, err := g.emitFunction(fn, label, align, false)
	if err == nil && retry {
		retry, err = g.emitFunction(fn, label, align, true)
		if err == nil && retry {
			return fmt.Errorf("function '%s': branch out of range", fn.Name)
		}
	}
	return err
}
