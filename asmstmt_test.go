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
// the flags between the instructions of a template.
func TestAsmPrograms(t *testing.T) {
	requireInterop(t)
	libPath := buildLibgastonc(t)
	for _, name := range []string{"packages", "operands", "system"} {
		t.Run(name, func(t *testing.T) {
			src := filepath.Join("testdata/asm", name+".c")
			data, err := os.ReadFile(filepath.Join("testdata/asm", name+".out"))
			if err != nil {
				t.Fatal(err)
			}
			want := string(data)
			for _, level := range []string{"-O0", "-O2"} {
				if got := gccOutput(t, src, level); got != want {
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
	const no = "inline asm is not supported: "
	const gccToo = true
	bin := driverBin(t)
	for _, tt := range []struct {
		stmt, want string
		gcc        bool
	}{
		// the table
		{`asm("brk #1");`, no + "unknown instruction 'brk' (line 1, column 1 of the template)", false},
		{`asm("nop\n\tisb\n\tnop; svc 0");`, no + "unknown instruction 'svc' (line 3, column 7 of the template)", false},
		{`asm("fadd %d0, %d1, %d1" : "=w"(d) : "w"(d));`, no + "unknown instruction 'fadd' (line 1, column 1 of the template)", false},
		{`asm("b 1f\n1:");`, no + "label '1' (line 2, column 1 of the template)", false},
		{`asm("nop\n1: nop");`, no + "label '1' (line 2, column 1 of the template)", false},
		{`asm(".word 0");`, no + "directive '.word' (line 1, column 1 of the template)", false},
		{`asm("%0" :: "r"(x));`, no + "unexpected '%' (line 1, column 1 of the template)", gccToo},
		{`asm("mov v0.8b, v1.8b");`, no + "'mov': these operands are not supported (line 1, column 1 of the template)", false},
		{`asm("add %0, %0, %1" : "+r"(x) : "i"(4097));`, no + "'add': immediate 4097 (line 1, column 1 of the template)", gccToo},
		{`asm("nop\n\tadd %w0, %x1, #1" : "=r"(x) : "r"(x));`, no + "'add': these operands are not supported (line 2, column 2 of the template)", gccToo},
		{`asm("ldr %0, [%1, %2" : "=r"(x) : "r"(p), "r"(x));`, no + "an operand is missing (line 1, column 15 of the template)", gccToo},
		{`asm("mov %0, #foo" : "=r"(x));`, no + "'foo' is not a number (line 1, column 10 of the template)", gccToo},
		{`asm("mov %0, #1" "%w1" : "=r"(x) : "r"(x));`, no + "'1w1' is not a number (line 1, column 10 of the template)", gccToo},
		{`asm("mov %0, x1");`, no + "unexpected '%' (line 1, column 5 of the template)", gccToo},
		// the operands of the template
		{`asm("mov %0, %2" : "=r"(x) : "r"(x));`, no + "there is no operand '%2' (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %[y]" : "=r"(x) : [z] "r"(x));`, no + "there is no operand named 'y' (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %" : "=r"(x));`, no + "'%' is not an operand (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %?1" : "=r"(x) : "r"(x));`, no + "'%?' is not an operand (line 1, column 9 of the template)", gccToo},
		{`asm("mov %0, %d1" : "=r"(x) : "r"(x));`, no + "operand modifier 'd' (line 1, column 9 of the template)", gccToo},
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
		{`asm("nop" : : "w"(d));`, `asm constraint 'w' of "w" is not supported`, false},
		{`asm("nop" : : "Ush"(p));`, `asm constraint 'h' of "Ush" is not supported`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "I"(4097));`, `impossible constraint "I" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "I"(x));`, `impossible constraint "I" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("add %0, %0, %1" : "+r"(x) : "Z"(1));`, `impossible constraint "Z" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("nop" : : "i"(x));`, `impossible constraint "i" in asm: the operand is not a constant that fits`, gccToo},
		{`asm("nop" : : "r"(d));`, "a floating-point value in a register of an asm is not supported", false},
		{`asm("nop" : : "r"((__int128)x));`, "an integer in a register of an asm is not supported", false},
		{`asm("nop" : : "m"(x + 1));`, `asm operand with the constraint "m" is not in memory`, gccToo},
		{`asm("nop" : : "m"(s.b));`, `asm operand with the constraint "m" is not in memory`, gccToo},
		// outputs
		{`asm("nop" : "=r"(x + 1));`, "lvalue required as asm output operand", gccToo},
		{`asm("nop" : "=r"(k));`, "asm output of read-only parameter 'k'", gccToo},
		{`asm("nop" : "=r"(undeclared));`, "undeclared", gccToo},
		{`asm(" " : "=r"(x));`, `inline asm with an empty template leaves output operand "=r" undefined`, false},
		// clobbers
		{`asm("nop" ::: "x31");`, "unknown register name 'x31' in asm", gccToo},
		{`asm("nop" ::: "eax");`, "unknown register name 'eax' in asm", gccToo},
		{`asm("nop" ::: "x29");`, "asm clobbers 'x29', the frame pointer", false},
		{`asm("mov %0, %1" : "=r"(x) : "r"(x) : "x0", "x1", "x2", "x3", "x4", "x5", "x6", "x7", "x8", "x9", "x10", "x11", "x12", "x13", "x14", "x15", "x16", "x17", "x18", "x19", "x20", "x21", "x22", "x23", "x24", "x25", "x26", "x27", "x28", "x30");`,
			"asm operand has impossible constraints: there are not enough registers", gccToo},
		// the statement
		{`asm goto("nop" :::: out); out:;`, "asm goto is not supported", false},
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
