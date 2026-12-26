# gaston: fails "names no directory"; gcc: "names its directories"
# gcc prints "names its directories"; gaston "names no directory".
#
# With -v, gcc lists on standard error the directories it searches for headers:
#
#     #include "..." search starts here:
#     #include <...> search starts here:
#      /usr/include
#     End of search list.
#
# Perl's Configure takes them from there ($cppstdin -v try.c) to look at the
# headers itself. Without them it looks in /usr/include, which has the headers
# of the host's C library and not of gaston's: Perl 5.38.4 is then built with
# <execinfo.h>, which musl has not, and without pw_gecos, pw_passwd and
# gr_passwd, which it has (I_EXECINFO, PWGECOS, PWPASSWD, GRPASSWD of its
# config.h; third-party/programs/buildsys-config.txt).
#
# Run: CC="gaston -musl" sh include-directories.sh
echo 'extern int foo;' > try.c
if $CC -E -v try.c 2>&1 | sed -n '/^#include </,/^End of search /p' | grep -q '/include'; then
	echo names its directories
else
	echo names no directory
	exit 1
fi
