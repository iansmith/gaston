package muslsrc

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// tree writes a synthetic musl tree and returns its root.
func tree(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for _, a := range []string{"aarch64", "x86_64", "generic"} {
		files["arch/"+a+"/bits/x.h"] = ""
	}
	if _, ok := files["crt/crt1.c"]; !ok {
		files["crt/crt1.c"] = ""
	}
	for name, body := range files {
		p := filepath.Join(root, filepath.FromSlash(name))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func byPath(s *Selection) map[string]File {
	m := map[string]File{}
	for _, f := range s.Files {
		m[f.Path] = f
	}
	return m
}

func TestSelectClassifiesEveryKind(t *testing.T) {
	const asm = `double f(double x) { __asm__ ("fsqrt %d0, %d1" : "=w"(x) : "w"(x)); return x; }`
	root := tree(t, map[string]string{
		"crt/crti.c":                  "",
		"crt/aarch64/crti.s":          "",
		"src/string/memcpy.c":         "",
		"src/string/aarch64/memcpy.S": "",
		"src/string/x86_64/memcpy.s":  "",
		"src/setjmp/setjmp.c":         "",
		"src/setjmp/aarch64/setjmp.s": "",
		"src/math/sqrt.c":             "",
		"src/math/aarch64/sqrt.c":     asm,
		"src/math/cos.c":              "",
		"src/math/aarch64/cos.c":      "/* no __asm__ (here) */ int x;",
		"src/math/aarch64/only.c":     "int only;",
		"src/ldso/dlsym.c":            "",
		"src/ldso/aarch64/dlsym.s":    "",
		"src/complex/cabs.c":          "",
		"src/malloc/free.c":           "",
		"src/malloc/mallocng/free.c":  "",
		"src/malloc/oldmalloc/free.c": "",
		"src/internal/libc.h":         "",
		"src/include/sys/mman.h":      "",
		"src/time/__map_file.pre.c":   "",
		"src/linux/x86_64/thing.c":    "",
	})
	sel, err := Select(root)
	if err != nil {
		t.Fatal(err)
	}
	got := byPath(sel)

	want := map[string]struct {
		class Class
		by    string
	}{
		"crt/crt1.c":                  {Build, ""},
		"crt/crti.c":                  {ReplacedBy, "crt/aarch64/crti.s"},
		"crt/aarch64/crti.s":          {LinkerEmitted, ""},
		"src/string/memcpy.c":         {ReplacedBy, "src/string/aarch64/memcpy.S"},
		"src/string/aarch64/memcpy.S": {Build, ""},
		"src/string/x86_64/memcpy.s":  {OutOfScopeArch, ""},
		"src/setjmp/setjmp.c":         {ReplacedBy, "src/setjmp/aarch64/setjmp.s"},
		"src/setjmp/aarch64/setjmp.s": {LinkerEmitted, ""},
		"src/math/sqrt.c":             {ReplacedBy, "src/math/aarch64/sqrt.c"},
		"src/math/aarch64/sqrt.c":     {LinkerEmitted, ""},
		"src/math/cos.c":              {ReplacedBy, "src/math/aarch64/cos.c"},
		"src/math/aarch64/cos.c":      {Build, ""},
		"src/math/aarch64/only.c":     {Build, ""},
		"src/ldso/dlsym.c":            {Build, ""},
		"src/ldso/aarch64/dlsym.s":    {LinkerEmitted, ""},
		"src/complex/cabs.c":          {Build, ""},
		// Both are compiled by musl: src/* and src/malloc/mallocng.
		"src/malloc/free.c":           {Build, ""},
		"src/malloc/mallocng/free.c":  {Build, ""},
		"src/malloc/oldmalloc/free.c": {ReplacedBy, "src/malloc/mallocng/free.c"},
		"src/internal/libc.h":         {Header, ""},
		"src/include/sys/mman.h":      {Header, ""},
		"src/time/__map_file.pre.c":   {NotMusl, ""},
		"src/linux/x86_64/thing.c":    {OutOfScopeArch, ""},
	}
	for p, w := range want {
		f, ok := got[p]
		if !ok {
			t.Errorf("%s: not classified", p)
			continue
		}
		if f.Class != w.class || f.By != w.by {
			t.Errorf("%s: got %s by %q, want %s by %q", p, f.Class, f.By, w.class, w.by)
		}
		if f.Class != Build && f.Reason == "" {
			t.Errorf("%s: %s without a reason", p, f.Class)
		}
	}
	if len(got) != len(want) {
		t.Errorf("classified %d files, want %d", len(got), len(want))
	}
}

func TestSelectRejectsWhatItCannotExplain(t *testing.T) {
	cases := map[string]map[string]string{
		"unlisted assembly":     {"src/string/aarch64/strlen.s": "", "src/string/strlen.c": ""},
		"unlisted inline asm":   {"src/math/aarch64/f.c": `void f(void) { __asm__ volatile ("nop"); }`, "src/math/f.c": ""},
		"asm with no generic":   {"src/math/aarch64/f.c": `void f(void) { __asm__ volatile ("nop"); }`},
		"dlsym with no generic": {"src/ldso/aarch64/dlsym.s": ""},
		"unknown kind":          {"src/string/notes.txt": ""},
		"unreached source":      {"src/string/deeper/a.c": ""},
	}
	for name, files := range cases {
		if _, err := Select(tree(t, files)); err == nil {
			t.Errorf("%s: Select succeeded, want an error", name)
		}
	}
}

// TestSelectVendoredTree checks the selection against the real musl 1.2.5 tree.
func TestSelectVendoredTree(t *testing.T) {
	const muslDir = "../../musl"
	if _, err := os.Stat(muslDir + "/src"); err != nil {
		t.Skip("vendored musl/ tree not present")
	}
	sel, err := Select(muslDir)
	if err != nil {
		t.Fatal(err)
	}
	got := byPath(sel)

	// No entry of the exceptions list may be stale.
	for p, ex := range asmExceptions {
		if f, ok := got[p]; !ok {
			t.Errorf("asmExceptions lists %s, which is not in the tree", p)
		} else if f.Class != ex.class {
			t.Errorf("%s: class %s, want %s", p, f.Class, ex.class)
		}
	}
	for _, f := range sel.Files {
		switch {
		case f.Class == Build && !strings.HasSuffix(f.Path, ".c") && asmExceptions[f.Path].class != Build:
			t.Errorf("%s: non-C file selected for building", f.Path)
		case f.Class == Build && strings.HasPrefix(f.Path, "src/math/aarch64/"):
			t.Errorf("%s: inline-asm math override selected for building", f.Path)
		case f.By != "":
			if _, ok := got[f.By]; !ok {
				t.Errorf("%s: replaced by %s, which is not in the tree", f.Path, f.By)
			}
		}
	}
}

func TestDefinesAndIncludeOrder(t *testing.T) {
	if d := Defines("src/stdio/fopen.c"); !slices.Equal(d, []string{"_XOPEN_SOURCE=700"}) {
		t.Errorf("Defines(src) = %v", d)
	}
	if d := Defines("crt/crt1.c"); !slices.Contains(d, "CRT") {
		t.Errorf("Defines(crt) = %v, want CRT", d)
	}
	dirs := IncludeDirs("musl", "ov")
	want := []string{
		"ov/arch/aarch64", "musl/arch/aarch64", "musl/arch/generic", "ov/generated",
		"musl/src/include", "musl/src/internal", "musl/include",
	}
	if !slices.Equal(dirs, want) {
		t.Errorf("IncludeDirs = %v, want %v", dirs, want)
	}
}

// The musl build sees the library's headers as a user sees them, in the same
// order, with the internal ones added ahead of include/. Only a user sees the
// compiler's headers, after all of the library's.
func TestIncludeDirsExtendUserIncludeDirs(t *testing.T) {
	user := UserIncludeDirs("m", "o")
	build := IncludeDirs("m", "o")
	var shared []string
	for _, d := range build {
		if d != filepath.Join("m", "src", "include") && d != filepath.Join("m", "src", "internal") {
			shared = append(shared, d)
		}
	}
	last := len(user) - 1
	if !slices.Equal(shared, user[:last]) || len(build) != len(user)+1 {
		t.Errorf("user %v\nbuild %v", user, build)
	}
	if user[last] != filepath.Join("o", "compiler") || user[last] != CompilerIncludeDir("o") || user[last-1] != filepath.Join("m", "include") {
		t.Errorf("user %v: want the compiler's headers after include/", user)
	}
	if flags := UserFlags("m", "o"); flags[len(flags)-1] != user[last] || flags[len(flags)-2] != "-I" {
		t.Errorf("UserFlags %v", flags)
	}
}
