package main

import (
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"gaston/internal/muslsrc"
)

func TestClassify(t *testing.T) {
	verdict := func(s string) []byte { return []byte("src/x.c:1: failed\nFAIL /b/x-static.exe [" + s + "]\n") }
	for _, tt := range []struct {
		name       string
		e          execution
		output     []byte
		viaRuntest bool
		want       outcome
	}{
		{"pass", execution{}, []byte("noise\n"), false, outcome{status: Pass}},
		{"nonzero exit", execution{exit: 1}, nil, false, outcome{status: Fail}},
		{"signal", execution{signal: syscall.SIGSEGV}, nil, false, outcome{status: Crash, signal: "segmentation fault"}},
		{"timeout", execution{timedOut: true, signal: syscall.SIGKILL}, nil, false, outcome{status: Timeout}},
		{"runtest pass", execution{}, nil, true, outcome{status: Pass}},
		{"runtest status", execution{exit: 1}, verdict("status 1"), true, outcome{status: Fail}},
		{"runtest signal", execution{exit: 1}, verdict("signal Segmentation fault"), true, outcome{status: Crash, signal: "Segmentation fault"}},
		{"runtest timeout", execution{exit: 1}, verdict("timed out"), true, outcome{status: Timeout}},
		{"runtest last verdict wins", execution{exit: 1}, append(verdict("timed out"), verdict("status 2")...), true, outcome{status: Fail}},
		{"runtest itself crashes", execution{signal: syscall.SIGBUS}, nil, true, outcome{status: Crash, signal: "bus error"}},
		{"verdict text of a direct run is only text", execution{exit: 1}, verdict("timed out"), false, outcome{status: Fail}},
	} {
		if got := classify(tt.e, tt.output, tt.viaRuntest); got != tt.want {
			t.Errorf("%s: got %+v, want %+v", tt.name, got, tt.want)
		}
	}
}

// TestRunDirect runs shell scripts in the place of test programs.
func TestRunDirect(t *testing.T) {
	dir := t.TempDir()
	for _, tt := range []struct {
		name, script string
		want         Status
	}{
		{"pass", "echo output", Pass},
		{"fail", "exit 3", Fail},
		{"crash", "kill -SEGV $$", Crash},
		{"timeout", "sleep 20", Timeout},
		{"stack", `test "$(ulimit -s)" = 100`, Pass},
		{"empty directory", `test -z "$(ls -A)" && test "$HOME" = "$PWD"`, Pass},
		{"straggler", "sleep 20 & exit 0", Pass},
		// What keeps the crash above from waiting for a core dump.
		{"no core dump", `grep -q '^Max core file size  *1 ' /proc/self/limits`, Pass},
	} {
		// Only the case that is about the limit has a short one: a loaded
		// host must not turn another verdict into TIMEOUT.
		r := &runner{timeout: time.Minute, scratch: dir}
		if tt.want == Timeout {
			r.timeout = time.Second
		}
		exe := filepath.Join(dir, tt.name+".sh")
		if err := os.WriteFile(exe, []byte("#!/bin/sh\n"+tt.script+"\n"), 0o755); err != nil {
			t.Fatal(err)
		}
		start := time.Now()
		got, err := r.run(exe, filepath.Join(dir, "logs", tt.name+".log"))
		if err != nil || got.status != tt.want {
			t.Errorf("%s: got %+v, %v, want %s", tt.name, got, err, tt.want)
		}
		if d := time.Since(start); d > 10*time.Second {
			t.Errorf("%s: took %s", tt.name, d)
		}
	}
}

func TestResultFile(t *testing.T) {
	results := map[string]Status{"math/sin": Crash, "api/main": BuildFail, "functional/env": LinkFail}
	const want = "api/main BUILDFAIL\nfunctional/env LINKFAIL\nmath/sin CRASH\n"
	if got := string(formatResults(results)); got != want {
		t.Errorf("got %q, want %q", got, want)
	}
	back, err := parseResults(strings.NewReader("# header\n\n" + want + "functional/ipc_msg FLAKY\n"))
	if err != nil || len(back) != 4 || back["math/sin"] != Crash || back["functional/ipc_msg"] != "FLAKY" {
		t.Errorf("parsed %v, %v", back, err)
	}
	for _, bad := range []string{"math/sin\n", "a PASS extra\n", "a PASS\na FAIL\n"} {
		if _, err := parseResults(strings.NewReader(bad)); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestTargetSet(t *testing.T) {
	reference := map[string]Status{"a/one": Pass, "a/two": Pass, "a/three": "FLAKY", "a/four": Fail}
	deferred, err := parseDeferred(strings.NewReader("# comment\na/two  needs binary128\n"), reference)
	if err != nil {
		t.Fatal(err)
	}
	if got := targetSet(reference, deferred); !slices.Equal(got, []string{"a/one"}) {
		t.Errorf("target %v", got)
	}
	for _, bad := range []string{"a/two\n", "a/nosuch  reason\n"} {
		if _, err := parseDeferred(strings.NewReader(bad), reference); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

// The tracked exclusion file holds exactly what the project owner approved
// (design/musl-support-plan.md): the eight tests that need more than 53 bits of
// long double, on 2026-12-23. A new entry needs a new decision and a change here.
func TestTrackedDeferredFileIsWhatTheOwnerApproved(t *testing.T) {
	f, err := os.Open("../../third-party/musl/libc-test-deferred.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	approved := []string{
		"functional/strtod",
		"math/acoshl", "math/asinhl", "math/erfcl", "math/exp2l",
		"math/lgammal", "math/powl", "math/tgammal",
	}
	reference := map[string]Status{}
	for _, name := range approved {
		reference[name] = Pass
	}
	got, err := parseDeferred(f, reference)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for name := range got {
		names = append(names, name)
	}
	slices.Sort(names)
	if !slices.Equal(names, approved) {
		t.Errorf("deferred tests are %v, the owner approved %v", names, approved)
	}
}

func TestBaselineDiff(t *testing.T) {
	old := map[string]Status{"fixed": LinkFail, "broke": Pass, "further": BuildFail, "back": Fail,
		"moved": Crash, "same": Pass, "gone": Pass}
	now := map[string]Status{"fixed": Pass, "broke": Crash, "further": Fail, "back": LinkFail,
		"moved": Timeout, "same": Pass, "new": Pass}
	d := diffResults(old, now)
	want := baselineDiff{
		Better: []string{"fixed LINKFAIL -> PASS", "further BUILDFAIL -> FAIL"},
		Worse:  []string{"back FAIL -> LINKFAIL", "broke PASS -> CRASH"},
		Changed: []string{"gone PASS -> (absent)", "moved CRASH -> TIMEOUT",
			"new (absent) -> PASS"},
	}
	if !slices.Equal(d.Better, want.Better) || !slices.Equal(d.Worse, want.Worse) || !slices.Equal(d.Changed, want.Changed) {
		t.Errorf("got %+v", d)
	}
}

func TestNormalizeGroupsOneDefectAcrossFiles(t *testing.T) {
	same := [][2]string{
		{`src/api/a.c:38: syntax error [before: " ntohs;} {char*(" after: "*p)(struct in_addr) = inet_ntoa;}"]`,
			`src/api/b.c:2: syntax error [before: "endgrent;} {struct group*(" after: "*p)(void) = getgrent;}"]`},
		{`musl/include/regex.h:17: syntax error [before: "void *__opaque, *__padding[" after: "4]; size_t __nsub2;"]`,
			`x.h:9: syntax error [before: "int *a, *b[" after: "16]; }"]`},
		{`gaston: 'out' arg 3: pointer passed where non-pointer expected`,
			`src/b.c:7: gaston: 'f' arg 1: pointer passed where non-pointer expected`},
		{`a.c:1: syntax error [before: "\"a\" \"f(\\\"%s\\\")\"" after: ", x);"]`,
			`b.c:9: syntax error [before: "\"g(\\\"\" " after: "\\\")"]`},
	}
	seen := map[string]bool{}
	for _, pair := range same {
		a, b := normalize(pair[0]), normalize(pair[1])
		if a != b {
			t.Errorf("differ:\n%s\n%s", a, b)
		}
		if seen[a] {
			t.Errorf("two defects share the key %s", a)
		}
		seen[a] = true
	}
	// Which name is undefined is part of the defect.
	if normalize("gaston: undefined variable 'killpg'") == normalize("gaston: undefined variable 'sigaltstack'") {
		t.Error("different undefined names were grouped")
	}
}

func TestUndefinedSymbols(t *testing.T) {
	gaston := "linker: pulled a.o for x\ngaston: linker: undefined symbols:\n  'vfprintf' (referenced by a.o)\n  'exit' (referenced by b.o)\n  'exit' (referenced by c.o)\n"
	gnu := "/usr/bin/ld: x.o:(.text+0x8): undefined reference to `__syscall1'\n"
	prim := "gaston: linker: undefined symbol '__cancel' (referenced by linker-emitted '__syscall_cp_asm')\n"
	for in, want := range map[string][]string{
		gaston: {"exit", "vfprintf"}, gnu: {"__syscall1"}, prim: {"__cancel"}, "duplicate definition of 'y'\n": nil,
	} {
		if got := undefinedSymbols([]byte(in)); !slices.Equal(got, want) {
			t.Errorf("%q: got %v, want %v", in, got, want)
		}
	}
	if got := firstError([]byte("linker: pulled a.o for x\nwarning: w\n\ngaston: boom\n")); got != "gaston: boom" {
		t.Errorf("first error %q", got)
	}
}

func TestRanking(t *testing.T) {
	r := newRanking()
	r.add("rare", "t1", "")
	r.add("common", "t1", "z example")
	r.add("common", "t2", "a example", "s2", "s1")
	r.add("common", "t2", "", "s1")
	r.add("alone", "t3", "")
	got := r.ranked()
	var keys []string
	for _, c := range got {
		keys = append(keys, c.Key)
	}
	// Most tests first; among equals, the one that alone blocks more.
	if want := []string{"common", "alone", "rare"}; !slices.Equal(keys, want) {
		t.Fatalf("order %v, want %v", keys, want)
	}
	c := got[0]
	if !slices.Equal(c.Tests, []string{"t1", "t2"}) || c.Sole != 1 || c.Example != "a example" ||
		!slices.Equal(c.Details, []string{"s1", "s2"}) {
		t.Errorf("got %+v", c)
	}
}

func TestReport(t *testing.T) {
	mk := func(name string, s Status) testResult { return testResult{test: test{name: name}, status: s} }
	linked := mk("f/link", LinkFail)
	linked.undefined = []string{"exit"}
	built := mk("f/build", BuildFail)
	built.broken = []brokenObject{{"src/f/build.c", "gaston: undefined variable 'x'"}}
	ran := mk("f/ran", Crash)
	ran.signal = "Segmentation fault"
	ld := mk("m/ld", Fail)
	ld.crossing = []string{"sqrtl"}
	rep := &report{
		mode: modeGCCTests, results: []testResult{linked, built, ran, ld, mk("f/ok", Pass), mk("f/extra", Crash)},
		target: []string{"f/build", "f/link", "f/ok", "f/ran", "m/ld"},
		why:    func(string) (string, string) { return "src/exit/exit.c", "does not compile: boom" },
	}
	var b strings.Builder
	if got := rep.summary(&b); got != 1 {
		t.Errorf("matched %d", got)
	}
	rep.causes(&b, 10)
	rep.hybridNotes(&b, 10)
	for _, want := range []string{
		"mismatches: BUILDFAIL 1 LINKFAIL 1 CRASH 1\n", "not counted, a long double crosses between the compilers: 1 (0 of them pass)",
		"undefined variable 'x'", "src/exit/exit.c", "undefined: exit", "CRASH (Segmentation fault)",
		"m/ld FAIL: sqrtl",
	} {
		if !strings.Contains(b.String(), want) {
			t.Errorf("report lacks %q:\n%s", want, b.String())
		}
	}
	// Tests outside the target do not rank causes.
	if strings.Contains(b.String(), "f/extra") {
		t.Errorf("a test outside the target is in the report:\n%s", b.String())
	}
}

func TestParseCC(t *testing.T) {
	c, err := parseCC(strings.Fields("-Ib/common -I src/common -pipe -std=c99 -D_POSIX_C_SOURCE=200809L " +
		"-Wall -Werror=implicit-int -g -frounding-math -pedantic-errors -w -c -o b/x.o src/x.c"))
	if err != nil {
		t.Fatal(err)
	}
	if !c.compile || !c.pedantic || c.std != "-std=c99" || c.out != "b/x.o" || !slices.Equal(c.inputs, []string{"src/x.c"}) ||
		!slices.Equal(c.includes, []string{"b/common", "src/common"}) ||
		!slices.Equal(c.defines, []string{"_POSIX_C_SOURCE=200809L"}) {
		t.Errorf("got %+v", c)
	}
	c, err = parseCC(strings.Fields("-static -g -o x.exe x.o libtest.a -lpthread -lm"))
	if err != nil || c.compile || !slices.Equal(c.inputs, []string{"x.o", "libtest.a"}) {
		t.Errorf("link: got %+v, %v", c, err)
	}
	if _, err := parseCC([]string{"-mabi=ilp32"}); err == nil {
		t.Error("an unknown flag was accepted")
	}
}

// The CC passes its standard input on: libc-test's Makefile preprocesses
// options.h.in that way.
func TestCCReadsStdin(t *testing.T) {
	dir := t.TempDir()
	cc := filepath.Join(dir, "cc")
	if err := os.WriteFile(cc, []byte("#!/bin/sh\nexec cat\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	cfg, err := json.Marshal(ccConfig{ReferenceCC: cc, Timeout: time.Minute})
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv(ccEnv, string(cfg))
	in := filepath.Join(dir, "in")
	if err := os.WriteFile(in, []byte("input\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(in)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	stdin := os.Stdin
	os.Stdin = f
	defer func() { os.Stdin = stdin }()
	var out strings.Builder
	if err := runCC([]string{"-E", "-"}, &out, io.Discard); err != nil || out.String() != "input\n" {
		t.Errorf("got %q, %v", out.String(), err)
	}
}

func TestBisect(t *testing.T) {
	units := []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l", "m", "n", "o", "p"}
	// needs: the test passes when every unit of one of these sets is replaced.
	oracle := func(runs *int, needs ...[]string) func([]string) (bool, error) {
		return func(replaced []string) (bool, error) {
			*runs++
			for _, set := range needs {
				all := true
				for _, u := range set {
					all = all && slices.Contains(replaced, u)
				}
				if all {
					return true, nil
				}
			}
			return false, nil
		}
	}
	for _, tt := range []struct {
		name  string
		needs [][]string
		want  []string
		err   error
	}{
		{"one culprit", [][]string{{"k"}}, []string{"k"}, nil},
		{"first unit", [][]string{{"a"}}, []string{"a"}, nil},
		{"last unit", [][]string{{"p"}}, []string{"p"}, nil},
		{"two culprits", [][]string{{"c", "n"}}, []string{"c", "n"}, nil},
		{"all culprits", [][]string{units}, units, nil},
		{"fails even with all replaced", [][]string{{"z"}}, nil, errNotFixed},
		{"passes already", [][]string{{}}, nil, errPasses},
	} {
		runs := 0
		got, err := minimalFix(units, oracle(&runs, tt.needs...))
		if !errors.Is(err, tt.err) || !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %v, %v", tt.name, got, err)
		}
		if tt.name == "two culprits" && runs > 16 {
			t.Errorf("%s: %d runs", tt.name, runs)
		}
	}

	// Replacing more can break again what less had fixed. The set returned
	// still makes the test pass and has no superfluous unit.
	passes := func(replaced []string) (bool, error) {
		has := func(u string) bool { return slices.Contains(replaced, u) }
		return len(replaced) == len(units) || has("d") || has("b") && has("g") && !has("h"), nil
	}
	got, err := minimalFix(units, passes)
	if ok, _ := passes(got); err != nil || !ok || len(got) != 1 && !slices.Equal(got, []string{"b", "g"}) {
		t.Errorf("not monotone: got %v, %v", got, err)
	}

	boom := errors.New("boom")
	if _, err := minimalFix(units, func([]string) (bool, error) { return false, boom }); !errors.Is(err, boom) {
		t.Errorf("oracle error: got %v", err)
	}
}

func TestLongDoubleSetMovesTogether(t *testing.T) {
	units := []unit{
		{name: "src/stdio/vfprintf.c"},
		{name: "src/math/frexpl.c"},
		{name: "src/string/strlen.c"},
		{name: "src/complex/cabsl.c"},
		{name: "src/setjmp/aarch64/setjmp.s"},
	}
	joinLongDouble(units, func(name string) bool { return name != "src/string/strlen.c" })
	var got []string
	for _, u := range units {
		got = append(got, u.key())
	}
	want := []string{longDoubleSet, longDoubleSet, "src/string/strlen.c", longDoubleSet, "src/setjmp/aarch64/setjmp.s"}
	if !slices.Equal(got, want) {
		t.Errorf("got %v", got)
	}
}

func TestCrossings(t *testing.T) {
	dir := t.TempDir()
	object := func(name, src string) *relObject {
		c, o := filepath.Join(dir, name+".c"), filepath.Join(dir, name+".o")
		if err := os.WriteFile(c, []byte(src), 0o644); err != nil {
			t.Fatal(err)
		}
		if out, err := exec.Command("gcc", "-O0", "-ffreestanding", "-fno-builtin", "-c", "-o", o, c).CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v: %s", err, out)
		}
		r, err := readRelObject(o)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	const decls = "long double sqrtl(long double); long double strtold(const char *, char **); int printf(const char *, ...);\n"
	// The helper has one function that passes a long double and one that
	// does not.
	helper := object("helper", decls+`
double checkl(double x) { return sqrtl(x); }
double checkd(double x) { return x + 1; }
`)
	library := map[string]bool{"sqrtl": true, "strtold": true}
	for _, tt := range []struct {
		name, src string
		want      []string
	}{
		{"calls", `double f(char *s) { return strtold(s, 0); }`, []string{"strtold"}},
		{"format", `void f(double x) { printf("%d %.3Lf\n", 1, (long double)x); }`, []string{"format %.3Lf"}},
		{"format in a table", `static const char *const f[] = {"%La"}; void g(int i) { printf(f[i], 0.0L); }`, []string{"format %La"}},
		{"through a helper", `double checkl(double); double f(void) { return checkl(2); }`, []string{"sqrtl"}},
		{"static, called", `static double s(char *p) { return strtold(p, 0); } double f(char *p) { return s(p); }`, []string{"strtold"}},
		{"static, by address", `static double s(char *p) { return strtold(p, 0); } double (*const t[])(char *) = {s};`, []string{"strtold"}},
		{"static, never called", `static double s(char *p) { return strtold(p, 0); } int f(void) { return 0; }`, nil},
		{"beside it", `double checkd(double); double f(void) { return checkd(2); }`, nil},
	} {
		got := crossings([]*relObject{object("program", decls+tt.src)}, []*relObject{helper}, library)
		if !slices.Equal(got, tt.want) {
			t.Errorf("%s: got %q, want %q", tt.name, got, tt.want)
		}
	}
}

func TestDeclaredLongDouble(t *testing.T) {
	got := map[string]bool{}
	declaredLongDouble(`/* long double no(void); */
#define F(x) long double x(void)
typedef long double ld_t;
long double a(double, int *);
int b(const long double *);
double c(double);
`, got)
	if !slices.Equal(sortedKeys(got), []string{"a", "b"}) {
		t.Errorf("got %v", got)
	}
}

func TestMemberUse(t *testing.T) {
	got := memberUse.FindAllStringSubmatch("/w/a.b/libc-mixed.a(src__math__exp.c.o)\n  x.o (sym)\n/p/libprims.a(__clone.o)\n", -1)
	if len(got) != 2 || got[0][1] != "libc-mixed.a" || got[0][2] != memberName("src/math/exp.c") || got[1][2] != "__clone" {
		t.Errorf("got %q", got)
	}
}

func TestGastonSource(t *testing.T) {
	tree := &muslTree{sel: map[string]muslsrc.File{
		"src/math/aarch64/ceil.c":     {Class: muslsrc.LinkerEmitted},
		"src/setjmp/aarch64/setjmp.s": {Class: muslsrc.LinkerEmitted},
		"src/string/aarch64/memcpy.S": {Class: muslsrc.ReplacedBy, By: "src/string/memcpy.c"},
		"src/ldso/aarch64/dlsym.s":    {Class: muslsrc.Deferred},
	}}
	for src, want := range map[string]string{
		"src/math/aarch64/ceil.c":     "",
		"src/setjmp/aarch64/setjmp.s": "",
		"src/string/aarch64/memcpy.S": "src/string/memcpy.c",
		"src/ldso/aarch64/dlsym.s":    "src/ldso/dlsym.c",
		"src/string/strlen.c":         "src/string/strlen.c",
	} {
		if got := tree.gastonSource(src); got != want {
			t.Errorf("%s: got %q, want %q", src, got, want)
		}
	}
}

func TestDescribeUnit(t *testing.T) {
	h := &hybrid{units: []unit{
		{name: "src/math/aarch64/fabs.c", source: "src/math/fabs.c"},
		{name: "src/internal/intscan.c", source: "src/internal/intscan.c"},
		{name: "src/math/a.c", group: longDoubleSet}, {name: "src/math/b.c", group: longDoubleSet},
	}}
	for unit, want := range map[string]string{
		"musl:src/math/aarch64/fabs.c": "musl:src/math/fabs.c (stands for the reference's src/math/aarch64/fabs.c)",
		"musl:src/internal/intscan.c":  "musl:src/internal/intscan.c",
		"musl:" + longDoubleSet:        "musl:long double set, 2 files that cannot be separated: src/math/a.c src/math/b.c",
		"test:functional/x":            "test:functional/x",
	} {
		if got := h.describe(unit); got != want {
			t.Errorf("%s: got %q, want %q", unit, got, want)
		}
	}
}

func TestDefaultJobs(t *testing.T) {
	for load, want := range map[string]int{"0.5 1 1 1/2 3": 16, "12.0 1 1": 16, "14.2 9 9": 4, "": 16} {
		if got := defaultJobs(load, 16); got != want {
			t.Errorf("load %q: %d jobs, want %d", load, got, want)
		}
	}
}

func TestGastonArgs(t *testing.T) {
	g := &gnuLink{
		Start: []string{"-Wl,-u,_start", "/r/Scrt1.o", "/r/crti.o", "/g/crtbeginS.o"},
		Group: []string{"/r/libc.a", "/p/" + primLibName},
		End:   []string{"/g/crtendS.o", "/r/crtn.o"},
	}
	got := strings.Join(g.gastonArgs("x.exe", "/g/libgcc.a", []string{"x.o", "libtest.a"}), " ")
	if want := "-musl -link -o x.exe /r/Scrt1.o /g/crtbeginS.o x.o libtest.a /r/libc.a /g/libgcc.a /g/crtendS.o"; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}
