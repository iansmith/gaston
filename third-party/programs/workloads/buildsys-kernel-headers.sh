# The headers step of cmd/buildsys's packages that include <linux/...>, read by
# sh in the directory of the build: the kernel's headers, which are on every
# machine that compiles and which neither sysroot of musl has. They are the
# host's, in kernel/, without the rest of /usr/include.
set -e
mkdir kernel
for d in linux asm-generic; do
	test -d /usr/include/$d
	ln -s /usr/include/$d kernel/$d
done
test -d /usr/include/aarch64-linux-gnu/asm
ln -s /usr/include/aarch64-linux-gnu/asm kernel/asm
