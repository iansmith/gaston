#!/usr/bin/env bash
# Shows that eight libc-test failures of the gaston-built musl come from a
# 53-bit long double (-mlong-double-64) and not from the compiler: gcc gives
# the same results from the same C code.
#
# (a) math/{acosh,asinh,erfc,exp2,lgamma,pow,tgamma}l: with LDBL_MANT_DIG == 53
#     these tests run the tables of the double tests through functions that call
#     the double ones. The double tests tolerate the known deviations of musl
#     (they print them with an "X"), the long double tests do not. Every
#     deviation that gaston prints for the long double function has to be in the
#     log of the double test of the gcc-built musl.
# (b) functional/strtod: hexfloat() in musl's floatscan.c is built with gcc
#     after replacing long double by double, and has to return the two values
#     that gaston returns, which differ from the correct ones.
#
# Run it after third-party/musl/fetch.sh, third-party/musl/reference.sh and
# "go run ./cmd/libctest", whose logs it reads. Exit status 0: all of this holds.
set -euo pipefail
export LC_ALL=C

ROOT=$(cd "$(dirname "$0")/../../.." && pwd)
REF=$ROOT/build/musl-ref/logs/run1
GASTON=$ROOT/build/libctest/pure/logs
TMP=$(mktemp -d)
trap 'rm -rf "$TMP"' EXIT
bad=0

die() { echo "ld64.sh: $*" >&2; exit 2; }
[ -d "$REF" ] || die "no reference logs: run third-party/musl/reference.sh"
[ -d "$GASTON" ] || die "no gaston logs: run go run ./cmd/libctest"

# deviations LOG FUNCTION: one line per deviation, with table position,
# rounding mode, argument, result and flags or error, and without the "X" and
# the l of the function's name.
deviations() {
	{ grep -E '^(X )?src/math/' "$1" || true; } | sed -E "s/^X //; s/\\b${2}l\\(/$2(/" | sort -u
}

echo "== (a) long double math tests: deviations also in gcc's log of the double test"
for f in acosh asinh erfc exp2 lgamma pow tgamma; do
	[ -f "$GASTON/math/${f}l.log" ] && [ -f "$REF/math/$f.log" ] || die "no log for $f"
	deviations "$GASTON/math/${f}l.log" $f > "$TMP/l"
	deviations "$REF/math/$f.log" $f > "$TMP/ref"
	n=$(wc -l < "$TMP/l")
	new=$(comm -23 "$TMP/l" "$TMP/ref" | tee "$TMP/new" | wc -l)
	echo "math/${f}l: $((n - new)) of $n"
	if [ "$n" -eq 0 ]; then
		echo "  gaston printed none: this test no longer fails for this reason"
		bad=1
	elif [ "$new" -ne 0 ]; then
		sed 's/^/  only gaston: /' "$TMP/new"
		bad=1
	fi
done

echo "== (b) hexfloat() of floatscan.c with a 53-bit long double, built with gcc"
{
	cat <<'C'
#include <errno.h>
#include <float.h>
#include <limits.h>
#include <math.h>
#include <stdint.h>
#include <stdio.h>
struct text { const char *s; int i; };
#define FILE struct text
#define shgetc(f) ((f)->s[(f)->i] ? (f)->s[(f)->i++] : ((f)->i++, -1))
#define shunget(f) ((f)->i--)
#define shlim(f, x) ((void)0)
C
	# scanexp and hexfloat, each up to its closing brace
	awk '/^static .*(scanexp|hexfloat)\(FILE/ { on = 1 } on { print } /^}/ { on = 0 }' \
		"$ROOT/musl/src/internal/floatscan.c" |
		sed -E 's/long double/double/g; s/\bLDBL_/DBL_/g; s/\b(copysign|scalbn|fabs|fmod)l\b/\1/g'
	cat <<'C'
int main(void)
{
	/* the digits after "0x", the correct value and the value gaston returns */
	static const struct { const char *s; double right, gaston; } t[] = {
		{ "1.111111111111281", 0x1.1111111111113p0, 0x1.1111111111112p0 },
		{ "1.11111111111111", 0x1.1111111111111p0, 0x1.1111111111112p0 },
	};
	int i, bad = 0;
	for (i = 0; i < 2; i++) {
		struct text f = { t[i].s, 0 };
		double y = hexfloat(&f, DBL_MANT_DIG, DBL_MIN_EXP - DBL_MANT_DIG, 1, 1);
		printf("0x%s: correct %a, gcc-built musl %a, gaston-built musl %a\n",
			t[i].s, t[i].right, y, t[i].gaston);
		bad |= y != t[i].gaston;
	}
	return bad;
}
C
} > "$TMP/hexfloat.c"
gcc -std=gnu11 -O0 -ffp-contract=off -frounding-math -w -o "$TMP/hexfloat" "$TMP/hexfloat.c" -lm
"$TMP/hexfloat" || bad=1
for v in '0x1.111111111111281") want 0x1.1111111111113p+0 got 0x1.1111111111112p+0' \
	'0x1.11111111111111") want 0x1.1111111111111p+0 got 0x1.1111111111112p+0'; do
	grep -qF -- "$v" "$GASTON/functional/strtod.log" || { echo "not in gaston's strtod log: $v"; bad=1; }
done
n=$(grep -c '^src/functional/strtod' "$GASTON/functional/strtod.log" || true)
echo "functional/strtod: gaston's log has $n errors, 2 expected"
[ "$n" -eq 2 ] || bad=1

[ "$bad" -eq 0 ] && echo "all as described" || echo "NOT as described"
exit "$bad"
