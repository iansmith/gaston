package main

import (
	"path/filepath"
	"strings"
	"testing"
)

// TestEnvironment runs programs of the default runtime in environments of the
// test's choosing, the empty one among them.
func TestEnvironment(t *testing.T) {
	requireProgRunner(t)
	bin := driverBin(t)
	archive, err := filepath.Abs(trackedArchive)
	if err != nil {
		t.Fatal(err)
	}
	const count = "int n = 0; while (environ && environ[n]) n++;\n"
	for _, c := range []struct {
		name, source string
		archive      bool
		// What it prints with no environment and with two entries.
		empty, two string
	}{
		{"main of nothing", `#include <stdio.h>
#include <stdlib.h>
extern char **environ;
int main(void) { ` + count + `printf("%d %s\n", n, getenv("B") ? getenv("B") : "-"); return 0; }
`, true, "0 -\n", "2 two words\n"},
		{"main of two", `#include <stdio.h>
extern char **environ;
int main(int argc, char **argv) { ` + count + `printf("%d %d %d\n", argc, n, environ == argv + argc + 1); return 0; }
`, true, "1 0 1\n", "1 2 1\n"},
		{"main of three", `#include <stdio.h>
int main(int argc, char **argv, char **envp) { printf("%s %d\n", envp[0] ? envp[0] : "-", envp == argv + argc + 1); return 0; }
`, true, "- 1\n", "A=1 1\n"},
		// Nothing of the archive is linked: nothing defines environ.
		{"no library", `int main(int argc, char **argv, char **envp) { return !(envp == argv + argc + 1); }
`, false, "", ""},
		// The program's own variable gets the environment if it gave it no
		// value of its own.
		{"own, no value", `#include <stdio.h>
#include <stdlib.h>
char **environ;
int main(void) { printf("%d %d\n", environ != 0, getenv("A") != 0); return 0; }
`, true, "1 0\n", "1 1\n"},
		{"own, with a value", `#include <stdio.h>
#include <stdlib.h>
static char *mine[] = {"MINE=1", 0};
char **environ = mine;
int main(void) { printf("%d %d\n", environ == mine, getenv("MINE") != 0); return 0; }
`, true, "1 1\n", "1 1\n"},
		{"own, of another type", `#include <stdio.h>
int environ;
int after = 7;
int main(void) { printf("%d %d\n", environ, after); return 0; }
`, true, "0 7\n", "0 7\n"},
	} {
		dir := tree(t, map[string]string{"a.c": c.source})
		args := []string{"-o", "a", "a.c"}
		if c.archive {
			args = append(args, archive)
		}
		if got := runIn(t, dir, bin, args...); got.status != 0 {
			t.Errorf("%s: %s", c.name, got.stderr)
			continue
		}
		for _, run := range []struct {
			env  []string
			want string
		}{{[]string{}, c.empty}, {[]string{"A=1", "B=two words"}, c.two}} {
			cmd := progCmd(filepath.Join(dir, "a"))
			cmd.Env = run.env
			out, err := cmd.Output()
			if err != nil || strings.ReplaceAll(string(out), "\r", "") != run.want {
				t.Errorf("%s with %q: %v, %q, want %q", c.name, run.env, err, out, run.want)
			}
		}
	}
}
