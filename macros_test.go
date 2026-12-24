package main

import (
	"maps"
	"math/big"
	"os"
	"slices"
	"strings"
	"testing"
)

// The predefined macros are those of gcc 13 on aarch64, testdata/gccmacros,
// but for what the three lists below say. A name of gcc's that gaston lacks or
// gives another value, and that is in no list, fails the test, and so does a
// name of gaston's own.
//
// A name that ends in * stands for all that start so.

// gastonLacks are gcc's names that gaston must not define, or does not.
var gastonLacks = map[string]string{
	// Instructions and intrinsics that gaston does not offer: programs choose
	// <arm_neon.h>, <arm_acle.h> or inline asm by these.
	"__ARM_NEON":                    "no vectors, no <arm_neon.h>",
	"__ARM_FEATURE_CLZ":             "gaston emits clz, but what asks for this uses asm or <arm_acle.h>",
	"__ARM_FEATURE_FMA":             "likewise, of fmadd",
	"__ARM_FEATURE_IDIV":            "likewise, of sdiv",
	"__ARM_FEATURE_NUMERIC_MAXMIN":  "likewise, of fmaxnm",
	"__ARM_FP16_*":                  "no __fp16",
	"__BFLT16_*":                    "no __bf16",
	"__FLT16_*":                     "no _Float16",
	"__FLT32_*":                     "no _Float32",
	"__FLT64_*":                     "no _Float64",
	"__FLT128_*":                    "no _Float128",
	"__FLT32X_*":                    "no _Float32x",
	"__FLT64X_*":                    "no _Float64x",
	"__FP_FAST_FMAF32":              "no _Float32",
	"__FP_FAST_FMAF32x":             "no _Float32x",
	"__FP_FAST_FMAF64":              "no _Float64",
	"__DEC32_*":                     "no decimal floating point",
	"__DEC64_*":                     "no decimal floating point",
	"__DEC128_*":                    "no decimal floating point",
	"__DEC_EVAL_METHOD__":           "no decimal floating point",
	"__DECIMAL_BID_FORMAT__":        "no decimal floating point",
	"__PIC__":                       "the code is not position independent",
	"__pic__":                       "the code is not position independent",
	"__PIE__":                       "the executables are static, not position independent",
	"__pie__":                       "the executables are static, not position independent",
	"__SSP_STRONG__":                "no stack protector",
	"__GCC_ASM_FLAG_OUTPUTS__":      "no flag outputs of asm",
	"__GCC_HAVE_DWARF2_CFI_ASM":     "no unwind tables",
	"__HAVE_SPECULATION_SAFE_VALUE": "no __builtin_speculation_safe_value",
	// True of gaston, or harmless, and left out: nothing found reads them.
	"__AARCH64_CMODEL_SMALL__":           "true; nothing reads it",
	"__GCC_CONSTRUCTIVE_SIZE":            "of C++",
	"__GCC_DESTRUCTIVE_SIZE":             "of C++",
	"__GNUC_EXECUTION_CHARSET_NAME":      "true; nothing reads it",
	"__GNUC_WIDE_EXECUTION_CHARSET_NAME": "true; nothing reads it",
	// From glibc's <stdc-predef.h>, which gcc includes first. Neither of
	// gaston's libraries has it, and musl-gcc defines none of these.
	"_STDC_PREDEF_H":             "glibc's header",
	"__STDC_IEC_559__":           "glibc's header",
	"__STDC_IEC_559_COMPLEX__":   "glibc's header",
	"__STDC_IEC_60559_BFP__":     "glibc's header",
	"__STDC_IEC_60559_COMPLEX__": "glibc's header",
	"__STDC_ISO_10646__":         "glibc's header",
}

// gastonDiffers are the names that both define with different values, and
// gaston's.
var gastonDiffers = map[string][2]string{
	"__GNUC__":            {"4", "claims GCC 4.2.1, as clang does: a higher claim makes programs use what gaston lacks"},
	"__GNUC_MINOR__":      {"2", "of 4.2.1"},
	"__GNUC_PATCHLEVEL__": {"1", "of 4.2.1"},
	"__GXX_ABI_VERSION":   {"1002", "of GCC 4.2"},
	"__VERSION__":         {`"4.2.1 compatible gaston"`, "names the compiler"},
	"__ARM_FP":            {"12", "no half precision (2)"},
	"__DECIMAL_DIG__":     {"17", "long double has double's precision"},
	// long double has double's precision, by the owner's decision.
	"__LDBL_MANT_DIG__":    {"53", ""},
	"__LDBL_DIG__":         {"15", ""},
	"__LDBL_DECIMAL_DIG__": {"17", ""},
	"__LDBL_MIN_EXP__":     {"(-1021)", ""},
	"__LDBL_MAX_EXP__":     {"1024", ""},
	"__LDBL_MIN_10_EXP__":  {"(-307)", ""},
	"__LDBL_MAX_10_EXP__":  {"308", ""},
	"__LDBL_MAX__":         {"1.7976931348623157e+308L", ""},
	"__LDBL_NORM_MAX__":    {"1.7976931348623157e+308L", ""},
	"__LDBL_MIN__":         {"2.2250738585072014e-308L", ""},
	"__LDBL_EPSILON__":     {"2.2204460492503131e-16L", ""},
	"__LDBL_DENORM_MIN__":  {"4.9406564584124654e-324L", ""},
}

// muslDiffers are the names that differ with -musl, where long double has the
// size of double too: GCC has no such option on AArch64.
var muslDiffers = map[string][2]string{
	"__SIZEOF_LONG_DOUBLE__": {"8", ""},
	// Without the L: -mlong-double-64 gives the values of double.
	"__LDBL_MANT_DIG__":    {"53", ""},
	"__LDBL_DIG__":         {"15", ""},
	"__LDBL_DECIMAL_DIG__": {"17", ""},
	"__LDBL_MIN_EXP__":     {"(-1021)", ""},
	"__LDBL_MAX_EXP__":     {"1024", ""},
	"__LDBL_MIN_10_EXP__":  {"(-307)", ""},
	"__LDBL_MAX_10_EXP__":  {"308", ""},
	"__LDBL_MAX__":         {"1.7976931348623157e+308", ""},
	"__LDBL_NORM_MAX__":    {"1.7976931348623157e+308", ""},
	"__LDBL_MIN__":         {"2.2250738585072014e-308", ""},
	"__LDBL_EPSILON__":     {"2.2204460492503131e-16", ""},
	"__LDBL_DENORM_MIN__":  {"4.9406564584124654e-324", ""},
}

// gastonOnly are names that gcc does not define.
var gastonOnly = map[string]string{
	"__STDC_NO_THREADS__":          "the default runtime has no threads; not defined with -musl",
	"__GASTON__":                   "names the compiler",
	"__INT*_FMT*":                  "clang's, for <inttypes.h>",
	"__UINT*_FMT*":                 "clang's, for <inttypes.h>",
	"__SIZE_FMT*":                  "clang's",
	"__PTRDIFF_FMT*":               "clang's",
	"__INT64_C_SUFFIX__":           "clang's",
	"__UINT32_C_SUFFIX__":          "clang's",
	"__UINT64_C_SUFFIX__":          "clang's",
	"__INTMAX_C_SUFFIX__":          "clang's",
	"__UINTMAX_C_SUFFIX__":         "clang's",
	"__INT128_TYPE__":              "clang's",
	"__UINT128_TYPE__":             "clang's",
	"__BOOL_WIDTH__":               "clang's",
	"__LLONG_WIDTH__":              "clang's",
	"__POINTER_WIDTH__":            "clang's",
	"__UINTMAX_WIDTH__":            "clang's",
	"__UINTPTR_WIDTH__":            "clang's",
	"__LITTLE_ENDIAN__":            "clang's",
	"_ATTRIBUTE":                   "for picolibc",
	"_HAVE_*":                      "picolibc's configuration",
	"__HAVE_*":                     "picolibc's configuration",
	"__PICOLIBC_FALLTHROUGH":       "for picolibc",
	"__GNUCLIKE_PRAGMA_DIAGNOSTIC": "for picolibc",
	"__builtin_copysignl":          "a builtin that gaston has as a macro",
	"__builtin_issignalingl":       "a builtin that gaston has as a macro",
	"__builtin_offsetof":           "a builtin that gaston has as a macro",
}

func listed[V any](list map[string]V, name string) (V, bool) {
	if v, ok := list[name]; ok {
		return v, true
	}
	for pattern, v := range list {
		parts := strings.Split(pattern, "*")
		if len(parts) == 1 || !strings.HasPrefix(name, parts[0]) {
			continue
		}
		rest, ok := name[len(parts[0]):], true
		for _, part := range parts[1:] {
			i := strings.Index(rest, part)
			if ok = i >= 0; !ok {
				break
			}
			rest = rest[i+len(part):]
		}
		if ok {
			return v, true
		}
	}
	var none V
	return none, false
}

// macroTable reads the output of -dM: name (with its parameters) → value.
func macroTable(text string) map[string]string {
	m := map[string]string{}
	for _, line := range strings.Split(text, "\n") {
		if rest, ok := strings.CutPrefix(line, "#define "); ok {
			name, value, _ := strings.Cut(rest, " ")
			if i := strings.IndexByte(name, '('); i >= 0 {
				// Only the name of a function-like macro is compared.
				name, value = name[:i], ""
			}
			m[name] = strings.TrimSpace(value)
		}
	}
	return m
}

// sameMacro compares two replacement texts. Floating constants are compared by
// value and type, for GCC writes more digits, and double as a cast of a long
// double.
func sameMacro(a, b string) bool {
	if a == b {
		return true
	}
	number := func(s string) (*big.Float, byte) {
		kind, prec := byte('d'), uint(53)
		if inner, ok := strings.CutPrefix(s, "((double)"); ok {
			s = strings.TrimSuffix(strings.TrimSuffix(inner, ")"), "L")
		} else if t, ok := strings.CutSuffix(s, "F"); ok {
			s, kind, prec = t, 'f', 24
		} else if t, ok := strings.CutSuffix(s, "L"); ok {
			s, kind, prec = t, 'l', 113
		}
		if !strings.ContainsAny(s, ".e") {
			return nil, 0
		}
		v, _, err := big.ParseFloat(s, 10, prec, big.ToNearestEven)
		if err != nil {
			return nil, 0
		}
		return v, kind
	}
	x, xk := number(a)
	y, yk := number(b)
	return x != nil && y != nil && xk == yk && x.Cmp(y) == 0
}

func TestPredefinedMacros(t *testing.T) {
	bin := driverBin(t)
	dir := t.TempDir()
	type mode struct {
		gcc  string
		musl bool
		args []string
	}
	modes := []mode{{gcc: "gnu17"}, {gcc: "gnu17", musl: true, args: []string{"-musl", "-nostdinc"}}, {gcc: "c89", args: []string{"-ansi"}}}
	for _, std := range []string{"c89", "gnu89", "c99", "gnu99", "c11", "gnu11", "c17", "gnu17"} {
		modes = append(modes, mode{gcc: std, args: []string{"-std=" + std}})
	}
	for _, m := range modes {
		data, err := os.ReadFile("testdata/gccmacros/" + m.gcc + ".txt")
		if err != nil {
			t.Fatal(err)
		}
		gcc := macroTable(string(data))
		got := runIn(t, dir, bin, append(m.args, "-E", "-dM", "-")...)
		if got.status != 0 {
			t.Fatalf("%v: %s", m.args, got.stderr)
		}
		gaston := macroTable(got.stdout)
		for name, want := range gcc {
			have, defined := gaston[name]
			differs, isDiff := gastonDiffers[name]
			if d, ok := muslDiffers[name]; ok && m.musl {
				differs, isDiff = d, true
			}
			_, lacks := listed(gastonLacks, name)
			switch {
			case lacks:
				if defined {
					t.Errorf("%v: %s is defined, and listed as not to be", m.args, name)
				}
			case !defined:
				t.Errorf("%v: %s is not defined; gcc has %q", m.args, name, want)
			case isDiff:
				if have != differs[0] {
					t.Errorf("%v: %s is %q, listed as %q", m.args, name, have, differs[0])
				}
			case !sameMacro(have, want):
				t.Errorf("%v: %s is %q; gcc has %q", m.args, name, have, want)
			}
		}
		for name, have := range gaston {
			if _, ok := gcc[name]; ok {
				continue
			}
			if _, ok := listed(gastonOnly, name); !ok {
				t.Errorf("%v: %s (%q) is not gcc's and not listed", m.args, name, have)
			}
		}
	}
}

// The options that permit what gaston does not do show in the predefined
// macros as they do with gcc (testdata/gccmacros/math-options.txt).
func TestMathOptionMacros(t *testing.T) {
	bin := driverBin(t)
	dir := t.TempDir()
	data, err := os.ReadFile("testdata/gccmacros/math-options.txt")
	if err != nil {
		t.Fatal(err)
	}
	macros := func(args []string) map[string]bool {
		got := runIn(t, dir, bin, append(args, "-w", "-E", "-dM", "-")...)
		if got.status != 0 {
			t.Fatalf("%v: %s", args, got.stderr)
		}
		m := map[string]bool{}
		for _, l := range strings.Split(got.stdout, "\n") {
			// __NO_INLINE__ is of -O, which gaston does not follow.
			if l != "" && !strings.HasPrefix(l, "#define __NO_INLINE__ ") {
				m[l] = true
			}
		}
		return m
	}
	base := macros(nil)
	var options []string
	want := map[string]bool{}
	cases := 0
	check := func() {
		if options == nil {
			return
		}
		cases++
		got := map[string]bool{}
		with := macros(options)
		for l := range with {
			if !base[l] {
				got["+"+l] = true
			}
		}
		for l := range base {
			if !with[l] {
				got["-"+l] = true
			}
		}
		if !maps.Equal(got, want) {
			t.Errorf("%v: changes %v; gcc %v", options, slices.Sorted(maps.Keys(got)), slices.Sorted(maps.Keys(want)))
		}
	}
	for _, line := range strings.Split(string(data), "\n") {
		if list, ok := strings.CutPrefix(line, "@ "); ok {
			check()
			options, want = strings.Fields(list), map[string]bool{}
		} else if strings.HasPrefix(line, "+") || strings.HasPrefix(line, "-") {
			want[line] = true
		}
	}
	check()
	if cases < 50 {
		t.Errorf("only %d cases", cases)
	}
}

// A known difference that stays (third-party/programs/README.md): no -O level
// says the code is optimized. Code under #ifdef __OPTIMIZE__ relies on calls
// being removed that gaston keeps, so defining it would break the link.
func TestNoOptimizeMacros(t *testing.T) {
	bin := driverBin(t)
	dir := t.TempDir()
	for _, level := range []string{"-O", "-O1", "-O2", "-O3", "-Os", "-Oz", "-Og", "-Ofast"} {
		got := runIn(t, dir, bin, level, "-E", "-dM", "-")
		m := macroTable(got.stdout)
		_, optimize := m["__OPTIMIZE__"]
		_, size := m["__OPTIMIZE_SIZE__"]
		if _, noInline := m["__NO_INLINE__"]; got.status != 0 || optimize || size || !noInline {
			t.Errorf("%s: __OPTIMIZE__ %v, __OPTIMIZE_SIZE__ %v, __NO_INLINE__ %v, status %d", level, optimize, size, noInline, got.status)
		}
	}
}

// Under -mstrict-align the macro that offers unaligned access is gone, unlike
// gcc 13, whose own code then keeps to alignment while gaston's does not.
func TestStrictAlignMacro(t *testing.T) {
	bin := driverBin(t)
	dir := t.TempDir()
	for _, tt := range []struct {
		args []string
		want bool
	}{
		{nil, true},
		{[]string{"-mstrict-align"}, false},
		{[]string{"-mstrict-align", "-mno-strict-align"}, true},
	} {
		got := runIn(t, dir, bin, append(tt.args, "-E", "-dM", "-")...)
		if _, ok := macroTable(got.stdout)["__ARM_FEATURE_UNALIGNED"]; ok != tt.want {
			t.Errorf("%v: __ARM_FEATURE_UNALIGNED defined %v, want %v", tt.args, ok, tt.want)
		}
	}
}
