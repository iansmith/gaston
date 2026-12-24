package main

import (
	"path/filepath"
	"strings"
)

// jq 1.7.1 with the Oniguruma that its tarball carries, on the test files of
// its "make check" and on a program of ours. The package's configure writes
// no config.h for jq: every answer is a -D option, and jqFlags is what it
// answers on this machine with musl (musl has every function it looks for
// but _isatty, __exp10 and gamma). Oniguruma's config.h is ours. The two
// files that the build rules write with sed are written the same way here;
// parser.c and lexer.c are in the tarball.

// jqFunctions is what AC_FIND_FUNC, AC_CHECK_FUNCS and AC_CHECK_MATH_FUNC of
// configure.ac find.
const jqFunctions = "memmem isatty strptime strftime setenv timegm gmtime_r gmtime localtime_r localtime gettimeofday " +
	"setlocale pthread_key_create pthread_once atexit acos acosh asin asinh atan2 atan atanh cbrt ceil copysign cos " +
	"cosh drem erf erfc exp10 exp2 exp expm1 fabs fdim floor fma fmax fmin fmod frexp hypot j0 j1 jn ldexp lgamma " +
	"log10 log1p log2 log logb modf lgamma_r nearbyint nextafter nexttoward pow10 pow remainder rint round scalb " +
	"scalbln significand scalbn ilogb sin sinh sqrt tan tanh tgamma trunc y0 y1 yn"

func jqFlags() []string {
	flags := []string{"-D_GNU_SOURCE=1", "-DUSE_DECNUM=1", "-DHAVE_PTHREAD=1", "-DHAVE_ALLOCA_H=1", "-DHAVE_ALLOCA=1",
		"-DHAVE_TM_TM_GMT_OFF=1", "-DHAVE_TM___TM_GMT_OFF=1", "-DHAVE___THREAD=1", "-DIEEE_8087=1", "-DHAVE_LIBONIG=1",
		"-DHAVE_CONFIG_H"} // the last for Oniguruma; no file of jq looks at it
	for _, f := range strings.Fields(jqFunctions) {
		flags = append(flags, "-DHAVE_"+strings.ToUpper(f)+"=1")
	}
	return flags
}

// jqGenerated writes src/builtin.inc and src/config_opts.inc with the
// commands of Makefile.am; the second is what that rule writes where no
// config.status is.
func jqGenerated(g generator) error {
	quote := []string{"-e", `s/\\/\\\\/g`, "-e", `s/"/\\"/g`, "-e", `s/^/"/`}
	steps := []struct {
		out  string
		argv []string
	}{
		{"", []string{"mkdir", "-p", "src"}},
		{"src/builtin.inc", append(append([]string{"sed"}, quote...), "-e", `s/$/\\n"/`, g.source("src/builtin.jq"))},
		{"src/config_opts.inc", []string{"sh", "-c",
			`echo "(unknown)" | sed ` + `-e 's/\\/\\\\/g' -e 's/"/\\"/g' -e 's/^/"/' -e 's/$/"/' -e 's/^/#define JQ_CONFIG /'`}},
	}
	for _, s := range steps {
		if err := g.run(s.out, s.argv...); err != nil {
			return err
		}
	}
	return nil
}

func jq() program {
	sources := prefixed("src", "main builtin bytecode compile execute jq_test jv jv_alloc jv_aux jv_dtoa jv_file "+
		"jv_parse jv_print jv_unicode linker locfile util decNumber/decContext decNumber/decNumber jv_dtoa_tsd "+
		"parser lexer")
	sources = append(sources, prefixed("modules/oniguruma/src", "regparse regcomp regexec regenc regerror regext "+
		"regsyntax regtrav regversion st reggnu unicode unicode_unfold_key unicode_fold1_key unicode_fold2_key "+
		"unicode_fold3_key ascii utf8 utf16_be utf16_le utf32_be utf32_le euc_jp euc_jp_prop sjis sjis_prop "+
		"iso8859_1 iso8859_2 iso8859_3 iso8859_4 iso8859_5 iso8859_6 iso8859_7 iso8859_8 iso8859_9 iso8859_10 "+
		"iso8859_11 iso8859_13 iso8859_14 iso8859_15 iso8859_16 euc_tw euc_kr big5 gb18030 koi8_r cp1251 onig_init")...)
	const in = "jq-input.json"
	tests := func(file string) step { return run("jq", "-L", "tests/modules", "--run-tests", "tests/"+file) }
	return program{
		name: "jq", dir: "jq-1.7.1", cflags: jqFlags(), incs: []string{"gen", ".", "src", "modules/oniguruma/src"},
		gen: map[string]string{"config.h": "ours/jq-onig-config.h"}, generate: jqGenerated,
		bins: []binary{{"jq", sources}},
		setup: func(src, workloads, work string) error {
			if err := copyTree(filepath.Join(src, "tests"), filepath.Join(work, "tests")); err != nil {
				return err
			}
			if err := copyFiles(filepath.Join(src, "src", "builtin.jq"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "jq-*.j*"), work)
		},
		steps: []step{
			tests("jq.test"), tests("onig.test"), tests("base64.test"), tests("optional.test"), tests("manonig.test"),
			// Two of its tests want PAGER=less in the environment, which the harness does not set.
			tests("man.test").failing(),
			run("jq", "-nf", "tests/utf8-truncate.jq"),

			// Ours: libm, the conversion of numbers, strings and regular
			// expressions, dates, paths, and programs that take a while.
			run("jq", "-n", "-r", "-c", "-f", "jq-run.jq"),
			run("jq", ".", in), run("jq", "-S", "--tab", ".", in), run("jq", "--indent", "1", "-C", ".", in),
			run("jq", "-c", "-a", ".", in), run("jq", "-c", "--stream", ".", in), run("jq", "--seq", "-c", ".[]", in),
			run("jq", "-c", "tostream", in), run("jq", "-c", "[.[] | .big, .ratio, .n | ., . + 0, tojson, tostring]", in),
			run("jq", "-r", `.[] | [.name, .n, (.tags | join(";")), (.nested | tojson)] | @csv, @tsv, @sh, @html, @uri, @base64, (@base64 | @base64d)`, in),
			run("jq", "-j", `.[] | .name, " ", .n, "\n"`, in), run("jq", "--raw-output0", ".[].name", in),
			run("jq", "-s", "-c", "map(type), length, (.[0] | map(.name))", in, "tests/modules/data.json", in),
			run("jq", "-c", "input_filename, input_line_number, $__loc__, ([inputs] | length)", in, in),
			run("jq", "-n", "-c", "[limit(1; inputs)] | map(length), input_line_number").from(in),
			run("jq", "-R", "-r", `select(test("^def ")) | capture("^def (?<name>[A-Za-z_0-9]+)(?<args>\\([^)]*\\))?") | "\(.name)/\(.args // "" | split(";") | length)"`, "builtin.jq"),
			run("jq", "-R", "-s", "-c", `[split("\n")[] | length] | [length, add, max, (map(select(. == 0)) | length)]`, "builtin.jq"),
			run("jq", "-R", "-c", `[match("[a-z_]+\\("; "g").string] | select(length > 3)`, "builtin.jq"),
			run("jq", "-n", "-c", "--arg", "a", "1", "--argjson", "b", `{"x":[2]}`, "--slurpfile", "s", in, "--rawfile", "r",
				"tests/modules/a.jq", `[$a, $b, ($s | length), ($r | length), $ARGS.named.a]`),
			run("jq", "-n", "-c", "$ARGS", "--args", "p", "q r", ""), run("jq", "-n", "-c", "$ARGS", "--jsonargs", "1", `"x"`, "null", "[{}]"),
			run("jq", "-n", "reduce range(0; 1000000) as $i (0; . + $i % 7)"),
			run("jq", "-n", "-c", "reduce range(0; 200) as $i (0; [.]) | tojson | [length, (fromjson | [recurse(.[0]?; type == \"array\")] | length)]"),
			run("jq", "-n", "-c", `[range(0; 20000) | tostring | test("^(1|2)+3$")] | map(select(.)) | length`),
			run("jq", "--version"), run("jq", "--build-configuration"), run("jq", "-h"),
			run("jq", "-e", ".[0].missing", in).failing(), run("jq", "-e", ".[0].n", in), run("jq", ".[", in).failing(),
			run("jq", ".", "no-such-file.json").failing(), run("jq", "-n", `"bye\n" | halt_error(7)`).failing(),
			run("jq", "-n", `error("boom")`).failing(), run("jq", "-n", `{"a": 1} | error`).failing(),
			run("jq", ".").from("builtin.jq").failing(), run("jq", "-n", "input").failing(), run("jq"),
			run("jq", "-n", "--no-such-option").failing(), run("jq", ".a.b", in).failing(),
			run("jq", "-n", "-L", "tests/modules", `import "no_such_module" as m; 1`).failing(),
		},
	}
}
