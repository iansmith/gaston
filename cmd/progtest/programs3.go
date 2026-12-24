package main

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// The third set of programs: more codecs, parsers, utilities and arithmetic,
// to find what ordinary C still meets.

func lz4() program {
	lib := []string{"lib/*.c"}
	p := program{
		name: "lz4", dir: "lz4-1.10.0", incs: []string{"lib", "programs"},
		cflags: []string{"-DXXH_NAMESPACE=LZ4_", "-DLZ4IO_MULTITHREAD"},
		bins: []binary{
			{"lz4", append([]string{"programs/*.c"}, lib...)},
			{"frametest", append([]string{"tests/frametest.c"}, lib...)},
			{"fuzzer", append([]string{"tests/fuzzer.c"}, lib...)},
		},
		setup: func(_, _, work string) error { return sample(filepath.Join(work, "in"), 11, 4<<20) },
	}
	for _, opts := range [][]string{{"-1"}, {"-9"}, {"-12", "-BD", "-B4"}, {"--fast=3", "--no-frame-crc"},
		{"-3", "-T4", "--content-size"}, {"-l", "-9"}} {
		name := "c" + opts[0] + ".lz4"
		args := append([]string{"-q", "-f"}, opts...)
		p.steps = append(p.steps,
			run("lz4", append(args, "in", name)...),
			run("lz4", "-q", "-f", "-d", name, "back"+opts[0]))
		p.outputs = append(p.outputs, name, "back"+opts[0])
	}
	p.steps = append(p.steps,
		run("lz4", "-t", "-m", "c-1.lz4", "c-9.lz4", "c-12.lz4"),
		run("lz4", "--list", "-m", "c-3.lz4", "c-9.lz4"),
		run("lz4", "-d", "-c", "no-such-file.lz4").failing(),
		run("lz4", "-d", "in", "out").failing(),
		run("frametest", "-s7", "-i300", "-q"),
		run("fuzzer", "--no-prompt", "-vvv", "-s7", "-i60"))
	return p
}

func brotli() program {
	p := program{
		name: "brotli", dir: "brotli-1.1.0", incs: []string{"c/include"},
		bins: []binary{{"brotli", []string{"c/common/*.c", "c/dec/*.c", "c/enc/*.c", "c/tools/brotli.c"}}},
		setup: func(_, _, work string) error {
			if err := sample(filepath.Join(work, "small"), 13, 9<<10+5); err != nil {
				return err
			}
			return sample(filepath.Join(work, "in"), 12, 1<<20)
		},
	}
	for _, opts := range [][]string{{"-q", "0"}, {"-q", "2", "-w", "16"}, {"-q", "5"}, {"-q", "9", "-w", "24"},
		{"-q", "11", "--large_window=26"}} {
		name := "q" + opts[1] + ".br"
		p.steps = append(p.steps,
			run("brotli", append([]string{"-f", "-o", name}, append(opts, "in")...)...),
			run("brotli", "-f", "-d", "-o", "back"+opts[1], name))
		p.outputs = append(p.outputs, name, "back"+opts[1])
	}
	p.steps = append(p.steps,
		run("brotli", "-t", "q0.br", "q5.br", "q9.br"),
		run("brotli", "-c", "-q", "10").from("small").to("small.br"),
		run("brotli", "-d", "-c").from("small.br").to("small.back"),
		run("brotli", "-d", "-c", "in").failing(),
		run("brotli", "-t", "no-such-file.br").failing())
	p.outputs = append(p.outputs, "small.br", "small.back")
	return p
}

func miniz() program {
	lib := prefixed(".", "miniz miniz_tdef miniz_tinfl miniz_zip")
	bin := func(name string) binary { return binary{name, append([]string{"examples/" + name + ".c"}, lib...)} }
	p := program{
		name: "miniz", dir: "miniz-3.0.2", incs: []string{"gen", "."},
		gen:   map[string]string{"miniz_export.h": "ours/miniz_export.h"},
		bins:  []binary{bin("example1"), bin("example2"), bin("example3"), bin("example4"), bin("example5"), bin("example6")},
		setup: func(_, _, work string) error { return sample(filepath.Join(work, "in"), 14, 3<<20+11) },
	}
	p.steps = []step{
		run("example1"),
		run("example2"),
		run("example3", "-l9", "c", "in", "z9"),
		run("example3", "d", "z9", "back9"),
		run("example3", "-l1", "c", "in", "z1"),
		run("example4", "z1", "back1"),
		run("example5", "-l10", "c", "in", "t10"),
		run("example5", "d", "t10", "back10"),
		run("example5", "-l3", "c", "in", "t3"),
		run("example5", "d", "t3", "back3"),
		run("example6"),
		run("example3", "d", "in", "bad").failing(),
	}
	// The archive that example2 writes has the time in it.
	p.outputs = []string{"z9", "back9", "z1", "back1", "t10", "back10", "t3", "back3", "mandelbrot.png"}
	return p
}

// jpeg is the Independent JPEG Group's library with its five programs: the
// package's own test, and more of the options.
func jpeg() program {
	lib := prefixed(".", "jaricom jcapimin jcapistd jcarith jccoefct jccolor jcdctmgr jchuff jcinit jcmainct jcmarker "+
		"jcmaster jcomapi jcparam jcprepct jcsample jctrans jdapimin jdapistd jdarith jdatadst jdatasrc jdcoefct "+
		"jdcolor jddctmgr jdhuff jdinput jdmainct jdmarker jdmaster jdmerge jdpostct jdsample jdtrans jerror "+
		"jfdctflt jfdctfst jfdctint jidctflt jidctfst jidctint jquant1 jquant2 jutils jmemmgr jmemnobs")
	bin := func(name, files string) binary { return binary{name, append(prefixed(".", name+" "+files), lib...)} }
	p := program{
		name: "jpeg", dir: "jpeg-9f", incs: []string{"gen", "."},
		gen: map[string]string{"jconfig.h": "jconfig.txt"},
		bins: []binary{
			bin("cjpeg", "rdppm rdgif rdtarga rdrle rdbmp rdswitch cdjpeg"),
			bin("djpeg", "wrppm wrgif wrtarga wrrle wrbmp rdcolmap cdjpeg"),
			bin("jpegtran", "rdswitch cdjpeg transupp"),
			{"rdjpgcom", []string{"rdjpgcom.c"}}, {"wrjpgcom", []string{"wrjpgcom.c"}},
		},
		setup: func(src, _, work string) error { return copyFiles(filepath.Join(src, "test*"), work) },
	}
	out := func(file string, s step) {
		p.steps = append(p.steps, s)
		p.outputs = append(p.outputs, file)
	}
	// The package's "make check".
	out("testout.ppm", run("djpeg", "-dct", "int", "-ppm", "-outfile", "testout.ppm", "testorig.jpg"))
	out("testout.gif", run("djpeg", "-dct", "int", "-gif", "-outfile", "testout.gif", "testorig.jpg"))
	out("testout.bmp", run("djpeg", "-dct", "int", "-bmp", "-colors", "256", "-outfile", "testout.bmp", "testorig.jpg"))
	out("testout.jpg", run("cjpeg", "-dct", "int", "-outfile", "testout.jpg", "testimg.ppm"))
	out("testoutp.ppm", run("djpeg", "-dct", "int", "-ppm", "-outfile", "testoutp.ppm", "testprog.jpg"))
	out("testoutp.jpg", run("cjpeg", "-dct", "int", "-progressive", "-opt", "-outfile", "testoutp.jpg", "testimg.ppm"))
	out("testoutt.jpg", run("jpegtran", "-outfile", "testoutt.jpg", "testprog.jpg"))
	// The floating-point and the fast transforms, arithmetic coding, scaling,
	// quantization to a colormap, the lossless transformations.
	out("float.jpg", run("cjpeg", "-dct", "float", "-quality", "83", "-outfile", "float.jpg", "testimg.ppm"))
	out("float.ppm", run("djpeg", "-dct", "float", "-outfile", "float.ppm", "float.jpg"))
	out("fast.jpg", run("cjpeg", "-dct", "fast", "-quality", "40", "-smooth", "20", "-outfile", "fast.jpg", "testimg.bmp"))
	out("fast.tga", run("djpeg", "-dct", "fast", "-targa", "-nosmooth", "-outfile", "fast.tga", "fast.jpg"))
	out("arith.jpg", run("cjpeg", "-arithmetic", "-grayscale", "-outfile", "arith.jpg", "testimg.gif"))
	out("arith.pgm", run("djpeg", "-outfile", "arith.pgm", "arith.jpg"))
	out("half.ppm", run("djpeg", "-scale", "1/2", "-outfile", "half.ppm", "testorig.jpg"))
	out("big.bmp", run("djpeg", "-scale", "11/8", "-bmp", "-outfile", "big.bmp", "testorig.jpg"))
	out("map16.gif", run("djpeg", "-colors", "16", "-dither", "ordered", "-gif", "-outfile", "map16.gif", "testorig.jpg"))
	out("map64.bmp", run("djpeg", "-colors", "64", "-dither", "fs", "-onepass", "-bmp", "-outfile", "map64.bmp", "testorig.jpg"))
	out("rot.jpg", run("jpegtran", "-rotate", "90", "-trim", "-outfile", "rot.jpg", "testorig.jpg"))
	out("flip.jpg", run("jpegtran", "-flip", "horizontal", "-progressive", "-outfile", "flip.jpg", "testimg.jpg"))
	out("crop.jpg", run("jpegtran", "-crop", "100x80+16+16", "-arithmetic", "-outfile", "crop.jpg", "testorig.jpg"))
	out("com.jpg", run("wrjpgcom", "-comment", "a comment of the test", "testorig.jpg").to("com.jpg"))
	p.steps = append(p.steps,
		run("rdjpgcom", "-verbose", "com.jpg"),
		run("djpeg", "-verbose", "-verbose", "-outfile", "v.ppm", "testprog.jpg"),
		run("djpeg", "-outfile", "bad.ppm", "testimg.ppm").failing(),
		run("cjpeg", "-outfile", "bad.jpg", "no-such-file.ppm").failing())
	return p
}

// onig is Oniguruma with the test programs of its "make check" and its
// samples, but for the tests in skip. config.h is ours: the package's comes
// out of configure.
func onig(name string, skip ...string) program {
	lib := prefixed("src", "regparse regcomp regexec regenc regerror regext regsyntax regtrav regversion st reggnu "+
		"regposix regposerr unicode unicode_unfold_key unicode_fold1_key unicode_fold2_key unicode_fold3_key "+
		"ascii utf8 utf16_be utf16_le utf32_be utf32_le euc_jp euc_jp_prop sjis sjis_prop iso8859_1 iso8859_2 "+
		"iso8859_3 iso8859_4 iso8859_5 iso8859_6 iso8859_7 iso8859_8 iso8859_9 iso8859_10 iso8859_11 iso8859_13 "+
		"iso8859_14 iso8859_15 iso8859_16 euc_tw euc_kr big5 gb18030 koi8_r cp1251 onig_init")
	p := program{
		name: name, dir: "onig-6.9.9", cflags: []string{"-DUSE_POSIX_API"}, incs: []string{"gen", "src"},
		gen:   map[string]string{"config.h": "ours/onig-config.h"},
		setup: func(_, _, _ string) error { return nil },
	}
	for _, t := range []string{"test_utf8", "test_syntax", "test_options", "testc", "testp", "testu", "test_regset", "test_back"} {
		if slices.Contains(skip, t) {
			continue
		}
		p.bins = append(p.bins, binary{t, append([]string{"test/" + t + ".c"}, lib...)})
		p.steps = append(p.steps, run(t))
	}
	for _, t := range []string{"simple", "names", "listcap", "sql", "syntax", "encode", "callout", "regset", "scan",
		"user_property", "count", "echo", "bug_fix", "callback_each_match", "posix"} {
		p.bins = append(p.bins, binary{"sample_" + t, append([]string{"sample/" + t + ".c"}, lib...)})
		p.steps = append(p.steps, run("sample_"+t))
	}
	return p
}

// ltm is LibTomMath with its unit tests, but for the three that take longest
// (mp_root_n, mp_prime_is_prime, mp_montgomery_reduce: 29 of 30 seconds);
// heavy adds mp_montgomery_reduce. The tests seed their generator from
// time(), which is ours here.
func ltm(name string, heavy bool, cflags ...string) program {
	p := program{
		name: name, dir: "libtommath-1.3.0", cflags: cflags, incs: []string{"."},
		bins:  []binary{{"test", []string{"*.c", "demo/test.c", "demo/shared.c", "ours/fixed-time.c"}}},
		setup: func(_, _, _ string) error { return nil },
		steps: []step{run("test", strings.Fields("feature_detection trivial_stuff mp_get_set_i32 mp_get_set_i64 mp_and "+
			"mp_cnt_lsb mp_complement mp_decr s_mp_div_3 mp_dr_reduce mp_pack_unpack mp_fread_fwrite mp_get_u32 "+
			"mp_get_u64 mp_get_ul mp_log_n mp_incr mp_invmod mp_is_square mp_kronecker mp_or mp_prime_next_prime "+
			"mp_prime_rand mp_rand mp_read_radix mp_read_write_ubin mp_read_write_sbin mp_reduce_2k mp_reduce_2k_l "+
			"mp_set_double mp_signed_rsh mp_sqrt mp_sqrtmod_prime mp_xor s_mp_balance_mul s_mp_karatsuba_mul "+
			"s_mp_karatsuba_sqr s_mp_toom_mul s_mp_toom_sqr")...)},
	}
	if heavy {
		p.steps = append(p.steps, run("test", "mp_montgomery_reduce"))
	}
	return p
}

// oksh is the portable OpenBSD Korn shell with a script of ours. pconfig.h is
// ours: the package's comes out of configure.
func oksh() program {
	return program{
		name: "oksh", dir: "oksh-7.5", cflags: []string{"-DEMACS", "-DVI", "-D_GNU_SOURCE"}, incs: []string{"gen", "."},
		gen: map[string]string{"pconfig.h": "ours/oksh-pconfig.h"},
		bins: []binary{{"oksh", prefixed(".", "alloc asprintf c_ksh c_sh c_test c_ulimit edit emacs eval exec expr "+
			"history io jobs lex mail main misc path shf syn table trap tree tty var version vi confstr reallocarray "+
			"siglist signame strlcat strlcpy strtonum unvis vis issetugid")}},
		setup: func(_, workloads, work string) error { return copyFiles(filepath.Join(workloads, "oksh-run.sh"), work) },
		steps: []step{
			run("oksh", "oksh-run.sh", "./oksh").failing(),
			run("oksh", "-c", `echo "$0: $*"; echo "flags $-"; set -o vi; set -o | while read a b c; do echo "$a $b"; done`, "name", "x", "y"),
			run("oksh", "-n", "oksh-run.sh"),
			run("oksh", "-c", "if then fi").failing(),
			run("oksh", "-s", "./oksh").from("oksh-run.sh").failing(),
		},
		outputs: []string{"sh.out", "sh.fd"},
	}
}

// pdpmake is a POSIX make with makefiles of ours. Its commands run under the
// machine's /bin/sh, in both builds. Which file is newer is fixed by the
// setup: every source is from the past, and what make builds is from now.
func pdpmake() program {
	mk := func(file string, args ...string) step {
		return run("make", append([]string{"-f", "pdpmake/" + file + ".mk"}, args...)...)
	}
	return program{
		name: "pdpmake", dir: "pdpmake-2.0.3",
		bins: []binary{{"make", []string{"*.c"}}},
		setup: func(_, workloads, work string) error {
			if err := copyTree(filepath.Join(workloads, "pdpmake"), work); err != nil {
				return err
			}
			for _, f := range []struct {
				name string
				year int
			}{{"one.src", 2020}, {"two.src", 2020}, {"extra.src", 2020}, {"stale.src", 2020}, {"stale.out", 2019},
				{"old.src", 2018}, {"old.mid", 2018}, {"old.out", 2019}} {
				path, when := filepath.Join(work, f.name), time.Date(f.year, 1, 1, 0, 0, 0, 0, time.UTC)
				if err := os.WriteFile(path, []byte(f.name+" from the setup\n"), 0o644); err != nil {
					return err
				}
				if err := os.Chtimes(path, when, when); err != nil {
					return err
				}
			}
			return nil
		},
		steps: []step{
			mk("macros", "CMD=given"), mk("macros", "-e"),
			mk("rules"), mk("rules"), mk("rules", "-q", "joined.txt"), mk("rules", "-n", "clean"), mk("rules", "clean"),
			mk("rules", "-q", "joined.txt").failing(), mk("rules", "-n", "one.out"), mk("rules", "joined.txt"),
			mk("rules", "nosuchtarget").failing(),
			mk("more"), mk("more", "MODE=fast", "sub"), mk("more", "-n", "prefixes"), mk("more", "-s", "prefixes"),
			mk("more", "after", "other").failing(), mk("more", "-k", "after", "other").failing(), mk("more", "-i", "after"),
			mk("bad").failing(), mk("nosuch").failing(),
		},
		outputs: []string{"joined.txt", "stale.out", "old.out", "one.mid"},
	}
}

// byacc is Berkeley Yacc on the 68 grammars of its test suite, 36 of which it
// is meant to refuse, and four parsers that the package ships as yacc wrote
// them, on a calculation.
func byacc() program {
	p := program{
		name: "byacc", dir: "byacc-20240109",
		cflags: []string{"-DYYPATCH=20240109", "-DHAVE_MKSTEMP=1", "-DHAVE_GETOPT=1", "-DHAVE_FCNTL_H=1", "-DHAVE_UNISTD_H=1",
			"-DHAVE_STDLIB_H=1", "-DHAVE_VSNPRINTF=1", "-DHAVE_INTTYPES_H=1"},
		bins: []binary{
			{"yacc", prefixed(".", "closure error graph lalr lr0 main mkpar mstring output reader yaccpar symtab verbose warshall")},
			{"calc", []string{"test/yacc/calc.tab.c"}}, {"calc3", []string{"test/yacc/calc3.tab.c"}},
			{"pure_calc", []string{"test/yacc/pure_calc.tab.c"}},
			{"code_calc", []string{"test/yacc/code_calc.code.c", "test/yacc/code_calc.tab.c"}},
		},
		setup: func(src, _, work string) error {
			if err := copyFiles(filepath.Join(src, "test", "*.y"), filepath.Join(work, "test")); err != nil {
				return err
			}
			sums := "a = 10\nb = a * 3 + 4\nb % 7\n(a + b) / 2\n-a\na & 6\na | 5\n017 + 1\nc = b * b * b\nc - 1\n) oops\nc / a\n"
			return os.WriteFile(filepath.Join(work, "calc.in"), []byte(sums), 0o644)
		},
	}
	for _, g := range strings.Fields("calc calc1 calc2 calc3 calc_code_all calc_code_default calc_code_imports " +
		"calc_code_provides calc_code_requires calc_code_top code_calc code_debug code_error empty err_syntax10 " +
		"err_syntax11 err_syntax12 err_syntax18 err_syntax20 error expr.oxout grammar inherit0 inherit1 ok_syntax1 " +
		"pure_calc pure_error quote_calc quote_calc2 quote_calc3 quote_calc4 varsyntax_calc1") {
		p.steps = append(p.steps, run("yacc", "-v", "-d", "-b", g, "test/"+g+".y"))
		p.outputs = append(p.outputs, g+".tab.c", g+".tab.h", g+".output")
	}
	for _, g := range strings.Fields("btyacc_calc1 btyacc_demo btyacc_destroy1 btyacc_destroy2 btyacc_destroy3 " +
		"err_inherit1 err_inherit2 err_inherit3 err_inherit4 err_inherit5 err_syntax1 err_syntax13 err_syntax14 " +
		"err_syntax15 err_syntax16 err_syntax17 err_syntax19 err_syntax2 err_syntax21 err_syntax22 err_syntax23 " +
		"err_syntax24 err_syntax25 err_syntax26 err_syntax27 err_syntax3 err_syntax4 err_syntax5 err_syntax6 " +
		"err_syntax7 err_syntax7a err_syntax7b err_syntax8 err_syntax8a err_syntax9 inherit2") {
		p.steps = append(p.steps, run("yacc", "-v", "-d", "-b", "bad", "test/"+g+".y").failing())
	}
	p.steps = append(p.steps,
		run("yacc", "-g", "-r", "-t", "-l", "-P", "-i", "-s", "-b", "opt", "test/grammar.y"),
		run("yacc", "-p", "zz", "-o", "named.c", "-H", "named.h", "test/quote_calc3.y"),
		run("yacc", "-V"),
		run("calc").from("calc.in"), run("calc3").from("calc.in"), run("pure_calc").from("calc.in"),
		run("code_calc").from("calc.in"))
	p.outputs = append(p.outputs, "opt.code.c", "opt.dot", "opt.tab.c", "opt.tab.i", "named.c", "named.h")
	return p
}

func programs3() []program {
	return []program{lz4(), brotli(), brotli().with("brotli-no-rbit", "-DBROTLI_BUILD_NO_RBIT"), miniz(), jpeg(),
		onig("onig"), onig("onig-no-ucn", "test_utf8", "test_back"), sbase(),
		ltm("ltm", false), ltm("ltm-iec559", true, "-D__STDC_IEC_559__=1"), ltm("ltm-32bit", false, "-DMP_32BIT"),
		ltm("ltm-32bit-iec559", true, "-DMP_32BIT", "-D__STDC_IEC_559__=1"), oksh(), pdpmake(), byacc(), tccSelf(), tccTests2()}
}
