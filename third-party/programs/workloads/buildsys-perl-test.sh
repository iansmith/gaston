# The test step of cmd/buildsys's perl package, read by sh in the directory of
# the build with make's -j as its argument: a slice of Perl's test suite, run
# by its own harness (t/harness, as "make test_harness" runs it), with one line
# for each test file in the form that cmd/buildsys reads, "CLASS: name". A file
# that the harness neither passes nor skips fails. The status is that of the
# filter: the files that fail are in the baseline.
#
# The slice is chosen by subject and not by result:
#   - of t/, what the interpreter is made of: base, comp, cmd, opbasic, op, re,
#     uni, io, mro, class, lib;
#   - the tests of the extensions that are written in C, of ext/, cpan/ and
#     dist/ (an .xs file is what says so).
# Left out: the extensions and libraries that are Perl alone, whose tests run
# the same interpreter once more; of those in C the ones for other systems or
# for threads, which this perl has not; and of t/ porting (the source tree),
# run, perf, bigmem, benchmark, japh and win32.
files=$(
	cd t || exit
	ls base/*.t comp/*.t cmd/*.t opbasic/*.t op/*.t re/*.t uni/*.t io/*.t mro/*.t class/*.t lib/*.t
	for d in $(find ../ext ../cpan ../dist -name '*.xs' | sed -E 's|^(\.\./[a-z]+/[^/]+)/.*|\1|' | sort -u); do
		case $d in
		*/Amiga-* | */VMS-* | */Win32* | */threads* | */?DBM_File | */DB_File) ;;
		*) find $d/t -name '*.t' 2>/dev/null | sort ;;
		esac
	done
)
(cd t && TEST_JOBS="${1#-j}" ./perl harness $files) </dev/null 2>&1 |
	awk -v files="$files" '
	{ print }
	# A line may follow, on the same line, what a failing test wrote meanwhile.
	match($0, /[^ ]+\.t \.+ ok$/) { set(substr($0, RSTART), "PASS") }
	match($0, /[^ ]+\.t \.+ skipped: /) { set(substr($0, RSTART), "SKIP") }
	/^[^ ]+\.t +\(Wstat: / { set($0, "FAIL") }
	function set(line, c) { sub(/ .*/, "", line); class[line] = c }
	END {
		n = split(files, list, "\n")
		for (i = 1; i <= n; i++) {
			c = class[list[i]]
			name = list[i]
			if (!sub(/^\.\.\//, "", name)) name = "t/" name
			print (c == "" ? "FAIL" : c) ": " name
		}
		print n " files"
	}'
