package main

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// intSemanticsTests cover C value semantics: integer arithmetic, conversions
// and calls. Each names testdata/<name>.c; the output must equal
// testdata/<name>.out, which is what gcc 13 produces for the same source on
// AArch64 Linux (gcc -w -O0).
var intSemanticsTests = []string{
	"align_locals",
	"address_of",
	"alias_uninitialized",
	"alignas_operand",
	"asm_labels",
	"asm_ties",
	"attr_aligned_expr",
	"attr_ignored",
	"auto_type",
	"builtin_assume_aligned",
	"builtin_bits_const",
	"builtin_const_args",
	"builtin_constant_p_table",
	"case_range",
	"case_range_scopes",
	"case_range_known",
	"case_range_types",
	"local_label",
	"builtin_address",
	"builtin_abs_types",
	"builtin_static_forward",
	"asm_label_static",       // an asm label on a static local names its symbol; on a typedef it names nothing
	"builtin_unused_name",    // "(void)__builtin_trap;": the name of a builtin without an address, where the value is not used
	"packed_enum",            // "enum __attribute__((packed)) e { ... }": the smallest type that holds the constants
	"object_size_null",       // __builtin_object_size(0, n): of a null pointer constant no object is known
	"stack_save",             // __builtin_stack_save/_restore around alloca and VLAs; __builtin_extract_return_addr
	"clear_padding",          // __builtin_clear_padding: every padding bit of structs, unions, bit-fields, arrays, and no other
	"vla_pointer_member",     // "struct { int (*p)[n]; }" in a function: the member is a pointer, the array type has the size of the declaration
	"vla_placement",          // the bounds in the type of such a member are evaluated in the substatement, clause or declarator that defines it
	"vla_member_typeof",      // typeof(expression) as the type of a member is not evaluated, the bounds of typeof(type name) are
	"name_in_initializer",    // the bounds in the initializer of an object see that object, not an outer one of its name
	"enum_mode",              // __attribute__((mode(M))) on the definition of an enumerated type: the type has the mode's integer type
	"copy_attr",              // __attribute__((copy(name))): constructors and destructors, alignments, a cleanup and noreturn of the copy
	"func_section",           // __attribute__((section("name"))) on a function, whatever the name: calls, addresses, what the function refers to
	"builtin_old_definition", // an old-style definition discards the built-in function, unless the name was declared before
	"builtin_expect",
	"builtin_expect_pointer",
	"builtin_library_calls",
	"builtin_object_size",
	"builtin_own_prototype",
	"object_size_objects",
	"builtin_overflow_typed",
	"builtin_overflow_wide",
	"builtin_types",
	"builtin_types_compatible",
	"call_prototype_later",
	"cond_omitted",
	"const_convert",
	"const_int_types",
	"escapes",
	"fp_convert",
	"func_name",
	"funcptr_signature",
	"int128_const",
	"int128_const_float",
	"int128_ops", "atomic_funcptr",
	"int128_switch",
	"int_arith",
	"label_table",
	"limits_types",
	"lvalue_ops",
	"plain_char",
	"range_designator",
	"range_designator_copied",
	"range_designator_labels",
	"typeof_literal",
	"range_designator_large",
	"range_designator_once",
	"range_designator_override",
	"typeof_member",
	"typeof_bitfield",
	"typeof_param",
	"addr_const_ops",
	"label_diff",
	"union_cast",
	"alignof_object",
	"bitfield_aligned",
	"attr_mode",
	"bool_bitfield_init",
	"bitfield_addr",
	"incomplete_deref",
	"for_decl_attrs",
	"typeof_types",
	"ushort_param",
	"wide_bitfields",
}

func TestIntSemantics(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	for _, name := range intSemanticsTests {
		runTestdata(t, libPath, name)
	}
}

// runTestdata compiles and runs testdata/<name>.c and compares its output with
// testdata/<name>.out.
func runTestdata(t *testing.T, libPath, name string) {
	t.Run(name, func(t *testing.T) {
		want, err := os.ReadFile("testdata/" + name + ".out")
		if err != nil {
			t.Fatal(err)
		}
		dir := t.TempDir()
		obj, bin := filepath.Join(dir, name+".o"), filepath.Join(dir, name)
		if err := compileObjPath("testdata/"+name+".c", obj, nil); err != nil {
			t.Fatalf("compile: %v", err)
		}
		if err := link(bin, []string{obj, libPath}); err != nil {
			t.Fatalf("link: %v", err)
		}
		out, err := progCmd(bin).Output()
		if err != nil {
			t.Errorf("run: %v", err)
		}
		got := strings.Split(string(out), "\n")
		exp := strings.Split(string(want), "\n")
		for i := 0; i < len(got) || i < len(exp); i++ {
			g, e := "<missing>", "<missing>"
			if i < len(got) {
				g = got[i]
			}
			if i < len(exp) {
				e = exp[i]
			}
			if g != e {
				t.Errorf("line %d:\n got %s\nwant %s", i+1, g, e)
			}
		}
	})
}

// TestValueEncodings checks the encoders of valueenc.go against GNU as.
func TestValueEncodings(t *testing.T) {
	for _, tt := range []struct {
		asm       string
		got, want uint32
	}{
		{"mov w3, w4", encMOVregW(3, 4), 0x2a0403e3},
		{"fcvtzs w3, d4", encFCVTZSW(3, 4), 0x1e780083},
		{"fcvtzu w3, d4", encFCVTZUW(3, 4), 0x1e790083},
		{"fcvtzu x3, d4", encFCVTZUX(3, 4), 0x9e790083},
		{"scvtf s3, x4", encSCVTFS(3, 4), 0x9e220083},
		{"ucvtf d3, x4", encUCVTFD(3, 4), 0x9e630083},
		{"ucvtf s3, x4", encUCVTFS(3, 4), 0x9e230083},
		{"madd x3, x4, x5, x6", encMADD(3, 4, 5, 6), 0x9b051883},
	} {
		if tt.got != tt.want {
			t.Errorf("%s: got %#08x, want %#08x", tt.asm, tt.got, tt.want)
		}
	}
}

// TestIntSemanticsErrors checks constants that must be rejected.
func TestIntSemanticsErrors(t *testing.T) {
	for _, tt := range []struct {
		name, src string
		ok        bool
	}{
		{"divide_by_zero", "int a[1 / 0];", false},
		{"unevaluated_division", "int a[1 || 1 / 0];", true},
		{"case_equal_after_conversion", "int f(int x) { switch (x) { case -1: return 1; case 4294967295u: return 2; } return 0; }", false},
		{"case_distinct_in_long", "int f(long x) { switch (x) { case -1: return 1; case 4294967295u: return 2; } return 0; }", true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			lex := newLexer(tt.src, tt.name)
			yyParse(lex)
			ok := lex.errors == 0 && lex.result != nil && semCheck(lex.result, false) == nil
			if ok != tt.ok {
				t.Errorf("accepted = %v, want %v", ok, tt.ok)
			}
		})
	}
}

// TestPicolibcCharLimits checks that the <limits.h> picolibc is built with has
// the same range for plain char as the limits gaston predefines. <ctype.h>
// derives the name of picolibc's character table from CHAR_MIN, so a library
// and a program that disagree do not link.
func TestPicolibcCharLimits(t *testing.T) {
	patch, err := os.ReadFile("third-party/picolibc/gaston-picolibc.patch")
	if err != nil {
		t.Fatal(err)
	}
	_, header, ok := strings.Cut(string(patch), "\n+/* Simplified limits.h for gaston")
	if !ok {
		t.Fatal("limits.h is not in the patch")
	}
	header, _, _ = strings.Cut(header, "\ndiff ")
	for name, want := range map[string]string{"CHAR_MIN": "0", "CHAR_MAX": "255"} {
		m := regexp.MustCompile(`(?m)^\+#define ` + name + `\s+(.*)$`).FindStringSubmatch(header)
		if m == nil || m[1] != want {
			t.Errorf("%s in picolibc's limits.h: got %q, want %q", name, m, want)
		}
	}
}
