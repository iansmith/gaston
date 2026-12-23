package main

import (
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
