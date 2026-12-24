package main

import "path/filepath"

// ltc is LibTomCrypt with LibTomMath as its arithmetic, as makefile.unix
// builds it (but for aes_enc.o, a second compilation of aes.c with another
// option, which nothing here refers to). Two programs: the package's test,
// one test function to a run, without dh_test and ecc_tests, which take 122
// and 42 of its 188 seconds; and ltc-run.c, ours. The package's tests check
// themselves, draw their keys from /dev/urandom and print times and the
// compiler's name, so their standard output goes to a file that is not
// compared; what ltc-run.c prints is compared, and it covers the two that are
// left out with keys from a generator that is seeded with fixed bytes.
func ltc() program {
	lib := []string{"src/*/*.c", "src/*/*/*.c", "src/*/*/*/*/*.c", "../libtommath-1.3.0/*.c"}
	p := program{
		name: "ltc", dir: "libtomcrypt-1.18.2", cflags: []string{"-DUSE_LTM", "-DLTM_DESC", "-DLTC_SOURCE"},
		incs: []string{"src/headers", "tests", "../libtommath-1.3.0"},
		bins: []binary{{"test", append([]string{"tests/*.c"}, lib...)}, {"run", append([]string{"ours/ltc-run.c"}, lib...)}},
		setup: func(src, _, work string) error {
			return copyTree(filepath.Join(src, "tests"), filepath.Join(work, "tests"))
		},
		steps: []step{run("run")},
	}
	for _, t := range []string{"store", "rotate", "misc", "mpi", "cipher_hash", "mac", "modes", "der", "pkcs_1", "rsa",
		"dsa", "file", "multi", "prng"} {
		p.steps = append(p.steps, run("test", t).to("test-"+t+".log"))
	}
	return p
}
