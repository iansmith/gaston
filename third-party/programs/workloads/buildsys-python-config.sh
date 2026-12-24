# The configure step of cmd/buildsys's python package, read by sh in the
# directory of the build, with CC in the environment.
set -e

# A static interpreter: no libpython.so, and the modules of the standard
# library that are written in C linked into the program, since a static
# program of musl cannot load one. Modules/Setup.stdlib is what configure
# found the modules to need; as Setup.local it is what make builds in.
# OPT replaces configure's "-DNDEBUG -g -fwrapv -O3 -Wall", for the time of the
# reference build. No pkg-config: it would answer with the host's libraries,
# which are glibc's.
MODULE_BUILDTYPE=static OPT='-DNDEBUG -fwrapv' PKG_CONFIG=false \
	./configure --disable-shared --without-ensurepip
ln -s Setup.stdlib Modules/Setup.local
