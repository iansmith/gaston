package main

import (
	"bytes"
	"debug/elf"
	"slices"
	"strings"
	"testing"
)

// oddCode is a code generator with functions of odd lengths, which refer to
// symbols at any offset and with addends, unlike those of AArch64.
type oddCode struct{ codeArch }

func (oddCode) genCode(in *codeInput) (*codeResult, error) {
	res := &codeResult{align: 1, labels: map[string]uint64{}, ends: map[string]uint64{}, used: map[string]bool{}}
	for _, fn := range in.funcs {
		res.labels[funcLabel(fn.Name)] = uint64(len(res.text))
		for _, q := range fn.Quads {
			res.text = append(res.text, byte(q.Op))
			ref := codeRef{off: uint64(len(res.text)), rtype: 40, addend: -4, name: q.Extra}
			switch q.Op {
			case IRLabel:
				res.labels[codeLabel(fn.Name, q.Extra)] = uint64(len(res.text))
				continue
			case IRCall:
				ref.kind = refCall
			case IRFuncAddr:
				ref.kind = refFunc
			case IRStrAddr:
				ref.kind = refString
			default:
				used := []IRAddr{q.Src1, q.Src2, q.Dst}
				i := slices.IndexFunc(used, func(a IRAddr) bool { return a.Kind == AddrGlobal })
				if i < 0 {
					continue
				}
				ref.kind, ref.name = refVar, used[i].Name
				res.used[ref.name] = true
			}
			res.refs = append(res.refs, ref)
			res.text = append(res.text, 0, 0, 0, 0)
		}
		res.ends[funcLabel(fn.Name)] = uint64(len(res.text))
	}
	return res, nil
}

// The object writer takes offsets, addends, sizes and the alignment as they
// are, and the names in the order of their uses.
func TestObjectOfOddCode(t *testing.T) {
	const src = `
extern int far;
int one(void), two(void);
int f(int i) {
	static void *const labels[] = {&&a, &&b};
	static const int distance = &&b - &&a;
	goto *labels[i];
a:	return two() + far + distance;
b:	return one();
}
const char *g(void) { int (*p)(void) = one; return p() ? "x" : 0; }
int cold(void) __attribute__((section(".text.cold")));
int cold(void) { return f(two()); }
`
	withTarget(func(t *target) { t.code = oddCode{t.code} }, func() {
		irp := irOf(t, src)
		object, err := genObjectBytes(irp)
		if err != nil {
			t.Fatal(err)
		}
		f, err := elf.NewFile(bytes.NewReader(object))
		if err != nil {
			t.Fatal(err)
		}
		syms, err := f.Symbols()
		if err != nil {
			t.Fatal(err)
		}
		var undefined []string
		for _, s := range syms {
			if s.Section == elf.SHN_UNDEF {
				undefined = append(undefined, s.Name)
			}
		}
		if want := []string{"far", "two", "one"}; !slices.Equal(undefined, want) {
			t.Errorf("undefined symbols %v, want %v", undefined, want)
		}
		labels := map[string]uint64{}
		for _, name := range []string{"", ".text.cold"} {
			in := &codeInput{irp: irp}
			for _, fn := range irp.Funcs {
				if fn.SectionName == name {
					in.funcs = append(in.funcs, fn)
				}
			}
			want, _ := tgt.code.genCode(in)
			if name == "" {
				name, labels = ".text", want.labels
			}
			sec := f.Section(name)
			if text, err := sec.Data(); err != nil || !bytes.Equal(text, want.text) || sec.Addralign != 1 {
				t.Errorf("%s: %x aligned to %d, want %x (%v)", name, text, sec.Addralign, want.text, err)
			}
			for _, s := range syms {
				if elf.ST_TYPE(s.Info) == elf.STT_FUNC && s.Section != elf.SHN_UNDEF && f.Sections[s.Section] == sec &&
					(s.Value != want.labels[s.Name] || s.Value+s.Size != want.ends[s.Name]) {
					t.Errorf("%s: %s is at %d with %d bytes, want %d to %d", name, s.Name, s.Value, s.Size, want.labels[s.Name], want.ends[s.Name])
				}
			}
			rela, err := f.Section(".rela" + name).Data()
			if err != nil || len(rela) != 24*len(want.refs) || len(rela) == 0 {
				t.Fatalf("%s: %d bytes of relocations for %d (%v)", name, len(rela), len(want.refs), err)
			}
			for i, ref := range want.refs {
				r := rela[24*i:]
				info := f.ByteOrder.Uint64(r[8:])
				if f.ByteOrder.Uint64(r) != ref.off || uint32(info) != 40 || int64(f.ByteOrder.Uint64(r[16:])) != -4 || syms[info>>32-1].Name != ref.name {
					t.Errorf("%s: relocation %d is %x, want %+v", name, i, r[:24], ref)
				}
			}
		}
		// A label in data is the section and the offset, and the distance of two
		// is a number.
		rela, err := f.Section(".rela.rodata").Data()
		if err != nil || len(rela) != 48 {
			t.Fatalf("%d bytes of relocations of the labels (%v)", len(rela), err)
		}
		var at []uint64
		for name, off := range labels {
			if strings.HasPrefix(name, codeLabel("f", "user_")) {
				at = append(at, off)
			}
		}
		slices.Sort(at)
		if len(at) != 2 || f.ByteOrder.Uint64(rela[16:]) != at[0] || f.ByteOrder.Uint64(rela[40:]) != at[1] {
			t.Fatalf("the labels are at %v, in data %x", at, rela)
		}
		for _, s := range syms {
			if strings.Contains(s.Name, "distance") {
				data, _ := f.Sections[s.Section].Data()
				if got := f.ByteOrder.Uint32(data[s.Value:]); uint64(got) != at[1]-at[0] {
					t.Errorf("the distance of the labels is %d, want %d", got, at[1]-at[0])
				}
			}
		}
	})
}

// otherOperands has one modifier, "k", the constraint "Q" for registers, and
// keeps three registers for the caller.
type otherOperands struct{ asmOperandRules }

func (o otherOperands) constraint(text string, isOutput bool, output func(string) int) (asmConstraint, string) {
	return o.asmOperandRules.constraint(strings.ReplaceAll(text, "Q", "r"), isOutput, output)
}
func (o otherOperands) text(p asmPlace, modifier byte) (string, bool) {
	if modifier == 'k' {
		modifier = 'w'
	} else if modifier != 0 {
		return "", false
	}
	return o.asmOperandRules.text(p, modifier)
}
func (otherOperands) preserved(reg int) bool { return reg == 3 || reg == 12 || reg == 15 }

type otherOperandsAsm struct{ asmArch }

func (a otherOperandsAsm) operands() asmOperandRules { return otherOperands{a.asmArch.operands()} }

// The modifiers, the constraints that only memory meets and the number of
// preserved registers are the target's.
func TestOperandRulesOfTarget(t *testing.T) {
	check := func(modifiers string, memory bool, preserved int) {
		t.Helper()
		for m := byte('A'); m <= 'z'; m++ {
			if isAsmModifier(m) != (strings.IndexByte(modifiers, m) >= 0) {
				t.Errorf("modifier %c: %v", m, isAsmModifier(m))
			}
		}
		if onlyMemory('Q') != memory || !onlyMemory('m') || onlyMemory('r') || onlyMemory('g') || onlyMemory(',') {
			t.Errorf("Q is for memory: %v, m: %v, r: %v, g: %v", onlyMemory('Q'), onlyMemory('m'), onlyMemory('r'), onlyMemory('g'))
		}
		if n := preservedRegs(); n != preserved {
			t.Errorf("%d preserved registers, want %d", n, preserved)
		}
	}
	check("lxwcabhsdq", true, 18)
	withTarget(func(t *target) { t.asm = otherOperandsAsm{t.asm} }, func() { check("k", false, 3) })
}
