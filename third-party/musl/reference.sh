#!/usr/bin/env bash
# Build the gcc reference oracle: pristine musl 1.2.5 (static only) and
# libc-test against it, run every static test RUNS times, and write the
# committed results under third-party/musl/reference/.
#
# known-flaky.txt lists tests forced to FLAKY. Environment: RUNS (default 3), TIMEOUT (seconds per test, default 30),
# JOBS (default nproc). Everything is built and run under build/musl-ref/.
set -euo pipefail
export LC_ALL=C
unset CC CFLAGS CPPFLAGS LDFLAGS LDLIBS CROSS_COMPILE REALGCC MAKEFLAGS MFLAGS

ROOT=$(cd "$(dirname "$0")/../.." && pwd)
HERE=$ROOT/third-party/musl
OUT=$HERE/reference
REF=$ROOT/build/musl-ref
SRC=$REF/musl-src		# pristine, unpacked from the verified tarball
MB=$REF/musl-build
SYSROOT=$REF/sysroot
LT=$REF/libc-test		# copy of libc-test at the pinned commit
B=$REF/tests
LOGS=$REF/logs
RUNS=${RUNS:-3}
TIMEOUT=${TIMEOUT:-30}
JOBS=${JOBS:-$(nproc)}

die() { echo "reference.sh: $*" >&2; exit 1; }
start=$(date +%s)
[ "$RUNS" -ge 3 ] || die "RUNS must be at least 3"

"$HERE/fetch.sh"

rm -rf "$REF"
mkdir -p "$SRC" "$MB" "$LT" "$B/common" "$LOGS" "$OUT"

# --- musl -------------------------------------------------------------------
tar -xzf "$ROOT"/build/dl/musl-1.2.5.tar.gz -C "$SRC" --strip-components=1

echo "== building musl"
(
	cd "$MB"
	"$SRC/configure" --prefix="$SYSROOT" --disable-shared --enable-wrapper=gcc CC=gcc
	make -j"$JOBS"
	make install
) >"$LOGS/musl-build.log" 2>&1 || die "musl build failed, see $LOGS/musl-build.log"

# Object list from musl's own Makefile variables, mapped back to sources.
make -s -C "$MB" --eval='print-objs: ; @printf "%s\n" $(AOBJS) $(CRT_OBJS)' print-objs >"$REF/objs.txt"
: >"$REF/sources.txt"
while read -r obj; do
	stem=${obj#obj/}
	stem=${stem%.*}
	found=
	for ext in c s S; do
		if [ -f "$SRC/$stem.$ext" ]; then
			[ -z "$found" ] || die "two sources for $obj"
			found=$stem.$ext
		fi
	done
	[ -n "$found" ] || die "no source for $obj"
	echo "$found" >>"$REF/sources.txt"
done <"$REF/objs.txt"
# The list must agree with what is actually in the archive.
# (With a PIE-default gcc, AOBJS is the .lo, i.e. -fPIC, form of LIBC_OBJS.)
cmp -s <(grep -v '^obj/crt/' "$REF/objs.txt" | sed 's|.*/||' | sort) \
	<(ar t "$SYSROOT/lib/libc.a" | sort) || die "libc.a members differ from AOBJS"
sort "$REF/sources.txt" >"$OUT/libc-objects.txt"
nm -g --defined-only "$SYSROOT/lib/libc.a" |
	awk 'NF == 3 { print $3, $2 }' | sort -u >"$OUT/libc-symbols.txt"
nm -S -t d -g --defined-only "$SYSROOT/lib/libc.a" |
	awk 'NF == 4 && $3 !~ /[TW]/ { print $4, $2 + 0 }' | sort -u >"$OUT/libc-object-sizes.txt"

# --- libc-test --------------------------------------------------------------
git -C "$ROOT/libc-test" archive HEAD | tar -x -C "$LT"
cp "$LT/config.mak.def" "$LT/config.mak"

# math tests are dynamic-only upstream; build them static like the rest. The
# BINS_TEMPL overrides restrict every suite to its static binaries, and leave
# alone the .mk files that declare a test dynamic-only.
ltmake() {
	make -C "$LT" B="$B" CC="$SYSROOT/bin/musl-gcc" AR=ar RANLIB=ranlib \
		functional.BINS_TEMPL=bin-static.exe \
		regression.BINS_TEMPL=bin-static.exe \
		math.BINS_TEMPL=bin-static.exe \
		musl.BINS_TEMPL=bin-static.exe \
		'api/main-static.OBJS=$(api.OBJS)' "$@"
}

ltmake -s --eval='print-bins: ; @printf "%s\n" $(filter %-static.exe,$(BINS))' print-bins >"$REF/bins.txt"
ltmake -s --eval='print-api: ; @printf "%s\n" $(api.OBJS)' print-api >"$REF/api-objs.txt"
mapfile -t BINS <"$REF/bins.txt"
mapfile -t APIOBJS <"$REF/api-objs.txt"

echo "== building libc-test (${#BINS[@]} static binaries, ${#APIOBJS[@]} api objects)"
{
	ltmake -j"$JOBS" "$B/common/libtest.a"
	ltmake "$B/common/runtest-static.exe"
	ltmake -k -j"$JOBS" "${BINS[@]}" "${APIOBJS[@]}"
	# api/main links every api object; its prerequisites are built above.
	ltmake "$B/api/main-static.exe"
} >"$LOGS/libc-test-build.log" 2>&1 || die "libc-test build failed, see $LOGS/libc-test-build.log"
RUNTEST=$B/common/runtest-static.exe
[ -x "$RUNTEST" ] || die "runtest did not build"

# --- run --------------------------------------------------------------------
: >"$REF/buildfail.txt"
: >"$REF/compiled.txt"
: >"$REF/runnable.txt"
for exe in "${BINS[@]}" "$B/api/main-static.exe"; do
	name=${exe#"$B"/}
	name=${name%-static.exe}
	if [ -x "$exe" ]; then
		echo "$name" >>"$REF/runnable.txt"
	else
		echo "$name BUILDFAIL" >>"$REF/buildfail.txt"
	fi
done
# The other api/ entries are compile-only checks.
for obj in "${APIOBJS[@]}"; do
	name=${obj#"$B"/}
	name=${name%.o}
	[ "$name" = api/main ] && continue
	if [ -f "$obj" ]; then
		echo "$name PASS" >>"$REF/compiled.txt"
	else
		echo "$name BUILDFAIL" >>"$REF/buildfail.txt"
	fi
done

# run_one <run number> <suite/name>: prints "<suite/name> <result>".
run_one() {
	local run=$1 name=$2 dir=$REF/run/$1/$2 log=$LOGS/run$1/$2.log res
	mkdir -p "$dir" "$(dirname "$log")"
	if (cd "$dir" && env -i PATH=/usr/bin:/bin HOME="$dir" \
		"$RUNTEST" -t "$TIMEOUT" "$B/$name-static.exe" </dev/null >"$log" 2>&1); then
		res=PASS
	elif grep -q '\[timed out\]' "$log"; then
		res=TIMEOUT
	else
		res=FAIL
	fi
	echo "$name $res"
}
export -f run_one
export REF LOGS B RUNTEST TIMEOUT

for run in $(seq "$RUNS"); do
	echo "== run $run of $RUNS"
	xargs -P "$JOBS" -I{} bash -c 'run_one "$@"' _ "$run" {} <"$REF/runnable.txt" >"$REF/result$run.raw"
	sort "$REF/result$run.raw" "$REF/buildfail.txt" "$REF/compiled.txt" >"$REF/result$run.txt"
done

# A test whose result differs between runs is FLAKY, as is one listed in
# known-flaky.txt.
grep -v '^#' "$HERE/known-flaky.txt" >"$REF/known-flaky.txt"
cat "$REF"/result[0-9]*.txt | sort -u |
	awk 'NR == FNR { flaky[$1] = 1; next }
		{ n[$1]++; r[$1] = $2 }
		END { for (t in n) print t, (n[t] > 1 || t in flaky ? "FLAKY" : r[t]) }' \
		"$REF/known-flaky.txt" - |
	sort >"$OUT/libc-test-static.txt"
while read -r name; do
	grep -q "^$name " "$OUT/libc-test-static.txt" || die "known-flaky.txt names no test: $name"
done <"$REF/known-flaky.txt"

expected=$((${#BINS[@]} + ${#APIOBJS[@]}))
[ "$(wc -l <"$OUT/libc-test-static.txt")" -eq "$expected" ] || die "result count differs from $expected"

echo "== results"
awk '{ split($1, p, "/"); c[p[1] " " $2]++; t[$2]++ }
	END { for (k in c) print k, c[k]; for (k in t) print "total", k, t[k] }' "$OUT/libc-test-static.txt" | sort
echo "== not passing"
grep -v ' PASS$' "$OUT/libc-test-static.txt" || true
echo "== done in $(($(date +%s) - start))s"
