# The configure step of cmd/buildsys's guile package, read by sh in the
# directory of the build, with CC and where the libraries are in the
# environment and configure's options as arguments.
case $CC in
*musl-gcc*)
	# The reference alone cannot optimize at link time, which Guile does by
	# default: gcc then takes a part of its library that needs glibc's
	# __getauxval, whatever -mno-outline-atomics says.
	set -- "$@" --disable-lto
	;;
esac
exec ./configure "$@"
