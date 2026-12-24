package main

import "path/filepath"

// bmake is the make of NetBSD with the unit tests of its package, which its
// own Makefile runs, each in a make of its own, and compares with what is
// expected: bmake-tests.mk, a makefile of ours for the make under test,
// starts that and keeps what does not depend on the directory or the time.
// The commands of the tests run under the machine's /bin/sh, sed, awk and
// diff, in both builds. config.h is ours: the package's comes out of
// configure, and so do the flags, which are those of its make-bootstrap.sh
// for this machine (there main.c alone gets the last four).
func bmake() program {
	return program{
		name: "bmake", dir: "bmake", incs: []string{"gen", ".", "missing"},
		cflags: []string{"-DHAVE_CONFIG_H", "-DMAKE_NATIVE", "-DUSE_META", "-DBMAKE_PATH_MAX=1024",
			`-DMAKE_VERSION="20230723"`, `-DMACHINE="aarch64"`, `-DMACHINE_ARCH="aarch64"`,
			`-D_PATH_DEFSYSPATH="/usr/local/share/mk"`},
		gen: map[string]string{"config.h": "ours/bmake-config.h"},
		bins: []binary{{"bmake", prefixed(".", "main job arch buf compat cond dir for hash lst make make_malloc "+
			"metachar parse sigcompat str suff targ trace var util meta stresep")}},
		setup: func(src, workloads, work string) error {
			if err := copyTree(filepath.Join(src, "unit-tests"), filepath.Join(work, "unit-tests")); err != nil {
				return err
			}
			return copyFiles(filepath.Join(workloads, "bmake-tests.mk"), work)
		},
		steps: []step{
			run("bmake", "-r", "-m", "/", "-f", "bmake-tests.mk"),
			run("bmake", "-r", "-f", "/dev/null", "-V", "MAKE_VERSION", "-V", "MACHINE", "-V", "MACHINE_ARCH", "-V", ".MAKE.OS"),
			run("bmake", "-Z").failing(),
		},
		outputs: []string{"tests.out"},
	}
}
