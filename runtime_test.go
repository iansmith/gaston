package main

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// TestRuntime checks what the default link mode's runtime and libgastonc.a do
// around main: process exit, the stdio flush, and the file functions.
func TestRuntime(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)

	tests := []struct {
		name   string // testdata/<name>.c
		args   []string
		stdin  string
		want   string // expected stdout
		exit   int
		signal syscall.Signal // nonzero: the program must die of it
	}{
		{name: "rt_exit_status", exit: 7},
		{name: "rt_main_return", exit: 5},
		{name: "rt_main_falloff"},
		{name: "rt_atexit", want: "main\nsecond\nfirst\n"},
		{name: "rt_exit_flush", want: "no newline"},
		{name: "rt_stdio_order", want: "aBcDeFg\nh\ni"},
		{name: "rt_abort", signal: syscall.SIGABRT},
		{name: "rt_files", stdin: "in\n", want: "ok0 -1 2\nin\n"},
		{name: "rt_fenv", want: "1 2 4 8 16 31\n0 4194304 8388608 12582912\nexact: 0\ninexact: 16\ndivbyzero: 2\ninvalid: 1\noverflow: 20\nunderflow: 24\n0 3fd5555555555555 bfd5555555555555 3eaaaaab\n4194304 3fd5555555555556 bfd5555555555555 3eaaaaab\n8388608 3fd5555555555555 bfd5555555555556 3eaaaaaa\n12582912 3fd5555555555555 bfd5555555555555 3eaaaaaa\n1 12582912\n4\nrestored: 1\n0 0\n4194304 16\nheld: 0\n4194304 18\n"},
		{name: "rt_fclose_stdout", want: "before\npartial", exit: 42},
		{name: "rt_exit_flush_files", want: "b\nd\nc\na\natexit\nstdout\n"},
		{name: "rt_sscanf", want: "3 1.50 7 -2.25 3.5\n4 -3 7 -4 7 -5 7 X 7\n3 -6 -7 4000000000\n1 1 7\n"},
		{name: "rt_calloc", want: "0 1 1 1\n"},
		{name: "rt_output_min", want: "-9223372036854775808\n0\n-9223372036854775808"},
		{name: "rt_signgam", want: "1.2655 -1\n1.2010 1\n"},
		{name: "builtin_library", want: "hello there 11\n0 1\nthere\n3 2.0\n"},
		{name: "builtin_abort", signal: syscall.SIGABRT},
		{name: "builtin_trap", signal: syscall.SIGTRAP},
		{name: "builtin_constant_p", want: "1 1 0 0 0\n"},
		{name: "builtin_choose_expr", want: "10 2.5 8 0\n"},
		{name: "builtin_prefetch", want: "2\n"},
		{name: "builtin_return_address", want: "1 1 1\n"},
		{name: "builtin_parity", want: "1 0 0 1\n"},
		{name: "builtin_clrsb", want: "31 31 30 30 0\n62 63\n"},
		{name: "builtin_classify_type", want: "1 1 1\n8 8 0\n5 5 5\n12 13\n"},
		{name: "builtin_frame_walk", want: "1 1\n"},
		{name: "rt_argv", args: []string{"one", "two words"}, want: "one\ntwo words\n", exit: 3},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			dir := t.TempDir()
			obj, bin := dir+"/main.o", dir+"/prog"
			if err := compileObjPath(fmt.Sprintf("testdata/%s.c", tt.name), obj, nil); err != nil {
				t.Fatalf("compile: %v", err)
			}
			if err := link(bin, []string{obj, libPath}); err != nil {
				t.Fatalf("link: %v", err)
			}
			cmd := progCmd(bin)
			cmd.Args = append(cmd.Args, tt.args...)
			cmd.Dir = dir
			cmd.Stdin = strings.NewReader(tt.stdin)
			out, err := cmd.Output()

			var ee *exec.ExitError
			if err != nil && !errors.As(err, &ee) {
				t.Fatalf("run: %v", err)
			}
			if string(out) != tt.want {
				t.Errorf("stdout = %q, want %q", out, tt.want)
			}
			if tt.signal != 0 {
				// Under docker a signal shows as exit status 128+n.
				var status syscall.WaitStatus
				if ee != nil {
					status = ee.Sys().(syscall.WaitStatus)
				}
				if !(status.Signaled() && status.Signal() == tt.signal) &&
					!(!runsNatively() && status.ExitStatus() == 128+int(tt.signal)) {
					t.Errorf("run: %v, want %v", err, tt.signal)
				}
				return
			}
			if got := cmd.ProcessState.ExitCode(); got != tt.exit {
				t.Errorf("exit status = %d, want %d (%v)", got, tt.exit, err)
			}
		})
	}
}

// A link with no archive, as "gaston -o prog prog.c" makes, still starts and
// ends the program.
func TestRuntimeWithoutArchive(t *testing.T) {
	requireProgRunner(t)
	dir := t.TempDir()
	obj, bin := dir+"/main.o", dir+"/prog"
	if err := compileObjPath("testdata/rt_argc.c", obj, nil); err != nil {
		t.Fatalf("compile: %v", err)
	}
	if err := link(bin, []string{obj}); err != nil {
		t.Fatalf("link: %v", err)
	}
	cmd := progCmd(bin)
	cmd.Args = append(cmd.Args, "a", "b")
	var ee *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &ee) {
		t.Fatalf("run: %v", err)
	}
	if got := cmd.ProcessState.ExitCode(); got != 3 {
		t.Errorf("exit status = %d, want argc = 3", got)
	}
}

// TestRuntimeAgainstGCC: each program links against the library and gives the
// results that gcc wrote to its .want file from the same source. rt_fma covers
// fma and its callers; the others the runtime at the edges of its arguments.
func TestRuntimeAgainstGCC(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	for _, name := range []string{"rt_fma", "rt_round", "rt_printf", "rt_strtod", "rt_posix", "rt_sscanf_edges"} {
		t.Run(name, func(t *testing.T) { testAgainstGCC(t, libPath, name) })
	}
}

func testAgainstGCC(t *testing.T, libPath, name string) {
	src, dir := "testdata/"+name+".c", t.TempDir()
	want, err := os.ReadFile("testdata/" + name + ".want")
	if err != nil {
		t.Fatal(err)
	}
	if gcc, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		ref := filepath.Join(dir, "ref")
		if out, err := exec.Command(gcc, "-O0", "-fno-builtin", "-w", "-o", ref, src, "-lm").CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		cmd := exec.Command(ref)
		cmd.Dir = dir
		if out, err := cmd.Output(); err != nil || string(out) != string(want) {
			t.Errorf("%s.want is not what the host prints (%v):\n%s", name, err, out)
		}
	}
	obj, bin := filepath.Join(dir, "main.o"), filepath.Join(dir, "prog")
	if err := compileObjPath(src, obj, []string{"third-party/picolibc/output/include"}); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, libPath}); err != nil {
		t.Fatal(err)
	}
	cmd := progCmd(bin)
	cmd.Dir = dir
	if out, err := cmd.Output(); err != nil || string(out) != string(want) {
		t.Errorf("%v, got:\n%swant:\n%s", err, out, want)
	}
}

// TestBuiltinHeaders: a program compiled against the built-in headers prints
// what gcc's does.
func TestBuiltinHeaders(t *testing.T) {
	requireProgRunner(t)
	libPath := buildLibgastonc(t)
	want, err := os.ReadFile("testdata/rt_headers.want")
	if err != nil {
		t.Fatal(err)
	}
	src, err := filepath.Abs("testdata/rt_headers.c")
	if err != nil {
		t.Fatal(err)
	}
	libPath, err = filepath.Abs(libPath)
	if err != nil {
		t.Fatal(err)
	}
	// From the repository root the headers in libc/ would stand in front.
	dir := t.TempDir()
	t.Chdir(dir)
	if gcc, err := exec.LookPath("gcc"); err == nil && runsNatively() {
		if out, err := exec.Command(gcc, "-O0", "-w", "-o", "ref", src, "-lm").CombinedOutput(); err != nil {
			t.Fatalf("gcc: %v\n%s", err, out)
		}
		if out, err := exec.Command("./ref").Output(); err != nil || string(out) != string(want) {
			t.Errorf("rt_headers.want is not what the host prints (%v):\n%s", err, out)
		}
	}
	obj, bin := filepath.Join(dir, "main.o"), filepath.Join(dir, "prog")
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatal(err)
	}
	if err := link(bin, []string{obj, libPath}); err != nil {
		t.Fatal(err)
	}
	if out, err := progCmd(bin).Output(); err != nil || string(out) != string(want) {
		t.Errorf("%v, got:\n%swant:\n%s", err, out, want)
	}
}
