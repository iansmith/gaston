# The compile step of cmd/buildsys's guile package, read by sh in the directory
# of the build with make's -j and the directory of this file as arguments: the
# Scheme that this Guile compiled is, byte for byte, what the Guile that musl-gcc
# built compiled, whose checksums are in buildsys-guile-go.sha256, and in
# buildsys-guile-go-full.sha256 for a build with -expensive. Left out is
# ice-9/psyntax-pp, which is another at each run in either build.
# To write a list anew: SHA=write, in the directory of a reference build.
list=$2/buildsys-guile-go.sha256
if [ -n "$RUN_EXPENSIVE_TESTS" ]; then
	list=$2/buildsys-guile-go-full.sha256
else
	# The optimizing compiler, on files of its own and others.
	mkdir -p optimized
	printf '%s\n' language/cps/intmap language/cps/types language/cps/slot-allocation \
		language/tree-il/peval system/vm/assembler ice-9/format ice-9/match \
		srfi/srfi-1 srfi/srfi-19 oop/goops web/http rnrs/bytevectors |
		xargs -P "${1#-j}" -I{} sh -c 'mkdir -p "optimized/$(dirname "$1")" &&
			GUILE_AUTO_COMPILE=0 meta/build-env guild compile -W0 -O2 -L module -o "optimized/$1.go" "module/$1.scm"' sh {} || exit
fi
sums=$(find stage1 stage2 optimized -name '*.go' ! -name psyntax-pp.go 2>/dev/null | LC_ALL=C sort | xargs sha256sum)
if [ "$SHA" = write ]; then echo "$sums" > "$list"; fi
echo "$sums" | diff "$list" - && echo "$(echo "$sums" | wc -l) files as the reference's"
