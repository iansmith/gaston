#!/bin/bash
# run.sh [NAME...]: applies each mutant of list.txt, or these, to the oracle
# commit in a worktree of its own and says which check of abicheck sees it:
# first the checks that list.txt names, with the sysroot of the base, then all.
# run.sh --old NAME...: these mutants TOGETHER under hostcheck and progtest: if
# neither differs, each of them is missed by both.
# Results: results/NAME, results/old.*. Call it without "heavy".
set -u -o pipefail
[ -z "${HEAVY:-}" ] || { echo "call this without heavy" >&2; exit 2; }
here=$(cd "$(dirname "$0")" && pwd)
state=$(dirname "$here") heavy=$(dirname "$state")/heavy
tree=${MUTANT_TREE:-/home/ubuntu/.t3/worktrees/gaston/arch-mutants}
bin=${MUTANT_BIN:-$state/frozen/bin} oracle=${MUTANT_ORACLE:-$(cat "$state/frozen/oracle")}
[ -n "$oracle" ] || exit 2
export PATH=$PATH:/usr/local/go/bin LC_ALL=C
exec 21>>"$here/lock"; flock 21
mkdir -p "$here/results"
cd "$tree" || exit 2
reset() { git checkout -q -- . ; }
[ -z "$(git status --porcelain)" ] || { echo "$tree is not clean"; git status --short; exit 2; }
trap reset EXIT
git checkout -q --detach "$oracle" || exit 2
base=$tree/build/mbase inst=$tree/build/minst

# The base of this tree: messages have its path. Made anew with a new oracle.
if [ "$(cat "$base/oracle" 2>/dev/null)" != "$oracle" ]; then
	rm -rf "$base" "$inst"; mkdir -p "$base" "$inst"
	go build -o "$inst/gaston" . || exit 2
	"$heavy" go run ./cmd/muslbuild -gaston "$inst/gaston" -out "$base/musl" -install "$inst/musl-sysroot" -j 4 >/dev/null || exit 2
	rm -rf "$base/musl"
	ln -s "$tree/libc" "$inst/libc"
	ln -s "$tree/third-party/picolibc/output/lib/libgastonc.a" "$inst/libgastonc.a"
	"$heavy" "$bin/abicheck" -installed "$inst" -j 4 -o "$base/abicheck.txt" | tail -n 1 || exit 2
	for c in hostcheck progtest; do
		[ $c = hostcheck ] && o=-o || o=-objects
		"$heavy" "$bin/$c" -j 4 $o "$base/$c.txt" >"$base/$c.log" 2>&1 || exit 2
	done
	echo "$oracle" >"$base/oracle"
fi

if [ "${1:-}" = --old ]; then
	shift
	for n in "$@"; do patch -s -p1 --no-backup-if-mismatch <"$here/$n.patch" || exit 2; done
	for c in hostcheck progtest; do
		[ $c = hostcheck ] && o=-o || o=-objects
		out=$here/results/old.$c.$1
		if "$heavy" "$bin/$c" -j 4 $o "$tree/build/m.$c.txt" >"$out.log" 2>&1; then
			diff "$base/$c.txt" "$tree/build/m.$c.txt" >"$out.diff"
			echo "$c: $(grep -c '^<' "$out.diff") lines differ with: $*"
		else
			echo "$c: FAILS with: $*: $(tail -n 2 "$out.log" | cut -c1-200)"
		fi
	done
	exit
fi

[ $# -gt 0 ] || set -- $(cut -f1 "$here/list.txt")
survivors=0
echo "# oracle ${oracle:0:12}, checker $bin/abicheck, sha256 $(sha256sum <"$bin/abicheck" | cut -c1-16)"
for n in "$@"; do
	IFS=$'\t' read -r _ hook only what < <(grep -P "^$n\t" "$here/list.txt")
	reset
	patch -s -p1 --no-backup-if-mismatch <"$here/$n.patch" || exit 2
	if ! go build -o "$inst/gaston" . 2>"$here/results/$n"; then
		echo "$n: DOES NOT COMPILE: $(tail -n 1 "$here/results/$n")"; continue
	fi
	found=
	for pat in "$only" .; do
		pat="^($pat)"; [ "$pat" != "^(.)" ] || pat=.
		if ! "$heavy" "$bin/abicheck" -installed "$inst" -j 4 -only "$pat" -o "$tree/build/m.txt" >"$here/results/$n.log" 2>&1; then
			found="the run fails: $(grep -v '^ ' "$here/results/$n.log" | tail -n 1 | cut -c1-160)"; break
		fi
		names=$("$bin/abicheck" -list | grep -E "$pat")
		diff <(awk -v names="$names" 'BEGIN { n = split(names, a, "\n"); for (i = 1; i <= n; i++) ok[a[i]] = 1 } $1 in ok' "$base/abicheck.txt") "$tree/build/m.txt" >"$here/results/$n"
		found=$(grep '^<' "$here/results/$n" | awk '{ c[$2]++ } END { for (k in c) printf "%s %d, ", k, c[k] }')
		[ -z "$found" ] || break
	done
	rm -f "$here/results/$n.log"
	[ -n "$found" ] || { found="SURVIVES"; survivors=$((survivors + 1)); }
	printf '%s\t%s\t%s\t%s\n' "$n" "$hook" "${found%, }" "$what" | tee "$here/results/$n.line"
done
echo "$survivors survive of $#"
[ $survivors = 0 ]
