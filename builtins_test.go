package main

import (
	"debug/elf"
	"os"
	"strings"
	"testing"
)

// An unknown __builtin_ name must not become a call to an undefined symbol.
func TestUnknownBuiltinIsACompileError(t *testing.T) {
	for _, call := range []string{"__builtin_nonesuch(1)", "__builtin_apply_args()"} {
		src := t.TempDir() + "/u.c"
		if err := os.WriteFile(src, []byte("int main(void) { "+call+"; return 0; }\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		name, _, _ := strings.Cut(call, "(")
		err := compileObjPath(src, src+".o", nil)
		if err == nil || !strings.Contains(err.Error(), "unsupported builtin '"+name+"'") {
			t.Errorf("%s: got %v, want an error naming %s", call, err, name)
		}
	}
}

// An object that is declared and never used leaves no symbol, as under gcc.
func TestUnusedExternHasNoSymbol(t *testing.T) {
	dir := t.TempDir()
	src, obj := dir+"/x.c", dir+"/x.o"
	code := "extern int unused, used[]; int main(void) { return used[0]; }\n"
	if err := os.WriteFile(src, []byte(code), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := compileObjPath(src, obj, nil); err != nil {
		t.Fatalf("compile: %v", err)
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
	have := map[string]bool{}
	for _, s := range syms {
		have[s.Name] = true
	}
	if have["unused"] || !have["used"] {
		t.Errorf("symbols: unused=%v used=%v, want false and true", have["unused"], have["used"])
	}
}
