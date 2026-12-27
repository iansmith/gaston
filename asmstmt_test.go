package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestAsmPrograms: asm statements with instructions do what gcc's do. The
// output beside each program is that of gcc -O0 and -O2: packages.c has the
// statements of the packages that gaston builds, operands.c the constraints,
// modifiers and clobbers, system.c the hints, barriers, system registers and
// the flags between the instructions of a template, goto.c the jumps of asm
// goto, empty.c outputs of an empty template and the bits that a tied input
// gives, structures in registers among them, text.c asm at file scope,
// labels, directives and relocations, fp.c operands in SIMD&FP registers,
// regvars.c variables that are bound to registers, platformreg.c one that is
// only read.
func TestAsmPrograms(t *testing.T) {
	requireInterop(t)
	libPath := buildLibgastonc(t)
	for _, name := range []string{"packages", "operands", "system", "text", "fp", "vectors", "regvars", "goto", "empty", "platformreg"} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join("testdata/asm", name+".c")
			data, err := os.ReadFile(filepath.Join("testdata/asm", name+".out"))
			if err != nil {
				t.Fatal(err)
			}
			want := string(data)
			for _, level := range []string{"-O0", "-O2"} {
				if got := gccOutput(t, src, level, "-fno-pie", "-no-pie"); got != want {
					t.Errorf("gcc %s:\n%s\nwant\n%s", level, got, want)
				}
			}
			defer func(old bool) { frameCheck = old }(frameCheck)
			for _, frameCheck = range []bool{false, true} {
				dir := t.TempDir()
				obj, bin := filepath.Join(dir, "p.o"), filepath.Join(dir, "p")
				if err := compileObjPath(src, obj, nil); err != nil {
					t.Fatal(err)
				}
				if err := link(bin, []string{obj, libPath}); err != nil {
					t.Fatal(err)
				}
				if got := runOutput(t, bin); got != want {
					t.Errorf("gaston (frameCheck %v):\n%s\nwant\n%s", frameCheck, got, want)
				}
			}
		})
	}
}

// TestAsmErrors: an asm statement that gaston cannot compile is one error that
// says why. gccToo says that gcc refuses it as well.
func TestAsmErrors(t *testing.T) {
	const no = "asm: "
	const gccToo = true
	bin := driverBin(t)
	for _, tt := range []struct {
		stmt, want string
		gcc        bool
	}{
		// the table
		{`asm("bork #1");`, no + "unknown instruction 'bork' (line 1, column 1 of the template)", gccToo},
		{`asm("nop\n\tisb\n\tnop; svk 0");`, no + "unknown instruction 'svk' (line 3, column 7 of the template)", gccToo},
		{`asm("b 1f");`, no + "there is no label '1' after this (line 1, column 1 of the template)", gccToo},
		{`asm("nop\nb 1b");`, no + "there is no label '1' before this (line 2, column 3 of the template)", gccToo},
		{`asm(".wurd 0");`, no + "unknown directive '.wurd' (line 1, column 1 of the template)", gccToo},
		{`asm("nop\n.if 1\nnop");`, no + "this .if has no .endif (line 2, column 1 of the template)", gccToo},
		{`asm("nop\n.data");`, no + "the statement ends in another section than it begins in (line 1, column 1 of the template)", gccToo},
		{`asm(".pushsection .text\nnop");`, no + "the statement has a .pushsection without .popsection (line 1, column 1 of the template)", false},
		{`asm(".skip later - 4\n.set later, 8");`, no + "the size of the statement depends on what is not known here (line 1, column 1 of the template)", false},
		{`asm("nop\nf: nop");`, no + "symbol 'f' is defined in the C code too (line 2, column 1 of the template)", gccToo},
		{`asm("%0" :: "r"(x));`, no + "unknown instruction 'x0' (line 1, column 1 of the template)", gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "i"(4097));`, no + "'add': immediate 4097 (line 1, column 1 of the template)", gccToo},
		{`asm("nop\n\tadd %w0, %x1, #1" : "=r"(x) : "r"(x));`, no + "'add': these operands are not supported (line 2, column 2 of the template)", gccToo},
		{`asm("ldr %0, [%1, %2" : "=r"(x) : "r"(p), "r"(x));`, no + "an operand is missing (line 1, column 15 of the template)", gccToo},
		{`asm("mov %0, #foo" : "=r"(x));`, no + "'mov': the value of 'foo' is not a constant (line 1, column 1 of the template)", gccToo},
		{`asm("mov %0, #1" "%w1" : "=r"(x) : "r"(x));`, no + "'1w1' is not a number (line 1, column 10 of the template)", gccToo},
		{`asm("mov %0, x1");`, no + "unexpected '%' (line 1, column 5 of the template)", gccToo},
		// the operands of the template
		{`asm("mov %0, %2" : "=r"(x) : "r"(x));`, no + "there is no operand '%2' (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %[y]" : "=r"(x) : [z] "r"(x));`, no + "there is no operand named 'y' (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %" : "=r"(x));`, no + "'%' is not an operand (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %?1" : "=r"(x) : "r"(x));`, no + "'%?' is not an operand (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %d1" : "=r"(x) : "r"(x));`, no + "operand modifier 'd' of an operand of this kind (line 1, column 9 of the template)", gccToo},
		{`asm("mov %w0, %w0" : "+m"(x));`, no + "operand modifier 'w' of an operand of this kind (line 1, column 5 of the template)", gccToo},
		{`asm("mov %0, %1" : [a] "=r"(x) : [a] "r"(x));`, "two asm operands are named 'a'", gccToo},
		// constraints
		{`asm("nop" : "r"(x));`, `asm output constraint "r" lacks '='`, gccToo},
		{`asm("nop" : : "=r"(x));`, `asm input operand has output constraint "=r"`, gccToo},
		{`asm("nop" : : "+r"(x));`, `asm input operand has output constraint "+r"`, gccToo},
		{`asm("nop" : : "&r"(x));`, `asm input operand has output constraint "&r"`, gccToo},
		{`asm("nop" : "=0"(x));`, `invalid asm constraint "=0"`, gccToo},
		{`asm("nop" : "=r"(x) : "1"(x));`, `asm input constraint "1" matches no write-only output operand`, gccToo},
		{`asm("nop" : "=r"(x) : "0"(x), "0"(x));`, "asm output operand 0 is matched by two inputs", gccToo},
		{`asm("nop" : "=m"(x) : "0"(1));`, `asm input constraint "0" matches an output that is not in a register`, gccToo},
		{`asm("nop" : "=r,m"(x) : "r"(x));`, "the operand constraints of an asm differ in the number of alternatives", gccToo},
		{`struct { long a, b; } t; asm("nop" : "=r"(t));`, `a structure in two registers of an asm is not supported`, false},
		{`long t[2]; asm("" : "=r"(t));`, `a structure in two registers of an asm is not supported`, false},
		{`struct { int a, b, c; } t; asm("" : "=r"(t));`, `impossible constraint "=r" in asm: there is no register for an operand of this type`, gccToo},
		{`struct { char a[3], b; } t; asm("" : "=w"(t));`, `impossible constraint "=w" in asm: there is no register for an operand of this type`, gccToo},
		{`struct { int a; char b[]; } *t = 0; asm("" : "+r"(x), "=r"(*t));`, `impossible constraint "=r" in asm: there is no register for an operand of this type`, gccToo},
		{`struct { char a[3]; } t; asm("nop" :: "r"(t));`, `impossible constraint "r" in asm: there is no register for an operand of this type`, gccToo},
		{`asm("nop" : : "Ush"(p));`, `asm constraint 'h' of "Ush" is not supported`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "I"(4097));`, `impossible constraint "I" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "I"(x));`, `impossible constraint "I" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "Z"(1));`, `impossible constraint "Z" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("nop" : : "i"(x));`, `impossible constraint "i" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("nop" : : "r"((long double)d));`, "a floating-point value in a register of an asm is not supported", false},
		{`asm("nop" : : "r"((__int128)x));`, "an integer in a register of an asm is not supported", false},
		{`asm("nop" : : "m"(x + 1));`, `asm operand with the constraint "m" is not in memory`, gccToo},
		{`asm("nop" : : "m"(s.b));`, `asm operand with the constraint "m" is not in memory`, gccToo},
		// outputs
		{`asm("nop" : "=r"(x + 1));`, "lvalue required as asm output operand", gccToo},
		{`asm("nop" : "=r"(k));`, "asm output of read-only parameter 'k'", gccToo},
		{`asm("nop" : "=r"(undeclared));`, "undeclared", gccToo},
		// an empty template
		{`asm("" : "=r"(x + 1));`, "asm output operand is not an lvalue", gccToo},
		{`asm("" : "=r"(k));`, "asm output of read-only parameter 'k'", gccToo},
		{`asm("" : "=i"(x));`, `impossible constraint "=i" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("" : "=r"(x) : "i"(x));`, `impossible constraint "i" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("" : "=r"(x) :: "x99");`, "unknown register name 'x99' in asm", gccToo},
		{`asm("" : "=r,r"(x) : "r"(x));`, "the operand constraints of an asm differ in the number of alternatives", gccToo},
		{`struct { int a[3]; } t; asm("" : "=r"(s) : "0"(t));`, "asm operands tied by a matching constraint have different kinds of types", gccToo},
		{`__int128 t; asm("" : "=r"(t));`, "an integer in a register of an asm is not supported", false},
		// clobbers
		{`asm("nop" ::: "x31");`, "unknown register name 'x31' in asm", gccToo},
		{`asm("nop" ::: "eax");`, "unknown register name 'eax' in asm", gccToo},
		{`asm("nop" ::: "x29");`, "asm clobbers 'x29', the frame pointer", false},
		{`asm("mov %0, %1" : "=r"(x) : "r"(x) : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x9", "x10", "x11", "x12", "x13", "x14", "x15", "x16", "x17", "x18", "x19", "x20", "x21", "x22", "x23", "x24", "x25", "x26", "x27", "x28", "x30");`,
			"asm operand has impossible constraints: there are not enough registers", gccToo},
		// variables in registers
		{`register long r asm("x5") = x; asm("nop" : : "w"(r));`, `impossible constraint "w" in asm: the variable is in register 'x5'`, false},
		{`register long r asm("x5") = x; asm("nop" : : "r"(r) : "x5");`, "the register 'x5' of a variable is among the clobbers of the asm", gccToo},
		{`register long r asm("x16") = x; asm("nop" : : "r"(r));`, "a variable in register 'x16' as an operand of an asm is not supported", false},
		// the statement
		// asm goto
		{`asm goto("nop");`, "asm goto without labels", gccToo},
		{`asm goto("nop" :::);`, "asm goto without labels", gccToo},
		{`asm goto("nop" ::::); out:;`, "syntax error", gccToo},
		{`asm("nop" :::: out); out:;`, "asm has labels and is not an 'asm goto'", gccToo},
		{`asm goto goto("nop" :::: out); out:;`, "duplicate asm qualifier 'goto'", gccToo},
		{`asm goto("nop" :::: out);`, "label 'out' is not defined", gccToo},
		{`asm goto("nop" :::: out, out); out:;`, "two asm operands are named 'out'", gccToo},
		{`asm goto("nop" :: [out] "r"(x) :: out); out:;`, "two asm operands are named 'out'", gccToo},
		{`{ __label__ out; asm goto("nop" :::: out); } out:;`, "label 'out' is not defined", gccToo},
		{`asm goto("nop" :::: out); long v[x]; out:;`, "goto 'out' jumps into the scope of a variable length array", gccToo},
		{`asm goto("nop" :::: out); ({ out:; 1; });`, "goto 'out' jumps into a statement expression", gccToo},
		{`asm goto("b %l1" :::: out); out:;`, no + "there is no operand '%l1' (line 1, column 3 of the template)", gccToo},
		{`asm goto("b %l[in]" :::: out); out:;`, no + "there is no operand named 'in' (line 1, column 3 of the template)", gccToo},
		{`asm goto("cbz %1, %l2" : "+r"(x) : "r"(x) :: out); out:;`, no + "operand modifier 'l' of an operand of this kind (line 1, column 9 of the template)", gccToo},
		{`asm goto("b %d0" :::: out); out:;`, no + "operand modifier 'd' of an operand of this kind (line 1, column 3 of the template)", gccToo},
		{`asm goto("tbz %0, %l1" :: "r"(x) :: out); out:;`, no + "'tbz': ", gccToo},
		{`asm("add %0, %0, %3" : "+r"(x) : "r"(x));`, no + "there is no operand '%3' (line 1, column 13 of the template)", gccToo},
		{`asm goto(".skip %l0 - ." :::: out); out:;`, no + "the size of the statement depends on what is not known here (line 1, column 1 of the template)", false},
	} {
		src := "void f(long x, long *p, double d, const long k) {\n struct { int a, b : 3; } s = { 0, 0 }; (void)s;\n " + tt.stmt + "\n}\n"
		dir := tree(t, map[string]string{"a.c": src})
		r := runIn(t, dir, bin, "-c", "-o", "a.o", "a.c")
		if r.status == 0 || !strings.Contains(r.stderr, tt.want) || strings.Count(r.stderr, "a.c:") != 1 || !strings.HasPrefix(r.stderr, "a.c:3: ") {
			t.Errorf("%s\n\texit %d, %q, want %q", tt.stmt, r.status, r.stderr, tt.want)
		}
		if checkGcc() {
			// At -O0, where the assembler sees every template.
			if r := runIn(t, dir, "gcc", "-w", "-c", "-o", "g.o", "a.c"); (r.status != 0) != tt.gcc {
				t.Errorf("gcc: %s\n\texit %d, %q", tt.stmt, r.status, r.stderr)
			}
		}
	}
}

// TestNoInlineAsm: with -fno-inline-asm, as musl is compiled, an asm with a
// body is an error whatever is in it, and one without is none.
func TestNoInlineAsm(t *testing.T) {
	bin := driverBin(t)
	for _, tt := range []struct {
		src string
		ok  bool
	}{
		{`void f(void) { __asm__("nop"); }`, false},
		{`void f(void) { __asm__ volatile("dmb ish" ::: "memory"); }`, false},
		{`void f(void) { __asm__(" "); }`, false},
		{`void f(int x) { __asm__ volatile("" : "+r"(x) :: "memory"); }`, true},
		{`void f(int x) { __asm__("" : "=r"(x)); }`, true},
		{`void f(int x) { __asm__ goto("" : "=r"(x) ::: l); l:; }`, true},
		{`void f(int x) { __asm__ goto("nop" : "=r"(x) ::: l); l:; }`, false},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		if r := runIn(t, dir, bin, "-c", "a.c"); r.status != 0 {
			t.Errorf("%s: %s", tt.src, r.stderr)
		}
		r := runIn(t, dir, bin, "-fno-inline-asm", "-c", "a.c")
		if (r.status == 0) != tt.ok || !tt.ok && !strings.HasPrefix(r.stderr, "a.c:1: inline asm is not supported [") {
			t.Errorf("-fno-inline-asm: %s: exit %d, %q", tt.src, r.status, r.stderr)
		}
	}
}
