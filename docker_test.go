package main

import (
	"debug/elf"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// runsNatively reports whether gaston's output (static Linux/AArch64 ELF)
// can be executed directly on the test host, with no container: an arm64
// host, or one whose kernel hands such programs to QEMU.
func runsNatively() bool {
	if runtime.GOOS != "linux" {
		return false
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/qemu-aarch64")
	return runtime.GOARCH == "arm64" || err == nil
}

// skipEmulated skips a test of something that QEMU's user mode does otherwise
// than a processor or the kernel.
func skipEmulated(t *testing.T, why string) {
	t.Helper()
	if runsNatively() && runtime.GOARCH != "arm64" {
		t.Skip("QEMU: " + why)
	}
}

// requireProgRunner skips the test when there is no way to execute a
// linux/arm64 binary: natively on a linux/arm64 host, otherwise via Docker.
func requireProgRunner(t *testing.T) {
	t.Helper()
	if runsNatively() {
		return
	}
	if _, err := exec.LookPath("docker"); err != nil {
		t.Skip("not a linux/arm64 host and docker not found in PATH; skipping run tests")
	}
}

// progCmd returns the command that executes the linked binary at binPath:
// directly on a linux/arm64 host, otherwise inside an Alpine ARM64 container.
func progCmd(binPath string) *exec.Cmd {
	if runsNatively() {
		return exec.Command(binPath)
	}
	return exec.Command("docker", "run", "--rm",
		"--platform", "linux/arm64",
		"-i",
		"-v", binPath+":/prog",
		"alpine:latest",
		"/prog",
	)
}

// dockerTest describes one end-to-end test: compile a .cm file, run the
// resulting ARM64 ELF in an Alpine container, check stdout.
type dockerTest struct {
	name  string // base name (testdata/<name>.cm → /tmp/gaston-test-<name>)
	stdin string // bytes piped to the program's stdin (usually empty)
	want  string // expected exact stdout
}

var featureTests = []dockerTest{
	// ── Feature 1: print_char / print_string ─────────────────────────────
	{name: "pc_literal", want: "Hello\n"},
	{name: "pc_var", want: "ABCDE\n"},
	{name: "ps_basic", want: "hello\n"},
	{name: "ps_multi", want: "one\ntwo\nthree\n"},

	// ── Feature 2: multiple declarations ─────────────────────────────────
	{name: "multi_local", want: "30\n"},
	{name: "multi_global", want: "100\n200\n300\n"},
	{name: "multi_three", want: "12\n3\n15\n"},

	// ── Feature 3: const ─────────────────────────────────────────────────
	{name: "const_global", want: "100\n5\n95\n"},
	{name: "const_local", want: "10\n7\n70\n"},
	{name: "const_loop", want: "15\n"},
	{name: "const_expr", want: "1\n0\n20\n"},

	// ── Feature 4: char type and literals ────────────────────────────────
	{name: "char_literal", want: "Hi\n"},
	{name: "char_arith", want: "abcde\n"},
	{name: "char_var", want: "ABCDE\n"},
	{name: "str_basic", want: "hello world\nsecond line\n"},
	{name: "str_escape", want: "tab:\there\nslash: \\\n"},

	// ── Feature 5: pointers ──────────────────────────────────────────────
	{name: "ptr_basic", want: "42\n99\n"},
	{name: "ptr_param", want: "12\n"},
	{name: "ptr_swap", want: "3\n7\n"},
	{name: "ptr_array", want: "10\n20\n30\n"},
	{name: "ptr_global", want: "42\n"},

	// ── Feature 6: malloc/free ───────────────────────────────────────────
	{name: "malloc_basic", want: "0\n1\n4\n9\n16\n25\n36\n49\n64\n81\n"},
	{name: "malloc_local", want: "1\n9\n25\n"},
	{name: "malloc_two", want: "11\n22\n33\n44\n55\n"},
	{name: "malloc_func", want: "0\n2\n4\n6\n8\n10\n"},
	{name: "malloc_reuse", want: "1\n30\n"},
	{name: "malloc_large", want: "5050\n"},
	{name: "malloc_modify", want: "12\n22\n32\n"},

	// ── Feature 7: long / long long ──────────────────────────────────────
	{name: "long_basic", want: "3000000\n"},
	{name: "long_types", want: "1000000000\n2000000000\n3000000000\n4000000000\n3000000000\n"},

	// ── Feature 8: unsigned int / unsigned long ───────────────────────────
	// unsigned_div: 100/7=14, 100%7=2, UINT_MAX/2>0→1, UINT_MAX%2=1→1
	{name: "unsigned_div", want: "14\n2\n1\n1\n"},
	// unsigned_cmp: big(-1 unsigned) vs small(1): >, >=, <, <= all true; ==, != correct
	{name: "unsigned_cmp", want: "1\n1\n1\n1\n1\n1\n"},
	// unsigned_shr: (-8)>>30 = 3; (-4)>>1 > 0 unsigned → 1
	{name: "unsigned_shr", want: "3\n1\n"},
	// bitwise_unit: &,|,^,~,<<,>> on int; compound &=,|=,^=,<<=,>>=
	{name: "bitwise_unit", want: "0\n255\n255\n-241\n480\n120\n170\n85\n0\n255\n255\n0\n170\n51\n204\n10\n11\n9\n48\n3\n"},
	// bitwise_shift_sign: signed arithmetic >> vs unsigned logical >>; compound shifts
	{name: "bitwise_shift_sign", want: "-4\n-2\n-1\n-16\n2\n3\n2147483647\n128\n1\n128\n65536\n-1\n8\n2\n1073741824\n"},
	// bitwise_byzantine: mixed types, casts, XOR tricks, compound ops — see file for derivation
	// Note: (short)-256 ^ 65535 = -65281 because short promotes to 64-bit before XOR
	{name: "bitwise_byzantine", want: "-256\n15\n-1\n-65281\n15\n205\n20\n10\n177\n181\n128\n128\n-32768\n32\n15\n63\n5557743\n65280\n4080\n"},
	// unsigned_arith: 13,7,30,4, then compound: 15,12,24,6,2, then ul: 2000000000
	{name: "unsigned_arith", want: "13\n7\n30\n4\n15\n12\n24\n6\n2\n2000000000\n"},

	// ── Feature 9: short / unsigned short ────────────────────────────────
	{name: "short_basic", want: "3000\n3000\n"},
	// short_types: 1000, 20000, 100, compound: 150,50, unsigned short: 700
	{name: "short_types", want: "1000\n20000\n100\n150\n50\n700\n"},

	// ── Feature 10: float / double ───────────────────────────────────────
	// float_basic: literal, assignment, int conversion
	{name: "float_basic", want: "1\n3\n2\n1\n"},
	// float_arith: +, -, *, / with exact binary fractions
	{name: "float_arith", want: "5\n2\n6\n3\n3\n"},
	// float_cmp: <, <=, >, >=, ==, != operators
	{name: "float_cmp", want: "1\n1\n0\n0\n0\n1\n1\n0\n"},
	// float_neg: unary negation
	{name: "float_neg", want: "3\n1\n7\n"},
	// float_conv: double→int (truncation) and int→double
	{name: "float_conv", want: "7\n15\n3\n-2\n"},
	// float_global: global double variables
	{name: "float_global", want: "10\n5\n18\n8\n"},
	// float_loop: accumulation and multiplication in loops
	{name: "float_loop", want: "4\n16\n"},
	// float_if: FP comparisons controlling if/while
	{name: "float_if", want: "1\n0\n1\n3\n"},
	// float_func: double function parameters and return values
	{name: "float_func", want: "6\n2\n5\n4\n"},
	// float_print: print_double runtime (integer-valued and fractional doubles)
	{name: "float_print", want: "3.000000\n0.500000\n-1.250000\n100.000000\n"},
	// longdouble_size: sizeof/alignof=16; variable declared, assigned, and read as double
	{name: "longdouble_size", want: "16\n16\n3\n"},

	// ── setjmp / longjmp ─────────────────────────────────────────────────
	// setjmp_basic: setjmp returns 0 on first call; longjmp resumes with val;
	// longjmp(buf,0) must cause setjmp to return 1 (not 0).
	{name: "setjmp_basic", want: "0\n42\n1\n"},

	// ── Feature: goto / labeled statements ──────────────────────────────
	// goto_basic: loop with goto, outputs 0–4 then 99
	{name: "goto_basic", want: "0\n1\n2\n3\n4\n99\n"},

	// ── Feature: continue inside switch targets enclosing loop ──────────
	// switch_continue: do-while, while, and for loops with continue inside switch
	{name: "switch_continue", want: "120\n12\n9\n"},

	// ── Feature: variable-length arrays (VLAs) ───────────────────────────
	// vla_basic: int[n] with runtime n=5 → sum(0+2+4+6+8)=20; n=4 → sum(0+2+4+6)=12
	{name: "vla_basic", want: "20\n12\n"},
	// vla_param: VLA inside function; dot-product: 3→14 (1+4+9), 4→30 (1+4+9+16)
	{name: "vla_param", want: "14\n30\n"},

	// ── Integration ──────────────────────────────────────────────────────
	{name: "combo_all", want: "63\nABC\nok\n"},

	// ── Feature 11: structs ──────────────────────────────────────────────
	// struct_basic: local struct, assign and read fields
	{name: "struct_basic", want: "10\n20\n30\n"},
	// struct_short_field: struct with short field; LP64 layout (short@0, int@4, sizeof=8)
	{name: "struct_short_field", want: "1000\n42\n8\n32767\n9999\n"},
	// struct_float_field: struct with float field (item 1+2); float@0, int@4, sizeof=8
	{name: "struct_float_field", want: "3.500000\n100\n8\n9.750000\n100\n"},
	// struct_ptr: pointer to struct, -> access, pass to function
	{name: "struct_ptr", want: "3\n7\n10\n"},
	// struct_global: global struct variable, function modifies via . access
	{name: "struct_global", want: "3\n60\n"},
	// struct_nested: 4-field struct, larger offsets, pass by pointer to function
	{name: "struct_nested", want: "1\n2\n10\n20\n200\n"},
	// struct_char_field: char+int struct; LP64 layout (char@0, int@4, size=8)
	{name: "struct_char_field", want: "65\n42\n8\n"},

	// ── Feature 12: variadic functions ───────────────────────────────────
	// variadic_basic: variadic sum of N integer args
	{name: "variadic_basic", want: "60\n100\n10\n"},
	// variadic_ptr: variadic function reading string pointer args
	{name: "variadic_ptr", want: "hello\nworld\ndone\n"},
	// vadouble_basic: va_arg with double — reads double bits and truncates to long
	{name: "vadouble_basic", want: "3\n7\n100\n"},

	// ── Feature 13: pointer arithmetic / void* / double pointers ─────────
	// ptr_double: store and load double values via double* pointer
	{name: "ptr_double", want: "3.000000\n7.000000\n7.000000\n"},
	// ptr_float: store and load float values via float* pointer (item 1: TypeFloatPtr)
	{name: "ptr_float", want: "2.500000\n7.250000\n7.250000\n"},
	// ptr_arith: p+n auto-scales by 8; p-1 retreats one element
	{name: "ptr_arith", want: "10\n20\n30\n40\n30\n20\n"},
	// ptr_inc: p++/p--/p+=/p-= advance/retreat by element size
	{name: "ptr_inc", want: "10\n20\n40\n30\n10\n"},
	// ptr_void: void* accepts int* in assignment; malloc returns void*
	{name: "ptr_void", want: "0\n2\n4\n"},
	// ptr_ptr: int** double pointer dereference and assignment through
	{name: "ptr_ptr", want: "42\n99\n99\n"},
	// ptr_ptr_arr: int** subscript on malloc'd array of pointers
	{name: "ptr_ptr_arr", want: "10\n20\n30\n20\n"},
	// char_ptr_ptr: char** array of string pointers
	{name: "char_ptr_ptr", want: "alpha\nbeta\ngamma\n"},

	// ── Feature 14: pointer comparisons ──────────────────────────────────
	// ptr_cmp: null check and same-type ordering comparisons
	{name: "ptr_cmp", want: "0\n1\n0\n1\n"},

	// ── Feature 15: sizeof operator ──────────────────────────────────────
	// sizeof_basic: sizeof(type), sizeof(expr), sizeof(struct) — LP64: int=4, ptr=8
	{name: "sizeof_basic", want: "4\n1\n4\n1\n8\n8\n8\n"},
	// struct_int_layout: verifies sizeof(int)==4 and LP64 struct layouts with int fields
	{name: "struct_int_layout", want: "8\n8\n16\n4\n7\n42\n1\n"},
	// struct_packed: __attribute__((packed)) removes alignment padding from structs
	{name: "struct_packed", want: "6\n6\n12\n5\n"},
	// sizeof_array: sizeof(local int arr)=N×4, sizeof(arr_param)=8, sizeof(global_arr)=N×4
	{name: "sizeof_array", want: "12\n20\n8\n"},
	// sizeof_types: sizeof for float=4, double=8, short=2, unsigned short=2, unsigned char=1, int=4, char=1
	{name: "sizeof_types", want: "4\n8\n2\n2\n1\n4\n1\n"},

	// ── Feature 16: struct-by-value fields ───────────────────────────────
	// struct_value: nested struct fields; LP64 layout: Point=8, Rect=16
	{name: "struct_value", want: "1\n2\n10\n20\n12\n8\n16\n"},

	// ── Feature 17: pointer assignment type checking ──────────────────────
	// ptr_compat: void*↔any pointer, same-type, and null constant are all valid
	{name: "ptr_compat", want: "99\n99\n"},

	// ── Feature 18: integer promotion (char/short → int before arithmetic) ─
	// int_promote: signed/unsigned char and short overflow, compound assign
	{name: "int_promote", want: "128\n200\n201\n200\n0\n-32768\n0\n"},
	// int_promote_arith: cross-type char+short arithmetic; no intermediate overflow
	{name: "int_promote_arith", want: "254\n254\n30000\n30000\n256\n"},

	// ── Item 9: enum / union / typedef / function pointers / const* ──────────
	// enum_basic: enum constants auto-increment from 0; explicit value restarts counter
	{name: "enum_basic", want: "0\n1\n2\n10\n11\n12\n"},
	// union_basic: all fields share offset 0; LP64: sizeof = max(sizeof(int)=4, sizeof(char)=1) = 4
	{name: "union_basic", want: "1094861636\n65\n4\n"},
	// typedef_basic: typedef creates an alias; variables declared with typedef'd name
	{name: "typedef_basic", want: "42\n50\n"},
	// funcptr_basic: function pointer assign and call
	{name: "funcptr_basic", want: "7\n12\n30\n"},
	// funcptr_struct: function pointer called through a struct field
	{name: "funcptr_struct", want: "42\n63\n"},

	// ── Integration tests: features used in combination ───────────────────
	// deep_struct: 5-level nested struct; chained dot access; sizeof at each level (LP64: L5=4)
	{name: "deep_struct", want: "1\n2\n3\n4\n5\n4\n8\n12\n16\n20\n"},
	// union_in_struct: struct↔union alternating nesting; aliasing; sizeof (LP64: Point=8, Shape=12)
	{name: "union_in_struct", want: "7\n3\n4\n3\n8\n8\n12\n12\n"},
	// enum_flags: enum bit flags combined with bitwise ops
	{name: "enum_flags", want: "5\n1\n0\n4\n7\n6\n2\n1\n"},
	// typedef_funcptr_param: typedef'd func ptr as local, global, and function parameter
	{name: "typedef_funcptr_param", want: "7\n12\n15\n5\n25\n"},
	// const_ptr_alias: const* aliasing; modify via writable alias; re-point const*
	{name: "const_ptr_alias", want: "42\n99\n99\n100\n10\n30\n"},
	// enum_union_dispatch: all 5 new features together — tagged union with enum discriminant,
	// typedef'd func ptr as callback parameter
	{name: "enum_union_dispatch", want: "42\n3.140000\n7\n99\n"},

	// ── Byzantine stress tests (one per type-system gap item) ─────────────────────
	// Item 2: struct with char+short+int+double+ptr; LP64 layout, sizeof=24
	{name: "struct_mixed_fields", want: "24\n65\n1000\n999999\n2.500000\n77\n"},
	// Item 3: 3-level mixed -> . . chains; double field via IRFFieldLoad at depth 3
	{name: "deep_arrow_dot", want: "42\n1.500000\n99\n7\n16\n24\n32\n"},
	// Item 6: sizeof used in arithmetic, as divisor for element count, in comparisons
	{name: "sizeof_exprs", want: "20\n4\n2\n3\n0\n0\n"},
	// Item 7: void* round-trip through three functions; int* and double* round-trips
	{name: "void_ptr_chain", want: "42\n99\n7.000000\n"},
	// Item 8: char+char → int (no overflow); stored back to char (wraps); short overflow
	{name: "promo_wrap", want: "200\n200\n10000\n-32768\n"},
	// Item 9a: function pointer as struct field; "vtable" dispatch through pointer
	{name: "vtable", want: "3\n8\n15\n0\n"},
	// Item 9b: enum constants as array indices, in arithmetic, mixed with sizeof
	{name: "enum_arith", want: "3\n1\n0\n30\n97\n1\n"},
	// Item 9c: const* aliasing, re-seat, passed to function
	{name: "const_ptr_write", want: "10\n20\n20\n30\n"},
	// Item 13: VLA filled in loop, passed to function; two different sizes
	{name: "vla_sum", want: "55\n15\n4\n"},
	// Items 1+4: double* pointer arithmetic, *(p+k) reads at stride 8
	{name: "double_ptr_ops", want: "1.000000\n3.000000\n6.000000\n9.000000\n"},
	// Items 4+12: char** as pointer table; deref through double indirection
	{name: "charpp_table", want: "65\n66\n90\n"},
	// Items 2+3+9 combined: union with double inside nested struct, 3-level dot chain
	{name: "union_float_chain", want: "42\n3.140000\n42\n24\n"},
	// Item 5: sizeof(int)=4 (LP64 C ABI); sizeof(long)=8; struct{int,int}=8
	{name: "sizeof_int_abi", want: "4\n8\n8\n"},

	// ── Item 4: double** and float** pointer-to-pointer types ─────────────
	{name: "dbl_ptr_ptr", want: "3.140000\n2.718000\n"},
	// ── Item 11: 2D arrays ────────────────────────────────────────────────
	{name: "multi_dim", want: "66\n0\n11\n"},
	// ── Item 12: arrays of pointers ───────────────────────────────────────
	{name: "ptr_arr", want: "10\n20\n30\n99\n"},
	// ── Item 14: _Bool / bool type ────────────────────────────────────────
	{name: "bool_basic", want: "1\n0\n1\n1\n"},
	// ── Item 15: bit-fields ───────────────────────────────────────────────
	{name: "bitfield_basic", want: "-3\n-15\n-28\n4\n"},
	// ── Item 16: flexible array members ──────────────────────────────────
	{name: "flex_array", want: "4\n100\n4\n"},
	// ── Item 17: static local variables ──────────────────────────────────
	{name: "static_local", want: "1\n2\n3\n"},
	// ── Items 17+18: register/volatile as no-ops ─────────────────────────
	{name: "register_volatile", want: "42\n43\n"},

	// ── va_list / va_arg built-in ─────────────────────────────────────────
	// va_arg_basic: va_arg reads int, double, and char* args, advancing the
	// va_list pointer correctly for each type.
	{name: "va_arg_basic", want: "60\n10\n4.000000\n6.000000\nalpha\ngamma\n"},

	// ── Parameterised TypePtr / CType byzantine pointer tests ─────────────
	// ptr_triple_chain: int*** via three-level typedef chain; read and write
	// through all three levels of indirection.
	{name: "ptr_triple_chain", want: "10\n30\n30\n20\n77\n"},
	// typedef_ptr_layers: struct Point* via PointPtr/PointPtrPtr typedefs;
	// function parameter, double-deref, arrow-through-deref, pointer redirect.
	{name: "typedef_ptr_layers", want: "7\n7\n300\n300\n15\n3\n3\n"},
	// void_ptr_launder: void* used as universal adapter at each level;
	// int*→void*→int* and int**→void*→int** round-trips must be transparent.
	{name: "void_ptr_launder", want: "42\n42\n99\n99\n"},

	// ── x++/x--/++x/--x ──────────────────────────────────────────────────
	// incr_stmt: all four forms used as statements (return value discarded)
	{name: "incr_stmt", want: "6\n5\n6\n5\n"},
	// incr_expr: postfix returns old value; prefix returns new value
	{name: "incr_expr", want: "10\n11\n11\n10\n11\n11\n10\n10\n4\n4\n6\n5\n"},
	// incr_ptr: pointer increment/decrement scales by element size; expression forms
	{name: "incr_ptr", want: "0\n10\n20\n10\n0\n0\n10\n20\n20\n"},
	// incr_arr: postfix/prefix on array elements and through pointer deref (++*p)
	{name: "incr_arr", want: "10\n11\n21\n21\n31\n31\n30\n30\n"},
	// incr_field: postfix/prefix on struct fields via dot and arrow
	{name: "incr_field", want: "5\n6\n7\n7\n7\n6\n5\n5\n"},

	// ── PRINTF-FEATURES item 4: type casts ───────────────────────────────
	// cast_int_double: (int)3.14→3; (int)((double)5)→5
	{name: "cast_int_double", want: "3\n5\n"},
	// cast_char: (char)300 wraps to 44 (300 & 0xFF)
	{name: "cast_char", want: "44\n"},
	// cast_ptr: (int*)0 is null; null == 0 is true
	{name: "cast_ptr", want: "1\n"},
	// cast_unsigned: (unsigned)(-1) is max unsigned; > 0 is true
	{name: "cast_unsigned", want: "1\n"},
	// assign_cross_width: narrowing (int→short/char, short→char) and widening
	//   (char/short/uchar/ushort → int/long/short) assignments; truncation via load-time sign/zero ext
	{name: "assign_cross_width", want: "-31072\n34464\n160\n4464\n12\n156\n156\n156\n200\n200\n-500\n60000\n"},
	// cast_cross_width: (short), (unsigned short), (char), (unsigned char) casts from int/-1/etc.,
	//   plus multi-step chains: (int)(short)N, (char)(short)N, (short)(char)N, (us)(char)(-100); char is unsigned
	{name: "cast_cross_width", want: "-31072\n34464\n160\n160\n-1\n65535\n255\n-31072\n160\n44\n34464\n200\n156\n"},

	// ── PRINTF-FEATURES item 5: struct return by value ────────────────────
	// struct_ret_small: 1-field struct (≤8 bytes) returned in X0
	{name: "struct_ret_small", want: "42\n"},
	// struct_ret_medium: 2-field int struct; LP64 size=8 (≤8 bytes) returned in X0
	{name: "struct_ret_medium", want: "10\n20\n"},
	// struct_ret_large: 3-field struct (>16 bytes) returned via hidden X8 pointer
	{name: "struct_ret_large", want: "7\n8\n9\n"},
	// struct_copy: x = y struct assignment (IRStructCopy word-copy loop)
	{name: "struct_copy", want: "11\n22\n22\n11\n1\n2\n3\n4\n"},
	// nested_struct_3level: 3-level nesting (Leaf→Mid→Top), chained field write+read
	{name: "nested_struct_3level", want: "10\n20\n99\n"},
	// nested_struct_decompose: Rect with two Vec2, decompose fields, compute area
	{name: "nested_struct_decompose", want: "2\n3\n7\n8\n25\n"},
	// nested_struct_chain_call: segments/midpoints built via chained calls and field access
	{name: "nested_struct_chain_call", want: "5\n2\n5\n2\n10\n4\n"},
	// nested_struct_assign: x=outer.inner and outer.inner=x (struct-typed field as lvalue/rvalue)
	{name: "nested_struct_assign", want: "1\n2\n9\n8\n9\n8\n30\n40\n"},

	// ── Struct-by-value parameters (all three ABI paths) ─────────────────
	// struct_param_small: ≤8-byte struct param (1 field), read field in callee
	{name: "struct_param_small", want: "42\n"},
	// struct_param_medium: ≤16-byte struct param (2 fields, X0+X1), both fields summed
	{name: "struct_param_medium", want: "30\n"},
	// struct_param_large: >16-byte struct param (3 fields, pointer), all fields summed
	{name: "struct_param_large", want: "6\n"},
	// struct_param_mixed: f(int, Pair, int) — interleaved register consumption
	{name: "struct_param_mixed", want: "10\n"},
	// struct_param_isolate: callee mutates copy; caller value unchanged (≤16)
	{name: "struct_param_isolate", want: "7\n"},
	// struct_param_ret_combo: struct param + struct return in same function (swap)
	{name: "struct_param_ret_combo", want: "9\n5\n"},
	// struct_param_multi: two struct params (dist2(Point a, Point b))
	{name: "struct_param_multi", want: "25\n"},
	// struct_param_field_arg: f(outer.inner) — exercises allocStructSlot + IRStructCopy path
	{name: "struct_param_field_arg", want: "42\n"},
	// struct_by_value_integration: all three size classes + return + assign in one program
	{name: "struct_by_value_integration", want: "10\n8\n12\n6\n12\n3\n3\n2\n4\n8\n4\n5\n13\n3\n2\n0\n"},
	// struct_byval_byzantine: adversarial combinations — medium param+return (Mat2=16) live together,
	// chained call-result-as-param, mixed register classes, double-transpose,
	// nested field assign then pass as param, recursion, two medium params+return.
	{name: "struct_byval_byzantine", want: "1\n3\n2\n4\n8\n12\n6\n12\n8\n16\n1\n2\n3\n4\n25\n15\n6\n7\n7\n8\n"},

	// ── Tier 3 item 11: anonymous struct/union members ───────────────────
	// anon_struct_basic: anonymous struct inside struct; fields accessed directly
	// on outer; LP64 layout: a@0, anon@4(b@4,c@8), d@12; sizeof=16
	{name: "anon_struct_basic", want: "1\n2\n3\n4\n16\n"},
	// anon_union_basic: anonymous union inside struct; aliasing via overlapping
	// fields; tag unaffected; sizeof=8
	{name: "anon_union_basic", want: "7\n1000\n65\n833\n8\n"},
	// anon_multi: two anonymous structs in one struct; -> access through pointer;
	// LP64 layout: anon0@0(x@0,y@4), anon1@8(z@8,w@12); sizeof=16
	{name: "anon_multi", want: "10\n20\n30\n40\n10\n30\n16\n"},

	// ── Tier 3 item 12: adjacent string literal concatenation ─────────────
	// adj_str_basic: 2-part, 3-part, empty-prefix, empty-middle concat
	{name: "adj_str_basic", want: "Hello, World!\nfoobarbaz\nnonempty\nAB\n"},
	// adj_str_escape: concat across escape sequences (\n, \t, \")
	{name: "adj_str_escape", want: "line1\nline2\ncol1\tcol2\tcol3\nsay \"hi\"\n"},

	// ── Tier 3 item 13: _Noreturn / GCC qualifier keywords ───────────────
	// noreturn_qual: _Noreturn, __inline__, __restrict__, __signed__ accepted.
	// The last three change nothing; the function declared _Noreturn ends
	// the program, and what follows its call is not compiled
	{name: "noreturn_qual", want: "21\n50\n-99\n42\n"},

	// ── Tier 3 item 15: wchar_t pre-registered typedef ───────────────────
	// wchar_t_basic: wchar_t scalar, array, arithmetic, unsigned semantics;
	// sizeof(unsigned int)=4; no sign extension at 200
	{name: "wchar_t_basic", want: "65\n4\n100\n200\n300\n400\n75\n200\n"},

	// ── Designated initializers (C99 §6.7.8) ─────────────────────────────
	// desinit_struct: .field designators on 3-field struct, out-of-order
	{name: "desinit_struct", want: "10\n20\n30\n"},
	// desinit_partial: only some fields designated; unspecified fields zero
	{name: "desinit_partial", want: "5\n0\n99\n"},
	// desinit_array: [index] designators; sparse array; zeros for unset slots
	{name: "desinit_array", want: "1\n0\n0\n4\n9\n"},
	// desinit_mixed: mix of plain and designated entries; position tracking
	{name: "desinit_mixed", want: "0\n10\n20\n0\n"},
	// desinit_nested: struct with a struct field init using nested braces
	{name: "desinit_nested", want: "10\n1\n2\n99\n"},
	// desinit_union: single designator on a union; aliased value
	{name: "desinit_union", want: "42\n42\n"},
	// desinit_global: global struct with constant designator initializers
	{name: "desinit_global", want: "1\n2\n3\n"},

	// ── Torture test: combined features 10+11+12+14 ──────────────────────
	{name: "torture_mix", want: "30\n40\n3\n4\n0\n24\n10\n20\n100\n200\n0\n330\n2500\n116\n116\n101\n65\n66\n67\n7\n42\n42\n42\n10\n20\n30\n15\n"},

	// ── Compound literals (C99 §6.5.2.5) ─────────────────────────────────
	// clit_struct: (struct T){...} passed by pointer; fields read back
	{name: "clit_struct", want: "1\n2\n"},
	// clit_array: (int[]){...} — pointer to first element; subscript read
	{name: "clit_array", want: "10\n20\n30\n"},
	// clit_scalar: (int){42} — scalar compound literal used as rvalue
	{name: "clit_scalar", want: "42\n"},
	// clit_nested: compound literal containing a designated nested struct field
	{name: "clit_nested", want: "7\n8\n"},
	// clit_arg: compound literal passed directly as a function argument
	{name: "clit_arg", want: "99\n"},

	// ── PRINTF-FEATURES items 1–3 ─────────────────────────────────────────
	// static/inline on functions: static and inline qualifiers parse and compile
	{name: "static_inline_func", want: "6\n16\n"},
	// bool keyword as typedef alias: typedef _Bool bool; works without re-lexing bool as INT
	{name: "bool_typedef", want: "1\n0\n"},
	// logical &&: short-circuit, 0/1 result, use in conditions
	{name: "logical_and", want: "1\n1\n0\n1\n"},
	// logical ||: short-circuit, 0/1 result, use in conditions
	{name: "logical_or", want: "1\n0\n1\n1\n1\n"},
	// ternary_basic: sign/abs/max2 via nested ternary expressions
	{name: "ternary_basic", want: "-1\n0\n1\n7\n4\n8\n10\n"},
	// ternary_fp: double abs and max via ternary (FP branch selection)
	{name: "ternary_fp", want: "3.140000\n2.710000\n2.500000\n"},
	// hexfloat_basic: C99 hex float literals (0x<hex>p<exp>)
	{name: "hexfloat_basic", want: "1.000000\n3.000000\n0.500000\n1024.000000\n1.937500\n"},

	// ── GCC bit-manipulation intrinsics ──────────────────────────────────
	// builtin_bitops: __builtin_clz, __builtin_ctz, __builtin_popcount (32-bit variants)
	{name: "builtin_bitops", want: "31\n0\n15\n0\n3\n4\n0\n1\n8\n32\n16\n"},

	// ── typeof / __typeof__ GCC extension ────────────────────────────────
	// typeof_basic: typeof(var), typeof(type), typeof(expr) in declarations
	{name: "typeof_basic", want: "43\n6.280000\n100\n85\n"},

	// ── Statement expressions (GCC extension, Tier 4 item 17) ────────────
	{name: "stmtexpr_basic", want: "42\n"},
	{name: "stmtexpr_decl", want: "84\n"},
	{name: "stmtexpr_typeof", want: "3\n7\n"},
	{name: "stmtexpr_fp", want: "3.140000\n"},
	{name: "stmtexpr_nested", want: "10\n"},

	// ── __int128 / __uint128_t (Tier 4 item 19) ──────────────────────────
	// int128_basic: __int128 declaration, assignment, cast to/from long
	{name: "int128_basic", want: "42\n"},
	// int128_mul: (__uint128_t)a * b >> 64 — high word of 2^63 * 2 = 2^64
	{name: "int128_mul", want: "1\n"},
	// int128_arith: equality, less-than, addition
	{name: "int128_arith", want: "1\n0\n1\n"},
	// int128_cast: cast chain long → __uint128_t → long
	{name: "int128_cast", want: "100\n"},
	// int128_wide: comprehensive 128-bit test with nonzero hi words throughout
	{name: "int128_wide", want: "1\n0\n0\n1\n1\n1\n1\n1\n1\n-2\n0\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n1\n"},
	// inline_union_local: local variable with inline anonymous union type + brace-init
	{name: "inline_union_local", want: "1\n"},
	// paren_assign: parenthesized lvalue "(x) = expr"
	{name: "paren_assign", want: "43\n"},

	// ── GCC compatibility features ────────────────────────────────────────
	// alloca_basic: alloca() stack allocation; pointer arithmetic on allocated region
	{name: "alloca_basic", want: "10\n30\n50\n"},
	// builtin_bswap: __builtin_bswap16/32/64 byte-swap intrinsics
	{name: "builtin_bswap", want: "2018915346\n13330\n16777216\n16777216\n"},
	// alignof_basic: _Alignof(type) returns natural alignment
	{name: "alignof_basic", want: "1\n4\n8\n8\n2\n"},
	// attr_weak: __attribute__((weak)) function definition; uses weak when no override
	{name: "attr_weak", want: "99\n"},
	// builtin_overflow: __builtin_add_overflow detects signed overflow
	{name: "builtin_overflow", want: "300\n0\n1\n-50\n0\n"},
	// generic_basic: _Generic controlling expression selects matching association
	{name: "generic_basic", want: "1\n2\n3\n2\n"},
	// attr_section: __attribute__((section)) parsed and ignored
	{name: "attr_section", want: "77\n"},
	// attr_aligned: __attribute__((aligned)) on a struct raises its size
	{name: "attr_aligned", want: "10\n16\n"},

	// ── GCC compatibility TODO items ──────────────────────────────────────
	// attr_alias: __attribute__((alias)) creates a link-time alias; both names
	//   call the same function / refer to the same variable.
	{name: "attr_alias", want: "42\n42\n1\n7\n7\n99\n"},
	// builtin_fpclassify: __builtin_isnan, __builtin_isinf, __builtin_copysign
	{name: "builtin_fpclassify", want: "1\n0\n0\n1\n1\n0\n0\n-3\n5\n4\n-4\n"},
	// copysign_typing: __builtin_copysign result is double-typed (GAST-4)
	{name: "copysign_typing", want: "-3\n-2\n2\n1\n"},
	// alignas_field: _Alignas on struct members — offsets, size, stride (GAST-5)
	{name: "alignas_field", want: "16\n0\n32\n0\n0\n"},
	// attr_section_data: globals in custom data sections get real storage (GAST-6)
	{name: "attr_section_data", want: "5\n0\n9\n3\n"},
	// bitfield_anon: anonymous/zero-width bit-fields with const-expr widths (GAST-14)
	{name: "bitfield_anon", want: "16\n5\n7\n5\n6\n7\n"},
	// param_static_arr: C99 [static N] array parameters (GAST-16)
	{name: "param_static_arr", want: "5\n6\n"},
	// param_fnptr_ptr: fn-ptr params with pointer return types (GAST-18)
	{name: "param_fnptr_ptr", want: "42\n"},
	// alignas_enforce: _Alignas(N) must make the variable's address a multiple of N;
	//   also widens struct layout when applied to a member.
	{name: "alignas_enforce", want: "0\n0\n0\n16\n8\n0\n"},
	// typedef_paren_functype: parenthesized function-type typedef (GAST-grammar-batch)
	{name: "typedef_paren_functype", want: "42\n"},
	// param_triple_ptr: triple-pointer function parameter (GAST-grammar-batch)
	{name: "param_triple_ptr", want: "65\n"},
	// param_bare_union: bare (nameless) struct/union value parameters (GAST-grammar-batch)
	{name: "param_bare_union", want: "8\n35\n"},
	// param_struct_arr: named struct-typed array parameters, plain and [static N] (GAST-grammar-batch)
	{name: "param_struct_arr", want: "42\n30\n"},
	// anon_union_compound_lit: anonymous union/struct compound literals (GAST-grammar-batch)
	{name: "anon_union_compound_lit", want: "1\n42\n"},
	// field_const_multi_ptr: const-qualified multi-pointer struct fields (GAST-grammar-batch)
	{name: "field_const_multi_ptr", want: "42\n"},
	// type_char_unsigned_order: reversed type-specifier order, CHAR UNSIGNED (GAST-grammar-batch)
	{name: "type_char_unsigned_order", want: "200\n200\n"},
	// func_ret_funcptr: function declarator returning a function pointer —
	// the sigset shape from musl's signal.h (GAST-22)
	{name: "func_ret_funcptr", want: "5\n10\n"},
	// func_ret_funcptr_adversary: adversary gap coverage for GAST-22 — bare
	// prototype (no body), zero-arg outer signature, direct chained call,
	// and the abstract pointer-to-function-returning-function-pointer form.
	{name: "func_ret_funcptr_adversary", want: "5\n10\n10\n15\n"},
	// int_fp_call_arg: int literal/variable -> float/double/long-double call
	// argument must promote, not misroute through the int register class (GAST-27)
	{name: "int_fp_call_arg", want: "2\n3\n4\n3\n"},
	// int_fp_global_init: FP-typed global with an int-literal initializer must
	// convert to the IEEE bit pattern, not store raw integer bits (GAST-27)
	{name: "int_fp_global_init", want: "5\n7\n-9\n"},
	// int_fp_array_init: FP array with int-literal elements must convert each (GAST-27)
	{name: "int_fp_array_init", want: "1\n2\n3\n"},
	// float_global_init: global scalar float (4-byte) initializer storage (GAST-28)
	{name: "float_global_init", want: "3\n5\n7\n3\n"},
	// struct_field_array_fp_init: a struct field that is itself a float array
	// must convert int-literal elements, global and local (GAST-30)
	{name: "struct_field_array_fp_init", want: "1\n2\n3\n4\n5\n6\n"},
	// charlit_fp_array_init: float array with char-literal elements must convert (GAST-30)
	{name: "charlit_fp_array_init", want: "97\n98\n99\n"},
}

// sepTest describes a separate-compilation test: compile multiple .cm files
// to .o, link them, run the result in Docker.
type sepTest struct {
	name  string   // test name (for /tmp paths and expected-output file)
	files []string // testdata/<file>.cm sources (first must contain main)
	want  string   // expected exact stdout
}

var sepTests = []sepTest{
	// two files: extern functions (add, mul)
	{name: "sep_basic", files: []string{"sep_main", "sep_lib"}, want: "7\n12\n"},
	// extern global variable shared between files
	{name: "sep_globals", files: []string{"sep_globals_main", "sep_globals_lib"}, want: "3\n"},
	// three-file call chain: main → compute → double_it
	{name: "sep_chain", files: []string{"sep_chain_main", "sep_chain_a", "sep_chain_b"}, want: "11\n"},
	// mutual recursion across two files (is_odd ↔ is_even)
	{name: "sep_mutual", files: []string{"sep_mutual_a", "sep_mutual_b"}, want: "1\n0\n"},
	// pointer parameter crosses file boundary; malloc used in main file
	{name: "sep_ptr", files: []string{"sep_ptr_main", "sep_ptr_lib"}, want: "2\n4\n6\n8\n10\n"},
}

// compileObj compiles testdata/<name>.cm to an ET_REL object at outPath.
func compileObj(name, outPath string) error {
	srcPath := fmt.Sprintf("testdata/%s.c", name)
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}
	pp := newPreprocessor(nil, nil)
	src, err := pp.Preprocess(string(raw), srcPath)
	if err != nil {
		return fmt.Errorf("preprocess %s: %w", srcPath, err)
	}
	lex := newLexer(src, srcPath)
	yyParse(lex)
	if lex.errors > 0 {
		return fmt.Errorf("%s: %d parse error(s)", name, lex.errors)
	}
	if lex.result == nil {
		return fmt.Errorf("%s: empty program", name)
	}
	// requireMain=false: library files don't need main
	if err := semCheck(lex.result, false); err != nil {
		return fmt.Errorf("%s: %w", name, err)
	}
	irp := genIR(lex.result)
	return genObjectFile(irp, outPath)
}

// TestSepCompile compiles multiple .cm files to .o, links them, and runs the
// result in an Alpine ARM64 container.
func TestSepCompile(t *testing.T) {
	requireProgRunner(t)

	libPath := buildLibgastonc(t)

	for _, tt := range sepTests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			var objPaths []string
			for _, f := range tt.files {
				obj := fmt.Sprintf(testTmp+"/gaston-test-%s-%s.o", tt.name, f)
				objPaths = append(objPaths, obj)
				t.Cleanup(func() { os.Remove(obj) })
				if err := compileObj(f, obj); err != nil {
					t.Fatalf("compile %s: %v", f, err)
				}
			}

			binPath := fmt.Sprintf(testTmp+"/gaston-test-%s", tt.name)
			t.Cleanup(func() { os.Remove(binPath) })
			if err := link(binPath, append(objPaths, libPath)); err != nil {
				t.Fatalf("link: %v", err)
			}

			cmd := progCmd(binPath)
			out, err := cmd.Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d):\nstdout: %s\nstderr: %s",
						ee.ExitCode(), string(out), string(ee.Stderr))
				}
				t.Fatalf("run: %v", err)
			}

			got := string(out)
			if got != tt.want {
				t.Errorf("output mismatch:\n  got  %q\n  want %q", got, tt.want)
			}
		})
	}
}

// compileObjPath compiles a .cm file at srcPath to an ET_REL object at outPath,
// using the given include search paths.
func compileObjPath(srcPath, outPath string, includePaths []string, defines ...string) error {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return fmt.Errorf("read %s: %w", srcPath, err)
	}
	pp := newPreprocessor(includePaths, defines)
	src, err := pp.Preprocess(string(raw), srcPath)
	if err != nil {
		return fmt.Errorf("preprocess %s: %w", srcPath, err)
	}
	lex := newLexer(src, srcPath)
	yyParse(lex)
	if lex.errors > 0 {
		return fmt.Errorf("%s: %d parse error(s)", srcPath, lex.errors)
	}
	if lex.result == nil {
		return fmt.Errorf("%s: empty program", srcPath)
	}
	if err := semCheck(lex.result, false); err != nil {
		return fmt.Errorf("%s: %w", srcPath, err)
	}
	irp := genIR(lex.result)
	return genObjectFile(irp, outPath)
}

// libcTest describes a test that links against the gaston libc (libc/stdio.cm).
type libcTest struct {
	name string // testdata/<name>.cm is the main program
	want string // expected stdout
}

var libcTests = []libcTest{
	// ── Feature 13: libc printf / puts / putchar ──────────────────────────
	{name: "hello_world", want: "Hello, world!\n"},
	{name: "printf_simple", want: "42\n3.140000\n"},
	{name: "printf_fmt", want: "count=42\nstr=hello!\nchar=A\n3+4=7\n"},
	{name: "puts_test", want: "one\ntwo\nthree\n"},
	// ── Feature 14: libc sscanf ───────────────────────────────────────────
	{name: "sscanf_basic", want: "n=42 r=1\ns=hello r=1\na=-7 b=99 r=2\nc=X r=1\n"},
	// ── Feature 15: libc printf float ────────────────────────────────────
	{name: "printf_float", want: "3.140000\n2.72\n1.234568e+04\n0.000123\n123456\n"},
	{name: "printf_f_large", want: "1234567890.000000\n9876543210.500000\n-12345678901.000000\n1000000000.12\n"},
	// ── Feature 16: sprintf / snprintf ───────────────────────────────────
	// snprintf returns would-be-written count per C standard (not actual written count).
	{name: "snprintf_basic", want: "x=42\npi=3.141590\nhello world len=11\nhello len=11\nempty='' len=3\n"},
	// ── Feature 17: sscanf float precision + inf/nan (P1-A, P1-B) ─────────
	{name: "sscanf_fp", want: "n=1 v=3.14159265\nn=1 v=0.001234\nn=1 v=-2.71828\nn=1 v=150\nn=1 v=0.75\nn=1 v=inf\nn=1 v=-inf\nn=1 v=nan\nn=1 v=nan\n"},
	// ── Feature 18: sscanf scanset %[...] (P1-C) ─────────────────────────
	{name: "sscanf_scanset", want: "n=1 s=hello\nn=1 s=hello\nn=1 s=12345\nn=1 s=abc123\nn=2 a=hello b=world\nn=1 s=rest\n"},
	// ── Feature 19: printf %p pointer format (P2-B) ───────────────────────
	{name: "printf_ptr", want: "0x000000000000002a\n0x0000000000000000\n0x00000000deadbeef\n"},
	// ── Feature 20: sscanf signed overflow clamping (P2-C) ───────────────
	{name: "sscanf_overflow", want: "n=1 v=9223372036854775807\nn=1 v=-9223372036854775808\nn=1 v=9223372036854775807\nn=1 v=9223372036854775807\n"},
	// ── Feature 21: sscanf EOF return (P2-D) ─────────────────────────────
	{name: "sscanf_eof", want: "n=-1\nn=-1\nn=1 v=42\nn=0\n"},
	// vadouble_libc: va_arg double in object-file mode
	{name: "vadouble_libc", want: "3 7 100\n"},
}

// buildLibgastonc returns the path to the committed, container-built
// libgastonc.a. It performs no compilation and the caller must NOT remove
// the returned path — it is a tracked artifact.
func buildLibgastonc(t *testing.T) (libPath string) {
	t.Helper()
	// picolibc/libm sources are not vendored on the host — they are built inside the
	// picolibc Docker container (third-party/picolibc/Dockerfile), which extracts the
	// archive to third-party/picolibc/output/lib/libgastonc.a. Host-side tests link
	// against that committed artifact rather than recompiling absent sources.
	// Rebuild it with `task docker-picolibc`.
	// GASTON_LIBGASTONC overrides the archive, e.g. one freshly built by
	// third-party/picolibc/build-native.sh from the working tree's gaston.
	if p := os.Getenv("GASTON_LIBGASTONC"); p != "" {
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("GASTON_LIBGASTONC=%s: %v", p, err)
		}
		return p
	}
	libPath = filepath.Join("third-party", "picolibc", "output", "lib", "libgastonc.a")
	if _, err := os.Stat(libPath); err != nil {
		t.Skipf("prebuilt libgastonc.a not found at %s (run `task docker-picolibc`): %v", libPath, err)
	}
	return libPath
}

// libmIncludePaths returns the include search paths for picolibc libm sources.
// Paths are relative to the cmd/gaston directory (where tests run).
func libmIncludePaths() []string {
	return []string{
		"libm/common",  // fdlibm.h, math_config.h
		"libm/include", // math.h, errno.h, picolibc.h, sys/*, machine/*
	}
}

// TestLibmCompile compiles every picolibc libm/math/*.c source file and
// archives them into libm.a.  This verifies gaston can parse and codegen all
// 87 libm math sources without needing Docker or QEMU.
func TestLibmCompile(t *testing.T) {
	entries, err := os.ReadDir("libm/math")
	if err != nil {
		t.Skipf("libm/math sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := libmIncludePaths()

	var objPaths []string
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		src := "libm/math/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/libm-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths); err != nil {
			t.Errorf("compile %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		objPaths = append(objPaths, obj)
	}
	if len(failed) > 0 {
		t.Fatalf("%d/%d files failed: %v", len(failed), len(failed)+len(objPaths), failed)
	}
	if len(objPaths) == 0 {
		t.Fatal("libm/math contains no .c files")
	}

	libPath := testTmp + "/libm.a"
	t.Cleanup(func() { os.Remove(libPath) })
	if err := archiveCreate(libPath, objPaths); err != nil {
		t.Fatalf("archive libm.a: %v", err)
	}
	t.Logf("built libm.a from %d objects", len(objPaths))
}

// TestDiagPreprocess is a helper to preprocess a file and show lines around an error.
// Not normally run — set the file names in the test to use.
func TestDiagPreprocess(t *testing.T) {
	t.Skip("diagnostic only — enable manually")
	files := []struct {
		src  string
		line int
	}{
		{"libm/common/s_fma.c", 17015},
		{"libm/common/sf_fma.c", 16970},
		{"libm/common/s_llrint.c", 16860},
		{"libm/common/s_llround.c", 16839},
		{"libm/common/sf_llrint.c", 16838},
		{"libm/common/sf_llround.c", 16809},
	}
	includePaths := libmIncludePaths()
	for _, f := range files {
		raw, err := os.ReadFile(f.src)
		if err != nil {
			t.Logf("read %s: %v", f.src, err)
			continue
		}
		pp := newPreprocessor(includePaths, nil)
		src, ppErr := pp.Preprocess(string(raw), f.src)
		if ppErr != nil {
			t.Logf("preprocess %s: %v", f.src, ppErr)
		}
		lines := strings.Split(src, "\n")
		t.Logf("=== %s (%d preprocessed lines, error at %d)", f.src, len(lines), f.line)
		lo := f.line - 5
		if lo < 0 {
			lo = 0
		}
		hi := f.line + 5
		if hi > len(lines) {
			hi = len(lines)
		}
		for i := lo; i < hi; i++ {
			t.Logf("%5d: %s", i+1, lines[i])
		}
	}
}

// preprocessToFile preprocesses srcPath and writes to a temp file, returning the path.
// Used for debugging parse errors by examining the preprocessed output.
func preprocessToFile(srcPath string, includePaths []string) (string, error) {
	raw, err := os.ReadFile(srcPath)
	if err != nil {
		return "", err
	}
	pp := newPreprocessor(includePaths, nil)
	src, err := pp.Preprocess(string(raw), srcPath)
	if err != nil {
		return "", err
	}
	tmp, err := os.CreateTemp("", "gaston-pp-*.c")
	if err != nil {
		return "", err
	}
	defer tmp.Close()
	if _, err := tmp.WriteString(src); err != nil {
		return "", err
	}
	return tmp.Name(), nil
}

// TestLibmCommonCompile compiles every picolibc libm/common/*.c source file.
// It reports failures but does not archive — some files are data-only or
// depend on features still being added.
func TestLibmCommonCompile(t *testing.T) {
	entries, err := os.ReadDir("libm/common")
	if err != nil {
		t.Skipf("libm/common sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := libmIncludePaths()

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		src := "libm/common/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/libm-common-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// tinystdioSkip is the set of tinystdio .c files excluded from TestTinystdioCompile.
var tinystdioSkip = map[string]bool{
	"conv_flt.c": true, // template file #include'd by vfscanf.c, not independently compilable
}

// tinysydioPosixIO is the set of tinystdio files that require -DPOSIX_IO.
var tinystdioPosixIO = map[string]bool{
	"fdopen.c":   true,
	"fmemopen.c": true,
	"fopen.c":    true,
	"freopen.c":  true,
	"posixiob.c": true,
}

// tinystdioIncludePaths returns the include search paths for picolibc tinystdio sources.
func tinystdioIncludePaths() []string {
	tsdir := "picolibc/libc/tinystdio"
	return []string{
		tsdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestTinystdioCompile compiles every picolibc tinystdio/*.c source file (minus the
// known-skipped files) and verifies gaston can parse and codegen each one.
// Files requiring POSIX_IO are compiled with -DPOSIX_IO.
func TestTinystdioCompile(t *testing.T) {
	tsdir := "picolibc/libc/tinystdio"
	entries, err := os.ReadDir(tsdir)
	if err != nil {
		t.Skipf("tinystdio sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := tinystdioIncludePaths()

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if tinystdioSkip[e.Name()] {
			continue
		}
		src := tsdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/tinystdio-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		var defines []string
		if tinystdioPosixIO[e.Name()] {
			defines = append(defines, "POSIX_IO")
		}
		// vfscanf/vfscanff include conv_flt.c which leaks #define base 10
		// unless _WANT_IO_C99_FORMATS makes it a local variable instead.
		switch e.Name() {
		case "vfscanf.c", "vfscanff.c":
			defines = append(defines, "_WANT_IO_C99_FORMATS=1")
		}
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// TestLibc compiles programs against libgastonc.a (the gaston standard C library)
// and runs them in an Alpine ARM64 container.
func TestLibc(t *testing.T) {
	requireProgRunner(t)

	libPath := buildLibgastonc(t)
	includePaths := []string{"libc"}

	for _, tt := range libcTests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			// Compile the main program with the libc include path.
			mainSrc := fmt.Sprintf("testdata/%s.c", tt.name)
			mainObj := fmt.Sprintf(testTmp+"/gaston-test-%s.o", tt.name)
			t.Cleanup(func() { os.Remove(mainObj) })
			if err := compileObjPath(mainSrc, mainObj, includePaths); err != nil {
				t.Fatalf("compile %s: %v", tt.name, err)
			}

			// Link: main.o + libgastonc.a → binary (lazy linking).
			binPath := fmt.Sprintf(testTmp+"/gaston-test-%s", tt.name)
			t.Cleanup(func() { os.Remove(binPath) })
			if err := link(binPath, []string{mainObj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}

			// Run in Alpine ARM64 container.
			cmd := progCmd(binPath)
			out, err := cmd.Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d):\nstdout: %s\nstderr: %s",
						ee.ExitCode(), string(out), string(ee.Stderr))
				}
				t.Fatalf("run: %v", err)
			}

			got := string(out)
			if got != tt.want {
				t.Errorf("output mismatch:\n  got  %q\n  want %q", got, tt.want)
			}
		})
	}
}

// semErrorTest describes a program that semCheck must reject with a specific
// error, or accept with a specific warning.
type semErrorTest struct {
	name  string // testdata/<name>.c
	want  string // expected substring in the message
	warns bool   // a warning, as with gcc 13
}

var semErrorTests = []semErrorTest{
	// ── Item 7: pointer assignment type checking ──────────────────────────
	// Assigning int* to char* is incompatible (neither is void*).
	{name: "err_ptr_incompat", want: "assignment of incompatible pointer types", warns: true},
	// Assigning a non-zero integer to a pointer needs a cast.
	{name: "err_ptr_int", want: "assignment of non-pointer to pointer type", warns: true},
	// Assigning double* to int* is incompatible (FP pointer types are not interchangeable).
	{name: "err_ptr_fp", want: "assignment of incompatible pointer types", warns: true},
	// ── Item 9: const pointer target ─────────────────────────────────────
	// Assigning through a const-qualified pointer must be rejected.
	{name: "err_const_ptr", want: "assignment of read-only location"},

	// ── Parameterised TypePtr / CType byzantine type-checking ─────────────
	// err_typedef_mismatch: IntPtr(=int*) and CharPtr(=char*) look like opaque
	// pointer aliases but must remain incompatible after typedef resolution.
	{name: "err_typedef_mismatch", want: "assignment of incompatible pointer types", warns: true},
	// err_double_ptr_inner: int** and char** are both depth-2 pointers, but the
	// inner element type differs; ctypeEq must recurse to the leaf to catch this.
	{name: "err_double_ptr_inner", want: "assignment of incompatible pointer types", warns: true},
	// err_struct_ptr_alias: CatPtr(=Cat*) and DogPtr(=Dog*) have identical layouts
	// but different struct tags; pointer compatibility is by name, not structure.
	{name: "err_struct_ptr_alias", want: "assignment of incompatible pointer types", warns: true},
	// err_typedef_chain_depth: T2 and U2 both expand to "double pointer" but with
	// int vs char at the leaf; the checker must follow the full typedef chain.
	{name: "err_typedef_chain_depth", want: "assignment of incompatible pointer types", warns: true},
	// err_func_typedef_arg: process() expects AlphaPtr(=Alpha*) but is called with
	// BetaPtr(=Beta*); call-site type check must resolve both typedef chains.
	{name: "err_func_typedef_arg", want: "passing of incompatible pointer types", warns: true},
}

// TestSemErrors verifies that semCheck rejects ill-typed programs, or warns of
// them, with the expected message.
func TestSemErrors(t *testing.T) {
	for _, tt := range semErrorTests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			srcPath := fmt.Sprintf("testdata/%s.c", tt.name)
			raw, err := os.ReadFile(srcPath)
			if err != nil {
				t.Fatalf("read %s: %v", srcPath, err)
			}
			pp := newPreprocessor(nil, nil)
			src, err2 := pp.Preprocess(string(raw), srcPath)
			if err2 != nil {
				t.Fatalf("preprocess: %v", err2)
			}
			lex := newLexer(src, srcPath)
			yyParse(lex)
			if lex.errors > 0 {
				t.Fatalf("parse errors in %s", tt.name)
			}
			said, semErr := quietly(t, func() error { return semCheck(lex.result, false) })
			if tt.warns {
				if semErr != nil || !strings.Contains(said, "warning: ") || !strings.Contains(said, tt.want) {
					t.Errorf("%s: error %v, said %q, want the warning %q", tt.name, semErr, said, tt.want)
				}
				return
			}
			if semErr == nil {
				t.Fatalf("%s: expected semCheck error containing %q, got none", tt.name, tt.want)
			}
			if !strings.Contains(semErr.Error(), tt.want) {
				t.Errorf("%s: error %q does not contain %q", tt.name, semErr.Error(), tt.want)
			}
		})
	}
}

// timeIncludePaths returns the include search paths for picolibc time/ sources.
func timeIncludePaths() []string {
	tdir := "picolibc/libc/time"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// timeSkip lists time/ source files that are not yet supported.
var timeSkip = map[string]bool{}

// TestTimeCompile compiles every picolibc time/*.c source file and verifies
// gaston can parse and codegen each one.
func TestTimeCompile(t *testing.T) {
	tdir := "picolibc/libc/time"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc time sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := timeIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if timeSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/time-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// stringSkip lists string/ source files that are not yet supported.
var stringSkip = map[string]bool{
	"strdup_r.c":       true, // calls _malloc_r (picolibc reentrant malloc)
	"strndup_r.c":      true, // calls _malloc_r (picolibc reentrant malloc)
	"strerror_r.c":     true, // calls _strerror_r (defined in strerror.c, cross-file link dependency)
	"xpg_strerror_r.c": true, // calls _strerror_r (same)
}

// stringIncludePaths returns the include search paths for picolibc string/ sources.
func stringIncludePaths() []string {
	tdir := "picolibc/libc/string"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestStringCompile compiles every picolibc string/*.c source file and verifies
// gaston can parse and codegen each one.
func TestStringCompile(t *testing.T) {
	tdir := "picolibc/libc/string"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc string sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := stringIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if stringSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/string-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// ctypeSkip lists ctype/ source files that are not yet supported.
var ctypeSkip = map[string]bool{}

// ctypeIncludePaths returns the include search paths for picolibc ctype/ sources.
func ctypeIncludePaths() []string {
	tdir := "picolibc/libc/ctype"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
		"picolibc/libc/locale",
	}
}

// TestCtypeCompile compiles every picolibc ctype/*.c source file and verifies
// gaston can parse and codegen each one.
func TestCtypeCompile(t *testing.T) {
	tdir := "picolibc/libc/ctype"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc ctype sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := ctypeIncludePaths()
	defines := []string{"__PICOLIBC__=1", "_LIBC=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if ctypeSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/ctype-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// searchSkip lists search/ source files that are not yet supported.
var searchSkip = map[string]bool{
	"ndbm.c": true, // BSD db internals: function pointer fields in typedef'd struct, local headers
}

// searchIncludePaths returns the include search paths for picolibc search/ sources.
func searchIncludePaths() []string {
	tdir := "picolibc/libc/search"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestSearchCompile compiles every picolibc search/*.c source file and verifies
// gaston can parse and codegen each one.
func TestSearchCompile(t *testing.T) {
	tdir := "picolibc/libc/search"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc search sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := searchIncludePaths()
	defines := []string{"__PICOLIBC__=1", "_LIBC=1", "_SEARCH_PRIVATE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if searchSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/search-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// miscIncludePaths returns the include search paths for picolibc misc/ sources.
func miscIncludePaths() []string {
	return []string{
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestMiscCompile compiles every picolibc misc/*.c source file.
func TestMiscCompile(t *testing.T) {
	tdir := "picolibc/libc/misc"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc misc sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := miscIncludePaths()
	defines := []string{"__PICOLIBC__=1", "_LIBC=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/misc-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// argzSkip lists argz/ source files that are not yet supported.
var argzSkip = map[string]bool{}

// TestArgzCompile compiles every picolibc argz/*.c source file.
func TestArgzCompile(t *testing.T) {
	tdir := "picolibc/libc/argz"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc argz sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := miscIncludePaths()
	defines := []string{"__PICOLIBC__=1", "_LIBC=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if argzSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/argz-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// stdlibSkip lists stdlib/ source files that are not yet supported.
var stdlibSkip = map[string]bool{}

// stdlibIncludePaths returns the include search paths for picolibc stdlib/ sources.
func stdlibIncludePaths() []string {
	tdir := "picolibc/libc/stdlib"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestStdlibCompile compiles every picolibc stdlib/*.c source file and verifies
// gaston can parse and codegen each one.
func TestStdlibCompile(t *testing.T) {
	tdir := "picolibc/libc/stdlib"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc stdlib sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := stdlibIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1", "_LIBC=1", "__SINGLE_THREAD=1", "TINY_STDIO=1", "MALLOC_PROVIDED=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if stdlibSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/stdlib-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// localeSkip lists locale/ source files that are not yet supported.
var localeSkip = map[string]bool{}

// localeIncludePaths returns the include search paths for picolibc locale/ sources.
func localeIncludePaths() []string {
	tdir := "picolibc/libc/locale"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestLocaleCompile compiles every picolibc locale/*.c source file and verifies
// gaston can parse and codegen each one.
func TestLocaleCompile(t *testing.T) {
	tdir := "picolibc/libc/locale"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc locale sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := localeIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if localeSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/locale-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// posixSkip lists posix/ source files that are not yet supported.
var posixSkip = map[string]bool{
	"engine.c":  true, // template file #include'd by regexec.c, not independently compilable
	"regexec.c": true, // regmatch_t array param type mismatch in smatcher call
}

// posixIncludePaths returns the include search paths for picolibc posix/ sources.
func posixIncludePaths() []string {
	tdir := "picolibc/libc/posix"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestPosixCompile compiles every picolibc posix/*.c source file and verifies
// gaston can parse and codegen each one.
func TestPosixCompile(t *testing.T) {
	tdir := "picolibc/libc/posix"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc posix sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := posixIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if posixSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/posix-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// signalSkip lists signal/ source files that are not yet supported.
var signalSkip = map[string]bool{}

// signalIncludePaths returns the include search paths for picolibc signal/ sources.
func signalIncludePaths() []string {
	tdir := "picolibc/libc/signal"
	return []string{
		tdir,
		"libm/include",
		"picolibc/libc/include",
	}
}

// TestSignalCompile compiles every picolibc signal/*.c source file and verifies
// gaston can parse and codegen each one.
func TestSignalCompile(t *testing.T) {
	tdir := "picolibc/libc/signal"
	entries, err := os.ReadDir(tdir)
	if err != nil {
		t.Skipf("picolibc signal sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := signalIncludePaths()
	defines := []string{"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"}

	passed := 0
	var failed []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".c") {
			continue
		}
		if signalSkip[e.Name()] {
			continue
		}
		src := tdir + "/" + e.Name()
		obj := fmt.Sprintf(testTmp+"/signal-%s.o", strings.TrimSuffix(e.Name(), ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths, defines...); err != nil {
			t.Logf("FAIL %s: %v", e.Name(), err)
			failed = append(failed, e.Name())
			continue
		}
		passed++
	}
	t.Logf("%d passed, %d failed", passed, len(failed))
	if len(failed) > 0 {
		t.Errorf("failed files: %v", failed)
	}
}

// TestDockerRun compiles each test program, links it with libgastonc.a,
// and runs it in an Alpine ARM64 container, comparing stdout to the expected string.
func TestDockerRun(t *testing.T) {
	requireProgRunner(t)

	libPath := buildLibgastonc(t)

	for _, tt := range featureTests {
		tt := tt // capture loop variable
		t.Run(tt.name, func(t *testing.T) {
			// Compile to object file.
			mainSrc := fmt.Sprintf("testdata/%s.c", tt.name)
			mainObj := fmt.Sprintf(testTmp+"/gaston-test-%s.o", tt.name)
			t.Cleanup(func() { os.Remove(mainObj) })
			if err := compileObjPath(mainSrc, mainObj, nil); err != nil {
				t.Fatalf("compile: %v", err)
			}

			// Link: main.o + libgastonc.a → binary.
			binPath := fmt.Sprintf(testTmp+"/gaston-test-%s", tt.name)
			t.Cleanup(func() { os.Remove(binPath) })
			if err := link(binPath, []string{mainObj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}

			cmd := progCmd(binPath)
			cmd.Stdin = strings.NewReader(tt.stdin)
			out, err := cmd.Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d):\nstdout: %s\nstderr: %s",
						ee.ExitCode(), string(out), string(ee.Stderr))
				}
				t.Fatalf("run: %v", err)
			}

			got := string(out)
			if got != tt.want {
				t.Errorf("output mismatch:\n  got  %q\n  want %q", got, tt.want)
			}
		})
	}
}

// TestTinystdioRun compiles picolibc's tinystdio snprintf chain with gaston,
// links with a test program, and runs in Docker to verify function-pointer-
// based stdio works end to end.
func TestTinystdioRun(t *testing.T) {
	requireProgRunner(t)

	tsdir := "picolibc/libc/tinystdio"
	if _, err := os.Stat(tsdir); err != nil {
		t.Skipf("tinystdio sources not present on host (built in the picolibc container): %v", err)
	}
	includePaths := tinystdioIncludePaths()

	// Minimal set of tinystdio .c files needed for snprintf.
	tsFiles := []string{
		"snprintf.c",
		"vfprintf.c",
		"filestrput.c",
		"dtoa_engine.c",
		"dtoa_data.c",
	}
	var tsObjs []string
	for _, f := range tsFiles {
		src := tsdir + "/" + f
		obj := fmt.Sprintf(testTmp+"/gaston-ts-%s.o", strings.TrimSuffix(f, ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, includePaths,
			"__PICOLIBC__=1", "TINY_STDIO=1", "FORMAT_DEFAULT_DOUBLE=1"); err != nil {
			t.Fatalf("compile tinystdio %s: %v", f, err)
		}
		tsObjs = append(tsObjs, obj)
	}

	// Picolibc string functions (strcmp, strlen).
	stringDir := "picolibc/libc/string"
	for _, f := range []string{"strcmp.c", "strlen.c"} {
		src := stringDir + "/" + f
		obj := fmt.Sprintf(testTmp+"/gaston-ts-str-%s.o", strings.TrimSuffix(f, ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, stringIncludePaths(),
			"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"); err != nil {
			t.Fatalf("compile string %s: %v", f, err)
		}
		tsObjs = append(tsObjs, obj)
	}

	// Gaston's libc for print_char/errno.
	libPath := buildLibgastonc(t)

	// Compile the test program.
	testSrc := "testdata/tinystdio_snprintf.c"
	testObj := testTmp + "/gaston-ts-test.o"
	t.Cleanup(func() { os.Remove(testObj) })
	if err := compileObjPath(testSrc, testObj, nil); err != nil {
		t.Fatalf("compile test: %v", err)
	}

	// Link everything.
	binPath := testTmp + "/gaston-ts-test"
	t.Cleanup(func() { os.Remove(binPath) })
	linkInputs := append([]string{testObj}, tsObjs...)
	linkInputs = append(linkInputs, libPath)
	if err := link(binPath, linkInputs); err != nil {
		t.Fatalf("link: %v", err)
	}

	// Run in Docker.
	cmd := progCmd(binPath)
	out, err := cmd.Output()
	if err != nil {
		if ee, ok := err.(*exec.ExitError); ok {
			t.Fatalf("run failed (exit %d):\nstdout: %s\nstderr: %s",
				ee.ExitCode(), string(out), string(ee.Stderr))
		}
		t.Fatalf("run: %v", err)
	}

	want := "A\nB\nhello\n"
	// snprintf("hello") → buf contains "hello", printed char-by-char
	if got := string(out); got != want {
		t.Errorf("output mismatch:\n  got  %q\n  want %q", got, want)
	}
}

// TestPicolibcRun compiles picolibc test programs with gaston, links them
// against gaston's libc and picolibc string functions, and runs in Docker.
func TestPicolibcRun(t *testing.T) {
	requireProgRunner(t)
	if _, err := os.Stat("picolibc/libc/string"); err != nil {
		t.Skipf("picolibc sources not present on host (built in the picolibc container): %v", err)
	}

	// Build gaston's libc archive (printf, snprintf, errno, etc.)
	libPath := buildLibgastonc(t)

	// Picolibc string functions needed by the test programs.
	stringDir := "picolibc/libc/string"
	stringFuncs := []string{"strcmp.c", "strlen.c", "strcpy.c"}
	var stringObjs []string
	for _, f := range stringFuncs {
		src := stringDir + "/" + f
		obj := fmt.Sprintf(testTmp+"/gaston-ptest-%s.o", strings.TrimSuffix(f, ".c"))
		t.Cleanup(func() { os.Remove(obj) })
		if err := compileObjPath(src, obj, stringIncludePaths(),
			"__SVID_VISIBLE=1", "__POSIX_VISIBLE=1", "__XSI_VISIBLE=1"); err != nil {
			t.Fatalf("compile %s: %v", f, err)
		}
		stringObjs = append(stringObjs, obj)
	}

	testDir := "picolibc/test/libc-testsuite"
	testIncludePaths := []string{
		"picolibc/libc/tinystdio",
		"libm/include",
		"picolibc/libc/include",
		testDir,
	}
	testDefines := []string{"__PICOLIBC__=1", "TINY_STDIO=1"}

	tests := []struct {
		name string // source file base name without .c
		want string // expected stdout
	}{
		{name: "snprintf", want: "snprintf test passed\n"},
	}

	for _, tt := range tests {
		tt := tt
		t.Run(tt.name, func(t *testing.T) {
			src := testDir + "/" + tt.name + ".c"
			obj := fmt.Sprintf(testTmp+"/gaston-ptest-%s.o", tt.name)
			t.Cleanup(func() { os.Remove(obj) })
			if err := compileObjPath(src, obj, testIncludePaths, testDefines...); err != nil {
				t.Fatalf("compile %s: %v", tt.name, err)
			}

			binPath := fmt.Sprintf(testTmp+"/gaston-ptest-%s", tt.name)
			t.Cleanup(func() { os.Remove(binPath) })
			linkInputs := append([]string{obj}, stringObjs...)
			linkInputs = append(linkInputs, libPath)
			if err := link(binPath, linkInputs); err != nil {
				t.Fatalf("link: %v", err)
			}

			cmd := progCmd(binPath)
			out, err := cmd.Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d):\nstdout: %s\nstderr: %s",
						ee.ExitCode(), string(out), string(ee.Stderr))
				}
				t.Fatalf("run: %v", err)
			}

			got := string(out)
			if got != tt.want {
				t.Errorf("output mismatch:\n  got  %q\n  want %q", got, tt.want)
			}
		})
	}
}

// TestAttrSectionELF compiles attr_section_verify.c and inspects the produced
// ELF object file to confirm that each function/variable landed in the section
// named by its __attribute__((section("..."))) rather than the default .text.
// This test does not require Docker; it runs entirely on the host.
func TestAttrSectionELF(t *testing.T) {
	obj := testTmp + "/gaston-test-attr-section-verify.o"
	t.Cleanup(func() { os.Remove(obj) })

	if err := compileObj("attr_section_verify", obj); err != nil {
		t.Fatalf("compile: %v", err)
	}

	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()

	syms, err := ef.Symbols()
	if err != nil {
		t.Fatalf("read symbol table: %v", err)
	}

	// Map symbol name → expected section name.
	want := map[string]string{
		"hot_fn":    ".text.hot",
		"cold_fn":   ".text.cold",
		"cfg_val":   ".rodata.cfg",
		"normal_fn": ".text",
	}

	found := map[string]bool{}
	for _, sym := range syms {
		expected, ok := want[sym.Name]
		if !ok {
			continue
		}
		found[sym.Name] = true
		if int(sym.Section) >= len(ef.Sections) {
			t.Errorf("symbol %q: section index %d out of range", sym.Name, sym.Section)
			continue
		}
		got := ef.Sections[sym.Section].Name
		if got != expected {
			t.Errorf("symbol %q: in section %q, want %q", sym.Name, got, expected)
		}
	}

	for name := range want {
		if !found[name] {
			t.Errorf("symbol %q not found in object file", name)
		}
	}
}

// TestAttrAliasELF compiles attr_alias.c and checks the object file's symbol
// table to verify that alias symbols:
//   - exist as defined (not SHN_UNDEF) symbols
//   - share the same section and value (offset) as the originals
//
// Currently fails: the alias attribute is silently dropped, so "aliased" and
// "aliased_val" appear as undefined external references rather than aliases.
func TestAttrAliasELF(t *testing.T) {
	obj := testTmp + "/gaston-test-attr-alias.o"
	t.Cleanup(func() { os.Remove(obj) })

	if err := compileObj("attr_alias", obj); err != nil {
		t.Fatalf("compile: %v", err)
	}

	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()

	syms, err := ef.Symbols()
	if err != nil {
		t.Fatalf("read symbol table: %v", err)
	}

	symMap := map[string]elf.Symbol{}
	for _, s := range syms {
		symMap[s.Name] = s
	}

	checkAlias := func(aliasName, origName string) {
		t.Helper()
		orig, ok := symMap[origName]
		if !ok {
			t.Errorf("original symbol %q not found in object", origName)
			return
		}
		alias, ok := symMap[aliasName]
		if !ok {
			t.Errorf("alias symbol %q not found in object", aliasName)
			return
		}
		if alias.Section == elf.SHN_UNDEF {
			t.Errorf("alias %q is SHN_UNDEF; should be defined at same location as %q",
				aliasName, origName)
			return
		}
		if alias.Value != orig.Value {
			t.Errorf("alias %q value 0x%x != original %q value 0x%x",
				aliasName, alias.Value, origName, orig.Value)
		}
		if alias.Section != orig.Section {
			origSect := ef.Sections[orig.Section].Name
			aliasSect := ef.Sections[alias.Section].Name
			t.Errorf("alias %q in section %q; original %q in section %q — must be the same",
				aliasName, aliasSect, origName, origSect)
		}
	}

	checkAlias("aliased", "original")         // function alias
	checkAlias("aliased_val", "original_val") // variable alias
}

// TestAlignasGlobalELF compiles alignas_global.c and verifies that global
// variables declared with _Alignas(N) have symbol values (byte offsets within
// their section) that are multiples of N.  The test does not require Docker.
//
// Currently fails: _Alignas is silently dropped, so aligned16/aligned32/bss_aligned
// land at whatever offset the default layout assigns.
func TestAlignasGlobalELF(t *testing.T) {
	obj := testTmp + "/gaston-test-alignas-global.o"
	t.Cleanup(func() { os.Remove(obj) })

	if err := compileObj("alignas_global", obj); err != nil {
		t.Fatalf("compile: %v", err)
	}

	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()

	syms, err := ef.Symbols()
	if err != nil {
		t.Fatalf("read symbol table: %v", err)
	}

	want := map[string]int{
		"aligned16":   16,
		"aligned32":   32,
		"bss_aligned": 16,
	}

	found := map[string]bool{}
	for _, sym := range syms {
		align, ok := want[sym.Name]
		if !ok {
			continue
		}
		found[sym.Name] = true
		if sym.Value%uint64(align) != 0 {
			t.Errorf("symbol %q: value 0x%x is not %d-byte aligned", sym.Name, sym.Value, align)
		}
	}
	for name := range want {
		if !found[name] {
			t.Errorf("symbol %q not found in object file", name)
		}
	}
}

// TestBuiltinFpclassifyELF compiles builtin_fpclassify.c and verifies that
// __builtin_isnan, __builtin_isinf, and __builtin_copysign are emitted as
// inline code rather than calls to undefined external symbols.
//
// Currently fails: gaston treats these as ordinary function calls, so the
// object file contains SHN_UNDEF references to "__builtin_isnan" etc.
// Once implemented as intrinsics, those undefined symbols must not appear.
func TestBuiltinFpclassifyELF(t *testing.T) {
	obj := testTmp + "/gaston-test-builtin-fpclassify.o"
	t.Cleanup(func() { os.Remove(obj) })

	if err := compileObj("builtin_fpclassify", obj); err != nil {
		t.Fatalf("compile: %v", err)
	}

	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()

	syms, err := ef.Symbols()
	if err != nil {
		t.Fatalf("read symbol table: %v", err)
	}

	// Any of these appearing as SHN_UNDEF means gaston emitted a call
	// instruction to an external function instead of inlining the operation.
	mustBeInlined := []string{
		"__builtin_isnan",
		"__builtin_isinf",
		"__builtin_copysign",
	}

	for _, sym := range syms {
		if sym.Section != elf.SHN_UNDEF {
			continue
		}
		for _, name := range mustBeInlined {
			if sym.Name == name {
				t.Errorf("builtin %q emitted as undefined external call — must be inlined as an intrinsic", name)
			}
		}
	}
}

// TestBuiltinExtrasELF verifies that the additional GCC builtins added to
// support picolibc are handled as intrinsics (no SHN_UNDEF references):
//   - __builtin_ffs / __builtin_ffsl: find-first-set (IRFfs inline)
//   - __builtin_signbit / __builtin_isfinite / __builtin_isnormal: FP
//     classification macros that expand to __builtin_copysign/__builtin_isnan/
//     __builtin_isinf intrinsics — none should appear as external calls.
func TestBuiltinExtrasELF(t *testing.T) {
	obj := testTmp + "/gaston-test-builtin-extras.o"
	t.Cleanup(func() { os.Remove(obj) })

	if err := compileObj("builtin_extras", obj); err != nil {
		t.Fatalf("compile: %v", err)
	}

	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatalf("open ELF: %v", err)
	}
	defer ef.Close()

	syms, err := ef.Symbols()
	if err != nil {
		t.Fatalf("read symbol table: %v", err)
	}

	// These must never appear as undefined externals — they must be inlined.
	mustBeInlined := []string{
		"__builtin_ffs",
		"__builtin_ffsl",
		"__builtin_signbit",
		"__builtin_isfinite",
		"__builtin_isnormal",
		"__builtin_isnan",
		"__builtin_isinf",
		"__builtin_copysign",
	}

	for _, sym := range syms {
		if sym.Section != elf.SHN_UNDEF {
			continue
		}
		for _, name := range mustBeInlined {
			if sym.Name == name {
				t.Errorf("builtin %q emitted as undefined external call — must be inlined", name)
			}
		}
	}
}
