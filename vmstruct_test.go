package main

import (
	"strings"
	"testing"
)

// TestTypeofEvaluated: gcc evaluates the operand of typeof if its type has a
// variable length array. gaston does not, and refuses an operand where that
// makes a difference: a side effect, or a cast that sets the size of its type.
func TestTypeofEvaluated(t *testing.T) {
	for _, tt := range []struct{ stmt, want string }{
		{"typeof(p++) q;", evaluatedTypeof},
		{"typeof(*p++) q;", evaluatedTypeof},
		{"typeof((p = 0)) q;", evaluatedTypeof},
		{"typeof((int (*)[n])v) q;", evaluatedTypeof},
		{"typeof(({ p; })) q;", evaluatedTypeof},
		{"struct { typeof(p++) m; } s;", evaluatedTypeof},
		{"void g(typeof(p++));", evaluatedTypeof},
		{"typeof(p) q; typeof(*p) r; typeof(&p[1]) s;", ""},
		{"typeof(n++) q; typeof(f(p)) r; typeof((*p)[n++]) s;", ""},
		{"__auto_type q = p++;", ""},
	} {
		src := "int f(void *);\nvoid g(int n, void *v) { int (*p)[n]; " + tt.stmt + " }\n"
		if err, _ := compileWarnings(t, src); tt.want == "" && err != "" || !strings.Contains(err, tt.want) {
			t.Errorf("%s\n\tgot error %q, want %q", tt.stmt, err, tt.want)
		}
	}
}
