# The config step of cmd/buildsys's busybox packages, read by sh in the
# directory of the build: what the build needs of the host that is not where
# it looks, and the configuration.
set -e

# bzip2 is a filter in scripts/mkconfigs, scripts/embedded_scripts and
# applets/usage_compressed, which pack text into the program. A host without it
# has it in Python, which fetch.sh unpacked the sources with.
mkdir host kernel
if ! command -v bzip2 >/dev/null; then
	cat >host/bzip2 <<'END'
#!/bin/sh
exec python3 -I -c 'import sys, bz2; sys.stdout.buffer.write(bz2.compress(sys.stdin.buffer.read(), 1))'
END
	chmod +x host/bzip2
	test "$(echo text | host/bzip2 | python3 -I -c 'import sys, bz2; sys.stdout.write(bz2.decompress(sys.stdin.buffer.read()).decode())')" = text
fi

# The kernel's headers, which neither sysroot of musl has: the host's, without
# the rest of /usr/include.
for d in linux asm-generic mtd; do
	test -d /usr/include/$d
	ln -s /usr/include/$d kernel/$d
done
test -d /usr/include/aarch64-linux-gnu/asm
ln -s /usr/include/aarch64-linux-gnu/asm kernel/asm

make defconfig HOSTCC=gcc </dev/null >defconfig.log 2>&1 || { tail -n 20 defconfig.log; exit 1; }
# networking/tc.c is written for CBQ, which the kernel's headers have not had
# since 6.8: it compiles with neither compiler.
sed -i 's/^CONFIG_TC=y$/# CONFIG_TC is not set/' .config
make oldconfig HOSTCC=gcc </dev/null >oldconfig.log 2>&1 || { tail -n 20 oldconfig.log; exit 1; }
grep -c '=y$' .config
grep -x '# CONFIG_TC is not set' .config
grep -x '# CONFIG_STATIC is not set' .config
