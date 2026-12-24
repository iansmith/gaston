package main

import "testing"

// TestOldStyleDefinition: C2X has no old-style function definitions, and
// -Wold-style-definition finds them in the older modes. gaston said nothing.
func TestOldStyleDefinition(t *testing.T) {
	dir := tree(t, map[string]string{
		"os.c": "#include <kr.h>\nint a() { return 1; }\nint b(x) int x; { return x; }\nint c(int);\nint c(x) int x; { return x; }\n" +
			"int e(void) { return 0; }\nint g();\nint main() { return 0; }\n",
		"sys/kr.h": "extern int s(int);\nint s(x) int x; { return x; }\n",
	})
	const w = ": " + oldStyleDefinition
	lists := []string{"3" + w, "5" + w}
	checkSaid(t, dir, []saidRow{
		{"os.c", "", nil, false},
		{"os.c", "-Wall -Wextra -pedantic-errors", nil, false},
		{"os.c", "-Wold-style-definition", []string{"2" + w, "3" + w, "5" + w, "8" + w}, false},
		{"os.c", "-Wold-style-definition -std=c89 -pedantic-errors", []string{"2" + w, "3" + w, "5" + w, "8" + w}, false},
		{"os.c", "-std=c2x", lists, false},
		{"os.c", "-std=c2x -Wno-old-style-definition", nil, false},
		{"os.c", "-std=gnu2x -pedantic-errors", lists, true},
		{"os.c", "-std=gnu2x -pedantic-errors -Wno-error=old-style-definition", lists, false},
	})
}
