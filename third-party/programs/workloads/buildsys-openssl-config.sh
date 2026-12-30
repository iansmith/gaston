# The configure step of cmd/buildsys's openssl package, read by sh in the
# directory of the build, with CC in the environment.
set -e

# On a Mac: the target of OpenSSL for arm64 there, with its assembly and its
# shared libraries, and -O0 as below.
if test "$(uname -s)" = Darwin; then
	exec ./Configure darwin64-arm64-cc CFLAGS=-O0
fi

# crypto/mem_sec.c includes <linux/mman.h> where there is mlock2. The kernel's
# headers, which neither sysroot of musl has: the host's, without the rest of
# /usr/include.
mkdir kernel
for d in linux asm-generic; do
	test -d /usr/include/$d
	ln -s /usr/include/$d kernel/$d
done
test -d /usr/include/aarch64-linux-gnu/asm
ln -s /usr/include/aarch64-linux-gnu/asm kernel/asm

# With the assembly of the target, .S files that its Perl scripts write.
# Its libraries are shared, and its programs use them. CFLAGS replaces
# the target's -O3, for the time the reference build takes.
./Configure linux-aarch64 CFLAGS=-O0 "CPPFLAGS=-I$PWD/kernel"
