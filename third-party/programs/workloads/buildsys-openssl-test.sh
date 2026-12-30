# The test step of cmd/buildsys's openssl package, read by sh in the directory
# of the build with make's -j as its argument: a slice of OpenSSL's test
# recipes, run by its own harness (test/run_tests.pl, as "make test" runs
# it), with one line for each recipe in the form that cmd/buildsys reads,
# "CLASS: name". A recipe that the harness neither passes nor skips fails.
# The status is that of the filter: the recipes that fail are in the baseline.
#
# The slice is chosen by the number of the recipe, which is its subject, and
# not by result:
#   - 00 to 06: the test framework, the internal tests (ASN.1, bn, chacha,
#     poly1305, curve448, modes, siphash, sm2/3/4, namemap, the property
#     parser), ASN.1 and PEM coding, BIO, params, providers, the ciphers;
#   - 10: bntest on its data files, and exptest;
#   - 15: the public-key algorithms (dh, dsa, ec, ecdsa, rsa, oaep, pss);
#   - 30: EVP (evp_test on its data files, evp_extra_test, the KDFs, fetching);
#   - 90-test_sslapi by name: TLS, client and server in one process.
# Left out of those: of 15 the recipes that generate keys and parameters with
# the command line tool (gen*, *param, mp_rsa), whose time is the search for
# primes. Left out altogether, for the time: 20 and 25 (the command line tool
# on certificates and requests), 60 to 71 (X.509 verification, and TLS through
# the proxy that is written in Perl), 80 (CA, CMS, OCSP, and ssl_new, which is
# TLS again), the rest of 90 and 95 to 99.
jobs=${1#-j}
recipes=$(ls test/recipes | sed -n 's/\.t$//p' |
	grep -E '^(0[0-6]|10|15|30)-test_|^90-test_sslapi$' |
	grep -Ev '^15-test_(gen.*|.*param|mp_rsa)$')
names=$(printf '%s\n' $recipes | sed 's/^[0-9]*-//')
SRCTOP=. BLDTOP=. PERL=perl EXE_EXT= HARNESS_JOBS="${jobs:-1}" perl test/run_tests.pl $names </dev/null 2>&1 |
	awk -v recipes="$(echo $recipes)" '
	{ print }
	# The line of a recipe may follow, on the same line, what a failing one
	# wrote meanwhile.
	match($0, /[0-9][0-9]-test_[A-Za-z0-9_]+\.t \.+ ok$/) { set(substr($0, RSTART), "PASS") }
	match($0, /[0-9][0-9]-test_[A-Za-z0-9_]+\.t \.+ skipped: /) { set(substr($0, RSTART), "SKIP") }
	/^[0-9][0-9]-test_[A-Za-z0-9_]+\.t +\(Wstat: / { set($0, "FAIL") }
	function set(line, c) { sub(/\.t .*/, "", line); class[line] = c }
	END {
		n = split(recipes, list, " ")
		for (i = 1; i <= n; i++) {
			c = class[list[i]]
			print (c == "" ? "FAIL" : c) ": " list[i]
		}
		print n " recipes"
	}'
