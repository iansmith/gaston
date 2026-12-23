package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// The members of the interop archives: names longer than the header's 15 bytes
// that agree in their first 15, one of exactly 15 and one of 16.
var arNames = []string{
	"a_long_member_name_one.o",
	"a_long_member_name_two.o",
	"exactly_15_ch.o",
	"sixteen_chars_.o",
}

// arObjects compiles one function per name of arNames, and a main that calls
// them all and returns their sum, 15.
func arObjects(t *testing.T, dir string) (main string, objs []string) {
	t.Helper()
	compile := func(obj, code string) string {
		t.Helper()
		src := filepath.Join(dir, strings.TrimSuffix(obj, ".o")+".c")
		if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(dir, obj)
		if err := compileObjPath(src, path, nil); err != nil {
			t.Fatal(err)
		}
		return path
	}
	for i, name := range arNames {
		f := "f" + string(rune('0'+i))
		objs = append(objs, compile(name, "int "+f+"(void) { return "+string(rune('1'+i*1))+" + "+string(rune('0'+i/2))+"; }\n"))
	}
	main = compile("main.o", `int f0(void), f1(void), f2(void), f3(void);
int main(void) { return f0() + f1() + f2() + f3() + 3; }
`)
	return main, objs
}

func arTool(t *testing.T, dir, tool string, args ...string) string {
	t.Helper()
	if _, err := exec.LookPath(tool); err != nil {
		t.Skipf("%s not found", tool)
	}
	cmd := exec.Command(tool, args...)
	cmd.Dir = dir
	var out, diag bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &diag
	if err := cmd.Run(); err != nil {
		t.Fatalf("%s %v: %v\n%s", tool, args, err, diag.String())
	}
	return out.String()
}

// TestArchiveReadByGNU: ar lists and extracts every member of an archive that
// gaston wrote under its full name, reads its symbol index, and GNU ld links
// from it.
func TestArchiveReadByGNU(t *testing.T) {
	dir := t.TempDir()
	main, objs := arObjects(t, dir)
	lib := filepath.Join(dir, "lib.a")
	if err := archiveCreate(lib, objs); err != nil {
		t.Fatal(err)
	}

	if got := strings.Fields(arTool(t, dir, "ar", "t", lib)); !slices.Equal(got, arNames) {
		t.Errorf("ar t = %q, want %q", got, arNames)
	}
	out := t.TempDir()
	arTool(t, out, "ar", "x", lib)
	for i, name := range arNames {
		want, err := os.ReadFile(objs[i])
		if err != nil {
			t.Fatal(err)
		}
		if got, err := os.ReadFile(filepath.Join(out, name)); err != nil || !bytes.Equal(got, want) {
			t.Errorf("ar x: %s differs from the member put in: %v", name, err)
		}
	}

	// nm -s prints the index as "symbol in member". ar s writes it anew.
	index := func() string {
		s := arTool(t, dir, "nm", "-s", lib)
		s, _, _ = strings.Cut(s[strings.Index(s, "Archive index:\n")+1:], "\n\n")
		return s
	}
	before := index()
	for i, name := range arNames {
		if line := "f" + string(rune('0'+i)) + " in " + name; !strings.Contains(before, line) {
			t.Errorf("index lacks %q:\n%s", line, before)
		}
	}
	arTool(t, dir, "ar", "s", lib)
	if after := index(); after != before {
		t.Errorf("ar s changed the index:\n%s\nbefore:\n%s", after, before)
	}
	if err := archiveCreate(lib, objs); err != nil {
		t.Fatal(err)
	}

	if !strings.Contains(arTool(t, dir, "ld", "-V"), "aarch64") {
		t.Skip("ld does not link AArch64")
	}
	arTool(t, dir, "ld", "-e", "main", "-o", "linked", main, lib)
	syms := arTool(t, dir, "nm", "linked")
	for _, f := range []string{" T f0\n", " T f1\n", " T f2\n", " T f3\n"} {
		if !strings.Contains(syms, f) {
			t.Errorf("GNU ld's program lacks%s", f)
		}
	}
}

// TestArchiveWrittenByGNU: gaston reads the long names of an archive ar wrote,
// and links a program from it.
func TestArchiveWrittenByGNU(t *testing.T) {
	requireProgRunner(t)
	dir := t.TempDir()
	main, objs := arObjects(t, dir)
	lib := filepath.Join(dir, "lib.a")
	arTool(t, dir, "ar", append([]string{"rcs", lib}, objs...)...)
	members, _, err := archiveRead(lib)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, m := range members {
		names = append(names, m.name)
	}
	if !slices.Equal(names, arNames) {
		t.Errorf("members = %q, want %q", names, arNames)
	}
	bin := filepath.Join(dir, "prog")
	if err := link(bin, []string{main, lib}); err != nil {
		t.Fatal(err)
	}
	cmd := progCmd(bin)
	_ = cmd.Run()
	if got := cmd.ProcessState.ExitCode(); got != 15 {
		t.Errorf("exit status = %d, want 15", got)
	}
}
