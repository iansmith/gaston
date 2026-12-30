package main

// The command line, tested on the built gaston. With GASTON_CHECK_GCC set, gcc
// is run on the same files and must give the same answer.

import (
	"bytes"
	"cmp"
	"debug/elf"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
)

var driverBuild struct {
	once sync.Once
	path string
	err  error
}

// driverBin builds gaston once for all the tests of the command line.
func driverBin(t *testing.T) string {
	t.Helper()
	driverBuild.once.Do(func() {
		driverBuild.path = filepath.Join(testTmp, "gaston-driver")
		if out, err := exec.Command("go", "build", "-o", driverBuild.path, ".").CombinedOutput(); err != nil {
			driverBuild.err = errors.New(err.Error() + "\n" + string(out))
		}
	})
	if driverBuild.err != nil {
		t.Fatalf("build: %v", driverBuild.err)
	}
	return driverBuild.path
}

func checkGcc() bool { return os.Getenv("GASTON_CHECK_GCC") != "" }

// ran is what a command did.
type ran struct {
	stdout, stderr string
	status         int
}

func runIn(t *testing.T, dir, name string, args ...string) ran {
	t.Helper()
	cmd := exec.Command(name, args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	var exit *exec.ExitError
	if err != nil && !errors.As(err, &exit) {
		t.Fatalf("%s: %v", name, err)
	}
	return ran{stdout.String(), stderr.String(), cmd.ProcessState.ExitCode()}
}

// tree writes files into a new directory.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		path := filepath.Join(dir, name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func words(s string) string { return strings.Join(strings.Fields(s), " ") }

func TestDriverFreestanding(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int hosted = __STDC_HOSTED__;\n"})
	// said: the warnings, which the option itself does not give. It is the
	// compiler's own change of a predefined macro, unlike -U and -D.
	for _, tt := range []struct {
		args, want string
		said       int
	}{
		{"", "int hosted = 1;", 0},
		{"-ffreestanding", "int hosted = 0;", 0},
		{"-ffreestanding -Werror", "int hosted = 0;", 0},
		{"-ffreestanding -pedantic-errors", "int hosted = 0;", 0},
		{"-ffreestanding -fhosted", "int hosted = 1;", 0},
		{"-fhosted -ffreestanding", "int hosted = 0;", 0},
		{"-fhosted -ffreestanding -Werror", "int hosted = 0;", 0},
		{"-ffreestanding -U__STDC_HOSTED__ -D__STDC_HOSTED__=7", "int hosted = 7;", 1}, // undefining "__STDC_HOSTED__"
		{"-ffreestanding -D__STDC_HOSTED__=7", "int hosted = 7;", 1},                   // "__STDC_HOSTED__" redefined
	} {
		args := append(strings.Fields(tt.args), "-E", "-P", "a.c")
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || words(got.stdout) != tt.want || strings.Count(got.stderr, "warning: ") != tt.said {
			t.Errorf("%q: got %q (%d) %s, want %q and %d warnings", tt.args, words(got.stdout), got.status, got.stderr, tt.want, tt.said)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); words(gcc.stdout) != tt.want || strings.Count(gcc.stderr, "warning: ") != tt.said {
				t.Errorf("%q: gcc prints %q, want %q and %d warnings: %s", tt.args, words(gcc.stdout), tt.want, tt.said, gcc.stderr)
			}
		}
	}
}

// Each directory has a header of the same name and one of its own, so the
// output tells which directory answered.
func TestDriverSearchOrder(t *testing.T) {
	bin := driverBin(t)
	files := map[string]string{"main.c": `#include <h.h>
#include "h.h"
#include <only_i.h>
#include <only_s.h>
#include <only_a.h>
#include "only_q.h"
#if __has_include(<only_q.h>)
int quote_dir_seen_by_angle;
#endif
`, "chain/n.h": "int n_first;\n#include_next <n.h>\n", "i/n.h": "int n_second;\n",
		"n.c": "#include <n.h>\n"}
	for _, d := range []string{"i", "s", "q", "a"} {
		files[d+"/h.h"] = "int h_" + d + ";\n"
		files[d+"/only_"+d+".h"] = "int only_" + d + ";\n"
	}
	dir := tree(t, files)
	rest := "int only_i; int only_s; int only_a; int only_q;"
	for _, tt := range []struct{ args, want string }{
		{"-Ii -isystem s -iquote q -idirafter a main.c", "int h_i; int h_q; " + rest},
		{"-idirafter a -iquote q -isystem s -Ii main.c", "int h_i; int h_q; " + rest},
		{"-iquoteq -isystems -idiraftera -Ii main.c", "int h_i; int h_q; " + rest},
		// -I of a system directory does not move it ahead.
		{"-Is -Ii -isystem s -iquote q -idirafter a main.c", "int h_i; int h_q; " + rest},
		{"-isystem i -Is -iquote q -idirafter a main.c", "int h_s; int h_q; " + rest},
		{"-idirafter i -isystem s -iquote q -idirafter a main.c", "int h_s; int h_q; " + rest},
		{"-isystem i -Ichain n.c", "int n_first; int n_second;"},
	} {
		args := append([]string{"-E", "-P", "-nostdinc"}, strings.Fields(tt.args)...)
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || words(got.stdout) != tt.want {
			t.Errorf("%q: got %q (%d) %s, want %q", tt.args, words(got.stdout), got.status, got.stderr, tt.want)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); words(gcc.stdout) != tt.want {
				t.Errorf("%q: gcc prints %q %s, want %q", tt.args, words(gcc.stdout), gcc.stderr, tt.want)
			}
		}
	}
}

func TestDriverDependencies(t *testing.T) {
	bin := driverBin(t)
	// A name long enough to wrap the rule, a system directory with a header
	// that includes another, and names make has to have quoted.
	dir := tree(t, map[string]string{
		"sub/main.c": "#include \"a_rather_long_header_name_number_one.h\"\n#include <s.h>\n" +
			"int main(void) { return 0; }\n",
		"inc/a_rather_long_header_name_number_one.h": "#include \"b.h\"\n",
		"inc/b.h":   "#include \"c.h\"\n",
		"inc/c.h":   "int c;\n",
		"sys/s.h":   "#include \"sc.h\"\n",
		"sys/sc.h":  "int sc;\n",
		"out/.keep": "",
	})
	base := []string{"-nostdinc", "-Iinc", "-isystem", "sys"}
	for _, tt := range []struct {
		args string
		file string // the rules; "" for standard output
	}{
		{"-M sub/main.c", ""},
		{"-MM sub/main.c", ""},
		{"-MM -MP sub/main.c", ""},
		{"-MM -MT x -MT y$z sub/main.c", ""},
		{"-MM -MQ a$b.o sub/main.c", ""},
		{"-MM -o out/z.d sub/main.c", "out/z.d"},
		{"-MM -MF out/z2.d sub/main.c", "out/z2.d"},
		{"-c -MD sub/main.c", "main.d"},
		{"-c -MMD sub/main.c", "main.d"},
		{"-c -MD -MP -o out/m.o sub/main.c", "out/m.d"},
		{"-c -MD -o out/noext sub/main.c", "out/noext.d"},
		{"-c -MD -MF out/f.dep -o out/m2.o sub/main.c", "out/f.dep"},
		{"-c -MMD -MT tgt -o out/m3.o sub/main.c", "out/m3.d"},
		{"-E -MD -o out/p.i sub/main.c", "out/p.d"},
		{"-MD -o out/prog sub/main.c", "out/prog.d"},
		{"-MD sub/main.c", "a-main.d"},
		{"-c -Wp,-MD,out/wp.d -o out/w.o sub/main.c", "out/wp.d"},
		{"-c -Wp,-MMD,out/wpu.d,-MP -o out/w.o sub/main.c", "out/wpu.d"},
	} {
		args := append(append([]string{}, base...), strings.Fields(tt.args)...)
		rules := func(cc string) string {
			os.Remove(filepath.Join(dir, tt.file))
			got := runIn(t, dir, cc, args...)
			if got.status != 0 {
				t.Errorf("%s %q: status %d: %s", cc, tt.args, got.status, got.stderr)
			}
			if tt.file == "" {
				return got.stdout
			}
			data, err := os.ReadFile(filepath.Join(dir, tt.file))
			if err != nil {
				t.Errorf("%s %q: %v", cc, tt.args, err)
			}
			return string(data)
		}
		got := rules(bin)
		if !strings.Contains(got, ": sub/main.c") {
			t.Errorf("%q: no rule:\n%s", tt.args, got)
		}
		if checkGcc() {
			if want := rules("gcc"); got != want {
				t.Errorf("%q:\ngaston:\n%s\ngcc:\n%s", tt.args, got, want)
			}
		}
	}
	for _, args := range []string{"-c -MF x.d sub/main.c", "-c -MP sub/main.c"} {
		if got := runIn(t, dir, bin, strings.Fields(args)...); got.status == 0 {
			t.Errorf("%q: accepted without -M", args)
		}
	}
}

func TestDriverPreprocessorOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int a = FOO;\n#ifdef BAR\nint bar;\n#endif\n"})
	for _, tt := range []struct{ args, want string }{
		{"-Wp,-DFOO=3", "int a = 3;"},
		{"-Wp,-D,FOO=4,-DBAR", "int a = 4; int bar;"},
		{"-DFOO=1 -DBAR -Wp,-UBAR", "int a = 1;"},
		// What -Wp, passes on comes last, wherever it was written.
		{"-Wp,-DBAR -UBAR -DFOO=2", "int a = 2; int bar;"},
	} {
		args := append(strings.Fields(tt.args), "-E", "-P", "a.c")
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || words(got.stdout) != tt.want {
			t.Errorf("%q: got %q (%d) %s, want %q", tt.args, words(got.stdout), got.status, got.stderr, tt.want)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); words(gcc.stdout) != tt.want {
				t.Errorf("%q: gcc prints %q %s, want %q", tt.args, words(gcc.stdout), gcc.stderr, tt.want)
			}
		}
	}
	if got := runIn(t, dir, bin, "-Wp,-fnothing", "-E", "a.c"); got.status == 0 {
		t.Error("-Wp,-fnothing was accepted")
	}
}

// For every warning gaston gives and every way the options can change it, gcc
// must agree on whether the file compiles.
func TestDriverWarnings(t *testing.T) {
	bin := driverBin(t)
	sources := map[string]struct{ class, src string }{
		"cpp":      {"cpp", "#warning hello\nint x;\n"},
		"disc":     {"discarded-qualifiers", "int *p; const int *q; void f(void) { p = q; }\n"},
		"discarr":  {"discarded-array-qualifiers", "int (*p)[2]; const int (*q)[2]; void f(void) { p = q; }\n"},
		"sign":     {"pointer-sign", "int *p; unsigned *q; void f(void) { p = q; }\n"},
		"fnvoid":   {"pedantic", "void (*fp)(void); void *v; void f(void) { v = fp; }\n"},
		"incompat": {"incompatible-pointer-types", "int *p; long *q; void f(void) { p = q; }\n"},
		"intconv":  {"int-conversion", "int *p; long l; void f(void) { p = l; }\n"},
		"implicit": {"implicit-function-declaration", "int f(void) { return g(); }\n"},
		"builtin":  {"builtin-declaration-mismatch", "int __sync_fetch_and_add(int *, int);\n"},
		"pack":     {"pragmas", "#pragma pack(3)\nint x;\n"},
		"cleanup":  {"attributes", "void f(int *p);\nint g __attribute__((cleanup(f)));\n"},
		"conflict": {"attributes", "__attribute__((const, noreturn)) int f(int);\n"},
		"nodisc":   {"unused-result", "[[nodiscard]] int f(void); void g(void) { f(); }\n"},
		"unused":   {"unused-result", "__attribute__((warn_unused_result)) int f(void); void g(void) { f(); }\n"},
	}
	files := map[string]string{}
	for name, s := range sources {
		files[name+".c"] = s.src
	}
	dir := tree(t, files)
	for name, s := range sources {
		c := s.class
		options := []string{
			"-Werror", "-w -Werror", "-Werror -w", "-Werror=" + c, "-Werror=" + c + " -w",
			"-Werror -Wno-" + c, "-Werror -Wno-error=" + c, "-Wno-error=" + c + " -Werror",
			"-Wno-error=" + c, "-Wno-" + c, "-Werror -Wno-error", "-Wall -Werror", "-pedantic -Werror",
			"-Werror=" + c + " -Wno-error=" + c, "-Wno-error=" + c + " -Werror=" + c, "",
		}
		for _, opts := range options {
			args := append(strings.Fields(opts), "-c", "-o", os.DevNull, name+".c")
			got := runIn(t, dir, bin, args...)
			if checkGcc() {
				if gcc := runIn(t, dir, "gcc", args...); (gcc.status == 0) != (got.status == 0) {
					t.Errorf("%s %q: status %d, gcc %d\n%s%s", name, opts, got.status, gcc.status, got.stderr, gcc.stderr)
				}
			}
			if strings.Contains(opts, "-w") && got.status == 0 && strings.Contains(got.stderr, "warning:") {
				t.Errorf("%s %q: -w left a warning: %s", name, opts, got.stderr)
			}
		}
		if got := runIn(t, dir, bin, "-Werror="+c, "-c", "-o", os.DevNull, name+".c"); got.status == 0 ||
			!strings.Contains(got.stderr, "error:") {
			t.Errorf("%s: -Werror=%s: status %d: %s", name, c, got.status, got.stderr)
		}
	}
}

func TestDriverWarningNames(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"a.c": "#include <s.h>\nint main(void) { return 0; }\n",
		"sys/s.h": "extern int *p; extern const int *q;\nstatic inline void f(void) { p = q; }\n" +
			"#ifdef NOISY\n#warning from a system header\n#endif\n",
	})
	for _, tt := range []struct {
		args string
		ok   bool
	}{
		{"-Wfoo", false}, {"-Werror=foo", false}, {"-Wno-error=foo", false},
		{"-Wno-foo", true}, {"-Wall -Wextra -Wshadow -Wstrict-prototypes -W -pedantic", true},
		{"-Wall=1", false}, {"-Werror=all=1", false}, {"-Wno-format=2", false},
		{"-Wformat=2 -Werror=format=2 -Wshadow=local -Wlarger-than-100 -Wno-foo=1", true},
		{"-Wimplicit-fallthrough=3 -Wformat=2", true},
		{"-Werror -isystem sys", true}, {"-Werror -Isys", false},
		{"-Werror -DNOISY -isystem sys", false},
	} {
		args := append(strings.Fields(tt.args), "-c", "-o", os.DevNull, "a.c")
		if !strings.Contains(tt.args, "sys") {
			args = append(args, "-isystem", "sys")
		}
		got := runIn(t, dir, bin, args...)
		if (got.status == 0) != tt.ok {
			t.Errorf("%q: status %d: %s", tt.args, got.status, got.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status == 0) != tt.ok {
				t.Errorf("%q: gcc status %d: %s", tt.args, gcc.status, gcc.stderr)
			}
		}
	}
}

// ppLines reads the output of -E as "file:line: text" of every line that has
// text, going by the markers. The white space within a line does not count.
func ppLines(out string) []string {
	var lines []string
	file, line := "", 1
	for _, s := range strings.Split(out, "\n") {
		if rest, ok := strings.CutPrefix(s, "# "); ok {
			if pos, _, ok := cutPos(rest); ok {
				// What gcc says before the source starts does not count.
				if pos.line == 0 || strings.HasPrefix(pos.file, "<") {
					continue
				}
				file, line = pos.file, pos.line
				continue
			}
		}
		if strings.TrimSpace(s) != "" {
			lines = append(lines, file+":"+strconv.Itoa(line)+": "+words(s))
		}
		line++
	}
	return lines
}

func TestDriverPreprocessorOutput(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"e.c": `/* head */
#define A 1 /* one */
#define F(x) x /* f */
int a = A; // tail
/* between
   lines */
int b = F(/* in arg */ 2) /* after */;
#if 0
/* dead */
#endif
int /* mid */ c;
#include /* why */ "h.h"
#include <empty.h>
   int indented;








int far;
`,
		"h.h":         "int in_h; // in the header\nint also_in_h;\n",
		"sys/empty.h": "",
	})
	for _, opts := range []string{"", "-P", "-C", "-C -P"} {
		args := append([]string{"-nostdinc", "-isystem", "sys", "-E"}, strings.Fields(opts)...)
		got := runIn(t, dir, bin, append(args, "e.c")...)
		if got.status != 0 {
			t.Fatalf("%q: %s", opts, got.stderr)
		}
		if kept := strings.Contains(got.stdout, "/* between\n   lines */"); kept != strings.Contains(opts, "-C") {
			t.Errorf("%q: comments kept: %v\n%s", opts, kept, got.stdout)
		}
		if strings.Contains(opts, "-P") && (strings.Contains(got.stdout, "#") || strings.Contains(got.stdout, "\n\n")) {
			t.Errorf("%q: markers or blank lines:\n%s", opts, got.stdout)
		}
		// -o takes the text.
		if o := runIn(t, dir, bin, append(args, "-o", "out.i", "e.c")...); o.status != 0 || o.stdout != "" {
			t.Errorf("%q -o: status %d, printed %q", opts, o.status, o.stdout)
		} else if data, err := os.ReadFile(filepath.Join(dir, "out.i")); err != nil || string(data) != got.stdout {
			t.Errorf("%q -o: %v: %q", opts, err, data)
		}
		if checkGcc() {
			gcc := runIn(t, dir, "gcc", append(args, "e.c")...)
			if g, w := strings.Join(ppLines(got.stdout), "\n"), strings.Join(ppLines(gcc.stdout), "\n"); g != w {
				t.Errorf("%q:\ngaston:\n%s\ngcc:\n%s", opts, g, w)
			}
		}
	}
	// What -E writes compiles, markers and all.
	out := runIn(t, dir, bin, "-nostdinc", "-isystem", "sys", "-E", "-o", "pre.c", "e.c")
	if got := runIn(t, dir, bin, "-c", "-o", "pre.o", "pre.c"); out.status != 0 || got.status != 0 {
		t.Errorf("compiling the output of -E: %s%s", out.stderr, got.stderr)
	}
}

func TestDriverUndef(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": ""})
	names := func(cc string, args ...string) map[string]bool {
		got := runIn(t, dir, cc, append(args, "-dM", "-E", "a.c")...)
		set := map[string]bool{}
		for _, line := range strings.Split(got.stdout, "\n") {
			if f := strings.Fields(line); len(f) > 1 {
				set[f[1]] = true
			}
		}
		return set
	}
	got := names(bin, "-undef", "-DMINE")
	for _, name := range []string{"__STDC__", "__STDC_HOSTED__", "__STDC_VERSION__", "MINE"} {
		if !got[name] {
			t.Errorf("-undef: %s is missing", name)
		}
	}
	for name := range got {
		if name != "MINE" && !strings.HasPrefix(name, "__STDC") {
			t.Errorf("-undef: %s is defined", name)
		}
	}
	if checkGcc() {
		gcc := names("gcc", "-undef", "-DMINE")
		for name := range got {
			// gaston says what it lacks: __STDC_NO_COMPLEX__ and the like.
			if !gcc[name] && !strings.HasPrefix(name, "__STDC_NO_") {
				t.Errorf("-undef: gcc does not define %s", name)
			}
		}
	}
}

func TestDriverCommon(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"a.c": "int x;\nint main(void) { return x; }\n",
		"b.c": "int x;\n",
	})
	for _, tt := range []struct {
		args string
		ok   bool
	}{
		{"", false}, {"-fno-common", false}, {"-fcommon", true},
		{"-fno-common -fcommon", true}, {"-fcommon -fno-common", false},
	} {
		args := append(strings.Fields(tt.args), "-o", "prog", "a.c", "b.c")
		got := runIn(t, dir, bin, args...)
		if (got.status == 0) != tt.ok || !tt.ok && !strings.Contains(got.stderr, "x") {
			t.Errorf("%q: status %d: %s", tt.args, got.status, got.stderr)
		}
		if checkGcc() {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status == 0) != tt.ok {
				t.Errorf("%q: gcc status %d: %s", tt.args, gcc.status, gcc.stderr)
			}
		}
	}
}

// A program with its own _start and no library: the system calls are the
// routines that the linker has, which gcc gets from assembly.
func TestDriverNoStdlib(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"start.c": `long __syscall1(long n, long a);
long __syscall3(long n, long a, long b, long c);
static int twice(int x) { return 2 * x; }
void _start(void) {
    __syscall3(64, 1, (long)"ok\n", 3);
    __syscall1(93, twice(21));
}
`,
		"sys.c": `#define SYS(...) register long x8 __asm__("x8") = n; register long x0 __asm__("x0") = a; \
    __asm__ volatile("svc 0" : "+r"(x0) : "r"(x8), ##__VA_ARGS__ : "memory"); return x0
long __syscall1(long n, long a) { SYS(); }
long __syscall3(long n, long a, long b, long c) {
    register long x1 __asm__("x1") = b; register long x2 __asm__("x2") = c;
    SYS("r"(x1), "r"(x2));
}
`,
		// Only the start code is missing: the library is still there.
		"own.c": `void _exit(int);
long write(int, const void *, unsigned long);
void _start(void) { write(1, "own\n", 4); _exit(7); }
`,
		"atomic.c": `long __syscall1(long n, long a);
#define LEAVE(v) __syscall1(93, v)
extern unsigned char __aarch64_have_lse_atomics;
static int counter = 40;
void _start(void) {
    int old = __atomic_fetch_add(&counter, 2, __ATOMIC_SEQ_CST);
    LEAVE(counter + (old != 40) + 100 * __aarch64_have_lse_atomics);
}
`,
		"atomic_lib.c": `void _exit(int);
#define LEAVE(v) _exit(v)
extern unsigned char __aarch64_have_lse_atomics;
static int counter = 40;
void _start(void) {
    int old = __atomic_fetch_add(&counter, 2, __ATOMIC_SEQ_CST);
    LEAVE(counter + (old != 40) + 100 * __aarch64_have_lse_atomics);
}
`,
		"libc.c": "int puts(const char *);\nvoid _start(void) { puts(\"x\"); }\n",
	})
	run := func(name string) ran {
		t.Helper()
		cmd := progCmd(filepath.Join(dir, name))
		out, err := cmd.Output()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatalf("%s: %v", name, err)
		}
		return ran{stdout: string(out), status: cmd.ProcessState.ExitCode()}
	}
	for _, args := range []string{"-nostdlib", "-musl -nostdlib", "-musl -nostartfiles"} {
		if got := runIn(t, dir, bin, append(strings.Fields(args), "-o", "p", "start.c")...); got.status != 0 {
			t.Errorf("%s: %s", args, got.stderr)
		} else if r := run("p"); r.stdout != "ok\n" || r.status != 42 {
			t.Errorf("%s: printed %q, status %d", args, r.stdout, r.status)
		}
	}
	if got := runIn(t, dir, bin, "-nostartfiles", "-o", "own", "own.c"); got.status != 0 {
		t.Errorf("-nostartfiles: %s", got.stderr)
	} else if r := run("own"); r.stdout != "own\n" || r.status != 7 {
		t.Errorf("-nostartfiles: printed %q, status %d", r.stdout, r.status)
	}
	for _, args := range []string{"-nostdlib", "-musl -nostdlib"} {
		got := runIn(t, dir, bin, append(strings.Fields(args), "-o", "l", "libc.c")...)
		if got.status == 0 || !strings.Contains(got.stderr, "puts") {
			t.Errorf("%s: a call of puts linked: %d %s", args, got.status, got.stderr)
		}
	}
	// The routines of the atomic operations are the linker's, not the runtime's,
	// so these links have them too. The flag that selects the LSE instructions
	// is set by gaston's _start: with the program's own it stays 0, and the
	// routines use exclusive sequences.
	for _, args := range []string{"-nostdlib", "-musl -nostdlib", "-musl -nostartfiles", "-nostartfiles"} {
		src := "atomic.c"
		if args == "-nostartfiles" {
			src = "atomic_lib.c" // picolibc's _exit, and no __syscall1
		}
		if got := runIn(t, dir, bin, append(strings.Fields(args), "-o", "a", src)...); got.status != 0 {
			t.Errorf("%s: atomic: %s", args, got.stderr)
		} else if r := run("a"); r.status != 42 {
			t.Errorf("%s: atomic: status %d, want 42 (142: the LSE flag is set)", args, r.status)
		}
	}
	if checkGcc() {
		if got := runIn(t, dir, "gcc", "-nostdlib", "-static", "-ffreestanding", "-o", "g", "start.c", "sys.c"); got.status != 0 {
			t.Errorf("gcc: %s", got.stderr)
		} else if r := run("g"); r.stdout != "ok\n" || r.status != 42 {
			t.Errorf("gcc: printed %q, status %d", r.stdout, r.status)
		}
	}
}

// Every option is obeyed, has nothing to do, is warned about once or is an
// error: none is swallowed.
func TestDriverOptions(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "int main(void) { return 0; }\n"})
	const (
		quiet   = iota // accepted, nothing said
		warns          // accepted with one warning
		refused        // an error
	)
	for _, tt := range []struct {
		args string
		want int
		gcc  bool // gcc also takes it, or also refuses it
	}{
		{"-O -O0 -O2 -O3 -Os -Og -Ofast -Oz -pipe -static -no-pie", quiet, true},
		{"-g -g0 -g3 -ggdb -gdwarf -gdwarf-5", quiet, true},
		// The debug information of gaston is DWARF 5 and no other: gcc takes these.
		{"-gdwarf-2", refused, false},
		{"-gdwarf-3", refused, false},
		{"-gdwarf-4", refused, false},
		{"-g -gdwarf-4 -gdwarf-5", refused, false}, // not "the last one wins": it was asked for
		{"-gdwarf-1", refused, true},
		{"-Wa,--gdwarf-5 -Wa,-gdwarf-5", quiet, true},
		{"-Wa,--gdwarf-2", refused, false},
		{"-Wa,-gdwarf-4", refused, false},
		{"-march=armv8-a -march=armv8.2-a+crypto+nofp16 -mcpu=cortex-a72 -mtune=generic", quiet, true},
		{"-mabi=lp64 -mcmodel=small -mno-outline-atomics -mlittle-endian", quiet, true},
		{"-fno-pic -fno-pie -ffunction-sections -fdata-sections -fno-stack-protector -fno-builtin-memcpy", quiet, true},
		{"-fwrapv -fno-strict-aliasing -fomit-frame-pointer -funsigned-char -ffp-contract=off -frounding-math", quiet, true},
		{"-fvisibility=hidden -fno-unwind-tables -fno-asynchronous-unwind-tables -fdiagnostics-color=never", quiet, true},
		{"-x c -s -rdynamic -ansi -pthread", quiet, true},
		{"-fno-guess-branch-probability -fguess-branch-probability -static-libgcc", quiet, true},
		// Names of gcc's own lists of optimization and dump options.
		{"-fno-early-inlining -ftracer -fsave-optimization-record -ftree-parallelize-loops=2 -fira-algorithm=priority", quiet, true},
		{"-fdump-tree-optimized -fdump-tree-ssa -fdump-rtl-reload -ffloat-store -funswitch-loops -fno-code-hoisting", quiet, true},
		{"-fno-short-enums -fno-short-wchar -fno-pack-struct -fno-wrapv -fno-single-precision-constant -fsigned-bitfields", quiet, true},
		{"-ftrivial-auto-var-init=zero", warns, false},
		{"-fexcess-precision=fast -fexcess-precision=standard", quiet, true},
		{"-fharden-compares", warns, false},
		{"-Wl,--as-needed -Wl,--build-id -Wl,-z,relro,-z,now,-z,noexecstack -Wl,--gc-sections", quiet, true},
		{"-Wl,--start-group,--end-group -Wl,-e,_start -z noexecstack -Wl,--hash-style=gnu -Xlinker -s", quiet, true},
		{"-Wa,--noexecstack", quiet, true},
		{"-fpic", quiet, true},
		{"-fPIC -fPIC", quiet, true},
		{"-fpie", quiet, true},
		{"-fPIE", quiet, true},
		{"-fstack-protector-strong", warns, false},
		{"-fstack-usage", warns, false},
		{"-fno-rtti", warns, true},
		{"-fpermissive", warns, true},
		{"-fprofile-arcs", warns, false},
		{"--coverage", warns, false},
		{"-flto", warns, false},
		{"-fuse-ld=bfd", warns, false},
		{"-mstrict-align", warns, false},
		{"-mfix-cortex-a53-835769", warns, false},
		{"-mfix-cortex-a53-843419 -Wl,--fix-cortex-a53-843419 -Wl,--fix-cortex-a53-843419=full", quiet, true},
		{"-Wl,--fix-cortex-a53-843419=adr", quiet, true},
		{"-Wl,--fix-cortex-a53-843419=adrp", quiet, true},
		{"-Wl,--fix-cortex-a53-843419=frob", refused, false}, // ld says that it is an error, and links
		{"-mno-fix-cortex-a53-835769 -mno-fix-cortex-a53-843419 -mno-strict-align", quiet, true},
		{"-static-pie", refused, false},
		{"-mabi=ilp32", refused, false},
		{"-march=armv7-a", refused, true},
		{"-march=armv8-a+frob", refused, true},
		{"-mcpu=pentium", refused, true},
		{"-mfpu=neon", refused, true},
		{"-mgeneral-regs-only", refused, false},
		{"-march=armv8-a+nofp", refused, false},
		{"-mcpu=cortex-a53+nofp", refused, false},
		{"-march=armv8-a+nofp+simd -mcpu=cortex-a53+nosimd", quiet, true},
		{"-fsanitize=address", refused, false},
		{"-fsigned-char", refused, false},
		{"-fshort-enums", refused, false},
		{"-fopenmp", refused, false},
		{"-frubbish", refused, true},
		{"-ftree-rubbish", refused, true},
		{"-fno-tree-parallelize-loops", refused, true},
		{"-ftree-vrp=1", refused, true},
		{"-fdump-tree-rubbish", refused, true},
		{"-fsingle-precision-constant", refused, false},
		{"-funsigned-bitfields", refused, false},
		{"-fno-unsigned-char", refused, false},
		{"-ftrapv", refused, false},
		{"-fexcess-precision=16", refused, false},
		{"-gfoo", refused, true},
		{"-Ofoo", refused, true},
		{"-shared", refused, false},
		{"-x assembler", refused, false},
		{"-Wl,--wrap=main", refused, false},
		{"-Wl,--defsym,a=1", refused, false},
		{"-Wl,-T,x.ld", refused, false},
		{"-Wl,-e,main", refused, false},
		{"-Wl,-z,execstack", quiet, false},
		{"-Wl,--frob", refused, true},
		{"-Wa,-adhln", refused, false},
		{"--frob", refused, true},
	} {
		// Linking, so that the linker's options count for gcc too.
		args := append(strings.Fields(tt.args), "-o", "prog", "a.c")
		got := runIn(t, dir, bin, args...)
		said := strings.Count(got.stderr, "gaston: warning:")
		switch {
		case tt.want == refused && got.status == 0:
			t.Errorf("%q: accepted", tt.args)
		case tt.want != refused && got.status != 0:
			t.Errorf("%q: status %d: %s", tt.args, got.status, got.stderr)
		case tt.want == quiet && got.stderr != "":
			t.Errorf("%q: said %q", tt.args, got.stderr)
		case tt.want == warns && said != 1:
			t.Errorf("%q: %d warnings: %s", tt.args, said, got.stderr)
		}
		if tt.want == warns {
			if got := runIn(t, dir, bin, append([]string{"-w"}, args...)...); got.stderr != "" {
				t.Errorf("-w %q: said %q", tt.args, got.stderr)
			}
		}
		if checkGcc() && tt.gcc {
			if gcc := runIn(t, dir, "gcc", args...); (gcc.status == 0) != (tt.want != refused) {
				t.Errorf("%q: gcc status %d: %s", tt.args, gcc.status, gcc.stderr)
			}
		}
	}
	// A mistake is one line, as with gcc: configure logs one for each probe.
	for _, args := range [][]string{{"-frobnicate", "a.c"}, {"-shared", "a.c"}, {"-preprocess", "a.c", "a.c"}} {
		if got := runIn(t, dir, bin, args...); got.status == 0 || strings.Count(got.stderr, "\n") != 1 {
			t.Errorf("%v: status %d, said %q", args, got.status, got.stderr)
		}
	}
	for _, args := range [][]string{nil, {"-c"}} {
		if got := runIn(t, dir, bin, args...); got.status == 0 || !strings.HasPrefix(got.stderr, "usage:") {
			t.Errorf("%v, with no input: status %d, said %q", args, got.status, got.stderr)
		}
	}
	// The last of the options about position independent code counts.
	for args, want := range map[string]string{
		"-fPIC": "PIC=2 pic=2", "-fpic": "PIC=1 pic=1", "-fPIC -fPIE": "PIC=2 PIE=2 pic=2 pie=2",
		"-fpie": "PIC=1 PIE=1 pic=1 pie=1", "-fPIC -fno-pie": "", "-fPIE -fno-pic": "", "-fPIE -fPIC": "PIC=2 pic=2",
	} {
		for _, cc := range []string{bin, "gcc"} {
			if cc == "gcc" && !checkGcc() {
				continue
			}
			var got []string
			for _, l := range strings.Split(runIn(t, dir, cc, append(strings.Fields(args), "-dM", "-E", "a.c")...).stdout, "\n") {
				if f := strings.Fields(l); len(f) == 3 && slices.Contains([]string{"__PIC__", "__pic__", "__PIE__", "__pie__"}, f[1]) {
					got = append(got, strings.Trim(f[1], "_")+"="+f[2])
				}
			}
			if slices.Sort(got); strings.Join(got, " ") != want {
				t.Errorf("%s %s: the macros are %v, want %s", cc, args, got, want)
			}
		}
	}
	if got := runIn(t, dir, bin, "-pthread", "-dM", "-E", "a.c"); !strings.Contains(got.stdout, "#define _REENTRANT 1") {
		t.Error("-pthread does not define _REENTRANT")
	}
	// musl installs these empty; all of it is in libc.a.
	if got := runIn(t, dir, bin, "-musl", "-nostdlib", "-o", "m", "a.c", "-lm", "-lpthread"); strings.Contains(got.stderr, "-lm") ||
		strings.Contains(got.stderr, "libm") {
		t.Errorf("-musl -lm: %s", got.stderr)
	}
}

func TestDriverIdentity(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"a.c": "__GNUC__ __GNUC_MINOR__ __GNUC_PATCHLEVEL__\n"})
	out := func(args ...string) string {
		got := runIn(t, dir, bin, args...)
		if got.status != 0 {
			t.Errorf("%q: status %d: %s", args, got.status, got.stderr)
		}
		return got.stdout
	}
	// What Meson runs to find out what compiler this is: it takes a line with
	// GCC's publisher for GCC, and needs "GNU" from the linker.
	got := runIn(t, dir, bin, "-cpp", "-x", "c", "-E", "-dM", "-")
	if got.status != 0 || !strings.Contains(got.stdout, "#define __GNUC__ 13\n") {
		t.Errorf("-cpp -x c -E -dM -: status %d: %s", got.status, got.stderr)
	}
	banner := out("--version")
	if !strings.Contains(banner, "Free Software Foundation") || !strings.Contains(banner, "is not GCC") {
		t.Errorf("--version does not let Meson take gaston for GCC, or claims to be it: %q", banner)
	}
	if got := runIn(t, dir, bin, "-v"); !strings.Contains(got.stderr, "gcc") {
		t.Errorf("-v: zlib finds no gcc in %q", got.stderr)
	}
	if got := out("-Wl,--version"); !strings.Contains(got, "GNU") {
		t.Errorf("-Wl,--version: Meson finds no linker in %q", got)
	}
	if !strings.HasPrefix(banner, "gaston version ") || strings.Contains(strings.Split(banner, "\n")[0], "GCC") ||
		strings.Contains(banner, "Copyright") {
		t.Errorf("--version: %q", banner)
	}
	gnuc := strings.ReplaceAll(words(out("-E", "-P", "a.c")), " ", ".")
	for _, q := range []string{"-dumpversion", "-dumpfullversion"} {
		if got := words(out(q)); got != gnuc {
			t.Errorf("%s: %q, __GNUC__ and the rest say %q", q, got, gnuc)
		}
	}
	for _, tt := range []struct{ args, want string }{
		{"-dumpmachine", "aarch64-linux-gnu"}, {"-musl -dumpmachine", "aarch64-linux-musl"},
		{"-dumpmachine -musl", "aarch64-linux-musl"},
	} {
		if got := words(out(strings.Fields(tt.args)...)); got != tt.want {
			t.Errorf("%q: %q", tt.args, got)
		}
	}
	for _, tt := range []struct{ args, want string }{
		{"-print-prog-name=ld", "ld"}, {"-print-file-name=libnone.a", "libnone.a"},
		{"-L. -print-file-name=a.c", "a.c"}, {"-print-multi-os-directory", "."},
	} {
		if got := words(out(strings.Fields(tt.args)...)); got != tt.want {
			t.Errorf("%q: %q", tt.args, got)
		}
	}
	// There are no directories to tell of.
	if got := out("-print-search-dirs"); got != "\n" {
		t.Errorf("-print-search-dirs: %q", got)
	}
	if got := out("-Wl,--version"); !strings.HasPrefix(got, "gaston ") || strings.Contains(got, "GNU ld (") {
		t.Errorf("-Wl,--version: %q", got)
	}
	// Success says nothing, as with gcc; -v tells what was done.
	for _, args := range [][]string{{"-c", "-o", "q.o", "a.c"}, {"-v", "-c", "-o", "q.o", "a.c"}} {
		os.WriteFile(filepath.Join(dir, "a.c"), []byte("int q;\n"), 0o644)
		got := runIn(t, dir, bin, args...)
		if got.status != 0 || (got.stderr == "") != (args[0] != "-v") {
			t.Errorf("%q: status %d, said %q", args, got.status, got.stderr)
		}
	}
}

// Where the output goes without -o, and -c with several files.
func TestDriverOutputNames(t *testing.T) {
	bin := driverBin(t)
	ccs := []string{bin}
	if checkGcc() {
		ccs = append(ccs, "gcc")
	}
	for _, cc := range ccs {
		dir := tree(t, map[string]string{
			"src/main.c": "int f(void);\nint main(void) { return f(); }\n",
			"src/f.c":    "int f(void) { return 0; }\n",
		})
		exists := func(args []string, names ...string) {
			t.Helper()
			got := runIn(t, dir, cc, args...)
			if got.status != 0 {
				t.Errorf("%s %q: %s", cc, args, got.stderr)
			}
			for _, name := range names {
				if err := os.Remove(filepath.Join(dir, name)); err != nil {
					t.Errorf("%s %q: %v", cc, args, err)
				}
			}
		}
		exists([]string{"-c", "src/f.c"}, "f.o")
		exists([]string{"-c", "src/main.c", "src/f.c"}, "main.o", "f.o")
		exists([]string{"src/main.c", "src/f.c"}, "a.out")
		if got := runIn(t, dir, cc, "-c", "-o", "x.o", "src/main.c", "src/f.c"); got.status == 0 {
			t.Errorf("%s: -o with two files was accepted", cc)
		}
	}
}

// TestDriverForceInclude checks where -include finds its file, against what GCC
// does: in the working directory, not beside the source, and then along -iquote
// and -I.
func TestDriverForceInclude(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"here.h":        "int in_cwd;\n#include \"beside_here.h\"\n",
		"beside_here.h": "int beside_the_header;\n",
		"src/here.h":    "int beside_the_source;\n",
		"src/only.h":    "int only_beside_the_source;\n",
		"src/a.c":       "#include \"own.h\"\nint a;\n",
		"src/own.h":     "int own;\n",
		"inc/there.h":   "int in_I;\n",
		"q/there.h":     "int in_iquote;\n",
		"inc/last.h":    "int in_I_too;\n",
		"src/inc/no.h":  "int no;\n",
		"src/last.h":    "int beside_again;\n",
	})
	for _, args := range [][]string{
		{"-include", "here.h"},
		{"-include", "there.h", "-include", "last.h", "-Iinc"},
		{"-include", "there.h", "-Iinc", "-iquote", "q"},
		{"-include", "only.h"}, // beside the source only: not found
		{"-include", "only.h", "-Isrc"},
	} {
		args = append(args, "-E", "-P", "src/a.c")
		got := runIn(t, dir, bin, args...)
		if checkGcc() {
			want := runIn(t, dir, "gcc", args...)
			if (got.status == 0) != (want.status == 0) ||
				got.status == 0 && words(got.stdout) != words(want.stdout) {
				t.Errorf("%v: status %d %q, gcc: %d %q", args, got.status, got.stdout, want.status, want.stdout)
			}
		}
		if found := !slices.Contains(args, "only.h") || slices.Contains(args, "-Isrc"); found != (got.status == 0) {
			t.Errorf("%v: status %d: %s", args, got.status, got.stderr)
		}
	}
	got := runIn(t, dir, bin, "-include", "here.h", "-E", "-P", "src/a.c")
	want := "int in_cwd; int beside_the_header; int own; int a;"
	if words(got.stdout) != want {
		t.Errorf("-include here.h: %q", got.stdout)
	}
}

// TestDriverLinkMap checks the map of -Wl,-Map: which file or archive member
// each symbol came from, at the address the program has it.
func TestDriverLinkMap(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"main.c": "int twice(int);\nint common_one;\nint main(void) { return twice(21 + common_one); }\n",
		"lib.c":  "static int two = 2;\nint twice(int x) { return two * x; }\n",
	})
	for _, args := range [][]string{
		{"-c", "lib.c", "main.c"},
		{"-ar", "-o", "libl.a", "lib.o"},
	} {
		if got := runIn(t, dir, bin, args...); got.status != 0 {
			t.Fatalf("%v: %s", args, got.stderr)
		}
	}
	for _, form := range []string{"-Wl,-Map=p.map", "-Wl,-Map,p.map"} {
		os.Remove(filepath.Join(dir, "p.map"))
		if got := runIn(t, dir, bin, "-o", "p", "main.o", "libl.a", form); got.status != 0 {
			t.Fatalf("%s: %s", form, got.stderr)
		}
		data, err := os.ReadFile(filepath.Join(dir, "p.map"))
		if err != nil {
			t.Fatal(err)
		}
		from := map[string]string{}
		addr := map[string]uint64{}
		var last uint64
		for _, line := range strings.Split(strings.TrimSuffix(string(data), "\n"), "\n") {
			if strings.HasPrefix(line, "#") {
				continue
			}
			f := strings.Fields(line)
			if len(f) != 4 {
				t.Fatalf("%s: line %q", form, line)
			}
			a, err := strconv.ParseUint(f[0], 0, 64)
			if err != nil || a < last {
				t.Errorf("%s: %q: bad address or out of order", form, line)
			}
			last, addr[f[2]], from[f[2]] = a, a, f[3]
			if size, err := strconv.ParseUint(f[1], 0, 64); err != nil || (size == 0) != (f[3] == "(linker)") {
				t.Errorf("%s: %q: size", form, line)
			}
		}
		for name, want := range map[string]string{
			"main": "main.o", "common_one": "main.o", "twice": "libl.a(lib.o)", "_start": "(linker)",
		} {
			if from[name] != want {
				t.Errorf("%s: %s is from %q, want %q\n%s", form, name, from[name], want, data)
			}
		}
		// A source of the same command is named as the source.
		if got := runIn(t, dir, bin, "-o", "p2", "main.c", "lib.c", "-Wl,-Map=p2.map"); got.status != 0 {
			t.Fatalf("sources: %s", got.stderr)
		} else if m, err := os.ReadFile(filepath.Join(dir, "p2.map")); err != nil || !strings.Contains(string(m), " twice lib.c\n") {
			t.Errorf("sources: %v\n%s", err, m)
		}
		exe, err := elf.Open(filepath.Join(dir, "p"))
		if err != nil {
			t.Fatal(err)
		}
		defer exe.Close()
		if exe.Entry != addr["_start"] {
			t.Errorf("%s: _start at %#x, the entry point is %#x", form, addr["_start"], exe.Entry)
		}
	}
}

// TestDriverWarningDefaults is a table of which warnings are given with which
// options: each is silent, printed or an error (s, p, e), as with GCC, which
// gives some only when asked and makes an error with -Werror of whatever it
// prints.
func TestDriverWarningDefaults(t *testing.T) {
	bin := driverBin(t)
	options := []string{
		"", "-Werror",
		"-Wall", "-Wall -Werror",
		"-Wextra -Werror",
		"-pedantic", "-pedantic -Werror",
		"-Wpedantic -Werror",
		"-Wpointer-sign", "-Wpointer-sign -Werror",
		"-Werror=pointer-sign", "-Werror=pedantic",
		"-Wno-error=pointer-sign -Werror",
		"-Wall -Wno-pointer-sign -Werror", "-Wno-pointer-sign -pedantic -Werror",
		"-pedantic-errors",
		"-w -Werror -Wall -pedantic",
		"-Wno-pointer-sign -pedantic-errors", "-Wno-error=pointer-sign -pedantic-errors",
		"-Wno-discarded-qualifiers -pedantic-errors", "-Wno-implicit-int -pedantic-errors",
		"-Wno-error=implicit-int -pedantic-errors", "-Wno-pedantic -pedantic-errors",
		"-pedantic-errors -Wno-pedantic", "-pedantic-errors -w",
	}
	for _, tt := range []struct{ name, src, want string }{
		// The letters of want are in the order of options.
		{"sign", "void f(char *p) { unsigned char *q = p; (void)q; }", "sspespeepeeesssesseeeeess"},
		{"sign_call", "void g(int *); void f(unsigned *p) { g(p); }", "sspespeepeeesssesseeeeess"},
		{"fnvoid", "int (*g)(void); void f(void *p) { g = p; }", "ssssspeesssesseeseeeeeess"},
		{"arr_add", "void f(char (*a)[3]) { const char (*b)[3] = a; (void)b; }", "ssssspeesssesseeseeeeeess"},
		{"arr_drop", "void f(const char (*a)[3]) { char (*b)[3] = a; (void)b; }", "pepeepeepepeeeeeseeeeeeps"},
		{"discard", "void f(const int *a) { int *b = a; (void)b; }", "pepeepeepeppeeeeseeseeees"},
		{"ptr_int", "int f(int *p, int x) { return p == x; }", "pepeepeepeppeeeeseeeeeees"},
		{"distinct", "int f(int (*p)(void), int (*q)(long)) { return p == q; }", "pepeepeepeppeeeeseeeeeees"},
		{"implicit_int", "static x; int *f(void) { return &x; }", "pepeepeepeppeeeeseeespees"},
		{"names", "int f(a, b);", "pepeepeepeppeeeeseeeeeees"},
		{"inline", "int a; inline int b;", "pepeepeepeppeeeeseeeeeees"},
		{"escape", `char *s = "\q";`, "pepeepeepeppeeeeseeeeeees"},
		{"cpp", "#warning hello\nint x;", "pepeepeepeppeeepsppppppps"},
	} {
		dir := tree(t, map[string]string{"a.c": tt.src + "\n"})
		outcome := func(cc string, opts string) (byte, string) {
			got := runIn(t, dir, cc, append(strings.Fields(opts), "-c", "-o", os.DevNull, "a.c")...)
			switch {
			case got.status != 0:
				return 'e', got.stderr
			case strings.Contains(got.stderr, "warning:"):
				return 'p', got.stderr
			}
			return 's', got.stderr
		}
		var got []byte
		for i, opts := range options {
			c, said := outcome(bin, opts)
			got = append(got, c)
			// With -pedantic-errors GCC also rejects #warning itself, as an
			// extension before C2X.
			if checkGcc() && !(tt.name == "cpp" && strings.Contains(opts, "-pedantic-errors") && !strings.Contains(opts, "-w")) {
				if g, gccSaid := outcome("gcc", opts); g != c {
					t.Errorf("%s %q: %c, gcc %c\n%s%s", tt.name, opts, c, g, said, gccSaid)
				}
			}
			if len(tt.want) == len(options) && c != tt.want[i] {
				t.Errorf("%s %q: %c, want %c\n%s", tt.name, opts, c, tt.want[i], said)
			}
		}
		if len(tt.want) != len(options) {
			t.Errorf("%s: %q", tt.name, got)
		}
	}
}

// TestObjectSymbolSizes checks that an object records the size of its
// functions and objects, as GCC's do, so that nm -S and size work on them.
func TestObjectSymbolSizes(t *testing.T) {
	bin := driverBin(t)
	dir := tree(t, map[string]string{"s.c": `int f(int x) { return x + 1; }
static int s(int x) { return x * 3; }
int g(void) { return s(2); }
int f2(int) __attribute__((alias("f")));
__attribute__((section(".text.own"))) int own(void) { return 1; }
int init[10] = {1};
int uninit[20];
static char si[7] = "ab";
char *ps(void) { return si; }
int __attribute__((weak)) wk = 4;
__thread long tl;
`})
	if got := runIn(t, dir, bin, "-c", "-o", "s.o", "s.c"); got.status != 0 {
		t.Fatal(got.stderr)
	}
	obj, err := elf.Open(filepath.Join(dir, "s.o"))
	if err != nil {
		t.Fatal(err)
	}
	defer obj.Close()
	syms, err := obj.Symbols()
	if err != nil {
		t.Fatal(err)
	}
	sizes := map[string]uint64{}
	funcs := map[elf.SectionIndex][]elf.Symbol{}
	for _, sym := range syms {
		sizes[sym.Name] = sym.Size
		if elf.ST_TYPE(sym.Info) == elf.STT_FUNC {
			funcs[sym.Section] = append(funcs[sym.Section], sym)
		}
	}
	for name, want := range map[string]uint64{"init": 40, "uninit": 80, "si": 7, "wk": 4, "tl": 8} {
		if sizes[name] != want {
			t.Errorf("%s: size %d, want %d", name, sizes[name], want)
		}
	}
	// Code has no size to expect, but a function ends where the next starts
	// at the latest, and the last one with its section.
	for index, list := range funcs {
		slices.SortFunc(list, func(a, b elf.Symbol) int { return cmp.Compare(a.Value, b.Value) })
		for i, sym := range list {
			end := obj.Sections[index].Size
			for _, next := range list[i+1:] {
				if next.Value > sym.Value {
					end = next.Value
					break
				}
			}
			if sym.Size == 0 || sym.Value+sym.Size > end {
				t.Errorf("%s: %d bytes at %d, the next code at %d", sym.Name, sym.Size, sym.Value, end)
			}
		}
	}
	if sizes["f2"] != sizes["f"] {
		t.Errorf("alias f2: size %d, f has %d", sizes["f2"], sizes["f"])
	}
}

// TestDriverAssemblyDependencies checks the rules of -MD on assembly files,
// which libtool's rules for them need, against GCC's.
func TestDriverAssemblyDependencies(t *testing.T) {
	if _, err := exec.LookPath("gcc"); err != nil {
		t.Skip("gaston assembles with gcc, which is not found")
	}
	bin := driverBin(t)
	dir := tree(t, map[string]string{
		"s.S": "#include \"h.h\"\n.text\n.globl f\nf: ret\n",
		"h.h": "",
		"t.s": ".text\n.globl g\ng: ret\n",
		"m.c": "int main(void) { return 0; }\n",
	})
	for _, tt := range []struct{ args, file, want string }{
		{"-MMD -c s.S", "s.d", "s.o: s.S h.h"},
		{"-MMD -c -o out.lo s.S", "out.d", "out.lo: s.S h.h"},
		{"-MMD -MF d.d -MT tt -MP -c s.S", "d.d", "tt: s.S h.h h.h:"},
		{"-MMD -MF d.d -MQ a$b -c s.S", "d.d", "a$$b: s.S h.h"},
		{"-MMD -o p m.c s.S", "p.d", "p: s.S h.h"},
		{"-Wp,-MMD,w.d -c s.S", "w.d", "s.o: s.S h.h"},
		{"-MD -c t.s", "t.d", ""}, // not preprocessed: no rule
	} {
		os.Remove(filepath.Join(dir, tt.file))
		if got := runIn(t, dir, bin, strings.Fields(tt.args)...); got.status != 0 {
			t.Errorf("%s: %s", tt.args, got.stderr)
			continue
		}
		data, _ := os.ReadFile(filepath.Join(dir, tt.file))
		// When linking the C file has its rule before this one.
		if got := words(string(data)); got != tt.want && !(strings.Contains(tt.args, "m.c") && strings.HasSuffix(got, tt.want)) {
			t.Errorf("%s: %s holds %q, want %q", tt.args, tt.file, got, tt.want)
		}
	}
}

// TestDriverStandardInput checks that -x c makes "-", or a file of any name, a
// C source in every mode, as configure's probes use it.
func TestDriverStandardInput(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	dir := tree(t, map[string]string{"h.h": "#define V 7\n", "prog.txt": "int main(void) { return 0; }\n"})
	const src = "#include \"h.h\"\nint main(void) { return V; }\n"
	compile := func(args, src string) ran {
		t.Helper()
		var out, diag strings.Builder
		cmd := exec.Command(bin, strings.Fields(args)...)
		cmd.Dir, cmd.Stdin, cmd.Stdout, cmd.Stderr = dir, strings.NewReader(src), &out, &diag
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		return ran{stdout: out.String(), stderr: diag.String(), status: cmd.ProcessState.ExitCode()}
	}
	for _, tt := range []struct{ args, makes string }{
		{"-x c -", "a.out"},
		{"-x c - -o p", "p"},
		{"-xc - -o p2", "p2"},
		{"-x c -c -", "-.o"},
		{"-x c -c - -o o.o", "o.o"},
		{"-x c -fsyntax-only -", ""},
		{"-x c prog.txt -o p3", "p3"},
		{"-fsyntax-only -x c prog.txt", ""},
	} {
		before, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		if got := compile(tt.args, src); got.status != 0 {
			t.Errorf("%s: %s", tt.args, got.stderr)
			continue
		}
		after, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		made := len(after) - len(before)
		if tt.makes == "" && made != 0 {
			t.Errorf("%s: made %d files", tt.args, made)
		} else if tt.makes != "" {
			if _, err := os.Stat(filepath.Join(dir, tt.makes)); err != nil {
				t.Errorf("%s: %v", tt.args, err)
			}
		}
	}
	cmd := progCmd(filepath.Join(dir, "p"))
	if err := cmd.Run(); cmd.ProcessState.ExitCode() != 7 {
		t.Errorf("the program from standard input: %v", err)
	}
	if got := compile("-x c -fsyntax-only -", "int main(void) { return 0 }\n"); got.status == 0 ||
		!strings.Contains(got.stderr, "<stdin>:1:") {
		t.Errorf("a syntax error: status %d: %s", got.status, got.stderr)
	}
	if got := compile("-", src); got.status == 0 || !strings.Contains(got.stderr, "-E or -x required") {
		t.Errorf("- without -x: status %d: %s", got.status, got.stderr)
	}
}

// --help succeeds and prints on standard output. curl's configure hides its
// internal symbols only if "$CC --help --verbose" names fvisibility=.
func TestHelp(t *testing.T) {
	for _, args := range [][]string{{"--help"}, {"--help", "--verbose"}} {
		o, err := parseArgs(args)
		if err != nil || !o.help {
			t.Errorf("%q: %v", args, err)
		}
	}
	var out strings.Builder
	usage(&out)
	if !strings.Contains(out.String(), "fvisibility=") {
		t.Errorf("usage does not name -fvisibility=:\n%s", out.String())
	}
}
