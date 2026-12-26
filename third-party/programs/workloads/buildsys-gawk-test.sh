# The test step of cmd/buildsys's gawk package, read by sh in the directory of
# the build with make's -j as its argument: "make check", with one line for each
# test in the form that cmd/buildsys reads, "CLASS: name". gawk's makefile
# prints the name of a test before it, and a test that fails leaves its output
# in test/_NAME. One that did not start is skipped: those of a list that the
# makefile found this gawk or this machine not to be made for. The status is
# that of the filter: the tests that fail are in the baseline.
make -k "$1" check </dev/null 2>&1 | tee check.log
{ cat test/Makefile; cat <<'EOF'
buildsys-list:
	@printf '%s\n' $(BASIC_TESTS) $(UNIX_TESTS) $(GAWK_EXT_TESTS) $(ARRAYDEBUG_TESTS) \
		$(LOCALE_CHARSET_TESTS) $(SHLIB_TESTS) $(MPFR_TESTS) $(MACHINE_TESTS) $(NEED_PMA)
EOF
} > test/buildsys.mk
names=$(make -s --no-print-directory -C test -f buildsys.mk buildsys-list | sort -u)
n=0
for name in $names; do
	n=$((n + 1))
	if ! grep -qxF "$name" check.log; then
		echo "SKIP: $name"
	elif [ -e "test/_$name" ]; then
		echo "FAIL: $name"
	else
		echo "PASS: $name"
	fi
done
echo "$n tests"
