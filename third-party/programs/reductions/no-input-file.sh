# gaston: fails "read standard input"; gcc: "refused"
# gcc prints "refused": without a file it says "no input files" and exits with
# 1, and reads standard input only for the file name "-". gaston -E without a
# file reads standard input. Perl's Configure therefore writes CPPMINUS "" and
# CPPLAST "" where the reference has "-"; nothing is built otherwise.
#
# Run: CC="gaston -musl" sh no-input-file.sh
if echo 'int foo;' | $CC -E > out 2>/dev/null; then
	echo read standard input
	exit 1
fi
echo refused
