# The test step of cmd/buildsys's perl package, read by sh in the directory of
# the build with make's -j as its argument: Perl's whole test suite as "make
# test_harness_notty" runs it, the core's, the libraries' and the extensions',
# with one line for each test file in the form that cmd/buildsys reads,
# "CLASS: name". The files are those that Perl's harness lists; one of which it
# says neither "ok" nor "skipped" fails. The status is that of the filter: the
# files that fail are in the baseline. PERL_TEST_HARNESS_ASAP is the harness's
# switch for running the core's tests among the others and not before them, so
# that no job waits for the longest of a group.
make test_prep </dev/null || exit
files=$(cd t && ./perl harness --dumptests </dev/null) || exit
TEST_JOBS="${1#-j}" PERL_TEST_HARNESS_ASAP=1 make test_harness_notty </dev/null 2>&1 |
	awk -v files="$(echo $files)" '
	# Indented, or cmd/buildsys would take "op/x.t ... ok" for a line of GNU
	# make'\''s test driver.
	{ print "  " $0 }
	# What a test wrote meanwhile may stand before this on the same line.
	match($0, /[^ ]+ \.+ ok$/) { set("PASS") }
	match($0, /[^ ]+ \.+ skipped: /) { set("SKIP") }
	function set(c, name) {
		name = substr($0, RSTART)
		sub(/ .*/, "", name)
		# The harness runs in t/; the list has paths from the root.
		if (!sub(/^\.\.\//, "", name)) name = "t/" name
		class[name] = c
	}
	END {
		n = split(files, list, " ")
		for (i = 1; i <= n; i++)
			print (list[i] in class ? class[list[i]] : "FAIL") ": " list[i]
		print n " files"
	}'
