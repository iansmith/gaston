#!/bin/bash
# gate.sh [options] COMMIT: does the compiler of COMMIT make the bytes of the
# frozen base? Exit status 0 only if it does. design/multiarch-plan.md,
# section 4, is what this is for.
#
#   gate.sh COMMIT
#   gate.sh --args '--target=aarch64-linux-gnu' COMMIT     every gaston command
#           gets these arguments first, and has to give the same bytes
#   gate.sh --allow-paths 'why' COMMIT      a change of a file that the rule
#           below protects is no failure; the result says so in capitals
#   gate.sh --expect FILE COMMIT            FILE is a CHECK.diff of out/, which
#           somebody has read and wants: just that difference of that check is no
#           failure, and the result says so. One more or less line is. Again for
#           each check that has one
#   gate.sh --checks 'abicheck' COMMIT      some checks only: to look into a
#           difference. It never passes: the exit status is 3 at best
#   gate.sh --freeze COMMIT                 the oracle: builds the checkers of
#           COMMIT, runs each twice and keeps what they say as the base
#
# Call it as it is and not through "heavy": it takes a slot for each check when
# it has the tree. Two callers wait for each other here.
#
# The checkers are cmd/hostcheck, cmd/progtest -objects and cmd/abicheck, as
# binaries that were built once from the oracle commit, so that a commit cannot
# change what is compared. They build the compiler, and musl with it, from the
# tree that is checked out. The digests have the path of the tree in them,
# through __FILE__ and messages: so there is one tree, and one run at a time.
#
# The path rule: COMMIT may not change cmd/, testdata/, third-party/, .github/
# from where it left the history of the oracle commit. Baselines are in these.
# Changed and deleted *_test.go files are listed, for a person to look at.
#
# State, outside of git ($GATE_STATE):
#   gate.sh     this, of the oracle commit: the one to call
#   frozen/     oracle, bin/, base/, inputs.txt and SHA256SUMS over them
#   logs/       a file for each run
#   out/        the lists of runs that failed
#   results.txt a line for each run
#   lock        held during a run; holder says by whom
set -u -o pipefail
HEAVY_DIR=${HEAVY_DIR:-/home/ubuntu/.t3/worktrees/gaston-heavy}
STATE=${GATE_STATE:-$HEAVY_DIR/arch-gate}
TREE=${GATE_TREE:-/home/ubuntu/.t3/worktrees/gaston/gate}
JOBS=${GATE_JOBS:-4}
PROTECTED=(cmd testdata third-party .github)
ALL_CHECKS="abicheck hostcheck progtest"

usage() { sed -n '2,21p' "$0" >&2; exit 2; }
die() { echo "gate: $*" >&2; exit 2; }

args= allow= checks=$ALL_CHECKS mode=check commit=
declare -A expect
while [ $# -gt 0 ]; do
	case $1 in
	--args) [ $# -gt 1 ] || usage; args=$2; shift ;;
	--allow-paths) [ $# -gt 1 ] && [ -n "$2" ] || usage; allow=$2; shift ;;
	--checks) [ $# -gt 1 ] && [ -n "$2" ] || usage; checks=$2; shift ;;
	--expect)
		[ $# -gt 1 ] && [ -s "$2" ] || usage
		c=$(basename "$2" .diff)
		case " $ALL_CHECKS " in *" $c "*) expect[$c]=$(realpath "$2") ;; *) die "$2 is no CHECK.diff" ;; esac
		shift ;;
	--freeze) mode=freeze ;;
	-*) usage ;;
	*) [ -z "$commit" ] || usage; commit=$1 ;;
	esac
	shift
done
[ -n "$commit" ] || usage
for c in $checks; do
	case " $ALL_CHECKS " in *" $c "*) ;; *) die "there is no check $c" ;; esac
done
[ "$mode" = check ] || [ "$checks" = "$ALL_CHECKS" -a -z "$args$allow${expect[*]}" ] || die "--freeze takes no other option"
[ -z "${HEAVY:-}" ] || die "call this without 'heavy': it would hold a slot while it waits for the tree"
export PATH=$PATH:/usr/local/go/bin LC_ALL=C
unset GOFLAGS GOOS GOARCH GASTON_SYSROOT GASTON_RUNTIME GASTON_TARGET ${!GIT_@}
command -v go >/dev/null || die "no go"
sha=$(git -C "$TREE" rev-parse --verify --quiet "$commit^{commit}") || die "$commit is no commit"

mkdir -p "$STATE/logs" "$STATE/out" || exit 2
exec 20>>"$STATE/lock"
if ! flock -n 20; then
	echo "gate: waiting for the tree, which has $(cat "$STATE/holder" 2>/dev/null)"
	flock 20
fi
echo "$sha since $(date +%T), pid $$" >"$STATE/holder"
trap 'rm -f "$STATE/holder"; [ -z "${tmp:-}" ] || rm -rf "$tmp"' EXIT
trap 'exit 130' INT TERM

began=$(date +%s)
stamp=$(date +%Y%m%d-%H%M%S)
log=$STATE/logs/${sha:0:12}-$stamp.log
tmp=$(mktemp -d "$STATE/out/.run.XXXXXX") || exit 2
say() { echo "$*" | tee -a "$log"; }

# checkout puts the commit into the tree, which has to be clean: a change or a
# source file that somebody left there would be compiled.
checkout() {
	local dirt
	dirt=$(git -C "$TREE" status --porcelain) || die "$TREE is no checkout"
	[ -z "$dirt" ] || die "$TREE is not clean; look at it and clean it by hand:
$dirt"
	git -C "$TREE" checkout -q --detach "$sha" || die "cannot check $sha out"
	[ "$(git -C "$TREE" rev-parse HEAD)" = "$sha" ] || die "$TREE is not at $sha"
}

# inputs lists the files that the checkers read and git does not have: the
# corpora with digests, the sources of the programs with sizes. Something else
# that writes there would change what is compared, or stop it.
inputs() {
	(cd "$TREE" &&
		find third-party/conformance/corpus -name .git -prune -o -type f -print0 | sort -z | xargs -0 sha256sum &&
		find third-party/programs/src musl/ libc-test/ -name .git -prune -o -type f -printf '%s %p\n' | sort)
}

# run_check NAME FILE runs a checker in the tree and leaves its list in FILE.
run_check() {
	local t0 status path=$PATH
	t0=$(date +%s)
	# The shim gives every command the arguments of --args.
	[ -z "$args" ] || path=$tmp/shim:$PATH
	local -a cmd
	case $1 in
	hostcheck | abicheck) cmd=("$bin/$1" -j "$JOBS" -o "$2") ;;
	progtest) cmd=("$bin/progtest" -j "$JOBS" -objects "$2") ;;
	esac
	touch "$tmp/before"
	(cd "$TREE" && PATH=$path "$HEAVY_DIR/heavy" "${cmd[@]}") >>"$log" 2>&1
	status=$?
	# progtest leaves its programs there, 300 MB a run. Only what this run made.
	[ "$1" != progtest ] || find "$TREE/build/progtest" -mindepth 1 -maxdepth 1 -type d -name 'run.*' -newer "$tmp/before" -exec rm -rf {} +
	say "  $1: $(wc -l <"$2" 2>/dev/null || echo no) lines in $(($(date +%s) - t0)) s"
	[ $status = 0 ] || { say "  $1 FAILED with exit status $status; the log ends:"; tail -n 15 "$log" | cut -c1-300; return 1; }
	[ "$1" != abicheck ] || grep 'is not compared' "$log" | tail -n 1 | sed 's/^/    /'
	[ -s "$2" ]
}

# make_shim writes a go command that builds a gaston with the arguments in it:
# the checkers and muslbuild start the compiler by the name they gave it.
make_shim() {
	mkdir "$tmp/shim"
	printf '%s\n' "$args" >"$tmp/shim/args"
	cat >"$tmp/shim/go" <<-SHIM
		#!/bin/bash
		if [ \$# = 4 ] && [ "\$1 \$2 \$4" = "build -o ." ]; then
			$(command -v go) build -o "\$3.real" . || exit
			{
				printf '#!/bin/sh\nexec "%s.real" ' "\$3"
				cat "$tmp/shim/args" | tr '\n' ' '
				printf '"\$@"\n'
			} >"\$3"
			chmod +x "\$3"
			echo built >>"$tmp/shim/used"
			exit
		fi
		exec $(command -v go) "\$@"
	SHIM
	chmod +x "$tmp/shim/go"
}

if [ "$mode" = freeze ]; then
	say "gate: freezing $sha"
	checkout
	bin=$tmp/frozen/bin
	mkdir -p "$bin" "$tmp/frozen/base"
	for r in "$TREE"/third-party/conformance/corpus/*/; do
		[ "$(git -C "$r" status --porcelain --ignored)" = "?? .fetched" ] || die "$r is not what fetch.sh made"
	done
	inputs >"$tmp/frozen/inputs.txt" || exit 2
	for c in $ALL_CHECKS; do
		(cd "$TREE" && go build -o "$bin/$c" "./cmd/$c") || die "cannot build $c"
	done
	for c in $ALL_CHECKS; do
		for n in 1 2; do
			run_check $c "$tmp/$c.$n" || die "$c failed; see $log"
		done
		cmp "$tmp/$c.1" "$tmp/$c.2" || die "$c: two runs differ: $(diff "$tmp/$c.1" "$tmp/$c.2" | head -n 5 | cut -c1-300)"
		cp "$tmp/$c.1" "$tmp/frozen/base/$c.txt"
	done
	inputs | cmp - "$tmp/frozen/inputs.txt" || die "the checkers changed their inputs"
	echo "$sha" >"$tmp/frozen/oracle"
	(cd "$tmp/frozen" && sha256sum oracle inputs.txt bin/* base/* >SHA256SUMS) || exit 2
	if [ -e "$STATE/frozen" ]; then
		mv "$STATE/frozen" "$STATE/frozen.before-$stamp" || exit 2
		say "the frozen state before this is in $STATE/frozen.before-$stamp"
	fi
	mv "$tmp/frozen" "$STATE/frozen" || exit 2
	# By another name first: somebody may be running the one that is there.
	git -C "$TREE" show "$sha:cmd/abicheck/gate.sh" >"$STATE/.gate.sh" && chmod +x "$STATE/.gate.sh" && mv "$STATE/.gate.sh" "$STATE/gate.sh" || exit 2
	say "gate: frozen: $(wc -l "$STATE"/frozen/base/* | awk '{printf "%s%s %s", s, $1, $2; s=", "}' | sed "s,$STATE/frozen/base/,,g")"
	exit 0
fi

(cd "$STATE/frozen" && sha256sum --quiet -c SHA256SUMS) || die "the frozen state is not what it was"
bin=$STATE/frozen/bin
oracle=$(cat "$STATE/frozen/oracle")
bad= expected=
say "gate: $sha ($(git -C "$TREE" log -1 --format=%s "$sha" | cut -c1-80))"
say "  the oracle is ${oracle:0:12}${args:+; every command has $args}"

base=$(git -C "$TREE" merge-base "$oracle" "$sha") || die "$sha has no history in common with the oracle"
changed=$(git -C "$TREE" diff --no-renames --name-status "$base" "$sha" -- "${PROTECTED[@]}") || exit 2
if [ -n "$changed" ]; then
	say "  PROTECTED FILES CHANGED since ${base:0:12}:"
	echo "$changed" | sed 's/^/    /' | tee -a "$log"
	if [ -n "$allow" ]; then
		say "  ************************************************************"
		say "  THE PATH RULE IS OVERRIDDEN: $allow"
		say "  ************************************************************"
	else
		bad="$bad paths"
	fi
fi
tests=$(git -C "$TREE" diff --no-renames --name-status --diff-filter=a "$base" "$sha" -- '*_test.go') || exit 2
if [ -n "$tests" ]; then
	say "  TO REVIEW, existing test files that changed (D: deleted):"
	echo "$tests" | sed 's/^/    /' | tee -a "$log"
fi

checkout
if ! inputs | diff "$STATE/frozen/inputs.txt" - >"$tmp/inputs.diff"; then
	say "  THE INPUTS ARE NOT THOSE OF THE BASE, which says nothing about the commit:"
	head -n 10 "$tmp/inputs.diff" | cut -c1-300 | sed 's/^/    /' | tee -a "$log"
	bad="$bad inputs"
fi
[ -z "$args" ] || make_shim
for c in $checks; do
	new=$tmp/$c.txt
	if ! run_check $c "$new"; then
		bad="$bad $c"
		continue
	fi
	if [ -n "${expect[$c]:-}" ] && ! (set +o pipefail; diff "$STATE/frozen/base/$c.txt" "$new" | cmp -s - "${expect[$c]}"); then
		say "  $c does not have the difference that was expected"
		bad="$bad $c"
	elif [ -n "${expect[$c]:-}" ]; then
		say "  ************************************************************"
		say "  $c DIFFERS IN $(grep -c '^[<>]' "${expect[$c]}") LINES AS EXPECTED: ${expect[$c]}"
		say "  ************************************************************"
		expected="$expected $c: $(sha256sum <"${expect[$c]}" | cut -c1-12)"
		continue
	fi
	if ! cmp -s "$STATE/frozen/base/$c.txt" "$new"; then
		[ -n "${expect[$c]:-}" ] || bad="$bad $c"
		diff "$STATE/frozen/base/$c.txt" "$new" >"$tmp/$c.diff"
		say "  $c DIFFERS in $(grep -c '^<' "$tmp/$c.diff") lines of the base, $(grep -c '^>' "$tmp/$c.diff") of this; the first:"
		grep '^[<>]' "$tmp/$c.diff" | head -n 20 | cut -c1-400 | sed 's/^/    /' | tee -a "$log"
	fi
done
if [ -n "$args" ] && [ "$(wc -l <"$tmp/shim/used" 2>/dev/null || echo 0)" != "$(wc -w <<<"$checks")" ]; then
	say "  the arguments did not reach every compiler"
	bad="$bad args"
fi

took="$(($(date +%s) - began)) s"
notes="${args:+ [args: $args]}${allow:+ [PATH RULE OVERRIDDEN: $allow]}${expected:+ [EXPECTED DIFFERENCES:$expected]}${tests:+ [test files to review: $(wc -l <<<"$tests")]}"
status=0 verdict=PASS
if [ -n "$bad" ]; then
	status=1 verdict="FAIL ($(echo $bad))"
	for c in $checks; do
		[ ! -e "$tmp/$c.diff" ] || { mkdir -p "$STATE/out/${sha:0:12}-$stamp" && mv "$tmp/$c.txt" "$tmp/$c.diff" "$STATE/out/${sha:0:12}-$stamp/"; }
	done
	[ ! -d "$STATE/out/${sha:0:12}-$stamp" ] || say "  the lists are in $STATE/out/${sha:0:12}-$stamp"
elif [ "$checks" != "$ALL_CHECKS" ]; then
	status=3 verdict="NO DIFFERENCE, BUT ONLY $checks RAN"
fi
say "gate: $verdict: $sha in $took$notes"
echo "$(date '+%F %T') $verdict $sha $took$notes" >>"$STATE/results.txt"
say "  log: $log"
exit $status
