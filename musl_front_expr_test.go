package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// muslFrontExprFiles are the musl sources owned by the expression/statement/
// initializer front-end lane (design/musl-support-plan.md M2).
var muslFrontExprFiles = strings.Fields(`
network/sendmsg.c stdio/fputc.c stdio/fputwc.c stdio/putc.c stdio/putc_unlocked.c
stdio/putchar.c stdio/putchar_unlocked.c stdio/puts.c crypt/crypt_sha256.c
crypt/crypt_sha512.c multibyte/mbrtowc.c multibyte/mbtowc.c signal/siglongjmp.c
signal/sigsetjmp_tail.c time/timer_create.c locale/c_locale.c misc/setrlimit.c
thread/mtx_init.c thread/pthread_mutex_unlock.c thread/pthread_setattr_default_np.c
math/fmal.c math/hypotl.c thread/pthread_getname_np.c thread/pthread_setname_np.c
unistd/ttyname_r.c regex/regcomp.c regex/regerror.c regex/regexec.c regex/tre-mem.c
regex/glob.c math/__rem_pio2l.c math/__tanl.c math/exp2l.c math/cbrtl.c math/scalbnl.c
locale/dcngettext.c network/res_msend.c thread/pthread_mutex_timedlock.c
signal/sigaction.c thread/pthread_create.c stdio/vfprintf.c stdio/vfwprintf.c
misc/getopt.c crypt/crypt_blowfish.c exit/abort.c thread/pthread_barrier_init.c
locale/iconv.c multibyte/mbsrtowcs.c multibyte/wcstombs.c`)

// TestMuslFrontExprSweep compiles the lane's musl files through object
// generation and prints the first error per file. Opt-in: MUSL_FRONT_EXPR=1.
// MUSL_FILES overrides the list with space-separated paths under musl/src.
func TestMuslFrontExprSweep(t *testing.T) {
	if os.Getenv("MUSL_FRONT_EXPR") == "" {
		t.Skip("set MUSL_FRONT_EXPR=1 to run")
	}
	files := muslFrontExprFiles
	if f := os.Getenv("MUSL_FILES"); f != "" {
		files = strings.Fields(f)
	}
	includes := []string{
		"musl/arch/aarch64", "musl/arch/generic", "musl/src/include", "musl/src/internal",
		"third-party/musl/overlay/generated", "musl/include",
	}
	pass := 0
	for _, f := range files {
		class := compileOneForBucket(filepath.Join("musl/src", f), includes, []string{"_XOPEN_SOURCE=700"})
		if class == "" {
			pass++
			fmt.Printf("ok    %s\n", f)
		} else {
			fmt.Printf("FAIL  %s: %s\n", f, class)
		}
	}
	fmt.Printf("%d/%d compile\n", pass, len(files))
}

// muslFrontExprRunTests are compiled, linked against the libc archive and run.
// The expected output of each, in testdata/<name>.want, was produced by gcc
// from the same source.
var muslFrontExprRunTests = []string{
	"expr_precedence",
	"expr_addrof_2d",
	"block_scope",
	"init_local",
	"init_address",
	"stmt_labels",
	"tag_typedef_scope",
	"builtin_va_arg",
	"struct_values",
	"init_designators",
	"int_const",
	"vla_sizes",
}

func TestMuslFrontExprRun(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	for _, name := range muslFrontExprRunTests {
		t.Run(name, func(t *testing.T) {
			want, err := os.ReadFile("testdata/" + name + ".want")
			if err != nil {
				t.Fatal(err)
			}
			dir := t.TempDir()
			obj, bin := filepath.Join(dir, "t.o"), filepath.Join(dir, "t")
			if err := compileObjPath("testdata/"+name+".c", obj, nil); err != nil {
				t.Fatalf("compile: %v", err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}
			out, err := progCmd(bin).Output()
			if err != nil {
				if ee, ok := err.(*exec.ExitError); ok {
					t.Fatalf("run failed (exit %d), stdout:\n%s", ee.ExitCode(), out)
				}
				t.Fatalf("run: %v", err)
			}
			if string(out) != string(want) {
				t.Errorf("output mismatch:\n--- got\n%s--- want (gcc)\n%s", out, want)
			}
		})
	}
}

// TestMuslFrontExprErrors checks that invalid programs gcc also rejects are
// diagnosed, with every listed message.
func TestMuslFrontExprErrors(t *testing.T) {
	tests := []struct {
		name string
		want []string
	}{
		{"block_scope_err", []string{"redeclaration of 'a'", "undefined variable 'inner'"}},
		{"stmt_err", []string{"duplicate case value 1", "not an integer constant", "multiple default labels"}},
		{"int_const_err", []string{"known only at run time", "undefined variable 'UNDECLARED'", "'negative' is negative",
			"floating-point expression", "'fixed' is not constant", "'started' cannot be initialized", "compound literal has variable size"}},
		{"init_err", []string{"'not_const': initializer must be a constant", "initializer-string for array of 'char' is too long",
			"excess elements in array initializer", "no field 'b'",
			"'s': initializer must be a constant", "array index 2 out of bounds"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Syntax errors go to stderr as they are found.
			log, cerr := os.Create(filepath.Join(t.TempDir(), "stderr"))
			if cerr != nil {
				t.Fatal(cerr)
			}
			defer log.Close()
			saved := os.Stderr
			os.Stderr = log
			err := compileObjPath("testdata/"+tt.name+".c", filepath.Join(t.TempDir(), "t.o"), nil)
			os.Stderr = saved
			if err == nil {
				t.Fatal("compiled without an error")
			}
			diags, rerr := os.ReadFile(log.Name())
			if rerr != nil {
				t.Fatal(rerr)
			}
			all := string(diags) + err.Error()
			for _, w := range tt.want {
				if !strings.Contains(all, w) {
					t.Errorf("%q does not mention %q", all, w)
				}
			}
		})
	}
}
