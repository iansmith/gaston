# The test step of cmd/buildsys's guile package, read by sh in the directory of
# the build with make's -j as its argument: "make check", all of it: the C
# programs and scripts of test-suite/standalone, and the files of test-suite,
# each in a Guile of its own. One line for each of them in the form that
# cmd/buildsys reads, "CLASS: name", and one for each single test of a file that
# fails, "FAIL: file/test". A program that make's output does not mention fails.
# The status is that of the filter: the tests that fail are in the baseline.
make -k "$1" check </dev/null >check.log 2>&1
sed 's/^/  /' check.log
{
	for d in test-suite/standalone test-suite; do
		for t in $(make -s --no-print-directory -C $d \
			--eval='buildsys-list: ; @printf "%s\n" $(TEST_LOGS)' buildsys-list); do
			t=${t%.log}
			echo "file $d $t"
			cat "$d/$t.trs" 2>/dev/null
		done
	done
} | awk '
	function done() {
		if (name == "") return
		if (class == "") class = failed ? "FAIL" : passed ? "PASS" : skipped ? "SKIP" : "FAIL"
		printf "  %s: %d pass, %d fail, %d skipped, %d expected failures\n", name, passed, failed, skipped, expected
		print class ": " name
		files++; tests += passed + failed + skipped + expected
	}
	$1 == "file" && NF == 3 {
		done()
		name = $2 "/" $3; class = ""; passed = failed = skipped = expected = 0
		sub(/^test-suite\//, "", name)
		next
	}
	$1 == ":global-test-result:" && $2 != "PASS" { class = $2 == "SKIP" ? "SKIP" : "FAIL" }
	$1 == ":test-result:" {
		if ($2 == "PASS") passed++
		else if ($2 == "SKIP") skipped++
		else if ($2 == "XFAIL") expected++
		else {
			failed++
			if (NF > 2) {
				test = $0
				sub(/^[^ ]+ [^ ]+ /, "", test)
				gsub(/[^A-Za-z0-9_.+*\/<>=?!-]+/, "_", test)
				print $2 ": " name "/" substr(test, 1, 100)
			}
		}
	}
	END { done(); print "  " tests " single tests"; print files " files" }'
