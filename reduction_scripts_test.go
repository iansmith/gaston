package main

// The scripts of third-party/programs/reductions: the reductions that are about
// a command line and not about a program. Each is run in an empty directory
// with CC set, once to gcc and once to gaston, and held to its first line:
//
//	# gaston: same-as-gcc; gcc: "what the script prints with gcc"
//	# gaston: fails "text in what gaston says"; gcc: "..."
//
// as TestReductions holds the C files to theirs. One that gaston has come to
// run as gcc does fails until its line says so.

import (
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

var reductionScriptLine = regexp.MustCompile(`^# gaston: (same-as-gcc|fails "(?:[^"\\]|\\.)*"); gcc: ("(?:[^"\\]|\\.)*")$`)

// parseReductionScript reads the first line of a script: what gaston's message
// has in it ("" when gaston does as gcc) and what the script prints with gcc.
func parseReductionScript(line string) (fails, gcc string, ok bool) {
	m := reductionScriptLine.FindStringSubmatch(line)
	if m == nil {
		return "", "", false
	}
	var err error
	if text, failing := strings.CutPrefix(m[1], "fails "); failing {
		if fails, err = strconv.Unquote(text); err != nil || fails == "" {
			return "", "", false
		}
	}
	gcc, err = strconv.Unquote(m[2])
	return fails, gcc, err == nil
}

// runtimeRoot is a directory laid out as the repository is, with the headers
// and the archive of the default runtime: what --sysroot names without -musl.
func runtimeRoot(t *testing.T) string {
	t.Helper()
	lib := buildLibgastonc(t)
	root := t.TempDir()
	headers, err := filepath.Glob("libc/*.h")
	if err != nil || len(headers) == 0 {
		t.Fatalf("no headers in libc/: %v", err)
	}
	for _, from := range append(headers, lib) {
		data, err := os.ReadFile(from)
		if err != nil {
			t.Fatal(err)
		}
		to := filepath.Join(root, from)
		if from == lib {
			to = filepath.Join(root, runtimeArchive)
		}
		if err := os.MkdirAll(filepath.Dir(to), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(to, data, 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func TestReductionScripts(t *testing.T) {
	scripts, err := filepath.Glob(filepath.Join(reductionsDir, "*.sh"))
	if err != nil || len(scripts) == 0 {
		t.Fatalf("no scripts in %s: %v", reductionsDir, err)
	}
	for _, script := range scripts {
		t.Run(filepath.Base(script), func(t *testing.T) {
			requireProgRunner(t)
			src, err := os.ReadFile(script)
			if err != nil {
				t.Fatal(err)
			}
			path, err := filepath.Abs(script)
			if err != nil {
				t.Fatal(err)
			}
			line, _, _ := strings.Cut(string(src), "\n")
			fails, want, ok := parseReductionScript(line)
			if !ok {
				t.Fatalf("the first line does not say what to expect (see reduction_scripts_test.go): %q", line)
			}
			run := func(cc string) ran {
				t.Setenv("CC", cc)
				got := runIn(t, t.TempDir(), "sh", path)
				got.stdout = strings.TrimSuffix(got.stdout, "\n")
				return got
			}
			t.Run("gcc", func(t *testing.T) {
				requireInterop(t)
				if got := run("gcc"); got.status != 0 || got.stdout != want {
					t.Errorf("with gcc: printed %q with status %d, the first line says %q:\n%s", got.stdout, got.status, want, got.stderr)
				}
			})
			t.Run("gaston", func(t *testing.T) {
				got := run(driverBin(t) + " --sysroot=" + runtimeRoot(t))
				as := got.status == 0 && got.stdout == want
				switch {
				case fails == "" && !as:
					t.Errorf("with gaston: printed %q with status %d, want %q:\n%s", got.stdout, got.status, want, got.stderr)
				case fails != "" && as:
					t.Errorf("gaston does what gcc does now: say same-as-gcc in the first line")
				case fails != "" && !strings.Contains(got.stdout+got.stderr, fails):
					t.Errorf("gaston does not say %q:\n%s%s", fails, got.stdout, got.stderr)
				}
			})
		})
	}
}

func TestReductionScriptLine(t *testing.T) {
	if fails, gcc, ok := parseReductionScript(`# gaston: fails "-r: not \"x\""; gcc: "a b"`); !ok || fails != `-r: not "x"` || gcc != "a b" {
		t.Errorf("%v %q %q", ok, fails, gcc)
	}
	if fails, gcc, ok := parseReductionScript(`# gaston: same-as-gcc; gcc: "ok"`); !ok || fails != "" || gcc != "ok" {
		t.Errorf("%v %q %q", ok, fails, gcc)
	}
	for _, line := range []string{`# gcc prints "ok"`, `# gaston: fails ""; gcc: "ok"`, `# gaston: fixed; gcc: "ok"`, `// gaston: same-as-gcc; gcc: "ok"`} {
		if _, _, ok := parseReductionScript(line); ok {
			t.Errorf("accepted %s", line)
		}
	}
}
