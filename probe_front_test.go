package main

import (
	"encoding/binary"
	"fmt"
	"math"
	"os"
	"slices"
	"strings"
	"testing"
)

// probe_front_test.go: more of the probe's front end: other answers to the
// questions of typeFacts and frontArch, and programs with structs and va_lists,
// which run in an interpreter of the IR, since the probe has no code for them.

// frontForm is the front end of the probe with other conventions.
type frontForm struct {
	probeFront
	list       *CType
	def        *StructDef
	argValue   bool // a struct is passed by value
	resultSize int  // the largest result by value
}

func (f frontForm) vaList() (*CType, *StructDef) {
	if f.list == nil {
		return f.probeFront.vaList()
	}
	return f.list, f.def
}
func (f frontForm) argByRef(string, map[string]*StructDef) bool { return !f.argValue }
func (f frontForm) resultByRef(tag string, defs map[string]*StructDef) bool {
	size, _, err := layoutOf(structCType(tag), defs)
	return err != nil || size > f.resultSize
}

// probeVAList is the structure of the probe's other va_lists: where the next
// argument is, and a mark, which a copy has to have too.
func probeVAList() *StructDef {
	return buildStructDef(&Node{Kind: KindStructDef, Name: vaListTag, Children: []*Node{
		ctNode(KindVarDecl, leafCType(TypeLong), "next"), ctNode(KindVarDecl, leafCType(TypeLong), "mark")}}, nil, nil)
}

const probeVAMark = 0x5afe

// another runs f with a probe that change has made different.
func another(change func(*target), f func() error) error {
	was, targetsWere := *probeTarget, targets
	changed := was
	change(&changed)
	forget := func() {
		for i := range libraryTables {
			libraryTables[i] = libraryTable{}
		}
	}
	targets = append(slices.Clone(targets[:len(targets)-1]), &changed)
	forget()
	defer func() { targets, tgt = targetsWere, probeTarget; forget() }()
	return f()
}

// ── the interpreter ───────────────────────────────────────────────────────

// irMachine runs the IR of integers, float, double and structs. A floating value
// is a word with the bits of the double. An address is an index of mem.
// It follows the target in what a call does with a struct: with argByRef the
// parameter is the object that the caller gave, so that a function that changes it
// changes that of a caller which made no copy.
type irMachine struct {
	irp    *IRProgram
	mem    []byte
	names  map[string]int // the addresses of the globals
	sp     int
	steps  int
	params []Quad
}

type irFrame struct {
	fn   *IRFunc
	at   map[string]int
	kind map[string]TypeKind // of what is no aggregate
	rest int                 // the arguments behind the named ones
}

type irFault string

func runIR(irp *IRProgram) (status int64, err error) {
	m := &irMachine{irp: irp, mem: make([]byte, 1<<16), names: map[string]int{}, sp: 16}
	defer func() {
		if r := recover(); r != nil {
			fault, ok := r.(irFault)
			if !ok {
				panic(r)
			}
			err = fmt.Errorf("the IR: %s", string(fault))
		}
	}()
	for _, g := range irp.Globals {
		m.names[g.Name] = m.room(max(len(g.InitData), g.Size, 8))
		copy(m.mem[m.names[g.Name]:], g.InitData)
	}
	status = m.call("main", nil, 0)
	return status, nil
}

func (m *irMachine) fail(format string, args ...any) { panic(irFault(fmt.Sprintf(format, args...))) }

func (m *irMachine) room(size int) int {
	at := m.sp
	if m.sp += alignUp(size, 16); m.sp > len(m.mem) {
		m.fail("no memory")
	}
	return at
}

func (m *irMachine) bytes(at int64, size int) []byte {
	if at < 16 || at+int64(size) > int64(len(m.mem)) {
		m.fail("no object at %#x", at)
	}
	return m.mem[at:][:size]
}

func floatWord(v float64) int64 { return int64(math.Float64bits(v)) }
func wordFloat(w int64) float64 { return math.Float64frombits(uint64(w)) }

func (m *irMachine) load(at int64, kind TypeKind) int64 {
	size, ok := scalarSize(kind)
	if !ok || size > 8 || isFPType(kind) && kind != TypeFloat && kind != TypeDouble {
		m.fail("load of the type %d", kind)
	}
	if kind == TypeFloat {
		return floatWord(float64(math.Float32frombits(binary.LittleEndian.Uint32(m.bytes(at, 4)))))
	}
	var word [8]byte
	copy(word[:], m.bytes(at, size))
	v, unused := binary.LittleEndian.Uint64(word[:]), 64-8*size
	if isSignedMem(kind) {
		return int64(v<<unused) >> unused
	}
	return int64(v)
}

func (m *irMachine) store(at int64, kind TypeKind, v int64) {
	size, ok := scalarSize(kind)
	if !ok || size > 8 || isFPType(kind) && kind != TypeFloat && kind != TypeDouble {
		m.fail("store of the type %d", kind)
	}
	if kind == TypeFloat {
		v = int64(math.Float32bits(float32(wordFloat(v))))
	}
	copy(m.bytes(at, size), binary.LittleEndian.AppendUint64(nil, uint64(v)))
}

func (m *irMachine) size(tag string) int {
	size, _, err := layoutOf(structCType(tag), m.irp.StructDefs)
	if err != nil {
		m.fail("%v", err)
	}
	return size
}

// place is where the variable is.
func (m *irMachine) place(f *irFrame, a IRAddr) (at int64, kind TypeKind) {
	if at, ok := m.names[a.Name]; a.Kind == AddrGlobal && ok {
		for _, g := range m.irp.Globals {
			if g.Name == a.Name {
				if g.IsStruct || g.IsArr {
					return int64(at), TypeStruct
				}
				return int64(at), g.Type
			}
		}
	}
	n, ok := f.at[a.Name]
	if !ok || a.Kind == AddrGlobal {
		m.fail("%s: no storage for %s", f.fn.Name, a)
	}
	return int64(n), f.kind[a.Name]
}

// value is that of an operand: of an aggregate, its address.
func (m *irMachine) value(f *irFrame, a IRAddr) int64 {
	if a.Kind == AddrConst {
		return int64(a.IVal)
	} else if a.Kind == AddrFConst {
		return floatWord(a.FVal.float64())
	}
	at, kind := m.place(f, a)
	if kind == TypeStruct {
		return at
	}
	return m.load(at, kind)
}

func (m *irMachine) set(f *irFrame, a IRAddr, v int64) {
	if a.Kind == AddrNone {
		return
	}
	at, kind := m.place(f, a)
	if kind == TypeStruct {
		m.fail("%s: a value for the aggregate %s", f.fn.Name, a)
	}
	m.store(at, kind, v)
}

// call runs the function. result is the storage for a struct.
func (m *irMachine) call(name string, args []Quad, result int64) int64 {
	i := slices.IndexFunc(m.irp.Funcs, func(fn *IRFunc) bool { return fn.Name == name })
	if i < 0 {
		m.fail("call of %s", name)
	}
	fn, sp := m.irp.Funcs[i], m.sp
	defer func() { m.sp = sp }()
	f := &irFrame{fn: fn, at: map[string]int{}, kind: map[string]TypeKind{}}
	add := func(name string, kind TypeKind, size int) { f.at[name], f.kind[name] = m.room(size), kind }
	for _, l := range fn.Locals {
		if kind := l.Type; l.Inline {
			add(l.Name, TypeStruct, l.Size)
		} else {
			add(l.Name, kind, l.Size)
		}
	}
	for _, q := range fn.Quads {
		if q.Dst.Kind == AddrTemp && f.at[q.Dst.Name] == 0 {
			add(q.Dst.Name, TypeLong, 8)
		}
	}
	if len(args) < len(fn.Params) || len(args) > len(fn.Params) && !fn.IsVariadic {
		m.fail("%s has %d parameters and gets %d arguments", name, len(fn.Params), len(args))
	}
	for i, p := range fn.Params {
		v := int64(args[i].Src1.IVal) // evaluated by the caller
		if fn.ParamType[i] != TypeStruct {
			add(p, fn.ParamType[i], 8)
			m.store(int64(f.at[p]), fn.ParamType[i], v)
		} else if tag := fn.ParamStructTag[i]; tgt.front.argByRef(tag, m.irp.StructDefs) {
			f.at[p], f.kind[p] = int(v), TypeStruct
		} else {
			copy(m.bytes(int64(f.at[p]), m.size(tag)), m.bytes(v, m.size(tag)))
		}
	}
	// The other arguments lie one after the other.
	var area []byte
	for _, a := range args[len(fn.Params):] {
		if v := int64(a.Src1.IVal); a.TypeHint != TypeStruct || tgt.front.argByRef(a.StructTag, m.irp.StructDefs) {
			area = binary.LittleEndian.AppendUint64(area, uint64(v))
		} else {
			size := m.size(a.StructTag)
			area = append(append(area, m.bytes(v, size)...), make([]byte, -size&7)...)
		}
	}
	f.rest = m.room(len(area))
	copy(m.mem[f.rest:], area)
	byRef := fn.ReturnType == TypeStruct && tgt.front.resultByRef(fn.ReturnStructTag, m.irp.StructDefs)
	if slot := (IRAddr{Kind: AddrLocal, Name: resultSlot}); byRef {
		m.set(f, slot, result)
		result = 0 // the function has it from there
	}
	defer func() { clear(m.mem[sp:m.sp]) }()
	return m.run(f, byRef, result)
}

func (m *irMachine) run(f *irFrame, byRef bool, result int64) int64 {
	labels := map[string]int{}
	for i, q := range f.fn.Quads {
		if q.Op == IRLabel {
			labels[q.Extra] = i
		}
	}
	for pc := 0; pc < len(f.fn.Quads); pc++ {
		if m.steps++; m.steps > 1e5 {
			m.fail("%s does not end", f.fn.Name)
		}
		q := f.fn.Quads[pc]
		// Only what the operation reads can be asked for.
		x, y := func() int64 { return m.value(f, q.Src1) }, func() int64 { return m.value(f, q.Src2) }
		address := func() int64 { at, _ := m.place(f, q.Src1); return at }
		switch q.Op {
		case IREnter, IRLabel:
		case IRCopy:
			m.set(f, q.Dst, x())
		case IRAdd:
			m.set(f, q.Dst, x()+y())
		case IRFCopy:
			m.set(f, q.Dst, x())
		case IRFAdd:
			m.set(f, q.Dst, floatWord(wordFloat(x())+wordFloat(y())))
		case IRFMul:
			m.set(f, q.Dst, floatWord(wordFloat(x())*wordFloat(y())))
		case IRIntToDouble:
			m.set(f, q.Dst, floatWord(float64(x())))
		case IRDoubleToInt:
			m.set(f, q.Dst, int64(wordFloat(x())))
		case IRFRound:
			m.set(f, q.Dst, floatWord(float64(float32(wordFloat(x())))))
		case IRMul:
			m.set(f, q.Dst, x()*y())
		case IRSignExtend, IRZeroExtend:
			v, unused := x(), 64-q.Src2.IVal
			if q.Op == IRSignExtend {
				v = v << unused >> unused
			} else {
				v = int64(uint64(v) << unused >> unused)
			}
			m.set(f, q.Dst, v)
		case IRAddrOf:
			m.set(f, q.Dst, address())
		case IRGetAddr:
			m.set(f, q.Dst, x()) // a variable that is no aggregate has the address
		case IRFieldLoad, IRFFieldLoad:
			m.set(f, q.Dst, m.load(x()+y(), q.TypeHint))
		case IRFieldStore, IRFFieldStore:
			m.store(m.value(f, q.Dst)+y(), q.TypeHint, x())
		case IRStructCopy:
			copy(m.bytes(m.value(f, q.Dst), q.Src2.IVal), slices.Clone(m.bytes(x(), q.Src2.IVal)))
		case IRJump:
			pc = labels[q.Extra]
		case IRJumpT, IRJumpF:
			if (x() != 0) == (q.Op == IRJumpT) {
				pc = labels[q.Extra]
			}
		case IRParam, IRFParam:
			q.Src1 = IRAddr{Kind: AddrConst, IVal: int(x())}
			m.params = append(m.params, q)
		case IRCall:
			args, to := m.params, int64(0)
			m.params = nil
			if q.TypeHint == TypeStruct {
				to = y()
			}
			m.set(f, q.Dst, m.call(q.Extra, args, to))
		case IRReturn:
			switch {
			case q.Src1.Kind == AddrNone:
				return 0
			case q.TypeHint != TypeStruct:
				return x()
			case byRef:
				result = m.value(f, IRAddr{Kind: AddrLocal, Name: resultSlot})
			}
			size := m.size(f.fn.ReturnStructTag)
			copy(m.bytes(result, size), m.bytes(x(), size))
			return 0
		case IRVAStart:
			m.store(x(), TypeLong, int64(f.rest))
			if list, _ := tgt.front.vaList(); !isPtrType(list.Kind) {
				m.store(x()+8, TypeLong, probeVAMark)
			}
		case IRVAArg:
			if list, _ := tgt.front.vaList(); !isPtrType(list.Kind) && m.load(x()+8, TypeLong) != probeVAMark {
				m.fail("%s: no va_list at %#x", f.fn.Name, x())
			}
			next := m.load(x(), TypeLong)
			switch {
			case q.TypeHint != TypeStruct:
				m.store(x(), TypeLong, next+8)
				m.set(f, q.Dst, m.load(next, q.TypeHint))
			default:
				size := m.size(q.StructTag)
				from, step := next, alignUp(size, 8)
				if tgt.front.argByRef(q.StructTag, m.irp.StructDefs) {
					from, step = m.load(next, TypeLong), 8
				}
				m.store(x(), TypeLong, next+int64(step))
				copy(m.bytes(y(), size), m.bytes(from, size))
			}
		default:
			m.fail("%s: operation %d", f.fn.Name, q.Op)
		}
	}
	return 0
}

// runs compiles and runs a program, whose main returns want.
func (b *probeBench) runs(src string, want int64) error {
	irp, err := b.compiles(src)
	if err != nil {
		return err
	}
	got, err := runIR(irp)
	if err == nil && got != want {
		err = fmt.Errorf("main returns %d, want %d", got, want)
	}
	return err
}

// ── the cases ─────────────────────────────────────────────────────────────

const probeStructs = `
struct big { long x[3]; };
struct one { int v; };
struct pair { int a, b; };
struct big global = {{ 1000, 2000, 3000 }};
struct big make(long a) { struct big b; b.x[0] = a; b.x[1] = a + 1; b.x[2] = a + 2; return b; }
struct one single(int v) { struct one s; s.v = v; return s; }
struct pair two(int a, int b) { struct pair p; p.a = a; p.b = b; return p; }
long change(struct big b) { b.x[0] = b.x[0] + 100; return b.x[0]; }
int swap(struct pair p, struct one o) { int t = p.a; p.a = p.b; p.b = t; o.v = o.v + 1; return p.a * 10 + p.b + o.v; }
struct big through(struct big b, int n) { if (n) { b.x[1] = b.x[1] + 1; return through(b, n + -1); } return b; }
int main(void) {
	struct big b = make(1);
	struct big *p = &b;
	long sum = change(b);                    // 101
	sum = sum + change(*p) + b.x[0];         // 203
	sum = sum + change(make(5)) + b.x[2];    // 311
	sum = sum + change(global) + global.x[0]; // 2411
	struct pair q = two(3, 4);
	struct one o = single(6);
	sum = sum + swap(q, o) + q.a + o.v;      // 2411 + 43 + 7 + 9 = 2470
	b = through(b, 3);                       // the source is the destination
	return sum + b.x[1] + through(global, 2).x[1] + global.x[1]; // + 5 + 2002 + 2000
}
`

const probeStructsWant = 2470 + 5 + 2002 + 2000

// The list is used in each way that a program has: a local, a parameter, through a
// pointer to one, in a struct, copied. AFTER is what the list of the caller gives when
// a function has read one argument from it.
const probeVariadic = `
#include <stdarg.h>
struct big { long x[3]; };
struct one { int v; };
struct hold { int n; va_list l; };
int first(va_list l) { return va_arg(l, int); }
int by(va_list *l) { return va_arg(*l, int); }
int sum(int n, ...) {
	va_list l;
	int s = 0;
	va_start(l, n);
	while (n) { s = s + va_arg(l, int); n = n + -1; }
	va_end(l);
	return s;
}
int mixed(int n, int m, ...) {
	va_list l, k;
	va_start(l, m);
	va_copy(k, l);
	long s = va_arg(l, long);
	struct big b = va_arg(l, struct big);
	s = s + b.x[0] + b.x[2];
	s = s + va_arg(l, struct one).v;
	s = s + *va_arg(l, int *);
	s = s + va_arg(k, long) * 1000 + va_arg(k, struct big).x[1] * 1000;
	return s + (signed char)va_arg(l, int);
}
int passed(int n, ...) {
	va_list l;
	va_start(l, n);
	int s = first(l);
	return s * 10 + va_arg(l, int);
}
int pointed(int n, ...) {
	struct hold h;
	va_list *p = &h.l;
	va_start(h.l, n);
	int s = by(&h.l) * 100;
	s = s + by(p) * 10;
	return s + va_arg(h.l, int);
}
int main(void) {
	struct big b = {{ 10, 20, 30 }};
	struct one o = { 7 };
	int k = 50;
	if (sum(5, 1, 2, 3, 4, 5) + -15) return 1;
	if (sum(0)) return 2;
	// 4 + 10 + 30 + 7 + 50 + 4000 + 20000 - 1
	if (mixed(1, 2, 4L, b, o, &k, -1) + -24100) return 3;
	if (pointed(0, 1, 2, 3) + -123) return 4;
	return passed(0, 5, 6);
}
`

// Floating arguments between integers, float as a parameter and promoted, more
// than there are registers for on any machine, and through a list of each use.
const probeVariadicFP = `
#include <stdarg.h>
struct hold { int n; va_list l; };
struct two { double a; float b; };
double next(va_list l) { return va_arg(l, double); }
double by(va_list *l) { return va_arg(*l, double); }
double half(float x, int n, ...) {
	va_list l;
	double s = x;
	va_start(l, n);
	while (n) {
		s = s + va_arg(l, double);
		s = s + va_arg(l, int) * 100;
		n = n + -1;
	}
	va_end(l);
	return s;
}
int mixed(int n, ...) {
	struct hold h;
	va_list k;
	va_start(h.l, n);
	va_copy(k, h.l);
	double s = va_arg(h.l, double) * 2.0;     // 3
	struct two t = va_arg(h.l, struct two);
	s = s + t.a + t.b;                        // 3 + 20.25 + 0.75
	s = s + by(&h.l);                         // 24 + 5
	s = s + va_arg(h.l, long);                // 29 + 1000
	s = s + va_arg(k, double) * 2.0;          // 1032
	return (int)s;
}
int passed(int n, ...) {
	va_list l;
	va_start(l, n);
	int s = (int)next(l);
	return s * 10 + (int)va_arg(l, double);
}
int main(void) {
	float f = 0.5f;
	struct two t = { 20.25, 0.75f };
	if ((int)(half(0.25f, 10, f, 1, 1.5, 2, f, 3, f, 4, f, 5, f, 6, f, 7, f, 8, f, 9, 1.25, 10) * 4.0) + -(5500 * 4 + 28)) return 1;
	if (mixed(0, 1.5, t, 5.0, 1000L) + -1032) return 2;
	return passed(0, 5.0, 6.5);
}
`

// vaForms are the forms of a va_list. With an array a function reads from the list
// of its caller.
func vaForms() []struct {
	name   string
	front  frontForm
	passed int64
} {
	def := probeVAList()
	return []struct {
		name   string
		front  frontForm
		passed int64
	}{
		{"pointer", frontForm{list: ptrCType(leafCType(TypeVoid)), resultSize: 4}, 55},
		{"pointer to char", frontForm{list: leafCType(TypeCharPtr), resultSize: 16, argValue: true}, 55},
		{"structure", frontForm{list: structCType(vaListTag), def: def, resultSize: 8}, 55},
		{"array", frontForm{list: arrayCType(structCType(vaListTag), 1), def: def, argValue: true}, 56},
	}
}

// forms runs f with each.
func forms(f func(form string, passed int64) error) error {
	for _, c := range vaForms() {
		err := another(func(t *target) { t.front = c.front }, func() error { return f(c.name, c.passed) })
		if err != nil {
			return fmt.Errorf("%s: %w", c.name, err)
		}
	}
	return nil
}

// refuses compiles what is an error.
func (b *probeBench) refuses(src, want string, args ...string) error {
	if err := b.compile(src, args...); err == nil || !strings.Contains(err.Error(), want) {
		return fmt.Errorf("%s: %v, want %q", src, err, want)
	}
	return nil
}

// says returns what f writes to the standard error stream.
func says(f func() error) (string, error) {
	file, err := os.CreateTemp("", "probe")
	if err != nil {
		return "", err
	}
	defer os.Remove(file.Name())
	defer file.Close()
	stderr := os.Stderr
	os.Stderr = file
	err = f()
	os.Stderr = stderr
	text, _ := os.ReadFile(file.Name())
	return string(text), err
}

// otherFacts are types that differ from the probe's and from AArch64's.
func otherFacts(t *target) {
	t.facts.charSigned = false
	t.facts.wcharSigned = true
	t.facts.halfTypes = []TypeKind{TypeFloat16}
	t.facts.unnamedBits = true
}

func fixedChar(t *target) { t.facts.charFixed = true }

const probeLimits = `#include <limits.h>
#include <stddef.h>
#include <stdint.h>
_Static_assert(CHAR_MIN == ((char)-1 < 0 ? -128 : 0), "CHAR_MIN");
_Static_assert(CHAR_MAX == ((char)-1 < 0 ? 127 : 255), "CHAR_MAX");
#if ('\377' < 0) != (CHAR_MIN < 0)
#error char in #if
#endif
_Static_assert(('\377' < 0) == ((char)-1 < 0), "constant");
_Static_assert(((wchar_t)-1 < 0) == (WCHAR_MIN < 0), "WCHAR_MIN");
_Static_assert(((__typeof__(L'a'))-1 < 0) == ((wchar_t)-1 < 0), "L");
#if (L'\xffffffff' < 0) != (WCHAR_MIN < 0)
#error wchar_t in #if
#endif
wchar_t text[] = L"ab";
`

var probeFrontMoreCases = []probeCase{
	{"structs", func(b *probeBench) error {
		// 0: every result by reference; 4 and 8: the small ones not; 64: none.
		for _, size := range []int{0, 4, 8, 64} {
			for _, value := range []bool{false, true} {
				err := another(func(t *target) { t.front = frontForm{resultSize: size, argValue: value} }, func() error {
					return b.runs(probeStructs, probeStructsWant)
				})
				if err != nil {
					return fmt.Errorf("results by value up to %d bytes, arguments by value %v: %w", size, value, err)
				}
			}
		}
		return nil
	}},
	{"va_list of each form", func(b *probeBench) error {
		return forms(func(form string, passed int64) error { return b.runs(probeVariadic, passed) })
	}},
	{"va_list with floating arguments", func(b *probeBench) error {
		return forms(func(form string, passed int64) error { return b.runs(probeVariadicFP, passed) })
	}},
	{"va_list refused", func(b *probeBench) error {
		const start = "#include <stdarg.h>\nvoid f(int n, ...) { "
		return forms(func(form string, _ int64) error {
			return all(
				func() error { return b.refuses(start+"int l; va_start(l, n); }", "is not a va_list") },
				func() error { return b.refuses(start+"long *l; va_arg(l, int); }", "is not a va_list") },
				func() error { return b.refuses(start+"struct s { long a, b; } l; va_end(l); }", "is not a va_list") },
				func() error {
					if !strings.HasPrefix(form, "pointer") {
						return nil
					}
					return all(
						func() error { return b.refuses(start+"va_arg((va_list)0, int); }", "is not a variable") },
						func() error { return b.refuses(start+"va_start((va_list)0, n); }", "is not a variable") },
						func() error { return b.compile(start + "va_list l; va_copy(l, (va_list)0); va_end((va_list)0); }") })
				},
				func() error {
					// The parts of the standard library's declarations are of the target too.
					return b.compile("#include <stdarg.h>\nint vprintf(const char *, va_list);\nint p(const char *s, ...) { va_list l; va_start(l, s); int n = vprintf(s, l); va_end(l); return n; }\n", "-Werror")
				})
		})
	}},
	{"no __va_start", func(b *probeBench) error {
		const src = "long f(int n, ...) { long *p = __va_start(); return va_arg(p, int); }\n"
		text, err := says(func() error { return b.compile("void f(int n, ...) { __va_start(); }\n") })
		if err != nil || !strings.Contains(text, "implicit declaration of function '__va_start'") || b.compile(src) == nil {
			return fmt.Errorf("the probe has __va_start: %v, %q", err, text)
		}
		return another(func(t *target) { t.front, t.facts.argWords = vaForms()[2].front, true }, func() error {
			_, err := b.compiles("#include <stdarg.h>\n" + src)
			return err
		})
	}},
	{"char and wchar_t", func(b *probeBench) error {
		of := func(char, wide string) string {
			return probeLimits + fmt.Sprintf("_Static_assert((char)-1 %s 0 && (wchar_t)-1 %s 0, \"signs\");\n", char, wide)
		}
		return all(
			func() error { return b.compile(of("<", ">")) },
			func() error { return b.compile(of(">", ">"), "-funsigned-char") },
			func() error { return b.compile(of("<", ">"), "-funsigned-char", "-fno-unsigned-char") },
			func() error { return b.compile(of(">", ">"), "-fno-signed-char") },
			func() error { return b.compile(of("<", ">")) }, // the option was for one run
			func() error {
				return another(otherFacts, func() error {
					return all(
						func() error { return b.compile(of(">", "<")) },
						func() error { return b.compile(of("<", "<"), "-fsigned-char") },
						func() error {
							return b.compile("#if !defined __CHAR_UNSIGNED__ || defined __WCHAR_UNSIGNED__\n#error macros\n#endif\nint x;\n")
						},
					)
				})
			},
			func() error {
				return another(fixedChar, func() error {
					return all(
						func() error { return b.compile("int x;", "-fsigned-char") },
						func() error { return b.refuses("int x;", "char is signed", "-funsigned-char") })
				})
			},
		)
	}},
	{"half floats", func(b *probeBench) error {
		return all(
			func() error { return b.refuses("_Float16 x;", "") },
			func() error {
				return b.compile("#if defined __FLT16_MAX__ || defined __BFLT16_MAX__\n#error macros\n#endif\nint __fp16;\n")
			},
			func() error {
				return another(otherFacts, func() error {
					return all(
						func() error { return b.compile("_Float16 x = 1.5f16;\n_Static_assert(sizeof x == 2, \"\");\n") },
						func() error { return b.refuses("__fp16 x;", "") },
						func() error { return b.refuses("__bf16 x;", "") })
				})
			},
		)
	}},
	{"bit-field without a name", func(b *probeBench) error {
		const src = "struct s { char a; int : 5; char b; };\n_Static_assert(_Alignof(struct s) == %d, \"\");\nstruct z { char a; int : 0; char b; };\n_Static_assert(_Alignof(struct z) == %[1]d && sizeof(struct z) == %d, \"\");\n"
		return all(
			func() error { return b.compile(fmt.Sprintf(src, 1, 5)) },
			func() error {
				return another(otherFacts, func() error { return b.compile(fmt.Sprintf(src, 4, 8)) })
			})
	}},
	{"macros of a function", func(b *probeBench) error {
		const on = "#if !__probe_turbo__\n#error it is off\n#endif\n"
		const off = "#ifdef __probe_turbo__\n#error it is on\n#endif\n"
		return all(
			func() error {
				return b.compile(off + "#pragma GCC push_options\n#pragma GCC target(\"turbo\")\n" + on + "int x;\n#pragma GCC pop_options\n" + off)
			},
			func() error { return b.compile(on+"#pragma GCC target(\"no-turbo\")\n"+off+"int x;\n", "-mturbo") },
			func() error { return b.compile(on+"int x;\n", "-mno-turbo", "-mturbo") },
			func() error { return b.compile(off + "int x;\n") }) // the option was for one run
	}},
	{"attribute target", func(b *probeBench) error {
		if err := b.refuses("__attribute__((target(\"+crc\"))) void f(void) {}\n", "the probe has no '+crc'"); err != nil {
			return err
		}
		irp, err := b.compiles("__attribute__((target(\"turbo\"))) int f(int x) { return __probe_twice(x); }\nint g(void) { return f(2); }\n")
		if err == nil && len(irp.Funcs) != 2 {
			err = fmt.Errorf("%d functions", len(irp.Funcs))
		}
		return err
	}},
	{"attributes and pragmas", func(b *probeBench) error {
		return all(
			func() error {
				return b.refuses("int x __attribute__((probe_bank(1)));", "attribute 'probe_bank' is not supported")
			},
			func() error { return b.refuses("int x __attribute__((__probe_bank__(1, 2)));", "is not supported") },
			func() error { return b.refuses("[[gnu::probe_bank(1)]] int x;", "is not supported") },
			func() error { return b.refuses("int x __attribute__((probe_bank));", "wrong number of arguments") },
			func() error {
				return b.refuses("int x __attribute__((probe_bank(1, 2, 3)));", "wrong number of arguments")
			},
			func() error {
				text, err := says(func() error {
					return b.compile("#pragma GCC probe x\n#pragma GCC aarch64 y\nvoid f(void) __attribute__((aarch64_vector_pcs));\n", "-Wall")
				})
				if err == nil && (strings.Contains(text, "GCC probe") || !strings.Contains(text, "ignoring '#pragma GCC aarch64'") ||
					!strings.Contains(text, "'aarch64_vector_pcs' attribute directive ignored")) {
					err = fmt.Errorf("the messages are %q", text)
				}
				return err
			})
	}},
	{"frame record", func(b *probeBench) error {
		front := frontForm{resultSize: 4}
		return another(func(t *target) { t.front = otherRecord{front} }, func() error {
			irp, err := b.compiles("void *f(void) { return __builtin_return_address(2); }\n")
			if err != nil {
				return err
			}
			var got []int
			for _, q := range irp.Funcs[0].Quads {
				if q.Op == IRFieldLoad {
					got = append(got, q.Src2.IVal)
				}
			}
			if !slices.Equal(got, []int{-16, -16, -8}) {
				return fmt.Errorf("the offsets are %v", got)
			}
			return nil
		})
	}},
	{"builtins", func(b *probeBench) error {
		return all(
			func() error {
				return b.runs("#include <probeintrin.h>\nint main(void) { return PROBE_TWICE(4) + __probe_twice(1); }\n", 10)
			},
			func() error {
				return b.refuses("int f(void) { return __builtin_probe_twice(); }\n", "has one argument")
			},
			func() error {
				return b.refuses("int f(void) { return __builtin_probe_thrice(1); }\n", "unsupported builtin '__builtin_probe_thrice'")
			},
			func() error { return b.refuses("#include <arm_neon.h>\nint x;\n", "") },
			func() error { return b.refuses("int f(int x) { int32x4_t v; return x; }\n", "") })
	}},
	{"machine options", func(b *probeBench) error {
		return all(
			func() error { return b.refuses("int x;", "-mstrict-align", "-mstrict-align") },
			func() error { return b.refuses("int x;", "-mcpu=cortex-a53", "-mcpu=cortex-a53") })
	}},
}

// otherRecord has the frame record below the frame pointer, as RISC-V does.
type otherRecord struct{ frontForm }

func (otherRecord) frameRecord() (caller, ret int) { return -16, -8 }

// TestProbeFront runs the cases above. None waits for anything.
func TestProbeFront(t *testing.T) {
	for _, c := range probeFrontMoreCases {
		t.Run(c.name, func(t *testing.T) {
			var err error
			withProbe(func() { err = c.run(&probeBench{t, t.TempDir()}) })
			if err != nil {
				t.Error(err)
			}
		})
	}
}
