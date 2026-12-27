# The make step of cmd/buildsys's guile package, read by sh in the directory of
# the build with make's -j as its argument.
#
# Guile compiles its 349 files of Scheme three times over: with its interpreter
# and the three object files that come with the release, with the result, and
# with the result of that. By default the last two are optimized, which takes
# the whole build 33 minutes at -j 4 with gaston's Guile and 15 with musl-gcc's.
# So the makefiles' own variable has them all compiled by Guile's other
# compiler, the one for -O0. The optimizing one compiles a few files in the step
# "compile". With "buildsys -expensive" everything is as by default.
[ -n "$RUN_EXPENSIVE_TESTS" ] || set -- "$@" GUILE_OPTIMIZATIONS=-O0
exec make "$@"
