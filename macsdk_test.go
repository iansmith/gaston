package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"testing"
)

// macsdk_test.go: the headers of a program for macOS (GAST-147).
//
// The SDK of macOS is on Macs only. On Linux the tests make a small SDK of
// their own, which has what the search for one looks at and what the headers
// of Apple write that is not C; on a Mac they compile the headers of the SDK
// that is there.

// fakeSDK is an SDK of the tests' own writing: nothing in it is Apple's.
var fakeSDK = map[string]string{
	"Mac.sdk/SDKSettings.json": `{"CanonicalName":"macosx15.5","Version":"15.5"}`,
	"Mac.sdk/usr/include/stdint.h": `#ifndef _SDK_STDINT_H
#define _SDK_STDINT_H
typedef long long int64_t;
#define FROM_SDK_STDINT 40
#endif
`,
	"Mac.sdk/usr/include/limits.h": "#define CHAR_BIT 8\n#define PATH_MAX 1024\n",
	// A header that the compiler has too: the compiler's is taken.
	"Mac.sdk/usr/include/stdbool.h":                                   "#error the <stdbool.h> of the SDK was read before the compiler's own\n",
	"Mac.sdk/System/Library/Frameworks/Core.framework/Headers/Core.h": "int core_version(void);\n",
	"Mine/Own.framework/Headers/Own.h":                                "#define OWN_FRAMEWORK 2\n",
	// What the headers of macOS write, as they write it.
	"Mac.sdk/usr/include/applelike.h": `#include <stdarg.h>
#include <stddef.h>
#ifndef _SIZE_T
#error <stddef.h> did not say that size_t is declared
#endif
typedef __builtin_va_list __darwin_va_list;
#ifndef _VA_LIST_T
#define _VA_LIST_T
typedef __darwin_va_list va_list;
#endif
#if __has_feature(nullability) || defined(__clang__) || defined(__BLOCKS__)
#error gaston is GCC to the headers of macOS, not clang
#endif
#ifndef _Nullable
#define _Nullable
#endif
#if defined(__has_include) && __has_include(<nothere.h>)
#include <nothere.h>
#endif
#define __OSX_AVAILABLE(v) __attribute__((availability(macosx,introduced=v)))
#define __API_DEPRECATED __attribute__((availability(macos,introduced=10.0,deprecated=10.9,message="use other")))
#define __DARWIN_ALIAS(sym) __asm("_" #sym "$DARWIN_EXTSN")
struct FILE_;
struct FILE_ *fopen_(const char *__restrict __filename, const char *__restrict __mode) __DARWIN_ALIAS(fopen);
int fprintf_(struct FILE_ *__restrict, const char *__restrict, ...) __attribute__((__format__ (__printf__, 2, 3)));
void *malloc_(size_t __size) __attribute__((__warn_unused_result__)) __attribute__((alloc_size(1)));
char *_Nullable getenv_(const char *_Nonnull) __OSX_AVAILABLE(10.5);
int old_(void) __API_DEPRECATED;
int older_(void) __attribute__((deprecated("old", "newer_")));
int list_(const char *, ...) __attribute__((__sentinel__(0, 1)));
__private_extern__ int private_thing;
typedef __uint128_t wide_t;
typedef int (* _Nullable compar_t)(const void *_Nonnull, const void *_Null_unspecified);
#pragma clang assume_nonnull begin
static __inline __attribute__((__always_inline__)) int inl(int x) { return x + 1; }
#pragma clang assume_nonnull end
enum __attribute__((__enum_extensibility__(open))) color { red, green };
void noesc(int (*__attribute__((__noescape__)) cb)(void));
extern int unavailable_(void) __attribute__((__unavailable__));
struct __attribute__((__swift_private__)) sp { int a; };
extern int weak_one __attribute__((weak_import));
int dollar$name;
/* A compiler that is not clang is known as Apple's GCC, or is not known. */
#if defined(__GNUC__) && (defined(__APPLE_CPP__) || defined(__APPLE_CC__) || defined(__MACOS_CLASSIC__))
#define TARGET_OS_MAC 1
#else
#error TargetConditionals.h: unknown compiler
#endif
/* What is said to those who work on the system is not said to its users. */
#warning this header of the SDK is out of date
/* The macros that say from which version a function is there are for clang:
   the branch for other compilers is not kept up, and has no API_DEPRECATED_END.
   A header that defines __has_feature for itself moved the headers after it
   from the one branch to the other. */
#if defined(__has_feature) && defined(__has_attribute)
 #if __has_attribute(availability)
  #define __API_PLATFORM_macos(x) macos,introduced=x
  #define __API_PLATFORM_macosx(x) macosx,introduced=x
  #define __API_PLATFORM_ios(x) ios,introduced=x
  #define __API_A(x) __attribute__((availability(__API_PLATFORM_##x)))
  #define __API_AVAILABLE1(x) __API_A(x)
  #define __API_AVAILABLE2(x,y) __API_A(x) __API_A(y)
  #define __API_GET_MACRO(_1,_2,NAME,...) NAME
  #define __API_STR(x) __API_STR2(x)
  #define __API_STR2(x) #x
  #define __API_A_BEGIN(x) _Pragma(__API_STR(clang attribute push(__API_A(x), apply_to = any(record, enum, function, variable, field))))
 #endif
#endif
#ifndef __has_feature
#define __has_feature(x) 0
#endif
#if defined(__has_feature) && defined(__has_attribute)
 #if __has_attribute(availability)
  #define API_AVAILABLE(...) __API_GET_MACRO(__VA_ARGS__,__API_AVAILABLE2,__API_AVAILABLE1,0)(__VA_ARGS__)
  #define API_DEPRECATED_BEGIN(x) __API_A_BEGIN(x)
  #define API_DEPRECATED_END _Pragma("clang attribute pop")
  #define API_UNAVAILABLE(x) __attribute__((availability(x,unavailable)))
 #endif
#endif
#ifndef API_AVAILABLE
 #define API_AVAILABLE(...)
 #define API_DEPRECATED_BEGIN(x)
 #define API_UNAVAILABLE(x)
#endif
API_DEPRECATED_BEGIN(macos(10.4))
int in_between_(void);
API_DEPRECATED_END
int salted_(unsigned long salt) API_AVAILABLE(macosx(10.11.2), ios(9.2.1));
enum when_ { then_ API_AVAILABLE(macos(10.15)) = 3, now_ API_UNAVAILABLE(ios) };
struct since_ { int a API_AVAILABLE(macos(11.0)); } API_AVAILABLE(macos(10.8));
typedef int newer_t API_AVAILABLE(macos(12.0));
extern int there_ API_AVAILABLE(macos(10.9)), gone_(int x API_UNAVAILABLE(ios)) API_UNAVAILABLE(ios);
`,
}

// TestMacOSSDKSearch: where the headers of a program for macOS come from.
func TestMacOSSDKSearch(t *testing.T) {
	bin := driverBin(t)
	files := map[string]string{
		"a.c": `#include <stdint.h>
#include <limits.h>
#include <float.h>
#include <stdbool.h>
#include <applelike.h>
#include <Core/Core.h>
int64_t v = FROM_SDK_STDINT + PATH_MAX + CHAR_BIT + LDBL_MANT_DIG;
_Static_assert(sizeof(int64_t) == 8 && sizeof(wide_t) == 16 && sizeof(va_list) == 8, "types");
int main(void) { bool b = true; size_t n = 3; return core_version() + (int)n + inl(b) + (fopen_("a", "r") != 0); }
`,
		// What needs no SDK: the headers that the compiler gives.
		"own.c": `#include <stdarg.h>
#include <stddef.h>
#include <stdint.h>
#include <limits.h>
#include <float.h>
#include <stdbool.h>
#include <stdalign.h>
#include <stdnoreturn.h>
#include <iso646.h>
#include <stdatomic.h>
#include <arm_neon.h>
#include <arm_acle.h>
_Static_assert(sizeof(int64_t) == 8 && sizeof(intptr_t) == 8 && sizeof(int_fast16_t) == 2 && sizeof(wchar_t) == 4, "sizes");
_Static_assert(_Generic((int64_t)0, long long: 1, default: 0) && _Generic((uintptr_t)0, unsigned long: 1, default: 0), "types");
_Static_assert(INT64_MAX == 0x7fffffffffffffffLL && INT64_MIN < 0 && UINT8_MAX == 255 && SIZE_MAX == ~0UL, "limits of stdint");
_Static_assert(CHAR_MIN == -128 && CHAR_MAX == 127 && UINT_MAX == 0xffffffffU && LLONG_MIN < 0 && CHAR_BIT == 8, "limits");
_Static_assert(INT64_C(1) << 40 == 1LL << 40 && sizeof(UINT64_C(1)) == 8 && WCHAR_MIN < 0, "constants");
_Static_assert(LDBL_MANT_DIG == 53 && sizeof(max_align_t) == 8 && offsetof(struct { char a; int b; }, b) == 4, "float and stddef");
int sum(int n, ...) { va_list ap; int s = 0; va_start(ap, n); while (n--) s += va_arg(ap, int); va_end(ap); return s; }
atomic_int counter;
bool yes = true and not false;
noreturn void stop(void);
`,
		"fw.c":    "#include <Own/Own.h>\n#include <Core/Core.h>\nint x = OWN_FRAMEWORK;\n",
		"warn.c":  "#include <applelike.h>\n#warning of the program\nint f(void) __attribute__((availability(macos,introduced=11.0)));\n",
		"stdio.c": "#include <stdio.h>\nint main(void) { return 0; }\n",
	}
	for name, text := range fakeSDK {
		files[name] = text
	}
	dir := tree(t, files)
	const mac = macTarget
	sdk := "-isysroot Mac.sdk"
	hint := "no SDK of macOS was found"
	for _, tt := range []struct {
		args, env string
		status    int
		stderr    string // a part of it; "" is that nothing is said
	}{
		// -isysroot, in each of its spellings, and $SDKROOT.
		{mac + " " + sdk + " -c a.c -o a.o", "", 0, ""},
		{mac + " -isysrootMac.sdk -fsyntax-only a.c", "", 0, ""},
		{mac + " -fsyntax-only a.c", "SDKROOT=Mac.sdk", 0, ""},
		// The option wins over the variable.
		{mac + " " + sdk + " -fsyntax-only a.c", "SDKROOT=/nowhere", 0, ""},
		// One that is named and is not there.
		{mac + " -isysroot Mine -fsyntax-only own.c", "", 1, "-isysroot Mine: no SDK of macOS is there"},
		{mac + " -fsyntax-only own.c", "SDKROOT=/nowhere", 1, "SDKROOT=/nowhere: no SDK of macOS is there"},
		{mac + " -isysroot", "", 1, "missing argument to '-isysroot'"},

		// The compiler's own headers need no SDK, and are there with one.
		{mac + " -fsyntax-only own.c", "", 0, ""},
		// Frameworks: of the SDK, and of -F and -iframework.
		{mac + " " + sdk + " -F Mine -fsyntax-only fw.c", "", 0, ""},
		{mac + " " + sdk + " -FMine -fsyntax-only fw.c", "", 0, ""},
		{mac + " " + sdk + " -iframework Mine -fsyntax-only fw.c", "", 0, ""},
		{mac + " " + sdk + " -fsyntax-only fw.c", "", 1, `"Own/Own.h": file not found`},

		// The #warning of a header of the SDK is not shown.
		{mac + " " + sdk + " -Werror -fsyntax-only a.c", "", 0, ""},

		// -nostdinc: neither the compiler's headers nor the SDK's.
		{mac + " " + sdk + " -nostdinc -fsyntax-only own.c", "", 1, `"stdarg.h": file not found`},
		{mac + " " + sdk + " -nostdinc -I Mac.sdk/usr/include -fsyntax-only stdio.c", "", 1, `"stdio.h": file not found`},

		// The options are of the target for macOS.
		{"-isysroot Mac.sdk -fsyntax-only own.c", "", 1, "-isysroot: only with the target for macOS"},
		{"-F Mine -fsyntax-only own.c", "", 1, "-F: only with the target for macOS"},
	} {
		cmd := exec.Command(bin, strings.Fields(tt.args)...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(), "LC_ALL=C", "SDKROOT=")
		if tt.env != "" {
			cmd.Env = append(cmd.Env, tt.env)
		}
		out, err := cmd.CombinedOutput()
		status := 0
		if err != nil {
			status = cmd.ProcessState.ExitCode()
		}
		switch {
		case status != tt.status:
			t.Errorf("gaston %s (%s): status %d, want %d\n%s", tt.args, tt.env, status, tt.status, out)
		case tt.stderr == "" && len(out) > 0:
			t.Errorf("gaston %s (%s): said %q, want nothing", tt.args, tt.env, out)
		case !strings.Contains(string(out), tt.stderr):
			t.Errorf("gaston %s (%s): said %q, want %q in it", tt.args, tt.env, out, tt.stderr)
		}
	}
	// A #warning of the program is shown, and it is all that is said: the
	// one of the SDK's header is not, and the attribute that says from which
	// version a function is there is taken without a word.
	if r := runIn(t, dir, bin, mac, "-isysroot", "Mac.sdk", "-fsyntax-only", "warn.c"); r.status != 0 ||
		r.stderr != "warn.c:2: warning: #warning of the program\n" {
		t.Errorf("warn.c: status %d and %q, want the #warning of the program and no more", r.status, r.stderr)
	}
	// Where there is no SDK, a header of the C library is missing, and the
	// message says why. On a Mac there is one.
	if !checkMac() {
		r := runIn(t, dir, bin, mac, "-fsyntax-only", "stdio.c")
		if r.status != 1 || !strings.Contains(r.stderr, hint) || !strings.Contains(r.stderr, "xcode-select --install") {
			t.Errorf("without an SDK: status %d and %q, want the hint %q", r.status, r.stderr, hint)
		}
	}

	// The object file says which SDK its headers were of, and the private
	// symbol of the header is none of its own.
	f, _ := machoObject(t, dir, "-isysroot", "Mac.sdk", "a.c")
	if _, minos := machoBuildVersion(t, f); minos != 13<<16 {
		t.Errorf("the oldest system is %#x, want 13.0", minos)
	}
	if sdk := machoSDKVersion(t, f); sdk != 15<<16|5<<8 {
		t.Errorf("the SDK of LC_BUILD_VERSION is %#x, want 15.5 (0xf0500)", sdk)
	}
	kinds := machoKinds(f)
	for name, want := range map[string]string{
		"_core_version":       "(undefined) external",
		"_fopen$DARWIN_EXTSN": "(undefined) external",
		"_main":               "(__TEXT,__text) external",
		"_inl":                "(__TEXT,__text) non-external",
		"_dollar$name":        "(__DATA,__bss) external",
	} {
		if kinds[name] != want {
			t.Errorf("symbol %s is %q, want %q", name, kinds[name], want)
		}
	}
	if kind, ok := kinds["_private_thing"]; ok {
		t.Errorf("_private_thing, which the header only declares, is a symbol: %s", kind)
	}
}

// macSDKPath is the SDK of the Mac that the tests run on.
func macSDKPath(t *testing.T) string {
	t.Helper()
	out, err := exec.Command("xcrun", "--sdk", "macosx", "--show-sdk-path").Output()
	if err != nil {
		t.Fatalf("xcrun --show-sdk-path: %v", err)
	}
	return strings.TrimSpace(string(out))
}

var digits = regexp.MustCompile(`[0-9]+`)

// TestMacOSSDKHeaders: each header of standard C and of POSIX that the SDK
// has compiles alone with gaston, without a message. The headers are those of
// usr/include and usr/include/sys that clang takes alone.
func TestMacOSSDKHeaders(t *testing.T) {
	needMac(t)
	bin := driverBin(t)
	sdk := macSDKPath(t)
	var headers []string
	for _, sub := range []string{"", "sys"} {
		entries, err := os.ReadDir(filepath.Join(sdk, "usr", "include", sub))
		if err != nil {
			t.Fatal(err)
		}
		for _, e := range entries {
			if !e.IsDir() && strings.HasSuffix(e.Name(), ".h") {
				headers = append(headers, filepath.Join(sub, e.Name()))
			}
		}
	}
	if len(headers) < 150 {
		t.Fatalf("%s has only %d headers in usr/include and usr/include/sys", sdk, len(headers))
	}
	dir := t.TempDir()
	type result struct {
		header  string
		noClang bool   // clang does not take it alone
		blocks  bool   // clang takes it, and not without blocks
		said    string // what gaston said, "" if nothing
	}
	results := make([]result, len(headers))
	var wait sync.WaitGroup
	slots := make(chan bool, 6)
	for i, h := range headers {
		wait.Add(1)
		go func() {
			defer wait.Done()
			slots <- true
			defer func() { <-slots }()
			src := filepath.Join(dir, fmt.Sprintf("h%d.c", i))
			if err := os.WriteFile(src, []byte("#include <"+h+">\n"), 0o644); err != nil {
				t.Error(err)
				return
			}
			results[i].header = h
			clang := func(more ...string) bool {
				args := append([]string{"-target", "arm64-apple-macos13", "-x", "c", "-fsyntax-only", "-w"}, more...)
				return exec.Command("clang", append(args, src)...).Run() == nil
			}
			if !clang() {
				results[i].noClang = true
				return
			}
			// Blocks are an extension of clang's that gaston does not have
			// and does not say it has (__BLOCKS__). A header that clang
			// itself cannot take without them is not for gaston.
			if !clang("-fno-blocks") {
				results[i].noClang, results[i].blocks = true, true
				return
			}
			out, _ := exec.Command(bin, macTarget, "-fsyntax-only", src).CombinedOutput()
			results[i].said = string(out)
		}()
	}
	wait.Wait()

	// What failed, by its first message, so that one cause shows once.
	causes := map[string][]string{}
	tried, failed := 0, 0
	var needBlocks []string
	for _, r := range results {
		if r.blocks {
			needBlocks = append(needBlocks, r.header)
		}
		if r.noClang {
			continue
		}
		tried++
		if r.said == "" {
			continue
		}
		failed++
		lines := strings.Split(strings.TrimSpace(r.said), "\n")
		first := strings.ReplaceAll(lines[0], sdk, "SDK")
		key := digits.ReplaceAllString(first, "N")
		if len(key) > 160 {
			key = key[:160]
		}
		causes[key] = append(causes[key], r.header)
		if len(lines) > 8 {
			lines = lines[:8]
		}
		t.Logf("<%s>:\n%s", r.header, strings.ReplaceAll(strings.Join(lines, "\n"), sdk, "SDK"))
	}
	keys := make([]string, 0, len(causes))
	for k := range causes {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool { return len(causes[keys[i]]) > len(causes[keys[j]]) })
	for _, k := range keys {
		t.Logf("%d headers: %s\n    %s", len(causes[k]), k, strings.Join(causes[k], " "))
	}
	t.Logf("%s: %d headers in usr/include and usr/include/sys; clang takes %d alone without blocks (and with them only: %s); "+
		"gaston takes %d of those without a message", sdk, len(headers), tried, strings.Join(needBlocks, " "), tried-failed)
	if len(needBlocks) > 5 {
		t.Errorf("%d headers are left out because clang needs blocks for them", len(needBlocks))
	}
	if failed > 0 {
		t.Errorf("gaston has something to say of %d of the %d headers", failed, tried)
	}
	if tried < 150 {
		t.Errorf("clang takes only %d headers alone", tried)
	}
}
