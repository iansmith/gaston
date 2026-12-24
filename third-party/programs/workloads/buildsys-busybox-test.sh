# The test step of cmd/buildsys's busybox packages, read by sh in the directory
# of the build: BusyBox's testsuite, with one line for each test in the form
# that cmd/buildsys reads, "CLASS: name". The names of the testsuite have
# spaces and some are used twice, so what is not a letter, a digit or one of
# ._+=,:@%/- becomes _, and a name seen before gets ~2, ~3, ...
# The status is that of the filter: the tests that fail are in the baseline.
cd testsuite || exit 1
./runtest </dev/null 2>&1 | awk '
/^(PASS|FAIL|SKIPPED|UNTESTED): / {
	class = $1
	sub(/:$/, "", class)
	name = substr($0, length($1) + 2)
	gsub(/[^A-Za-z0-9._+=,:@%\/-]+/, "_", name)
	if (name == "") name = "_"
	if (class == "SKIPPED" || class == "UNTESTED") class = "SKIP"
	n = ++seen[name]
	if (n > 1) name = name "~" n
	print class ": " name
	total++
	next
}
{ print }
END { print total " tests" }
'
