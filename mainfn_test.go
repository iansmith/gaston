package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

const mainNoreturn = "'main' declared '_Noreturn'"

// mainCases are units of one line with what gcc 13 says of their main with
// -Wmain, in its order.
var mainCases = []struct {
	src  string
	want []string
}{
	{"static int main(void) { return 0; }", []string{"'main' is normally a non-static function"}},
	{"void main(void) { }", []string{"return type of 'main' is not 'int'"}},
	{"unsigned main(void) { return 0; }", []string{"return type of 'main' is not 'int'"}},
	{"long main(void) { return 0; }", []string{"return type of 'main' is not 'int'"}},
	{"int *main(void) { return 0; }", []string{"return type of 'main' is not 'int'"}},
	{"__extension__ void main(void) { }", []string{"return type of 'main' is not 'int'"}},
	{"_Atomic int main(void) { return 0; }", []string{"'_Atomic'-qualified return type of 'main'"}},
	{"int main(int argc) { return 0; }", []string{"'main' takes only zero or two arguments"}},
	{"int main(char c) { return 0; }", []string{"first argument of 'main' should be 'int'", "'main' takes only zero or two arguments"}},
	{"int main(long argc, char **argv) { return 0; }", []string{"first argument of 'main' should be 'int'"}},
	{"int main(unsigned argc, const char *const *argv) { return 0; }", []string{"first argument of 'main' should be 'int'"}},
	{"int main(int argc, char *argv) { return 0; }", []string{"second argument of 'main' should be 'char **'"}},
	{"int main(int argc, signed char **argv) { return 0; }", []string{"second argument of 'main' should be 'char **'"}},
	{"int main(int argc, void **argv) { return 0; }", []string{"second argument of 'main' should be 'char **'"}},
	{"int main(int argc, char ***argv) { return 0; }", []string{"second argument of 'main' should be 'char **'"}},
	{"int main(int argc, char argv[][3]) { return 0; }", []string{"second argument of 'main' should be 'char **'"}},
	{"int main(int argc, char **argv, int envp) { return 0; }", []string{"third argument of 'main' should probably be 'char **'"}},
	{"int main(int a, char **b, char **c, int d) { return 0; }", []string{"'main' takes only zero or two arguments"}},
	{"int main(int argc, ...) { return 0; }", []string{"'main' takes only zero or two arguments", "'main' declared as variadic function"}},
	{"int main(int argc, char **argv, char **envp, ...) { return 0; }", []string{"'main' declared as variadic function"}},
	{"enum e { A }; enum e main(enum e argc, unsigned char **argv) { return 0; }", []string{
		"return type of 'main' is not 'int'", "first argument of 'main' should be 'int'", "second argument of 'main' should be 'char **'"}},
	{"static void main(int a) { }", []string{
		"return type of 'main' is not 'int'", "'main' takes only zero or two arguments", "'main' is normally a non-static function"}},
	{"int main;", []string{"'main' is usually a function"}},
	{"extern int main;", []string{"'main' is usually a function"}},
	{"int main[2];", []string{"'main' is usually a function"}},
	{"int (*main)(void);", []string{"'main' is usually a function"}},
	{"void f(void) { extern int main; }", []string{"'main' is usually a function"}},
	{"_Noreturn int main(void) { for (;;); }", []string{mainNoreturn}},
	{"_Noreturn int main(void);", []string{mainNoreturn}},
	{"__extension__ _Noreturn int main(void);", []string{mainNoreturn}},
	{"void f(void) { _Noreturn int main(void); }", []string{mainNoreturn}},
	{"int main(void); _Noreturn int main(void) { for (;;); }", []string{mainNoreturn}},

	// What gcc takes for the main of a hosted program, and what it does not
	// look at: a declaration, a definition in the old style, a name without
	// external linkage.
	{"int main(void) { return 0; }", nil},
	{"int main() { return 0; }", nil},
	{"int main(int argc, char **argv) { return 0; }", nil},
	{"int main(int argc, char *argv[], char *envp[]) { return 0; }", nil},
	{"int main(int argc, char **argv, const char *const envp[]) { return 0; }", nil},
	{"int main(volatile int argc, char *const *argv) { return 0; }", nil},
	{"typedef int I; I main(const I argc, char **const argv) { return 0; }", nil},
	{"const int main(void) { return 0; }", nil},
	{"int main(argc, argv) int argc; char *argv; { return 0; }", nil},
	{"static int main(void); int main(void) { return 0; }", nil},
	{"void main(void);", nil},
	{"static long main(int, ...);", nil},
	{"int main(void), x; int main(void) { return 0; }", nil},
	{"__attribute__((noreturn)) int main(void);", nil},
	{"static int main;", nil},
	{"void f(void) { int main; (void)main; }", nil},
	{"typedef int main;", nil},
	{"struct s { int main; }; void f(int main) { }", nil},
}

// TestMainWarnings: -Wmain, which -Wall and -pedantic ask for in a hosted
// program, says of main what gcc 13 says, as errors with -pedantic-errors;
// "'main' declared '_Noreturn'" has no option.
func TestMainWarnings(t *testing.T) {
	compilers := []string{driverBin(t)}
	if checkGcc() {
		compilers = append(compilers, "gcc")
	}
	for _, mode := range []struct {
		opts     string
		named    bool // the warnings of -Wmain are given
		noreturn bool // and the one without an option
		fails    int  // 0: never, 1: if anything is said, 2: if what has no option is said
	}{
		{"", false, true, 0},
		{"-Wmain", true, true, 0},
		{"-Wall -Wno-unused", true, true, 0},
		{"-pedantic", true, true, 0},
		{"-ffreestanding -pedantic -fhosted", true, true, 0},
		{"-pedantic-errors", true, true, 1},
		{"-Wmain -Werror", true, true, 1},
		{"-pedantic-errors -Wno-error=main", true, true, 2},
		{"-pedantic-errors -Wno-main", false, true, 2},
		{"-Wall -Wno-unused -Wno-main", false, true, 0},
		{"-Wall -Wno-unused -ffreestanding", false, false, 0},
		{"-pedantic -ffreestanding", false, false, 0},
		{"-Wmain -ffreestanding", true, false, 0},
		{"-Wmain -w", false, false, 0},
	} {
		for _, tt := range mainCases {
			var want []string
			fails := false
			for _, msg := range tt.want {
				if shown := mode.noreturn; msg == mainNoreturn && shown || msg != mainNoreturn && mode.named {
					want = append(want, "1: "+msg)
					fails = fails || mode.fails == 1 || mode.fails == 2 && msg == mainNoreturn
				}
			}
			slices.Sort(want)
			dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
			for _, cc := range compilers {
				status, got := inlineSaid(t, dir, cc, "t.c", strings.Fields(mode.opts)...)
				if !slices.Equal(got, want) || (status != 0) != fails {
					t.Errorf("%s %s: %s: status %d, said\n\t%s\nwant\n\t%s", filepath.Base(cc), mode.opts, tt.src, status,
						strings.Join(got, "\n\t"), strings.Join(want, "\n\t"))
				}
			}
		}
	}
}

// TestMainOrder: the warnings come in gcc's order.
func TestMainOrder(t *testing.T) {
	for _, tt := range mainCases {
		if len(tt.want) < 2 {
			continue
		}
		dir := tree(t, map[string]string{"t.c": tt.src + "\n"})
		r := runIn(t, dir, driverBin(t), "-Wmain", "-c", "-o", os.DevNull, "t.c")
		at := 0
		for _, msg := range tt.want {
			i := strings.Index(r.stderr[at:], msg)
			if i < 0 {
				t.Errorf("%s: %q is not said after the others:\n%s", tt.src, msg, r.stderr)
				break
			}
			at += i
		}
	}
}

// TestMainProgram: the three forms of main that a hosted program has, and the
// name main for other things, with every warning an error.
func TestMainProgram(t *testing.T) {
	for _, cc := range []string{driverBin(t), "gcc"} {
		if cc == "gcc" && !checkGcc() {
			continue
		}
		for _, opts := range []string{"-Wmain -Werror", "-pedantic-errors"} {
			args := append(strings.Fields(opts), "-c", "-o", os.DevNull, "main_forms.c")
			r := runIn(t, filepath.Join("testdata", "oldc"), cc, args...)
			if r.status != 0 || r.stderr != "" {
				t.Errorf("%s %s: status %d:\n%s", filepath.Base(cc), opts, r.status, r.stderr)
			}
		}
	}
}
