# The configure step of cmd/buildsys's python package, read by sh in the
# directory of the build, with CC, ZLIB_CFLAGS and ZLIB_LIBS in the environment.
set -e

# configure stops where the compiler's --print-multiarch and its macros name
# different C libraries, as the reference's do: musl-gcc is the host's gcc with
# other directories. gaston -musl needs nothing here.
case $($CC --print-multiarch) in
*-musl) ;;
*)
	cat > cc-musl <<-EOF
	#!/bin/sh
	case \$1 in --print-multiarch) echo $(uname -m)-linux-musl; exit ;; esac
	exec $CC "\$@"
	EOF
	chmod +x cc-musl
	CC=$PWD/cc-musl
	;;
esac

# Modules/Setup.stdlib makes shared libraries of six modules of the test suite
# whatever MODULE_BUILDTYPE says: those are left out. _testinternalcapi calls a
# function of Modules/getpath.c, which Programs/_freeze_module is linked with
# every built-in module but without: a weak definition serves that program, and
# python has getpath.c's. The first mention of a module counts, and Setup.local
# is read first.
cat > Modules/getpath_weak.c <<'EOF'
__attribute__((weak)) void *_Py_Get_Getpath_CodeObject(void) { return 0; }
EOF
cat > Modules/Setup.local <<'EOF'
*static*
_testinternalcapi _testinternalcapi.c getpath_weak.c
*disabled*
_testimportmultiple
_testmultiphase
_testsinglephase
_ctypes_test
xxlimited
xxlimited_35
EOF

# Every other C module is built into the program. OPT replaces -O3 and -g, for
# the time the reference build takes. No pkg-config, which would find the
# host's libraries. ensurepip would install from the wheels of the package.
# A thread's stack is 128 KiB in musl; unoptimized code needs more than that.
MODULE_BUILDTYPE=static OPT='-DNDEBUG -fwrapv' PKG_CONFIG=false \
	CPPFLAGS=-DTHREAD_STACK_SIZE=0x1000000 \
	./configure --disable-shared --without-ensurepip
