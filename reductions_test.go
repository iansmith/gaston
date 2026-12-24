package main

// The programs of third-party/programs/reductions, each held to what its first
// line says:
//
//	// gaston: same-as-gcc; gcc: "what gcc's build prints"
//	// gaston: prints "what gaston's build prints"; gcc: "..."
//	// gaston: compile-error "text in gaston's message"; gcc: "..."
//	// gaston: link-error "text in gaston's message"; gcc: "..."
//
// gcc's side is `gcc: "output"` or `gcc: status N`, and may be followed by
// "; flags: ..." (given to both compilers) and "; gcc-headers: musl" (gcc reads
// the headers gaston does, where the host's cannot take the flags).
//
// gaston compiles as for a program built against musl (muslsrc.UserFlags). A
// reduction that changes, a fixed one included, fails until its line says so.

import (
	"bytes"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"gaston/internal/muslsrc"
)

const reductionsDir = "third-party/programs/reductions"

type reduction struct {
	verdict, text string // gaston's: text is the output or part of the message
	gcc           string // gcc's output
	status        int    // gcc's exit status
	flags         []string
	muslHeaders   bool
}

const quoted = `"(?:[^"\\]|\\.)*"`

var reductionLine = regexp.MustCompile(`^// gaston: (same-as-gcc|(?:prints|compile-error|link-error) ` + quoted + `)` +
	`; gcc: (` + quoted + `|status \d+)(?:; flags: ([^;]+))?(; gcc-headers: musl)?$`)

func parseReduction(line string) (r reduction, ok bool) {
	m := reductionLine.FindStringSubmatch(line)
	if m == nil {
		return r, false
	}
	var err error
	r.verdict, r.text, _ = strings.Cut(m[1], " ")
	if r.text != "" {
		if r.text, err = strconv.Unquote(r.text); err != nil {
			return r, false
		}
	}
	if n, status := strings.CutPrefix(m[2], "status "); status {
		r.status, err = strconv.Atoi(n)
	} else {
		r.gcc, err = strconv.Unquote(m[2])
	}
	r.flags, r.muslHeaders = strings.Fields(m[3]), m[4] != ""
	return r, err == nil
}

// printed runs a program and returns its output, without the last newline, and
// its exit status.
func printed(t *testing.T, bin string) (string, int) {
	t.Helper()
	var out bytes.Buffer
	cmd := exec.Command(bin)
	cmd.Stdout = &out
	var exit *exec.ExitError
	if err := cmd.Run(); err != nil && !errors.As(err, &exit) {
		t.Fatal(err)
	}
	return strings.TrimSuffix(out.String(), "\n"), cmd.ProcessState.ExitCode()
}

func TestReductions(t *testing.T) {
	files, err := filepath.Glob(filepath.Join(reductionsDir, "*.[cs]"))
	if err != nil || len(files) == 0 {
		t.Fatalf("no reductions in %s: %v", reductionsDir, err)
	}
	for _, file := range files {
		t.Run(filepath.Base(file), func(t *testing.T) {
			src, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			line, _, _ := strings.Cut(string(src), "\n")
			r, ok := parseReduction(line)
			if !ok {
				t.Fatalf("the first line does not say what to expect (see reductions_test.go): %q", line)
			}
			assembly := strings.HasSuffix(file, ".s")
			_, noGcc := exec.LookPath("gcc")
			dir := t.TempDir()

			t.Run("gcc", func(t *testing.T) {
				requireInterop(t)
				args := append([]string{"-o", filepath.Join(dir, "ref")}, r.flags...)
				if assembly {
					args = append(args, "-static")
				}
				if r.muslHeaders {
					requireMusl(t)
					args = append(args, "-nostdinc")
					for _, inc := range muslsrc.UserIncludeDirs("musl", "third-party/musl/overlay") {
						args = append(args, "-I", inc)
					}
				}
				if out, err := exec.Command("gcc", append(args, file)...).CombinedOutput(); err != nil {
					t.Fatalf("gcc: %v\n%s", err, out)
				}
				if out, status := printed(t, filepath.Join(dir, "ref")); out != r.gcc || status != r.status {
					t.Errorf("gcc's build printed %q with status %d, the first line says %q and %d", out, status, r.gcc, r.status)
				}
			})

			t.Run("gaston", func(t *testing.T) {
				if !runsNatively() {
					t.Skip("running the programs needs a linux/arm64 host")
				}
				lib, gaston := requireMusl(t), driverBin(t)
				obj, bin := filepath.Join(dir, "prog.o"), filepath.Join(dir, "prog")
				cc, args := gaston, append(muslsrc.UserFlags("musl", "third-party/musl/overlay"), r.flags...)
				if assembly {
					// An object of another assembler, for gaston's linker.
					if noGcc != nil {
						t.Skip("no gcc to assemble with")
					}
					cc, args = "gcc", nil
				}
				out, err := exec.Command(cc, append(args, "-c", "-o", obj, file)...).CombinedOutput()
				stage := "compile-error"
				if err == nil {
					stage = "link-error"
					if err = linkWithOptions(bin, nil, []string{lib.crt1, obj, lib.archive}, linkOptions{musl: true}); err != nil {
						out = []byte(err.Error())
					}
				}
				if err != nil {
					if stage != r.verdict || !strings.Contains(string(out), r.text) {
						t.Errorf("gaston: %s, the first line says %s %q:\n%s", stage, r.verdict, r.text, out)
					}
					return
				}
				got, status := printed(t, bin)
				want := r.gcc
				switch r.verdict {
				case "same-as-gcc":
				case "prints":
					want = r.text
					if got == r.gcc && status == r.status {
						t.Errorf("gaston prints what gcc does now: say same-as-gcc in the first line")
					}
				default:
					t.Errorf("gaston compiles and links this now (it prints %q with status %d), the first line says %s", got, status, r.verdict)
					return
				}
				if got != want || status != r.status {
					t.Errorf("gaston's build printed %q with status %d, want %q and %d", got, status, want, r.status)
				}
			})
		})
	}
}

func TestReductionLine(t *testing.T) {
	r, ok := parseReduction(`// gaston: compile-error "a \"b\"; c"; gcc: "1\n2"; flags: -w -std=gnu17`)
	if !ok || r.verdict != "compile-error" || r.text != `a "b"; c` || r.gcc != "1\n2" || len(r.flags) != 2 || r.muslHeaders {
		t.Errorf("%v %+v", ok, r)
	}
	r, ok = parseReduction(`// gaston: same-as-gcc; gcc: status 42; gcc-headers: musl`)
	if !ok || r.verdict != "same-as-gcc" || r.status != 42 || !r.muslHeaders {
		t.Errorf("%v %+v", ok, r)
	}
	for _, line := range []string{`/* gcc prints 3 */`, `// gaston: fixed; gcc: "3"`, `// gaston: prints; gcc: "3"`} {
		if _, ok := parseReduction(line); ok {
			t.Errorf("accepted %s", line)
		}
	}
}
