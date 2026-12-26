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

# Perl 5.38 does not link with every extension built in, with any compiler: the
# re extension is a second copy of the regular expression engine under other
# names, and these functions, which both copies export, have no other name.
# re_top.h is where the names are given; that of Perl 5.40 has six of these.
# With shared libraries re.so is linked apart, and this can go.
chmod u+w ext/re/re_top.h
for f in add_above_Latin1_folds construct_ahocorasick_from_trie \
	get_ANYOFHbbm_contents get_ANYOFM_contents is_ssc_worth_it join_exact \
	make_trie populate_anyof_bitmap_from_invlist populate_bitmap_from_invlist \
	populate_invlist_from_bitmap reg_add_data scan_commit set_ANYOF_arg \
	ssc_finalize ssc_init study_chunk; do
	echo "#define Perl_$f my_$f"
done >> ext/re/re_top.h
