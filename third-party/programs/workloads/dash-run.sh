# A session for a POSIX shell with nothing but its builtins and itself: the
# parser, the expansions, arithmetic, patterns, printf and test, redirection,
# pipes, traps and signals, options. Nothing printed depends on a process
# number, a time, the environment or the directory it runs in.
sh=$1

echo "== parameters"
v="hello world"; unset u; e=
echo "${v}" "${#v}" "${v%o*}" "${v%%o*}" "${v#*o}" "${v##*o}" "${v%"${v#?????}"}"
echo "${u:-default}" "${e:-empty}" "${e-set}" "${u:+alt}" "${v:+alt}" "${u-unset}" "${e:+x}|"
: ${u:=assigned} ${w=also}; echo "$u $w"
( : ${nothere:?is not set} ) 2>&1; echo "status $?"
( : ${e:?} ) 2>&1; echo "status $?"
set -- a "b c" d "" e
echo "$#" "$*" "$2" "${4:-fourth is empty}"
for a in "$@"; do printf '[%s]' "$a"; done; echo
for a in $*; do printf '[%s]' "$a"; done; echo
IFS=:; echo "$*"; set -- $(echo x::y:z:); unset IFS; echo "$# $3 $1 [$2]"
IFS=' :'; set -- $(echo 'p : q:r  s'); unset IFS; echo "$# $1$2$3$4"
set -- 1 2 3 4 5 6 7 8 9 10 11 12; echo "$10 ${10} ${12}"; shift 9; echo "$# $1"; shift; shift; echo "$*"
echo ~nosuchuser 'single $v' "double $v" \$v "a\\b" "tick \`" 'a'"b"c
x='*'; echo "$x"; echo $(echo nested $(echo deeper "$(echo deepest)")) `echo backquotes \`echo inner\``
q='a  b	c'; echo $q; echo "$q"; y=$q; echo "$y"
long=; i=0; while [ $i -lt 300 ]; do long="$long$i,"; i=$((i + 1)); done; echo "${#long} ${long#*298,}"
echo "line $LINENO"; f() { echo "in a function: $LINENO"; }; f
echo "$0 $# $? $-" | { read name rest; echo "${name##*/} $rest"; }

echo "== arithmetic"
i=7; j=3
echo $((i + j)) $((i - j)) $((i * j)) $((i / j)) $((i % j)) $((i << j)) $((i >> 1)) $((-i / j)) $((-i % j))
echo $((i > j)) $((i < j)) $((i >= 7)) $((i <= 6)) $((i == 7)) $((i != 7)) $((!i)) $((~i)) $((-i)) $((+i))
echo $((i & j)) $((i | 8)) $((i ^ j)) $((i && 0)) $((i || 0)) $((0 || 0)) $((i > j ? 100 : 200)) $((i < j ? 100 : j ? 300 : 400))
echo $((0x1f + 010 + 9)) $((2147483647 + 1)) $((1 << 40)) $((9223372036854775807)) $((-9223372036854775807 - 1))
echo $((9223372036854775807 + 1)) $((1 << 62 << 1)) $((0xffffffffffffffff)) $((123456789 * 987654321))
echo $((k = 5)) $((k += 3)) $((k -= 1)) $((k *= 6)) $((k /= 4)) $((k %= 7)) $((k <<= 4)) $((k >>= 2)) $((k |= 3)) $((k &= 6)) $((k ^= 15)) $k
echo $(( (i + j) * (i - j) )) $((i + j * i - j)) $((1 + 2 * 3 - 4 / 2 % 3)) $((2 * (3 + (4 - (5 * (6 - 7))))))
echo $((unsetvar + 1)) $((e + 1)) $(( $i$j + 1 )) $((i ? j : 1 / 0))
( echo $((1 / 0)) ) 2>&1; echo "status $?"
( echo $((1 +)) ) 2>&1; echo "status $?"
( n=abc; echo $((n + 1)); n=1x; echo $((n + 1)) ) 2>&1; echo "status $?"
a=0; b=1; n=0; while [ $n -lt 90 ]; do t=$((a + b)); a=$b; b=$t; n=$((n + 1)); done; echo "fib 90 = $a"
c=27; steps=0; while [ $c -ne 1 ]; do if [ $((c % 2)) -eq 0 ]; then c=$((c / 2)); else c=$((3 * c + 1)); fi; steps=$((steps + 1)); done; echo "collatz 27: $steps"
h=5381; for w in alpha beta gamma delta; do n=${#w}; h=$(( (h * 33 + n) & 0xffffffff )); done; echo "hash $h"

echo "== patterns"
for w in one two three four Five 6ix se-ven "ei ght" .nine '' '*' '[' 'a]'; do
	case $w in
	o*) echo "$w: starts with o" ;;
	*e) echo "$w: ends with e" ;;
	[[:upper:]]*) echo "$w: a capital" ;;
	[0-9]?[!a-w]) echo "$w: digit, any, not a to w" ;;
	*-*|*' '*) echo "$w: a dash or a space" ;;
	.[a-z]*) echo "$w: a dot" ;;
	'') echo "empty" ;;
	\*) echo "$w: a star" ;;
	[[]|a[]]) echo "$w: brackets" ;;
	f[!o]ur|f?ur) echo "$w: four" ;;
	*) echo "$w: another" ;;
	esac
done
p='t*'; case two in $p) echo "pattern from a variable";; esac; case 't*' in "$p") echo "quoted, it is literal";; esac
case abc in a[b-]c) echo "range with a dash";; esac; case 'a\c' in a\\c) echo "backslash";; esac
f=archive.tar.gz; echo "${f%.*} ${f%%.*} ${f#*.} ${f##*.} ${f%.[a-z][a-z]} ${f#[!.]*.}"
path=/usr/local/lib/libc.so.6; echo "${path##*/} ${path%/*} ${path#/*/} ${path%%/l*}"
star='a*b?c[d]'; echo "${star%\**}" "${star#*\?}" "${star##*[[]}" "${star%"*"*}"

echo "== control"
n=0; while [ $n -lt 6 ]; do n=$((n + 1)); [ $n -eq 2 ] && continue; [ $n -eq 5 ] && break; echo "n=$n"; done
until [ $n -le 0 ]; do n=$((n - 2)); done; echo "until $n"
for a in 1 2 3; do for b in x y z; do [ $b = y ] && continue 2; [ $a = 3 ] && break 2; echo "$a$b"; done; done
for a; do echo "never: no arguments"; done; set -- p q; for a; do echo "arg $a"; done
if false; then echo no; elif true; then echo "elif"; else echo no; fi
if ! false && { true || false; }; then echo "and-or"; fi
false || echo "or"; true && echo "and"; ! true; echo "not $?"; true && false || echo "chain"
{ echo grouped; echo "and redirected" >&2; } 2>&1
i=0; while :; do i=$((i + 1)); case $i in 3) continue;; 6) break;; esac; printf '%s ' $i; done; echo
while false; do :; done; echo "empty loop $?"

echo "== functions"
fact() { if [ $1 -le 1 ]; then echo 1; else echo $(($1 * $(fact $(($1 - 1))))); fi; }
echo "fact 15 = $(fact 15)"
scoped() { local loc=inner other; glob=changed; other=$#; echo "$loc $1 $other"; return 3; }
loc=outer; glob=before; scoped arg more; echo "status $? $loc $glob ${other-unset}"
ack() { if [ $1 -eq 0 ]; then r=$(($2 + 1)); elif [ $2 -eq 0 ]; then ack $(($1 - 1)) 1; else ack $1 $(($2 - 1)); ack $(($1 - 1)) $r; fi; }
ack 2 3; echo "ackermann 2 3 = $r"
opts() { local o; OPTIND=1; while getopts ":ab:c" o "$@"; do echo "opt $o ${OPTARG-}"; done; shift $((OPTIND - 1)); echo "rest $*"; }
opts -a -b value -c file1 file2; opts -ab joined -x -b; opts -- -a
redefined() { echo first; }; redefined; redefined() { echo second; }; redefined; unset -f redefined; redefined 2>/dev/null; echo "gone $?"
early() { for a in 1 2 3; do [ $a = 2 ] && return 7; echo "early $a"; done; }; early; echo "returned $?"
outer() { inner() { echo "inner sees $1 and $v2"; }; local v2=dynamic; inner "$@"; }; outer scope
depth() { [ $1 -ge 300 ] && { echo "depth $1"; return; }; depth $(($1 + 1)); }; depth 0

echo "== printf, echo, test"
printf '%s|%5s|%-5s|%.2s|%c|%%\n' str right left truncated char
printf '%d|%5d|%-5d|%05d|%+d|%x|%X|%o|%#x|%#o|%u\n' 42 42 42 42 42 255 255 8 255 8 42
printf '%d %d %d %d\n' 0x1f 010 -5 "'A"
printf '%.3f|%8.2f|%-8.1f|%e|%g|%g|%G\n' 3.14159265 2.71828 1.5 12345.678 0.0001 1e20 1e-10
printf '%s-%s\n' a b c d e; printf '%b|%s\n' 'tab\there\0101' 'tab\tnot'; printf 'no arguments\n'; printf '%5.1f%%\n' 99.44
printf '%d\n' notanumber 2>&1; echo "status $?"; printf '%d\n' 12abc 2>&1; echo "status $?"
printf '%s\n' "$(printf '%08.3f' -3.5)" "$(printf '%.0f %.0f %.0f' 0.5 1.5 2.5)" "$(printf '%i' 9223372036854775807)"
echo -n "no newline"; echo; echo 'escapes: a\tb\\c\0101\n'"second line"; echo 'stops here\cnot printed'; echo
[ -n "$v" ] && [ -z "$e" ] && [ "$v" = "hello world" ] && [ "$v" != x ] && [ abc \< abd ] && [ b \> a ] && echo "strings"
[ 10 -gt 9 ] && [ 9 -lt 10 ] && [ 5 -ge 5 ] && [ 5 -le 5 ] && [ 5 -eq 05 ] && [ 5 -ne 6 ] && [ -5 -lt 5 ] && echo "numbers"
[ ! -e /nonexistent/x ] && [ -d / ] && [ -e /dev/null ] && [ -c /dev/null ] && [ ! -f /dev/null ] && [ -r "$0" ] && [ -s "$0" ] && echo "files"
[ \( 1 -eq 1 -a 2 -eq 2 \) -o 3 -eq 4 ] && [ ! \( 1 -eq 2 \) ] && test -n x -a ! -n "" && echo "compound"
[ ] ; echo "empty test $?"; [ x ]; echo "one word $?"; [ "" ]; echo "empty word $?"; [ ! ]; echo "bang $?"; [ = = = ]; echo "equals $?"
[ 1 -eq x ] 2>&1; echo "status $?"; [ 1 -eq ] 2>&1; echo "status $?"; [ a b c d 2>&1; echo "status $?"

echo "== here documents and reading"
cat_() { while IFS= read -r line; do echo "> $line"; done; }
cat_ <<EOF1
expanded $v $((1 + 2)) $(echo command) \$v `echo old`
	tab kept \\ and a continued \
line
EOF1
cat_ <<-'EOF2'
	not expanded $v $(echo no) \
	EOF2
cat_ <<A; cat_ <<B
first document
A
second document
B
while IFS=: read -r name num rest; do echo "$num/$name/$rest"; done <<EOF3
alpha:1:x:y
beta:2:
:3
EOF3
read a b c <<EOF4
  one   two   three four
EOF4
echo "[$a][$b][$c]"
read -r raw <<'EOF5'
back\slash\
EOF5
echo "$raw"; read cooked <<'EOF6'
back\slash\
joined
EOF6
echo "$cooked"
read nothing < /dev/null; echo "read at the end $? [$nothing]"
big=$(i=0; while [ $i -lt 400 ]; do echo "a line of the here document, number $i"; i=$((i + 1)); done)
n=0; while read l; do n=$((n + ${#l})); done <<EOF7
$big
EOF7
echo "big document $n"

echo "== pipes and subshells"
echo "one two three" | while read a b c; do echo "$c $b $a"; done
(exit 7); echo "subshell $?"
( v=changed; echo "in subshell $v"; exit 3 ); echo "after $? $v"
{ echo first; echo second; } | { read x; read y; echo "$y then $x"; }
i=0; while [ $i -lt 3000 ]; do echo "line $i"; i=$((i + 1)); done | { n=0; while read l; do n=$((n + 1)); done; echo "piped $n lines"; }
echo a | { read x; echo "$x b"; } | { read x; echo "$x c"; } | { read x; echo "$x d"; }
false | true; echo "pipe status $?"; true | false; echo "pipe status $?"; ! true | false; echo "negated $?"
"$sh" -c 'echo "child got $# args: $2 in $0"; exit 5' name first second; echo "child status $?"
out=$("$sh" -c 'echo to stderr >&2; echo to stdout' 2>/dev/null); echo "captured: $out"
out=$("$sh" -c 'echo to stderr >&2; echo to stdout' 2>&1 >/dev/null); echo "captured: $out"
x=$(printf 'trailing newlines go\n\n\n'); echo "[$x]"; x=$(exit 9); echo "substitution status $?"
echo "$(echo "quotes $(echo "inside $(echo "quotes")")")" "$(case x in x) echo "case in a substitution";; esac)"
"$sh" -c 'read l; echo "stdin of a child: $l"' <<EOF8
handed down
EOF8
echo 'echo "a script on stdin: $1"' | "$sh" -s argument

echo "== files"
echo "written" > sh.out; echo "appended" >> sh.out
exec 3< sh.out; read l1 <&3; read l2 <&3; exec 3<&-; echo "$l1 $l2"
exec 4> sh.fd; echo "through fd 4" >&4; printf '%s\n' "and printf" >&4; exec 4>&-
{ read back; read more; } < sh.fd; echo "$back, $more"
exec 5<> sh.rw; echo "read and write" >&5; exec 5>&-; read rw < sh.rw; echo "$rw"
[ -f sh.out ] && [ -s sh.out ] && [ ! -d sh.out ] && [ sh.fd -nt sh.nosuch -o 1 -eq 1 ] && [ sh.out -ef ./sh.out ] && echo "tests ok"
: > sh.empty; [ -f sh.empty ] && [ ! -s sh.empty ] && echo "empty file"
for f in sh.o* sh.[ef]* sh.?? ./sh.r*; do echo "glob $f"; done; echo no-match-* 'sh.*' sh.\*
set -f; echo sh.*; set +f; set -- sh.*; echo "$# files"
( set -C; echo again > sh.out ) 2>&1; echo "noclobber $?"; ( set -C; echo forced >| sh.out ); read l < sh.out; echo "$l"
echo "to nowhere" > /nonexistent/dir/file; echo "status $?"
( exec < /nonexistent/file; echo "not reached" ) 2>&1; echo "status $?"
echo "duplicated" 2>&1 >&2 | { read l; echo "got $l"; } 2>&1
{ echo "out"; echo "err" >&2; } > sh.both 2>&1; while read l; do echo "both: $l"; done < sh.both
echo 'echo "sourced with $# and $v"; sourced=yes; return 4; echo "not reached"' > sh.inc; . ./sh.inc; echo "dot $? $sourced"
here=$PWD; cd /; echo "$PWD $(pwd)"; cd - > /dev/null; [ "$PWD" = "$here" ] && echo "back"; cd /nonexistent 2>&1; echo "status $?"
cd /dev/../dev/./; pwd; echo "$OLDPWD" | { read old; [ "$old" = "$here" ] && echo "OLDPWD is set"; }; cd -P .; cd "$here"
umask 027; umask; umask -S; umask 022

echo "== variables and commands"
readonly ro=fixed; ( ro=changed ) 2>&1; echo "readonly $? $ro"
export ex=exported; "$sh" -c 'echo "child sees ${ex-nothing} and ${v-nothing}"'; ex2=once "$sh" -c 'echo "for one command: $ex2"'; echo "${ex2-not kept}"
unset ex; "$sh" -c 'echo "after unset: ${ex-nothing}"'; v3=1 v4=2; echo "$v3$v4"
alias hi='echo aliased' twice='hi hi '
hi there; twice more; alias hi; unalias hi twice
hi 2>/dev/null; echo "unalias $?"
eval 'echo "eval $((6 * 7))"'; cmd='echo built; echo "in pieces"'; eval "$cmd"; eval "n1=1; n2=2"; echo $n1$n2
command -v echo; command -v fact; command -v if; command -v nosuchcommand; echo "status $?"
type echo fact if nosuchcommand 2>&1; echo "status $?"
echo() { command echo "wrapped: $*"; }; echo text; unset -f echo; echo text
nosuchcommand 2>&1; echo "status $?"; ./sh.out 2>&1; echo "status $?"; /nonexistent/program 2>&1; echo "status $?"
true; echo "$?"; false; echo "$?"; :; echo "$?"; (exit 300); echo "$?"
set -- "a b" c; set -- "$@" d; echo "$# $3"; set --; echo "$#"
PATH=/nonexistent; hash; command -V echo; PATH=/bin:/usr/bin

echo "== traps and signals"
trap 'echo "caught USR1"' USR1; kill -USR1 $$; trap; trap - USR1
trap 'echo "caught INT with $?"' INT; kill -s INT $$; trap - INT
trap 'echo "exit trap of subshell"' EXIT; ( trap 'echo "inner exit"' EXIT; exit 2 ); echo "status $?"; trap - EXIT
"$sh" -c 'trap "" TERM; kill -TERM $$; echo "TERM ignored"'; echo "status $?"
"$sh" -c 'trap "echo last words; exit 6" TERM; kill $$; echo "not reached"'; echo "status $?"
"$sh" -c 'kill -KILL $$' 2>/dev/null; s=$?; echo "killed child: $s $(kill -l $s)"
"$sh" -c 'trap "echo on exit" 0; echo body'; "$sh" -c 'trap "echo on exit of exit; exit 8" 0; exit 1'; echo "status $?"
for s in 1 2 3 9 15 137 143; do printf '%s ' $(kill -l $s); done; echo; kill -l | { n=0; while read l; do n=$((n + 1)); done; echo "$n lines of signals"; }
(i=0; while [ $i -lt 100000 ]; do i=$((i + 1)); done; exit 9) & p1=$!
(exit 4) & p2=$!
wait $p2; echo "second job $?"; wait $p1; echo "first job $?"; wait; echo "no jobs $?"
# The shell names the signal on stderr if the job is still there when wait
# asks for it, and says nothing if it has already seen it end: which of the
# two is a matter of time, so the message is not kept.
(while :; do :; done) & p3=$!; kill -TERM $p3; wait $p3 2>/dev/null; echo "terminated job $?"
(set -e; false; echo "not reached"); echo "errexit status $?"
(set -e; if false; then :; fi; false || true; ! false; echo "errexit spares conditions"); echo "status $?"
(set -u; echo "$undefined_variable") 2>&1; echo "nounset $?"
(set -x; : traced "$v"; i=$((1 + 1))) 2>&1
echo ': verbose; echo "read and run"' | "$sh" -v 2>&1
(set -o | while read name state; do case $name in errexit|noglob|nounset|xtrace) echo "$name $state";; esac; done)
(set -e -u -f; echo "flags $-" | { read w f; case $f in *e*f*u*|*e*u*f*|*f*e*u*|*f*u*e*|*u*e*f*|*u*f*e*) echo "$w has e, f and u";; esac; })
(eval 'if then fi') 2>&1; echo "syntax status $?"
(eval 'echo "unterminated') 2>&1; echo "syntax status $?"
(exec "$sh" -c 'echo "replaced by exec"; exit 11'); echo "status $?"
exit 42
