# A session for a Korn shell with nothing but its builtins and itself:
# expansion, arithmetic, control flow, functions, arrays, here documents,
# pipes, subshells, redirection, traps and signals, jobs. Nothing printed
# depends on a process number, a time or the directory it runs in.
sh=$1

echo "== expansion"
v="hello world"; unset u; e=
echo "${v}" "${#v}" "${v%o*}" "${v%%o*}" "${v#*o}" "${v##*o}"
echo "${u:-default}" "${e:-empty}" "${e-set}" "${u:+alt}" "${v:+alt}"
: ${u:=assigned}; echo "$u"
set -- a "b c" d
echo "$#" "$*" "$2"; for a in "$@"; do echo "[$a]"; done
IFS=:; set -- $(echo x:y:z); unset IFS; echo "$# $3 $1"
echo ~nosuchuser 'single $v' "double $v" \$v "a\\b"
x='*'; echo "$x" ; echo $(echo nested $(echo deeper)) `echo backquotes`

echo "== arithmetic"
i=7; j=3
echo $((i + j)) $((i / j)) $((i % j)) $((i << j)) $((i > j && j)) $((i == 7 ? 100 : 200))
echo $((0x1f + 010)) $((-i * -j)) $((~i & 0xff)) $((i ^ j)) $((2147483647 + 1)) $((1 << 40))
let k=i*j+1 "m = k / 2"; echo $k $m
typeset -i n=5; n=n*n; echo $n
typeset -i16 hex=255; echo $hex; typeset -Z5 pad=42; echo $pad; typeset -u up=shout; echo $up
typeset -L3 left=abcdef; typeset -R3 right=abcdef; echo "$left|$right"

echo "== control"
for w in one two three; do
	case $w in
	o*) echo "$w starts with o" ;;
	*e) echo "$w ends with e" ;;
	*) echo "$w is another" ;;
	esac
done
n=0; while [ $n -lt 5 ]; do n=$((n + 1)); [ $n -eq 2 ] && continue; [ $n -eq 4 ] && break; echo "n=$n"; done
until [ $n -le 0 ]; do n=$((n - 2)); done; echo "until $n"
if [[ abc = a* && 3 -lt 10 && -n $v && ! -e /nonexistent/x ]]; then echo "[[ ok"; fi
[[ $v = *wor* ]] && echo matched; [[ aa < ab ]] && echo ordered
select_test() { false || echo "or"; true && echo "and"; ! false && echo "not"; }; select_test

echo "== functions"
fact() { if [ $1 -le 1 ]; then echo 1; else echo $(($1 * $(fact $(($1 - 1))))); fi; }
echo "fact 10 = $(fact 10)"
function scoped { typeset loc=inner; glob=changed; echo "$loc $1 $#"; return 3; }
loc=outer; glob=before; scoped arg more; echo "status $? $loc $glob"
fib() { typeset a=0 b=1 t n=$1; while [ $n -gt 0 ]; do t=$((a + b)); a=$b; b=$t; n=$((n - 1)); done; echo $a; }
echo "fib 50 = $(fib 50)"
opts() { typeset o; OPTIND=1; while getopts "ab:c" o "$@"; do echo "opt $o ${OPTARG:-}"; done; shift $((OPTIND - 1)); echo "rest $*"; }
opts -a -b value -c file1 file2

echo "== arrays"
set -A arr zero one two three
arr[7]=seven
echo "${arr[2]} ${#arr[*]} ${arr[*]} ${arr[7]}"
i=0; sum=0; while [ $i -lt 100 ]; do sq[$i]=$((i * i)); sum=$((sum + sq[i])); i=$((i + 1)); done; echo "squares $sum ${sq[99]}"

echo "== here documents and reading"
cat_() { while IFS= read -r line; do echo "> $line"; done; }
cat_ <<EOF1
expanded $v $((1 + 2))
	tab kept
EOF1
cat_ <<-'EOF2'
	not expanded $v
	EOF2
while IFS=: read -r name num rest; do echo "$num/$name/$rest"; done <<EOF3
alpha:1:x:y
beta:2:
EOF3
print -r -- "print -r \n stays" ; print "print\ttab"; print -n "no newline"; echo

echo "== pipes and subshells"
echo "one two three" | while read a b c; do echo "$c $b $a"; done
(exit 7); echo "subshell $?"
( v=changed; echo "in subshell $v" ); echo "after $v"
{ echo first; echo second; } | { read x; read y; echo "$y then $x"; }
i=0; while [ $i -lt 2000 ]; do echo "line $i"; i=$((i + 1)); done | { n=0; while read l; do n=$((n + 1)); done; echo "piped $n lines"; }
echo "pipe status $(false | true; echo $?) $(true | false; echo $?)"
"$sh" -c 'echo "child got $# args: $2"; exit 5' name first second; echo "child status $?"
out=$("$sh" -c 'echo to stderr >&2; echo to stdout' 2>/dev/null); echo "captured: $out"

echo "== files"
echo "written" > sh.out; echo "appended" >> sh.out
exec 3< sh.out; read l1 <&3; read l2 <&3; exec 3<&-; echo "$l1 $l2"
exec 4> sh.fd; echo "through fd 4" >&4; exec 4>&-; read back < sh.fd; echo "$back"
[ -f sh.out ] && [ -s sh.out ] && [ ! -d sh.out ] && [ sh.out -ot sh.fd -o sh.out -nt sh.fd -o 1 ] && echo "tests ok"
for f in sh.o* sh.f*; do echo "glob $f"; done; echo no-match-*
( set -o noclobber; echo again > sh.out ) 2>/dev/null; echo "noclobber $?"

echo "== traps and signals"
trap 'echo "caught USR1"' USR1; kill -USR1 $$; trap - USR1
trap 'echo "exit trap of subshell"' EXIT; ( trap 'echo "inner exit"' EXIT; exit 2 ); echo "status $?"; trap - EXIT
"$sh" -c 'trap "" TERM; kill -TERM $$; echo "TERM ignored"'; echo "status $?"
"$sh" -c 'kill -KILL $$'; s=$?; echo "killed child: $s $(kill -l $s)"
(sleep_() { i=0; while [ $i -lt 100000 ]; do i=$((i + 1)); done; }; sleep_; exit 9) & p1=$!
(exit 4) & p2=$!
wait $p2; echo "second job $?"; wait $p1; echo "first job $?"
(set -e; false; echo "not reached"); echo "errexit status $?"
eval 'echo "eval $((6 * 7))"'; command -v echo; type fact | { read l; echo "$l"; }
set -u; ( echo "$undefined_variable" ) 2>/dev/null; echo "nounset $?"
exit 42
