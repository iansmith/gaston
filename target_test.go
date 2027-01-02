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
	for _, name := range []string{"aarch64-linux-gnu", "aarch64"} {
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
	for _, args := range []string{"--target=x86_64-linux-gnu -c a.c", "--target= -c a.c", "--target=aarch64 --target=arm -c a.c", "-dumpmachine --target=riscv64-linux-musl"} {
		if r := runIn(t, dir, gaston, strings.Fields(args)...); r.status != 1 || r.stdout != "" || !strings.Contains(r.stderr, "target") {
			t.Errorf("%s: %+v", args, r)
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
	if r := runIn(t, dir, gaston, "--target", "aarch64-linux-musl", "-dumpmachine"); r.status != 0 || r.stdout != "aarch64-linux-musl\n" {
		t.Errorf("--target: %+v", r)
	}
}

// genCode gives the code and the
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
			if _, err := genObjectTo(irp, &object); err != nil {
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
			routines := runtimeRoutines(set, needs)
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

func (r fewRegisters) constraintLetter(a *asmAlt, ch byte) {
	switch ch {
	case 'a':
		a.reg, a.among = true, []int{0}
	case 'D':
		a.reg, a.among = true, []int{7}
	default:
		r.asmOperandRules.constraintLetter(a, ch)
	}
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

// A second layout may give an expression a different value. Resolving
// either operand must leave its expression available for the next pass.
func TestAsmResolveAgain(t *testing.T) {
	a, b := &asmExpr{n: 3}, &asmExpr{n: 4}
	ops := []asmOpnd{{expr: a}, {expr: b}}
	insn := arm64Insn{asmInst: asmInst{ops: ops}, read: ops}
	for j := int64(0); j < 2; j++ {
		if err := insn.resolve(); err != nil {
			t.Fatal(err)
		}
		if insn.ops[0].imm != a.n || insn.ops[1].imm != b.n || insn.asmInst.pending() {
			t.Fatalf("pass %d: %+v", j, insn.ops)
		}
		a.n++
		b.n++
	}
}

// TestPlainCharOptionForTarget verifies -f[un]signed-char is evaluated against
// the target's system facts (e.g. macOS signed char) and selectedTarget honors
// GASTON_TARGET when no explicit --target= or -musl is given.
func TestPlainCharOptionForTarget(t *testing.T) {
	var saved []func()
	keep(&saved, &tgt)
	keep(&saved, &targetSystem)
	keep(&saved, &useLongDouble64)
	keep(&saved, &macosMin)
	keep(&saved, &macHeaders)
	keep(&saved, &noStdInc)
	keep(&saved, &warnWideFormats)
	keep(&saved, &picMode)
	keep(&saved, &picLevel)
	keep(&saved, &noPLT)
	keep(&saved, &defaultVisibility)
	keep(&saved, &tlsModelOption)
	keep(&saved, &floatingOptions)
	keep(&saved, &ofast)
	restore := func() {
		for _, fn := range saved {
			fn()
		}
		tgt.front.reset()
	}
	defer restore()

	if _, err := parseArgs([]string{"--target=arm64-apple-macos", "-fsigned-char", "a.c"}); err != nil {
		t.Fatalf("macOS -fsigned-char failed: %v", err)
	}
	if !tgt.facts.charSigned {
		t.Errorf("macOS -fsigned-char: charSigned = false, want true")
	}
	if _, err := parseArgs([]string{"--target=arm64-apple-macos", "-funsigned-char", "a.c"}); err == nil || !strings.Contains(err.Error(), "char is signed") {
		t.Errorf("macOS -funsigned-char: err = %v, want 'char is signed'", err)
	}
	if _, err := parseArgs([]string{"--target=arm64-apple-macos", "-fsigned-char-bogus", "a.c"}); err == nil || !strings.Contains(err.Error(), "unrecognized command-line option") {
		t.Errorf("macOS -fsigned-char-bogus: err = %v, want unrecognized option", err)
	}
	restore()

	withProbe(func() {
		t.Setenv(targetVariable, "probe-linux-gnu")
		if _, err := parseArgs([]string{"-mturbo", "a.c"}); err != nil {
			t.Fatalf("GASTON_TARGET=probe-linux-gnu -mturbo failed: %v", err)
		}
		if tgt.name != "probe" || !probeOption.turbo {
			t.Errorf("got target %q turbo=%v, want probe true", tgt.name, probeOption.turbo)
		}
		// -musl ignores GASTON_TARGET and selects the default Linux target.
		if _, err := parseArgs([]string{"-musl", "-march=armv8-a", "a.c"}); err != nil {
			t.Fatalf("-musl with GASTON_TARGET=probe-linux-gnu failed: %v", err)
		}
		if tgt.name != targets[0].name {
			t.Errorf("-musl selected %q, want %q", tgt.name, targets[0].name)
		}
	})
}

// TestEHRecordsEncodedSize verifies ehRecords uses encodedSize (rejecting
// invalid DW_EH_PE_aligned / signed-absptr personality encodings).
func TestEHRecordsEncodedSize(t *testing.T) {
	makeCIE := func(personEnc byte) []byte {
		body := []byte{
			0, 0, 0, 0, // CIE_id = 0
			1,                 // version = 1
			'z', 'P', 'R', 0, // augmentation
			1,    // code_alignment_factor
			0x78, // data_alignment_factor (-8)
			30,   // return_address_register
			11,   // aug data length
			personEnc,
			0, 0, 0, 0, 0, 0, 0, 0, // 8-byte personality placeholder
			0x1b, // R encoding
		}
		rec := make([]byte, 4+len(body))
		binary.LittleEndian.PutUint32(rec, uint32(len(body)))
		copy(rec[4:], body)
		return append(rec, 0, 0, 0, 0) // terminator
	}
	for _, enc := range []byte{0x08, 0x50} {
		if _, err := ehRecords(makeCIE(enc), func(ehCIE) bool { return true }, func(int, int) {}); !errors.Is(err, errEHUnread) {
			t.Errorf("personality encoding %#x: err = %v, want errEHUnread", enc, err)
		}
	}
}

// TestDynLinkerClearsStaleFlag verifies selectRoutines clears l.flag if a later
// object defines the helper flag symbol.
func TestDynLinkerClearsStaleFlag(t *testing.T) {
	flag := selectHelpers(nil).flag
	if flag == "" {
		t.Skip("target has no helper flag")
	}
	refObj := &objFile{syms: []lnkSym{{name: flag, secName: "", binding: elf.STB_GLOBAL}}}
	defObj := &objFile{syms: []lnkSym{{name: flag, secName: ".bss", binding: elf.STB_GLOBAL}}}
	l := &dynLinker{d: &dynOptions{kind: kindExec}, objs: []*objFile{refObj}}
	l.selectRoutines(nil)
	if l.flag == nil {
		t.Fatal("expected linker to supply helper flag when undefined")
	}
	l.objs = append(l.objs, defObj)
	l.selectRoutines(nil)
	if l.flag != nil {
		t.Errorf("expected l.flag to be cleared after object defines %q", flag)
	}
}

// TestLinkTextAddObjectsAlignsAddress verifies addObjects pads to an aligned
// virtual address (t.end()) rather than slice length.
func TestLinkTextAddObjectsAlignsAddress(t *testing.T) {
	lt := linkText{base: 2}
	lt.addObjects([]*objFile{{textAlign: 1, textData: []byte{0x11}}}, 0)
	if lt.end()%tgt.codeAlign != 0 {
		t.Errorf("t.end() = %d, not aligned to codeAlign=%d (len=%d)", lt.end(), tgt.codeAlign, len(lt.bytes))
	}
}

// TestDwBregExtended verifies dwBreg uses DW_OP_breg0..31 for regs < 32 and
// DW_OP_bregx for regs >= 32.
func TestDwBregExtended(t *testing.T) {
	if got, want := dwBreg(29, -16), []byte{dwOpBreg0 + 29, 0x70}; !bytes.Equal(got, want) {
		t.Errorf("dwBreg(29, -16) = %x, want %x", got, want)
	}
	if got, want := dwBreg(32, -16), []byte{dwOpBregx, 32, 0x70}; !bytes.Equal(got, want) {
		t.Errorf("dwBreg(32, -16) = %x, want %x", got, want)
	}
	if got, want := dwBreg(64, 8), []byte{dwOpBregx, 64, 8}; !bytes.Equal(got, want) {
		t.Errorf("dwBreg(64, 8) = %x, want %x", got, want)
	}
}

type restrictedAtomics struct{ targetFeatures }

func (restrictedAtomics) atomics() (cas, lockFree int) { return 4, 4 }

type restrictedAtomicsFront struct{ frontArch }

func (f restrictedAtomicsFront) features() targetFeatures {
	return restrictedAtomics{f.frontArch.features()}
}

// TestAtomicSizedAndFlagLockFree verifies sized __atomic_*_{1,2,4,8} and
// flag atomics respect targetFeatures.atomics() lockFree mask.
func TestAtomicSizedAndFlagLockFree(t *testing.T) {
	withTarget(func(t *target) { t.front = restrictedAtomicsFront{t.front} }, func() {
		for _, src := range []string{
			"unsigned long f(unsigned long *p) { return __atomic_load_8(p, 5); }\n",
			"void f(unsigned long *p) { __atomic_store_8(p, 1, 5); }\n",
			"int f(char *p) { return __atomic_test_and_set(p, 5); }\n",
			"void f(char *p) { __atomic_clear(p, 5); }\n",
		} {
			if err := semcheckError(src); err == nil || !strings.Contains(err.Error(), "libatomic") {
				t.Errorf("%q: err = %v, want libatomic error", src, err)
			}
		}
	})
}

func semcheckError(src string) error {
	pp := newPreprocessor(nil, nil)
	out, err := pp.Preprocess(src, "t.c")
	if err != nil {
		return err
	}
	lex := newLexer(out, "t.c")
	yyParse(lex)
	if lex.errors > 0 {
		return errors.New(lex.firstError)
	}
	return semCheck(lex.result, false)
}

// TestBuildFrameParamSlots verifies buildFrame matches irgen's parameter-slot
// placement even when tgt.stack.slot != 8.
func TestBuildFrameParamSlots(t *testing.T) {
	irp := irOf(t, "long f(long a, __int128 b) { return a + (long)b; }\n")
	fn := irp.Funcs[0]
	withTarget(func(t *target) { t.stack.slot = 16 }, func() {
		fr := buildFrame(fn)
		if _, hasKind := fr.kind["b"]; hasKind {
			t.Errorf("slot=16: 16-byte param 'b' should not have stale scalar kind")
		}
		if !fr.isArrBase["b"] {
			t.Errorf("slot=16: 16-byte param 'b' missing from isArrBase")
		}
		if fr.offsets["b"] == fr.offsets["a"] {
			t.Errorf("slot=16: params 'a' and 'b' share offset %d", fr.offsets["a"])
		}
	})
	withTarget(func(t *target) { t.stack.slot = 4 }, func() {
		fr := buildFrame(fn)
		if _, ok := fr.offsets["a"]; !ok {
			t.Errorf("slot=4: 8-byte param 'a' missing from frame offsets")
		}
	})
}

// TestMacOSUnsupportedSVEHeader verifies #include <arm_sve.h> still reports
// the SVE unsupported-header error on macOS.
func TestMacOSUnsupportedSVEHeader(t *testing.T) {
	dir := tree(t, map[string]string{"t.c": "#include <arm_sve.h>\n"})
	r := runIn(t, dir, driverBin(t), "--target=arm64-apple-macos", "-E", "t.c")
	if r.status == 0 || !strings.Contains(r.stderr, "SVE intrinsics are not supported") {
		t.Errorf("macOS #include <arm_sve.h>: status=%d stderr=%q, want SVE unsupported diagnostic", r.status, r.stderr)
	}
}

// TestCFIStartProcOffset verifies .cfi_startproc initializes fr.offset from
// tgt.asm.cfi().cfaOffset when not 'simple'.
func TestCFIStartProcOffset(t *testing.T) {
	withProbe(func() {
		src, bad := newAsmSource("t.s", ".text\n.globl f\nf:\n.cfi_startproc\n.insn 0\n.cfi_adjust_cfa_offset 8\n.insn 0\n.cfi_endproc\n", formatELF)
		if bad != nil {
			t.Fatal(bad)
		}
		obj, msg := assembleObject(src, false)
		if obj == nil {
			t.Fatal(msg)
		}
		f, err := elf.NewFile(bytes.NewReader(obj))
		if err != nil {
			t.Fatal(err)
		}
		eh, err := f.Section(".eh_frame").Data()
		if err != nil {
			t.Fatal(err)
		}
		// probeCFI has cfaOffset=8, so .cfi_adjust_cfa_offset 8 must emit DW_CFA_def_cfa_offset 16.
		if !bytes.Contains(eh, []byte{cfaDefOffset, 16}) {
			t.Errorf(".eh_frame = %x, want DW_CFA_def_cfa_offset 16 (0x0e 0x10)", eh)
		}
	})
}

type opDataAsm struct{ asmArch }

func (opDataAsm) dataReloc(size int, pcrel bool) (uint32, bool) {
	if size == 4 && pcrel {
		return rProbePC32, true
	}
	return probeAsm{}.dataReloc(size, pcrel)
}

type opNearLink struct{ linkArch }

func (opNearLink) classify(rtype uint32) relocInfo {
	if rtype == rProbePC32 {
		return relocInfo{class: relocPC, size: 4, align: 1, plain: true, near: true}
	}
	return probeLink{}.classify(rtype)
}

// TestAsmBSSOperatorAndNearDataReloc verifies @operator in .bss does not panic
// and PC-relative data fixups resolved near write their bytes into the section.
func TestAsmBSSOperatorAndNearDataReloc(t *testing.T) {
	withProbe(func() {
		withTarget(func(t *target) {
			t.syntax.operator = func(op string, size int, _ bool) (uint32, bool) {
				if op == "plt" && size == 4 {
					return rProbePLT32, true
				}
				return 0, false
			}
			t.asm = opDataAsm{t.asm}
			t.link = opNearLink{t.link}
		}, func() {
			src, bad := newAsmSource("bss.s", ".bss\n.long f@plt\n", formatELF)
			if bad != nil {
				t.Fatal(bad)
			}
			obj, msg := assembleObject(src, false)
			if obj == nil {
				t.Fatalf(".bss .long f@plt failed: %s", msg)
			}

			src2, bad := newAsmSource("near.s", ".text\n.local alias\n.weakref alias, target\ntarget:\n.insn 0xaa\n.long alias - .\n", formatELF)
			if bad != nil {
				t.Fatal(bad)
			}
			obj2, msg := assembleObject(src2, false)
			if obj2 == nil {
				t.Fatalf("near weakref .long failed: %s", msg)
			}
			f, err := elf.NewFile(bytes.NewReader(obj2))
			if err != nil {
				t.Fatal(err)
			}
			text, err := f.Section(".text").Data()
			if err != nil {
				t.Fatal(err)
			}
			if len(text) != 5 || int32(binary.LittleEndian.Uint32(text[1:5])) != -1 {
				t.Errorf(".text = %x, want aa ff ff ff ff", text)
			}
		})
	})
}

type narrowRegOperands struct{ asmOperandRules }

func (o narrowRegOperands) constraintLetter(a *asmAlt, ch byte) {
	if ch == 'a' {
		a.reg, a.among = true, []int{0}
		return
	}
	o.asmOperandRules.constraintLetter(a, ch)
}

type narrowRegAsm struct{ asmArch }

func (a narrowRegAsm) operands() asmOperandRules { return narrowRegOperands{a.asmArch.operands()} }

// TestAsmConstraintAnyRegClearsAmong verifies 'r' or 'g' combined with a
// narrow register-class constraint allows any general register.
func TestAsmConstraintAnyRegClearsAmong(t *testing.T) {
	withTarget(func(t *target) { t.asm = narrowRegAsm{t.asm} }, func() {
		for _, text := range []string{"ar", "ra", "ag", "ga", "aX", "Xa"} {
			alts, err := parseConstraint(text, false, func(string) int { return -1 })
			if err != "" || len(alts) != 1 || !alts[0].reg || alts[0].among != nil {
				t.Errorf("%q: alts=%+v err=%q, want reg=true among=nil", text, alts, err)
			}
		}
	})
}

// TestDynDataRelocRejectsAbsPartPIC verifies relocAbsPart in data is rejected
// in -pie and -shared outputs.
func TestDynDataRelocRejectsAbsPartPIC(t *testing.T) {
	withProbe(func() {
		b := &probeBench{t, t.TempDir()}
		s := b.write("p.s", ".text\n.globl _start\n_start:\n.insn 0\n.data\nlocal_sym:\n.quad 1\n.long local_sym\n")
		for _, flag := range []string{"-pie", "-shared"} {
			err := b.probe("-musl", "-nostdlib", flag, "-o", b.path("out_"+flag), s)
			if err == nil || !strings.Contains(err.Error(), "PIC") {
				t.Errorf("%s with relocAbsPart: err = %v, want PIC error", flag, err)
			}
		}
	})
}

// TestLinkTextZeroAlignRoutine verifies addRoutines tolerates res.align == 0.
func TestLinkTextZeroAlignRoutine(t *testing.T) {
	lt := linkText{base: 4}
	err := lt.addRoutines([]linkRoutine{{
		name: "zero_align",
		code: func() (*codeResult, error) {
			return &codeResult{text: []byte{0x1f, 0x20, 0x03, 0xd5}}, nil
		},
	}})
	if err != nil || len(lt.bytes) != 4 {
		t.Fatalf("addRoutines(align=0): err=%v len=%d", err, len(lt.bytes))
	}
}

type probeBankFront struct{ frontArch }

func (f probeBankFront) attribute(name, _ string) (attrSites, string) {
	if name == "probe_bank" {
		return attrOnFunc, ""
	}
	return f.frontArch.attribute(name, "")
}

// TestOwnAttrMixedAndCopy verifies target-owned attributes report errors on
// mixed declarators and invalid copy(...) targets.
func TestOwnAttrMixedAndCopy(t *testing.T) {
	withProbe(func() {
		withTarget(func(t *target) { t.front = probeBankFront{t.front} }, func() {
			for _, src := range []string{
				"__attribute__((probe_bank(1))) int f(void), x;\n",
				"__attribute__((probe_bank(1))) int f(void); struct s { int m __attribute__((copy(f))); };\n",
				"__attribute__((probe_bank(1))) int f(void); typedef int T __attribute__((copy(f)));\n",
				"__attribute__((probe_bank(1))) int f(void); void g(void) { __attribute__((copy(f))) void nested(void) {} }\n",
			} {
				if err := semcheckError(src); err == nil || !strings.Contains(err.Error(), "not supported here") {
					t.Errorf("%q: err = %v, want 'not supported here'", src, err)
				}
			}
		})
	})
}

type noDataRelocAsm struct{ asmArch }

func (noDataRelocAsm) dataReloc(int, bool) (uint32, bool) { return 0, false }

// TestAsmDebugMissingDataReloc verifies asm -g reports an error when the target
// provides no data relocation for debug sections.
func TestAsmDebugMissingDataReloc(t *testing.T) {
	withProbe(func() {
		withTarget(func(t *target) { t.asm = noDataRelocAsm{t.asm} }, func() {
			src, bad := newAsmSource("d.s", ".text\n.globl f\nf:\n.insn 0\n", formatELF)
			if bad != nil {
				t.Fatal(bad)
			}
			out, msg := assembleObject(src, true)
			if out != nil || !strings.Contains(msg, "relocation for debug information") {
				t.Errorf("got out=%v msg=%q, want debug relocation error", out != nil, msg)
			}
		})
	})
}

// TestAsmSameSectionOperatedPCRel verifies PC-relative @operator data
// expressions (e.g. f@plt - .) do not fold away when f is in the same section.
func TestAsmSameSectionOperatedPCRel(t *testing.T) {
	withProbe(func() {
		withTarget(func(t *target) {
			t.syntax.operator = func(op string, size int, pcrel bool) (uint32, bool) {
				if op == "plt" && size == 4 {
					return rProbePLT32, true
				}
				return 0, false
			}
		}, func() {
			for _, tc := range []struct {
				name, src string
			}{
				{"before", ".text\n.globl f\nf:\n.insn 0\n.long f@plt - .\n"},
				{"after", ".text\n.long f@plt - .\n.globl f\nf:\n.insn 0\n"},
				{"same_sym", ".text\n.globl f\nf:\n.long f@plt - f\n"},
				{"diff_before", ".text\na:\n.zero 4\nb:\n.long ext@plt + (b - a)\n"},
				{"diff_after", ".text\n.long ext@plt + (b - a) - .\na:\n.zero 4\nb:\n"},
			} {
				src, bad := newAsmSource(tc.name+".s", tc.src, formatELF)
				if bad != nil {
					t.Fatalf("%s: %v", tc.name, bad)
				}
				obj, msg := assembleObject(src, false)
				if obj == nil {
					t.Fatalf("%s: assemble failed: %s", tc.name, msg)
				}
				f, err := elf.NewFile(bytes.NewReader(obj))
				if err != nil {
					t.Fatalf("%s: %v", tc.name, err)
				}
				rela := f.Section(".rela.text")
				if rela == nil || rela.Size == 0 {
					t.Errorf("%s: expected .rela.text relocation for @plt", tc.name)
				}
			}
			// Invalid operated expressions: subtracted operated symbol or non-symbol LHS.
			for _, badSrc := range []string{
				".text\n.globl f\nf:\n.zero 4\n.long . - f@plt\n",
				".text\n.long 1@plt + f\n",
			} {
				src, bad := newAsmSource("bad.s", badSrc, formatELF)
				if bad != nil {
					t.Fatal(bad)
				}
				if obj, _ := assembleObject(src, false); obj != nil {
					t.Errorf("expected error for %q, but assembly succeeded", badSrc)
				}
			}
		})
	})
}

type overlapRegOperands struct{ asmOperandRules }

func (o overlapRegOperands) constraintLetter(a *asmAlt, ch byte) {
	switch ch {
	case 'q':
		a.reg, a.among = true, []int{0, 1, 2, 3}
		return
	case 'p':
		a.reg, a.among = true, []int{0, 4}
		return
	case 'u':
		a.reg, a.among = true, []int{0, 2}
		return
	case 'v':
		a.reg, a.among = true, []int{0, 1}
		return
	case 'a':
		a.reg, a.among = true, []int{0}
		return
	}
	o.asmOperandRules.constraintLetter(a, ch)
}

type overlapRegAsm struct{ asmArch }

func (a overlapRegAsm) operands() asmOperandRules { return overlapRegOperands{a.asmArch.operands()} }

// TestAsmNarrowConstraintOrder verifies checkAsm finds a valid register
// matching across overlapping narrow register classes and clobbers.
func TestAsmNarrowConstraintOrder(t *testing.T) {
	withTarget(func(t *target) { t.asm = overlapRegAsm{t.asm} }, func() {
		for _, src := range []string{
			`long f(long y) { long x; __asm__("nop" : "=q"(x) : "a"(y)); return x; }` + "\n",
			`long f(long y) { long x; __asm__("nop" : "=p"(x) : "q"(y) : "x1", "x2", "x3"); return x; }` + "\n",
			`long f(long a, long b) { long x; __asm__("nop" : "=u"(x) : "v"(a), "v"(b)); return x; }` + "\n",
		} {
			lex := newLexer(src, "t.c")
			yyParse(lex)
			if lex.errors > 0 {
				t.Fatalf("%s: %s", src, lex.firstError)
			}
			if err := semCheck(lex.result, false); err != nil {
				t.Fatalf("%s: %v", src, err)
			}
			var stmt *asmStmt
			var walk func(*Node)
			walk = func(n *Node) {
				if n == nil {
					return
				}
				if n.Kind == KindAsm {
					stmt = n.Asm
				}
				for _, c := range n.Children {
					walk(c)
				}
			}
			walk(lex.result)
			if stmt == nil || stmt.failed != "" {
				t.Fatalf("%s: asm failed: %v", src, stmt)
			}
			used := map[int]bool{}
			for i, p := range stmt.place {
				if used[p.reg] {
					t.Errorf("%s: duplicate register %d on operand %d", src, p.reg, i)
				}
				used[p.reg] = true
			}
		}
	})
}
