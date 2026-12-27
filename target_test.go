package main

import (
	"bytes"
	"debug/elf"
	"encoding/binary"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The option --target= gives the output of no option for every name of the
// default target, wherever it stands and whatever else is said.
func TestTargetOption(t *testing.T) {
	gaston := driverBin(t)
	dir := tree(t, map[string]string{
		"a.c": "#include <stdarg.h>\nint put(const char *, ...);\n_Thread_local int n;\n" +
			"int sum(int k, ...) { va_list l; va_start(l, k); int s = n; while (k--) s += va_arg(l, int); va_end(l); return put(\"%d\", s); }\n",
		"b.s": ".text\n.globl f\nf: adrp x0, g\n add x0, x0, :lo12:g\n ret\n",
	})
	object := func(args ...string) string {
		t.Helper()
		out := filepath.Join(dir, "x.o")
		os.Remove(out)
		r := runIn(t, dir, gaston, append(args, "-o", "x.o")...)
		data, err := os.ReadFile(out)
		if r.status != 0 || err != nil {
			t.Fatalf("%q: status %d, %v: %s", args, r.status, err, r.stderr)
		}
		return r.stdout + r.stderr + string(data)
	}
	for _, name := range []string{"aarch64-linux-musl", "aarch64-linux-gnu", "aarch64"} {
		option := "--target=" + name
		for _, args := range [][]string{{"-c", "a.c"}, {"-c", "-fPIC", "-march=armv8.2-a+lse", "a.c"}, {"-c", "b.s"}} {
			want := object(args...)
			if object(append([]string{option}, args...)...) != want || object(append(args[:len(args):len(args)], option)...) != want {
				t.Errorf("%s changes the object of %q", option, args)
			}
		}
		for _, args := range [][]string{{"-dumpmachine"}, {"-dumpmachine", "-musl"}, {"-print-multiarch"}, {"--version"}, {"-v"},
			{"-E", "-dM", "-x", "c", os.DevNull}} {
			want, got := runIn(t, dir, gaston, args...), runIn(t, dir, gaston, append([]string{option}, args...)...)
			if got != want || want.status != 0 {
				t.Errorf("%s changes the answer to %q: %+v, without it %+v", option, args, got, want)
			}
		}
	}
}

func TestTargetOptionRefused(t *testing.T) {
	gaston := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int x;\n"})
	const known = "; the targets are aarch64-linux-musl, aarch64-linux-gnu, aarch64\n"
	for _, c := range []struct{ args, name string }{
		{"--target=x86_64-linux-gnu -c a.c", "x86_64-linux-gnu"},
		{"--target= -c a.c", ""},
		{"--target=aarch64 --target=arm -c a.c", "arm"},
		{"-dumpmachine --target=riscv64-linux-musl", "riscv64-linux-musl"},
	} {
		want := "gaston: error: unknown target '" + c.name + "' in '--target=" + c.name + "'" + known
		if r := runIn(t, dir, gaston, strings.Fields(c.args)...); r.status != 1 || r.stdout != "" || r.stderr != want {
			t.Errorf("%s: %+v, want %q", c.args, r, want)
		}
	}
	// The target of before stays, for who goes on in the same process.
	if _, err := parseArgs([]string{"--target=vax"}); err == nil || tgt != targets[0] {
		t.Errorf("after a target that is not known: %v, %v", tgt, err)
	}
	// It is not one as the value of another option, nor without its value.
	if r := runIn(t, dir, gaston, "-c", "a.c", "-MF", "--target=vax", "-MD"); r.status != 0 {
		t.Errorf("as a file name: %+v", r)
	}
	if r := runIn(t, dir, gaston, "-c", "a.c", "--target", "aarch64"); r.status != 1 || !strings.Contains(r.stderr, "unrecognized command-line option '--target'") {
		t.Errorf("--target: %+v", r)
	}
}

// genCode, which the object writer does not call yet, gives the code and the
// relocations that the object has.
func TestCodeResult(t *testing.T) {
	const src = `
extern int ext, weak __attribute__((weak));
_Thread_local int here;
extern _Thread_local int there;
int far(int, ...), other(void), cold(void) __attribute__((section(".text.cold")));
static int local(int x) { return x + 1; }
int cold(void) { return local(ext); }
const char *text(int i) { static const char *const t[] = {"a", "bc"}; return i ? t[i] : "none"; }
int main(void) {
	static void *const labels[] = {&&one, &&two};
	int (*p)(void) = other;
	double d = ext * 1.5;
	if (d > 2) goto *labels[ext & 1];
one:	here += there + weak + cold();
two:	return far(local(here), "x", text(1), p, d) + p();
}
`
	for _, mode := range []struct {
		name string
		pic  picKind
	}{{"plain", picNone}, {"PIC", picPIC}} {
		t.Run(mode.name, func(t *testing.T) {
			defer func(m picKind) { picMode = m }(picMode)
			picMode = mode.pic
			irp := irOf(t, src)
			var object bytes.Buffer
			if err := genObjectTo(irp, &object); err != nil {
				t.Fatal(err)
			}
			f, err := elf.NewFile(bytes.NewReader(object.Bytes()))
			if err != nil {
				t.Fatal(err)
			}
			checkCodeResult(t, irp, f, ".text", "")
			checkCodeResult(t, irp, f, ".text.cold", ".text.cold")
		})
	}
}

func checkCodeResult(t *testing.T, irp *IRProgram, f *elf.File, section, name string) {
	t.Helper()
	in := &codeInput{irp: irp, refs: newSymbolRefs(irp), local: map[string]bool{}}
	for _, fn := range irp.Funcs {
		if fn.SectionName == name {
			in.funcs = append(in.funcs, fn)
			in.local[fn.Name] = fn.IsStatic || in.refs.bindsHere(fn.Name, true)
		}
	}
	res, err := tgt.code.genCode(in)
	if err != nil {
		t.Fatal(err)
	}
	sec := f.Section(section)
	want, err := sec.Data()
	if err != nil || !bytes.Equal(res.text, want) || res.align != sec.Addralign {
		t.Errorf("%s: %d bytes aligned to %d, the object has %d aligned to %d (%v)", section, len(res.text), res.align, len(want), sec.Addralign, err)
	}
	syms, err := f.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range syms {
		if elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Section != elf.SHN_UNDEF && f.Sections[s.Section] == sec {
			if at, ok := res.labels[funcLabel(s.Name)]; !ok || at != s.Value || res.ends[funcLabel(s.Name)] != s.Value+s.Size {
				t.Errorf("%s: %s is at %d to %d, in the object at %d with %d bytes", section, s.Name, at, res.ends[funcLabel(s.Name)], s.Value, s.Size)
			}
		}
	}
	rela, err := f.Section(".rela" + section).Data()
	if err != nil || len(rela) != 24*len(res.refs) || len(rela) == 0 {
		t.Fatalf("%s: %d relocations, the object has %d (%v)", section, len(res.refs), len(rela)/24, err)
	}
	for i, ref := range res.refs {
		r := rela[24*i:]
		off, info, addend := f.ByteOrder.Uint64(r), f.ByteOrder.Uint64(r[8:]), int64(f.ByteOrder.Uint64(r[16:]))
		sym := syms[info>>32-1].Name
		if off != ref.off || uint32(info) != ref.rtype || addend != ref.addend || sym != ref.name {
			t.Errorf("%s: relocation %d is %+v, in the object %d %s %s%+d", section, i, ref, off, tgt.link.relocName(uint32(info)), sym, addend)
		}
	}
}

// Every routine makes code, defines the labels that it says and refers to no
// function that it does not say.
func TestTargetRoutines(t *testing.T) {
	for set := routinesDefault; set <= routinesHelpers; set++ {
		for _, needs := range []routineNeeds{{}, {noStart: true}, {threads: true, environ: true, flag: true, dynamic: true}} {
			routines := tgt.link.routines(set, needs)
			if len(routines) == 0 {
				t.Errorf("set %d is empty", set)
			}
			for _, r := range routines {
				res, err := r.code()
				if err != nil {
					t.Errorf("%s: %v", r.name, err)
					continue
				}
				for i, name := range append(append([]string{r.name}, r.aliases...), r.inner...) {
					if at, ok := res.labels[name]; !ok || i <= len(r.aliases) && at != 0 {
						t.Errorf("%s: %s is at %d, %v", r.name, name, at, ok)
					}
				}
				for _, ref := range res.refs {
					switch ref.kind {
					case refCall:
						if !slices.Contains(r.refs, ref.name) {
							t.Errorf("%s calls %s and does not say so", r.name, ref.name)
						}
					case refSlot:
						if !slices.Contains(r.slots, ref.name) {
							t.Errorf("%s has the slot of %s and does not say so", r.name, ref.name)
						}
					case refVar:
						array := strings.HasPrefix(ref.name, "__") && strings.Contains(ref.name, "_array_")
						if !array && !slices.Contains([]string{sbrkGlobalName, tpGlobalName, "_DYNAMIC", "environ", r.flag}, ref.name) {
							t.Errorf("%s refers to %s, which nobody supplies", r.name, ref.name)
						}
					default:
						t.Errorf("%s: a reference of kind %d to %s", r.name, ref.kind, ref.name)
					}
				}
				for ref, within := range r.fallback {
					if _, ok := res.labels[within]; !ok || !slices.Contains(r.refs, ref) {
						t.Errorf("%s: %s stands in for %s", r.name, within, ref)
					}
				}
				if r.fallback["main"] != "" && !needs.noStart {
					t.Errorf("%s does without main", r.name)
				}
			}
		}
	}
}

// The forms of a relocation, with the words that the linker makes of them.
func TestTargetApply(t *testing.T) {
	const (
		adrp = 0x90000000 // adrp x0, .
		ldr  = 0xf9400000 // ldr x0, [x0]
		ldr1 = 0xf9400001 // ldr x1, [x0]
		add  = 0x91000000 // add x0, x0, #0
		bl   = 0x94000000
		blr  = 0xd63f0020 // blr x1
		cbz  = 0xb4000000
		nop  = 0xd503201f
	)
	for _, c := range []struct {
		insn, rtype   uint32
		form          linkForm
		target, place uint64
		want          uint32
	}{
		{bl, rAArch64Call26, formGiven, 0x400100, 0x400000, bl | 0x40},
		{bl, rAArch64Call26, formNothing, 0, 0x400000, nop},
		{cbz, rAArch64CondBr19, formNothing, 0, 0x400000, cbz | 1<<5},
		{adrp, rAArch64AdrPrelPgHi21, formGiven, 0x403010, 0x400ffc, adrp | 3<<29},
		{adrp, rAArch64AdrPrelPgHi21, formNothing, 0, 1 << 40, 0xd2800000},
		{adrp, rAArch64AdrGotPage, formGiven, 0x401010, 0x400000, adrp | 1<<29},
		{ldr, rAArch64Ld64GotLo12NC, formGiven, 0x401010, 0x400000, ldr | 2<<10},
		{ldr, rAArch64Ld64GotLo12NC, formDirect, 0x401011, 0x400000, add | 0x11<<10},
		{ldr, rAArch64Ld64GotPage15, formGiven, 0x402010, 0x401ff0, ldr | (0x1010>>3)<<10},
		{ldr, rAArch64TLSIELd64Lo12NC, formGiven, 0x401010, 0x400000, ldr | 2<<10},
		{adrp, rAArch64TLSIEAdrPage21, formTPLocal, 0x50020, 0x400000, 0xd2a00000 | 5<<5},
		{ldr, rAArch64TLSIELd64Lo12NC, formTPLocal, 0x50020, 0x400000, 0xf2800000 | 0x20<<5},
		{ldr1, rAArch64TLSDescLd64Lo12, formGiven, 0x401010, 0x400000, ldr1 | 2<<10},
		{ldr1, rAArch64TLSDescLd64Lo12, formTPSlot, 0x401010, 0x400000, ldr | 2<<10},
		{add, rAArch64TLSDescAddLo12, formGiven, 0x401010, 0x400000, add | 0x10<<10},
		{add, rAArch64TLSDescAddLo12, formTPSlot, 0x401010, 0x400000, nop},
		{blr, rAArch64TLSDescCall, formGiven, 0x401010, 0x400000, blr},
		{blr, rAArch64TLSDescCall, formTPSlot, 0x401010, 0x400000, nop},
		{add, rAArch64TLSLEAddHi12, formGiven, 0x5010, 0x400000, add | 5<<10},
	} {
		text := binary.LittleEndian.AppendUint32([]byte{1, 2, 3, 4}, c.insn)
		use := relocUse{rtype: c.rtype, form: c.form}
		if ok, covers := tgt.link.canApply(text, 4, use); !ok || covers != 0 {
			t.Errorf("%s: form %d cannot be applied", tgt.link.relocName(c.rtype), c.form)
		}
		// The same with a part of the value as the addend.
		for _, use.addend = range []int64{0, 8, -16} {
			binary.LittleEndian.PutUint32(text[4:], c.insn)
			err := tgt.link.apply(text, 4, use, c.place, c.target-uint64(use.addend))
			if got := binary.LittleEndian.Uint32(text[4:]); err != nil || got != c.want || !bytes.Equal(text[:4], []byte{1, 2, 3, 4}) {
				t.Errorf("%s of %#x in form %d: %#x, want %#x (%v)", tgt.link.relocName(c.rtype), c.insn, c.form, got, c.want, err)
			}
		}
	}
	// No GOT slot is left out for a load that could not be changed.
	for _, use := range []relocUse{{rAArch64Ld64GotPage15, formDirect, 0}, {rAArch64Abs64, formNothing, 0}, {512, formTPLocal, 0}} {
		if ok, _ := tgt.link.canApply(nil, 0, use); ok {
			t.Errorf("%+v, a form that no code has, can be applied", use)
		}
	}
	var far relocRange
	if err := tgt.link.apply(make([]byte, 4), 0, relocUse{rtype: rAArch64Prel32}, 1<<33, 0); !errors.As(err, &far) || far != -1<<33 {
		t.Errorf("a distance of 8 GiB in 4 bytes: %v", err)
	}
}

// What the assembler and the linker ask of classify, for every type that an
// object can have.
func TestTargetClassify(t *testing.T) {
	for typ := uint32(0); typ < 1024; typ++ {
		info := tgt.link.classify(typ)
		inCode := isInsnReloc(typ) || typ == rAArch64Ld64GotPage15 || typ == rAArch64Abs64
		if info.code != inCode || info.plain != (typ == rAArch64Abs64 || typ == rAArch64Prel32) || (info.class != relocUnknown) != (info.code || info.plain) {
			t.Errorf("%s: %+v", tgt.link.relocName(typ), info)
		}
		if info.thread != (typ >= 512 && typ <= 573) || info.class != relocUnknown && info.thread != isTPRel(typ) {
			t.Errorf("%s: thread-local is %v", tgt.link.relocName(typ), info.thread)
		}
	}
}

// withTarget runs f for a target that differs from the default as change says.
func withTarget(change func(t *target), f func()) {
	defer func(t *target) { tgt = t }(tgt)
	t := *tgt
	tgt = &t
	change(&t)
	f()
}

// fewRegisters has the constraints "a" and "D" of x86-64, which mean one
// register each.
type fewRegisters struct{ asmOperandRules }

func (r fewRegisters) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	for letter, reg := range map[string]int{"a": 0, "D": 7} {
		if plain := strings.TrimLeft(text, "=+"); plain == letter {
			c, err := r.asmOperandRules.constraint(strings.Replace(text, letter, "r", 1), isOutput, output)
			c.alts[0].among = []int{reg}
			return c, err
		}
	}
	return r.asmOperandRules.constraint(text, isOutput, output)
}

type fewRegistersAsm struct{ asmArch }

func (a fewRegistersAsm) operands() asmOperandRules { return fewRegisters{a.asmArch.operands()} }

func TestConstraintOfOneRegister(t *testing.T) {
	withTarget(func(t *target) { t.asm = fewRegistersAsm{t.asm} }, func() {
		for _, c := range []struct {
			src, failed string
			regs        []int
		}{
			{`asm("nop" : "=r"(x) : "D"(y), "r"(z), "a"(x));`, "", []int{1, 7, 2, 0}},
			{`asm("nop" : "=a"(x) : "0"(y), "r"(z));`, "", []int{0, 0, 1}},
			{`asm("nop" : "=a"(x) : "a"(y));`, "not enough registers", nil},
			{`asm("nop" : "=r"(x) : "a"(y) : "x0");`, "not enough registers", nil},
			{`register long v asm("x3") = 1; asm("nop" : : "a"(v));`, "the variable is in register 'x3'", nil},
			{`register long v asm("x7") = 1; asm("nop" : : "D"(v), "r"(x));`, "", []int{7, 0}},
		} {
			lex := newLexer("void f(long x, long y, long z) { "+c.src+" }", "test.c")
			yyParse(lex)
			err := semCheck(lex.result, false)
			var stmt *asmStmt
			var find func(n *Node)
			find = func(n *Node) {
				if n == nil {
					return
				}
				if n.Kind == KindAsm {
					stmt = n.Asm
				}
				for _, c := range n.Children {
					find(c)
				}
			}
			find(lex.result)
			if stmt == nil {
				t.Fatalf("%s: no asm (%v)", c.src, err)
			}
			var regs []int
			for _, p := range stmt.place {
				regs = append(regs, p.reg)
			}
			if c.failed == "" && (stmt.failed != "" || !slices.Equal(regs, c.regs)) || !strings.Contains(stmt.failed, c.failed) {
				t.Errorf("%s: %q, registers %v, want %q, %v", c.src, stmt.failed, regs, c.failed, c.regs)
			}
		}
	})
}

type otherVAList struct {
	frontArch
	typ *CType
	def *StructDef
}

func (o otherVAList) vaList() (*CType, *StructDef) { return o.typ, o.def }

// The front end takes the type of va_list from the target, and goes without a
// structure for it. That it uses such a list right is another matter.
func TestVAListOfTarget(t *testing.T) {
	_, def := tgt.front.vaList()
	for _, c := range []struct {
		other otherVAList
		size  int64
	}{
		{otherVAList{typ: ptrCType(leafCType(TypeVoid))}, 8},
		{otherVAList{typ: arrayCType(structCType(vaListTag), 1), def: def}, 32},
	} {
		withTarget(func(t *target) { c.other.frontArch = t.front; t.front = c.other }, func() {
			irp := irOf(t, "typedef __builtin_va_list list; long size = sizeof(list); struct s { list l; char c; }; long after = sizeof(struct s);")
			for i, want := range []int64{c.size, c.size + 8} {
				if got := binary.LittleEndian.Uint64(irp.Globals[i].InitData); int64(got) != want {
					t.Errorf("%v: size %d of %s, want %d", c.other.typ, got, irp.Globals[i].Name, want)
				}
			}
		})
	}
}
