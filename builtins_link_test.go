package main

import (
	"debug/elf"
	"maps"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// builtinCalls are the calls of the builtins whose arguments a signature does
// not describe.
var builtinCalls = map[string]string{
	"va_start": "__builtin_va_start(ap, n)",
	"va_end":   "__builtin_va_end(ap)",
	"va_copy":  "__builtin_va_copy(ap2, ap)",

	"constant_p":         "__builtin_constant_p(n)",
	"classify_type":      "__builtin_classify_type(n)",
	"choose_expr":        "__builtin_choose_expr(1, n, x)",
	"types_compatible_p": "__builtin_types_compatible_p(int, typeof(n))",
	"offsetof":           "__builtin_offsetof(struct s, b)",
	"expect":             "__builtin_expect(n, 0)",

	"object_size":         "__builtin_object_size(p, 0)",
	"dynamic_object_size": "__builtin_dynamic_object_size(p, 0)",
	"copysignl":           "__builtin_copysignl(x, x)",
	"issignalingl":        "__builtin_issignalingl(x)",

	"add_overflow":   "__builtin_add_overflow(w, w, &w)",
	"sub_overflow":   "__builtin_sub_overflow(w, w, &w)",
	"mul_overflow":   "__builtin_mul_overflow(w, w, &w)",
	"return_address": "__builtin_return_address(0)",
	"frame_address":  "__builtin_frame_address(0)",
	"prefetch":       "__builtin_prefetch(p)",
	"fpclassify":     "__builtin_fpclassify(0, 1, 2, 3, 4, x)",
}

// allBuiltins maps every __builtin_ name the compiler knows, without the
// prefix, to a call of it.
func allBuiltins(t *testing.T) map[string]string {
	t.Helper()
	calls := map[string]string{}
	add := func(name string, params []TypeKind) {
		name = strings.TrimPrefix(name, builtinPrefix)
		var args []string
		for _, k := range params {
			switch {
			case isFPType(k):
				args = append(args, "x")
			case isPtrType(k):
				args = append(args, "p")
			default:
				args = append(args, "n")
			}
		}
		calls[name] = builtinPrefix + name + "(" + strings.Join(args, ", ") + ")"
	}

	for name, proto := range libraryBuiltins {
		sig := builtinSig(name, proto)
		add(name, sig.Params)
	}
	for name, sig := range newSymTable().funcs {
		if strings.HasPrefix(name, builtinPrefix) {
			add(name, sig.Params)
		}
	}
	for name := range classifyBuiltins() {
		add(name, []TypeKind{TypeDouble})
	}
	// The typed overflow builtins store through a pointer to their type.
	for name, o := range overflowBuiltins {
		if typeName, ok := map[TypeKind]string{
			TypeInt: "int", TypeUnsignedInt: "unsigned", TypeLong: "long", TypeUnsignedLong: "unsigned long",
		}[o.argType]; ok {
			if o.longLong {
				typeName += " long"
			}
			calls[name] = builtinPrefix + name + "(n, n, (" + typeName + " *)p)"
		}
	}
	for _, suffix := range []string{"", "f", "l"} {
		add("inf"+suffix, nil)
		add("huge_val"+suffix, nil)
		for _, nan := range []string{"nan", "nans"} {
			calls[nan+suffix] = builtinPrefix + nan + suffix + `("")`
		}
	}
	// The names that are macros of the predefined header.
	src, err := os.ReadFile("preproc.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, m := range regexp.MustCompile(`#define __builtin_(\w+)`).FindAllStringSubmatch(string(src), -1) {
		if _, ok := calls[m[1]]; !ok {
			calls[m[1]] = ""
		}
	}
	for name, call := range builtinCalls {
		calls[name] = call
	}
	for name, call := range calls {
		if call == "" {
			t.Errorf("__builtin_%s: add a call of it to builtinCalls", name)
		}
	}
	return calls
}

// undefinedSymbols compiles a function that makes one call and returns the
// symbols its object refers to and does not define.
func undefinedSymbols(t *testing.T, name, call string) []string {
	t.Helper()
	dir := t.TempDir()
	src, obj := filepath.Join(dir, "b.c"), filepath.Join(dir, "b.o")
	code := "struct s { char a; int b; };\n" +
		"void f(int n, ...) {\n" +
		"\tchar buf[64]; char *p = buf; double x = n; long w = n;\n" +
		"\t__builtin_va_list ap, ap2;\n" +
		"\t" + call + ";\n}\n"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Errorf("__builtin_%s: %s: %v", name, call, err)
		return nil
	}
	ef, err := elf.Open(obj)
	if err != nil {
		t.Fatal(err)
	}
	defer ef.Close()
	syms, err := ef.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	var undef []string
	for _, s := range syms {
		if s.Section == elf.SHN_UNDEF && s.Name != "" {
			undef = append(undef, s.Name)
		}
	}
	return undef
}

// Whatever a builtin turns into a call to must be in both C libraries, or be
// a routine that the linker adds in both link modes (clearcache.go;
// TestClearCache links and runs such programs).
func TestBuiltinCallsResolve(t *testing.T) {
	calls := allBuiltins(t)
	linkers := map[string]bool{}
	for _, p := range cachePrims {
		linkers[p.name] = true
	}
	for _, lib := range []struct {
		name         string
		archive      string
		longDouble64 bool
	}{
		{"libgastonc.a", buildLibgastonc(t), false},
		{"libmusl.a", requireMusl(t).archive, true},
	} {
		t.Run(lib.name, func(t *testing.T) {
			_, defined, err := archiveRead(lib.archive)
			if err != nil {
				t.Fatal(err)
			}
			defer func(old bool) { useLongDouble64 = old }(useLongDouble64)
			useLongDouble64 = lib.longDouble64
			for _, name := range slices.Sorted(maps.Keys(calls)) {
				for _, sym := range undefinedSymbols(t, name, calls[name]) {
					if _, ok := defined[sym]; !ok && !linkers[sym] {
						t.Errorf("__builtin_%s calls %s, which is not in %s", name, sym, lib.name)
					}
				}
			}
		})
	}
}
