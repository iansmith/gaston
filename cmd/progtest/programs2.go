package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// The second set of programs, chosen for the breadth of C and of the library
// that they use.

// add appends steps whose standard output is kept as a file of the work
// directory and compared.
func (p *program) add(out string, s step) {
	p.steps = append(p.steps, s.to(out))
	p.outputs = append(p.outputs, out)
}

// copyTree copies the directory from to to, subdirectories and all.
func copyTree(from, to string) error {
	if out, err := exec.Command("cp", "-r", from, to).CombinedOutput(); err != nil {
		return fmt.Errorf("cp %s: %v: %s", from, err, out)
	}
	return nil
}

func zstd() program {
	p := program{
		name: "zstd", dir: "zstd-1.5.6",
		cflags: []string{"-DZSTD_MULTITHREAD", "-DZSTD_DISABLE_ASM", "-DXXH_NAMESPACE=ZSTD_"},
		incs:   []string{"lib", "lib/common", "lib/dictBuilder", "programs"},
		bins: []binary{{"zstd", []string{"lib/common/*.c", "lib/compress/*.c", "lib/decompress/*.c",
			"lib/dictBuilder/*.c", "programs/*.c"}}},
		setup: func(_, _, work string) error {
			for i := range 40 {
				if err := sample(filepath.Join(work, fmt.Sprintf("train%02d", i)), uint64(100+i), 4<<10); err != nil {
					return err
				}
			}
			return sample(filepath.Join(work, "in"), 5, 4<<20)
		},
	}
	for _, level := range []string{"-1", "-3", "-9", "-19"} {
		p.steps = append(p.steps,
			run("zstd", "-q", "-f", level, "in", "-o", "l"+level+".zst"),
			run("zstd", "-q", "-f", "-d", "l"+level+".zst", "-o", "back"+level))
		p.outputs = append(p.outputs, "l"+level+".zst", "back"+level)
	}
	p.steps = append(p.steps,
		run("zstd", "-q", "-f", "-T4", "-6", "--long", "in", "-o", "mt.zst"),
		run("zstd", "-q", "-f", "--check", "--ultra", "-22", "train00", "-o", "ultra.zst"),
		run("zstd", "-t", "-q", "mt.zst", "ultra.zst"),
		run("zstd", "-l", "-v", "ultra.zst"),
		run("zstd", "-q", "-f", "--train", "train00", "train01", "train02", "train03", "train04", "train05", "train06",
			"train07", "train08", "train09", "train10", "train11", "train12", "train13", "train14", "train15",
			"--maxdict=4096", "--dictID=7", "-o", "dict"),
		run("zstd", "-q", "-f", "-D", "dict", "train20", "-o", "with-dict.zst"),
		run("zstd", "-d", "-c", "no-such-file.zst").failing())
	p.outputs = append(p.outputs, "mt.zst", "ultra.zst", "dict", "with-dict.zst")
	return p
}

func xxhash() program {
	p := program{
		name: "xxhash", dir: "xxHash-0.8.2", incs: []string{".", "cli"},
		bins: []binary{{"xxhsum", []string{"xxhash.c", "cli/*.c"}}},
		setup: func(_, _, work string) error {
			if err := sample(filepath.Join(work, "a"), 6, 1<<20+7); err != nil {
				return err
			}
			return sample(filepath.Join(work, "b"), 7, 3<<10+1)
		},
	}
	for _, alg := range []string{"0", "1", "2", "3"} {
		p.add("sums"+alg, run("xxhsum", "-H"+alg, "a", "b"))
		p.steps = append(p.steps, run("xxhsum", "-c", "sums"+alg))
	}
	p.add("tag", run("xxhsum", "--tag", "-H64", "--little-endian", "a", "b"))
	p.steps = append(p.steps, run("xxhsum", "-c", "tag"), run("xxhsum", "no-such-file").failing(), run("xxhsum").from("b"))
	return p
}

func libpng() program {
	zlibDir := "../zlib-1.3.1"
	lib := append(prefixed(".", "png pngerror pngget pngmem pngpread pngread pngrio pngrtran pngrutil pngset pngtrans "+
		"pngwio pngwrite pngwtran pngwutil arm/arm_init arm/filter_neon_intrinsics arm/palette_neon_intrinsics"), prefixed(zlibDir, zlibSources)...)
	p := program{
		name: "libpng", dir: "libpng-1.6.43",
		cflags: []string{"-DHAVE_UNISTD_H", "-DHAVE_STDARG_H"},
		incs:   []string{"gen", ".", zlibDir},
		gen:    map[string]string{"pnglibconf.h": "scripts/pnglibconf.h.prebuilt"},
		bins: []binary{
			{"pngtest", append([]string{"pngtest.c"}, lib...)},
			{"pngvalid", append([]string{"contrib/libtests/pngvalid.c"}, lib...)},
			{"pngstest", append([]string{"contrib/libtests/pngstest.c"}, lib...)},
		},
		setup: func(src, _, work string) error {
			if err := copyFiles(filepath.Join(src, "pngtest.png"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(src, "contrib", "pngsuite", "*.png"), work)
		},
	}
	p.steps = []step{
		run("pngtest", "pngtest.png", "pngout.png"),
		run("pngvalid", "--standard"),
		run("pngvalid", "--size"),
		run("pngstest", "--tmpfile", "t-", "basn2c08.png", "basn6a16.png", "basn3p08.png", "basn0g01.png", "basn4a16.png"),
	}
	p.outputs = []string{"pngout.png"}
	return p
}

func quickjs() program {
	p := program{
		name: "quickjs", dir: "quickjs-2024-01-13", incs: []string{"."},
		cflags: []string{"-D_GNU_SOURCE", `-DCONFIG_VERSION="2024-01-13"`, "-DCONFIG_BIGNUM"},
		bins: []binary{{"qjs", []string{"quickjs.c", "libregexp.c", "libunicode.c", "cutils.c", "libbf.c",
			"quickjs-libc.c", "ours/qjs-run.c"}}},
		setup: func(src, workloads, work string) error {
			if err := copyFiles(filepath.Join(src, "tests", "test_*.js"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "bench.js"), work)
		},
	}
	for _, f := range strings.Fields("bench.js test_closure.js test_language.js test_loop.js test_builtin.js test_bignum.js") {
		p.steps = append(p.steps, run("qjs", f))
	}
	return p
}

func tcc() program {
	return program{
		name: "tcc", dir: "tcc-0.9.27", incs: []string{"gen", "."},
		cflags: []string{"-DONE_SOURCE=1", "-DTCC_TARGET_ARM64"},
		gen:    map[string]string{"config.h": "ours/tcc-config.h"},
		bins:   []binary{{"tcc", []string{"tcc.c"}}},
		// What is checked is the object code and the preprocessed text tcc
		// writes: nothing it compiles is run.
		setup: func(src, workloads, work string) error {
			musl := filepath.Join(workloads, "..", "..", "..", "build", "musl-ref", "sysroot", "include")
			if err := copyTree(musl, filepath.Join(work, "libc")); err != nil {
				return err
			}
			// musl takes va_list from the compiler's builtin, which tcc
			// 0.9.27 does not have on arm64: in this copy of the headers
			// tcc's own stdarg.h supplies it.
			if err := tccVaList(filepath.Join(work, "libc", "bits", "alltypes.h")); err != nil {
				return err
			}
			if err := copyFiles(filepath.Join(src, "include", "*.h"), filepath.Join(work, "tccinc")); err != nil {
				return err
			}
			if err := copyFiles(filepath.Join(workloads, "tcc-input.c"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(src, "tests", "tests2", "*.[ch]"), work)
		},
		steps:   tccSteps(),
		outputs: tccOutputs(),
	}
}

func tccVaList(path string) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	text := strings.NewReplacer("typedef __builtin_va_list va_list;", "#include <stdarg.h>",
		"typedef __builtin_va_list __isoc_va_list;", "#include <stdarg.h>\ntypedef va_list __isoc_va_list;").Replace(string(data))
	return os.WriteFile(path, []byte(text), 0o644)
}

// The programs of tcc's own tests/tests2 that are compiled.
const tccInputs = "00_assignment 03_struct 04_for 08_while 15_recursion 20_pointer_comparison 25_quicksort " +
	"30_hanoi 33_ternary_op 37_sprintf 41_hashif 46_grep 49_bracket_evaluation 51_static 54_goto " +
	"55_lshift_type 64_macro_nesting 67_macro_concat 71_macro_empty_arg 80_flexarray 83_utf8_in_identifiers " +
	"88_codeopt 89_nocode_wanted 90_struct-init 92_enum_bitfield 94_generic 95_bitfields 97_utf8_string_literal"

func tccArgs(args ...string) []string {
	return append([]string{"-nostdinc", "-Itccinc", "-Ilibc"}, args...)
}

func tccSteps() []step {
	var out []step
	for _, name := range append(strings.Fields(tccInputs), "tcc-input") {
		out = append(out, run("tcc", tccArgs("-c", name+".c", "-o", name+".o")...))
	}
	return append(out,
		run("tcc", tccArgs("-E", "tcc-input.c")...),
		run("tcc", "-v"))
}

func tccOutputs() []string {
	var out []string
	for _, name := range append(strings.Fields(tccInputs), "tcc-input") {
		out = append(out, name+".o")
	}
	return out
}

// document writes an XML file of records with attributes, entities, character
// data and a namespace.
func document(path string) error {
	var b strings.Builder
	b.WriteString("<?xml version=\"1.0\" encoding=\"UTF-8\"?>\n<!DOCTYPE list [<!ENTITY co \"Example &amp; Co\">]>\n" +
		"<list xmlns:x=\"urn:x\">\n")
	for i := range 2000 {
		fmt.Fprintf(&b, "  <x:item id=\"i%d\" n='%d'>&co; <![CDATA[a<b]]> caf\u00e9 &#x263a; %d<empty/><!-- c --></x:item>\n",
			i, i*7919%10007, i*i)
	}
	b.WriteString("</list>\n")
	return os.WriteFile(path, []byte(b.String()), 0o644)
}

func expat() program {
	lib := []string{"lib/xmlparse.c", "lib/xmlrole.c", "lib/xmltok.c"}
	p := program{
		name: "expat", dir: "expat-2.6.2", incs: []string{"gen", "lib"},
		// The unit tests read counters that the parser keeps for them.
		cflags: []string{"-DXML_TESTING"},
		gen:    map[string]string{"expat_config.h": "ours/expat_config.h"},
		bins: []binary{
			{"runtests", append([]string{"tests/*.c"}, lib...)},
			{"xmlwf", append(prefixed("xmlwf", "xmlwf xmlfile codepage unixfilemap"), lib...)},
		},
		setup: func(_, _, work string) error {
			if err := os.MkdirAll(filepath.Join(work, "out"), 0o755); err != nil {
				return err
			}
			if err := os.WriteFile(filepath.Join(work, "bad.xml"), []byte("<a><b></a>\n"), 0o644); err != nil {
				return err
			}
			return document(filepath.Join(work, "doc.xml"))
		},
		steps: []step{
			run("runtests"),
			run("xmlwf", "-n", "-d", "out", "doc.xml"),
			run("xmlwf", "bad.xml").failing(),
		},
		outputs: []string{"out/doc.xml"},
	}
	return p
}

func pcre2() program {
	p := program{
		name: "pcre2", dir: "pcre2-10.43", incs: []string{"gen", "src"},
		cflags: []string{"-DHAVE_CONFIG_H", "-DPCRE2_CODE_UNIT_WIDTH=8", "-DSUPPORT_PCRE2_8", "-DSUPPORT_UNICODE",
			"-DHAVE_STRERROR=1", "-DHAVE_MEMMOVE=1", "-DHAVE_UNISTD_H=1"},
		gen: map[string]string{
			"config.h": "src/config.h.generic", "pcre2.h": "src/pcre2.h.generic",
			"pcre2_chartables.c": "src/pcre2_chartables.c.dist",
		},
		bins: []binary{{"pcre2test", append(prefixed("src", "pcre2_auto_possess pcre2_chkdint pcre2_compile pcre2_config "+
			"pcre2_context pcre2_convert pcre2_dfa_match pcre2_error pcre2_extuni pcre2_find_bracket pcre2_jit_compile "+
			"pcre2_maketables pcre2_match pcre2_match_data pcre2_newline pcre2_ord2utf pcre2_pattern_info "+
			"pcre2_script_run pcre2_serialize pcre2_string_utils pcre2_study pcre2_substitute pcre2_substring "+
			"pcre2_tables pcre2_ucd pcre2_valid_utf pcre2_xclass pcre2posix pcre2test"), "gen/pcre2_chartables.c")},
			// testinput2 loads character tables that this program writes.
			{"dftables", []string{"src/pcre2_dftables.c"}}},
		setup: func(src, _, work string) error {
			return copyFiles(filepath.Join(src, "testdata", "test*"), filepath.Join(work, "testdata"))
		},
	}
	p.steps = append(p.steps, run("dftables", "-b", "testbtables"))
	p.outputs = append(p.outputs, "testbtables")
	for _, n := range []string{"1", "2", "4", "5", "6"} {
		p.steps = append(p.steps, run("pcre2test", "-q", "testdata/testinput"+n, "out"+n))
		p.outputs = append(p.outputs, "out"+n)
	}
	return p
}

func bearssl() program {
	p := program{
		name: "bearssl", dir: "bearssl-0.6", incs: []string{"inc", "src"},
		bins:  []binary{{"test_crypto", []string{"src/*.c", "src/*/*.c", "test/test_crypto.c"}}},
		setup: func(_, _, _ string) error { return nil },
	}
	for _, name := range strings.Fields("MD5 SHA1 SHA224 SHA256 SHA384 SHA512 MD5_SHA1 multihash HMAC KDF HKDF " +
		"SHAKE_HMAC_DRBG PRF AESBig AESSmall AESCt AESCt64 DES ChaCha20 Poly1305 GHASH EAX GCM CCM " +
		"RSA_i31 RSA_i32 RSA_i62 EC_prime_i31 EC_p256_m31 EC_p256_m64 EC_c25519_i31 EC_c25519_m31 ECDSA_i31") {
		p.steps = append(p.steps, run("test_crypto", name))
	}
	return p
}

func libyaml() program {
	lib := []string{"src/*.c"}
	bin := func(name string) binary { return binary{name, append([]string{"tests/" + name + ".c"}, lib...)} }
	p := program{
		name: "libyaml", dir: "yaml-0.2.5", incs: []string{"include", "src"},
		cflags: []string{"-DYAML_VERSION_MAJOR=0", "-DYAML_VERSION_MINOR=2", "-DYAML_VERSION_PATCH=5",
			`-DYAML_VERSION_STRING="0.2.5"`},
		bins: []binary{bin("example-reformatter"), bin("example-reformatter-alt"), bin("example-deconstructor"),
			bin("example-deconstructor-alt"), bin("run-parser-test-suite"), bin("run-scanner"), bin("run-loader"),
			bin("run-dumper"), bin("test-reader"), bin("test-version")},
		setup: func(_, workloads, work string) error { return copyFiles(filepath.Join(workloads, "doc.yaml"), work) },
	}
	p.steps = []step{
		run("example-reformatter").from("doc.yaml"),
		run("example-reformatter-alt").from("doc.yaml"),
		run("example-deconstructor").from("doc.yaml"),
		run("example-deconstructor-alt").from("doc.yaml"),
		run("run-parser-test-suite", "doc.yaml"),
		run("run-scanner", "doc.yaml"),
		run("run-loader", "doc.yaml"),
		run("run-dumper", "doc.yaml"),
		run("test-reader"),
		run("test-version"),
	}
	return p
}

func bc() program {
	return program{
		name: "bc", dir: "bc-1.07.1", incs: []string{"gen", "bc", "lib", "h"},
		cflags: []string{"-DHAVE_CONFIG_H", `-DBC_MATH_FILE="libmath.b"`},
		// libmath.h is made by the build, from bc running libmath.b; with
		// BC_MATH_FILE the file is read at run time instead.
		gen: map[string]string{"config.h": "ours/bc-config.h", "libmath.h": "ours/bc-libmath.h"},
		bins: []binary{{"bc", append(prefixed("bc", "bc execute global load main scan storage util warranty"),
			prefixed("lib", "getopt getopt1 number")...)}},
		setup: func(src, workloads, work string) error {
			if err := copyFiles(filepath.Join(src, "bc", "libmath.b"), work); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "script.bc"), work)
		},
		steps: []step{run("bc", "-l", "-q", "script.bc")},
	}
}

// quickjsStubAtomics is quickjs without computed goto (EMSCRIPTEN) and with a
// header of ours for <stdatomic.h>, which
// gaston does not offer under -nostdinc.
func quickjsStubAtomics() program {
	p := quickjs()
	p.name, p.incs = "quickjs-emscripten-stub", []string{"gen", "."}
	p.cflags = append(p.cflags, "-DEMSCRIPTEN")
	p.gen = map[string]string{"stdatomic.h": "ours/stdatomic-stub.h"}
	return p
}

// tccNoClearCache is tcc with a function of ours in place of __clear_cache.
func tccNoClearCache() program {
	p := tcc().with("tcc-no-clear-cache", "-D__clear_cache=stand_in_clear_cache")
	p.bins = []binary{{"tcc", []string{"tcc.c", "ours/clear-cache.c"}}}
	return p
}

// xxhashNoXXH3 is the library without XXH3, under a driver of ours: xxhsum does
// not build without it.
func xxhashNoXXH3() program {
	p := xxhash().with("xxhash-no-xxh3", "-DXXH_NO_XXH3")
	p.bins = []binary{{"xxh", []string{"xxhash.c", "ours/xxh-run.c"}}}
	p.steps, p.outputs = []step{run("xxh", "a", "b")}, nil
	return p
}
