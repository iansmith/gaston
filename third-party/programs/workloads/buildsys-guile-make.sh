# The make step of cmd/buildsys's guile package, read by sh in the directory of
# the build with make's -j as its argument.
#
# Guile compiles its 349 files of Scheme three times over: with its interpreter
# and the three object files that come with the release, with the result, and
# with the result of that. By default they are optimized, which takes the whole
# build 33 minutes at -j 4 with gaston's Guile and 15 with musl-gcc's. So each
# stage has the three files that a Guile starts from compiled as by default, and
# the others, by the makefiles' own variable, with Guile's other compiler, the
# one for -O0. (No Guile starts, whichever C compiler built it, with a boot-9
# from that one: it hangs.) The optimizing one compiles a few files more in the
# step "compile". With "buildsys -expensive" everything is as by default.
[ -n "$RUN_EXPENSIVE_TESTS" ] && exec make "$@"
make "$@" SUBDIRS='lib meta libguile module' || exit
for stage in stage0 stage1 stage2; do
	make "$@" -C $stage ice-9/eval.go ice-9/psyntax-pp.go ice-9/boot-9.go &&
		make "$@" -C $stage GUILE_OPTIMIZATIONS=-O0 || exit
done
exec make "$@"
