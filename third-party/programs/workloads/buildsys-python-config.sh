# The configure step of cmd/buildsys's python package, read by sh in the
# directory of the build, with CC, ZLIB_CFLAGS and ZLIB_LIBS in the environment.
set -e

# On a Mac: configure asks no compiler for the name of the C library there.
# OPT and PKG_CONFIG as below; the libraries are those of the SDK, and
# CPython gives a thread a stack of 16 MiB itself.
if test "$(uname -s)" = Darwin; then
	OPT='-DNDEBUG -fwrapv' PKG_CONFIG=false exec ./configure --without-ensurepip
fi

# configure stops where the compiler's --print-multiarch and its macros name
# different C libraries, as the reference's do: musl-gcc is the host's gcc with
# other directories. gaston -musl needs nothing here.
case $($CC --print-multiarch) in
*-musl) ;;
*)
	cat > cc-musl <<-EOF
	#!/bin/sh
	case " \$* " in *" --print-multiarch "*) echo $(uname -m)-linux-musl; exit ;; esac
	exec ${CC% -fPIE -pie} "\$@"
	EOF
	chmod +x cc-musl
	CC="$PWD/cc-musl -fPIE -pie"
	;;
esac

# The C modules are shared libraries, as configure has them. OPT replaces -O3
# and -g, for the time the reference build takes. No pkg-config, which would find
# the host's libraries. ensurepip would install from the wheels of the package.
# A thread's stack is 128 KiB in musl; unoptimized code needs more than that.
OPT='-DNDEBUG -fwrapv' PKG_CONFIG=false \
	CPPFLAGS=-DTHREAD_STACK_SIZE=0x1000000 \
	./configure --without-ensurepip
