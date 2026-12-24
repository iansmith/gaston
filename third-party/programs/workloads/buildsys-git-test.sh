# The test step of cmd/buildsys's git package, read by sh in the directory of
# the build with make's -j as its argument: git's unit tests and a slice of
# the scripts of t/, with one line for each in the form that cmd/buildsys
# reads, "CLASS: name". A script passes if it ran tests and none failed, and
# is skipped if it ran none (it found that something it needs is not there).
# What it counted is in the line after it, for the comparison with the
# reference build. The status is that of the last command: the scripts that
# fail are in the baseline.
#
# The slice is chosen by number and by subject, not by result:
#   - every script of t0 (the basics and the helpers that test git's own
#     data structures) and of t1 (object storage, the index, config, refs);
#   - of t2 to t7 (checkout, add, rebase, diff, apply, packs, transport
#     between local repositories, revision walking, merges, porcelain) the
#     scripts whose number ends in 0, and the ones named below, which are the
#     large ones of their subject.
# Left out: the other scripts of t2 to t7, for the time; t8 (blame, annotate)
# and t9 (CVS, Subversion, p4, the shell prompt, fast-import), most of which
# need Perl or a server. t/unit-tests/bin/t-basic is not run by itself: it
# fails on purpose, and t0080 checks how.
jobs=${1#-j}
cd t || exit 1
rm -rf test-results "trash directory".*
named='
t2200-add-update t3200-branch t3404-rebase-interactive t3701-add-interactive
t4001-diff-rename t4013-diff-various t4014-format-patch t4015-diff-whitespace
t4018-diff-funcname t4034-diff-words t4202-log t5302-pack-index
t5303-pack-corruption-resilience t5318-commit-graph t5319-multi-pack-index
t5601-clone t6002-rev-list-bisect t6006-rev-list-format t7001-mv t7004-tag
'
scripts=$({
	ls t[01][0-9][0-9][0-9]-*.sh t[2-7][0-9][0-9]0-*.sh | sed 's/\.sh$//'
	printf '%s\n' $named
} | sort -u)
total=0
for unit in unit-tests/bin/t-*; do
	case $unit in */t-basic | *.out) continue ;; esac
	if "$unit" >"$unit.out" 2>&1; then class=PASS; else class=FAIL; fi
	echo "$class: $unit"
	echo "# $unit: $(grep -c '^ok ' "$unit.out") ok, $(grep -c '^not ok ' "$unit.out") not ok"
	total=$((total + 1))
done
printf '%s\n' $scripts | xargs -P "${jobs:-1}" -I '{}' sh -c '
	start=$(date +%s)
	sh ./{}.sh >{}.out 2>&1
	echo "$? $(($(date +%s) - start))" >{}.status'
for script in $scripts; do
	read -r status seconds <"$script.status"
	counts=test-results/$script.counts
	tests=0 passed=0 failed=0 broken=0 fixed=0
	if [ -f "$counts" ]; then
		while read -r key value; do
			case $key in
			total) tests=$value ;; success) passed=$value ;; failed) failed=$value ;;
			broken) broken=$value ;; fixed) fixed=$value ;;
			esac
		done <"$counts"
	fi
	skipped=$((tests - passed - failed - broken - fixed))
	if [ "$status" != 0 ] || [ "$failed" != 0 ] || [ ! -f "$counts" ]; then
		class=FAIL
	elif [ "$tests" = 0 ]; then
		class=SKIP
	else
		class=PASS
	fi
	echo "$class: $script"
	echo "# $script: $tests tests, $passed passed, $failed failed, $skipped skipped, $broken known breakages, $fixed fixed; status $status"
	echo "#time $script ${seconds}s"
	[ "$class" != FAIL ] || grep '^not ok ' "$script.out" | sed 's/^/#   /'
	total=$((total + 1))
done
echo "$total scripts"
