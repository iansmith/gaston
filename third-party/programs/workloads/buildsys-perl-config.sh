# The configure step of cmd/buildsys's perl package, read by sh in the
# directory of the build, with CC in the environment.
set -e

# -Uusedl: a static perl with every extension in it. All the libraries are in
# musl's libc.a, so none is looked for: Configure would find the host's.
# hints/linux.sh knows musl by the name that uname or the host's libc has, so
# _GNU_SOURCE is given here. The names are fixed, since Configure asks the
# machine for them. No manual pages.
sh ./Configure -des -Dcc="$CC" -Uusedl -Uusenm -Doptimize=-O0 \
	-Accflags=-D_GNU_SOURCE -Dlibswanted=' ' -Dlibs=' ' -Dperllibs=' ' \
	-Dlocincpth=' ' -Dloclibpth=' ' -Dlibpth=/nonexistent -Dplibpth=/nonexistent \
	-Dmyhostname=localhost -Dmydomain=.localdomain -Dcf_by=buildsys \
	-Dcf_email=buildsys@localhost.localdomain -Dperladmin=buildsys@localhost.localdomain \
	-Dman1dir=none -Dman3dir=none -Dprefix="$PWD/installed"
