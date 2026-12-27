# The make step of cmd/buildsys's guile package, read by sh in the directory of
# the build with make's -j as its argument.
#
# Guile compiles its 349 files of Scheme three times over: with its interpreter
# and the three object files that come with the release, with the result, and
# with the result of that. By default this takes the whole build 33 minutes at
# -j 4 with gaston's Guile and 15 with musl-gcc's. Here all files are compiled
# in all three stages, too, but
#   - the first stage takes over those three files, which are optimized, where by
#     default it compiles them anew without that;
#   - it starts with the modules that every compilation runs, as each of the
#     others then takes a fraction of the time;
#   - the other two use the first one's option, -O1, and not -O2, but for two
#     files, which do not do the same without optimization, whichever C compiler
#     built the Guile: the evaluator (in what it raises for a letrec's undefined
#     variable) and srfi-207 (which then cannot be loaded). The optimizing
#     compiler compiles a few files more in the step "compile".
# -O0 would not do: no Guile starts, whichever C compiler built it, with an
# ice-9/boot-9 compiled so. With "buildsys -expensive" everything is as by default.
[ -n "$RUN_EXPENSIVE_TESTS" ] && exec make "$@"
make "$@" check-guile libguile/scmconfig.h config.h || exit
for dir in lib meta libguile module; do make "$@" -C $dir || exit; done
mkdir -p stage0/ice-9 && cp prebuilt/64-bit-little-endian/ice-9/*.go stage0/ice-9/ || exit
make "$@" -C stage0 language/tree-il.go language/tree-il/primitives.go language/tree-il/peval.go \
	language/tree-il/effects.go language/tree-il/fix-letrec.go language/tree-il/analyze.go \
	language/tree-il/compile-bytecode.go language/tree-il/optimize.go language/bytecode.go \
	system/vm/assembler.go system/vm/linker.go system/syntax.go \
	srfi/srfi-1.go srfi/srfi-9.go ice-9/vlist.go ice-9/match.go || exit
make "$@" -C stage0 && make "$@" -C stage1 GUILE_OPTIMIZATIONS=-O1 &&
	make "$@" -C stage2 ice-9/eval.go srfi/srfi-207.go || exit
exec make "$@" GUILE_OPTIMIZATIONS=-O1
