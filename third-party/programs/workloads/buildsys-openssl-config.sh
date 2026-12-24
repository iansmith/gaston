# The configure step of cmd/buildsys's openssl package, read by sh in the
# directory of the build, with CC in the environment.
set -e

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

# The target is the machine's: with no-asm it is linux-generic64, C alone.
# no-pic: the libraries are static and so are the programs. CFLAGS replaces
# the target's -O3, for the time the reference build takes.
./Configure linux-aarch64 no-asm no-shared no-dso no-pic CFLAGS=-O0 "CPPFLAGS=-I$PWD/kernel"
